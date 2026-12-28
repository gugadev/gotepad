package notepad

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	"notepad-go/internal/session"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNewWorkspace(t *testing.T) {
	w := New(appearance.State{})
	if w.Len() != 1 || w.Active() == nil || w.Active().Kind != documents.Text {
		t.Fatalf("new workspace = %+v", w.Docs())
	}
	if w.Prefs() != appearance.Default() {
		t.Errorf("prefs = %+v, want defaults", w.Prefs())
	}
}

func TestOpenAndSaveFormats(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "nota.txt")
	md := filepath.Join(dir, "readme.md")
	writeFile(t, txt, "hola")
	writeFile(t, md, "# Título")

	w := New(appearance.Default())
	d1, err := w.OpenPath(txt)
	if err != nil {
		t.Fatal(err)
	}
	if d1.Kind != documents.Text || d1.Content != "hola" || d1.Modified() {
		t.Fatalf("opened txt = %+v", d1)
	}
	// Opening the same path again activates the existing tab.
	again, err := w.OpenPath(txt)
	if err != nil || again != d1 || w.Len() != 2 {
		t.Fatalf("reopen: same=%v len=%d err=%v", again == d1, w.Len(), err)
	}

	d2, err := w.OpenPath(md)
	if err != nil {
		t.Fatal(err)
	}
	if d2.Kind != documents.Markdown || d2.ViewMode != documents.ViewSplit {
		t.Fatalf("opened md = %+v", d2)
	}
	if !w.SetViewMode(d2.ID, documents.ViewPreview) || d2.ViewMode != documents.ViewPreview {
		t.Fatal("preview mode not set")
	}
	if w.SetViewMode(d1.ID, documents.ViewPreview) || d1.ViewMode != documents.ViewEdit {
		t.Fatal("plain text left editor mode")
	}

	w.SetContent(d2.ID, "# Cambiado\n")
	if !d2.Modified() {
		t.Fatal("markdown not dirty after edit")
	}
	if err := w.Save(d2.ID, false); err != nil {
		t.Fatal(err)
	}
	if d2.Modified() || readFile(t, md) != "# Cambiado\n" {
		t.Fatalf("save failed: content=%q file=%q", d2.Content, readFile(t, md))
	}
}

func TestOpenRejectsUnsupportedAndMissing(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "foto.png")
	writeFile(t, bad, "x")
	w := New(appearance.Default())
	if _, err := w.OpenPath(bad); !errors.Is(err, documents.ErrUnsupportedExtension) {
		t.Fatalf("unsupported error = %v", err)
	}
	if _, err := w.OpenPath(filepath.Join(dir, "no-existe.txt")); err == nil {
		t.Fatal("opening a missing file succeeded")
	}
}

func TestSaveAsChangesKindAndPath(t *testing.T) {
	dir := t.TempDir()
	w := New(appearance.Default())
	d := w.Active()
	w.SetContent(d.ID, "# Hola")
	if err := w.Save(d.ID, false); !errors.Is(err, ErrNoPath) {
		t.Fatalf("Save untitled error = %v, want ErrNoPath", err)
	}
	target := filepath.Join(dir, "nueva.md")
	if err := w.SaveAs(d.ID, target); err != nil {
		t.Fatal(err)
	}
	if d.Path != target || d.Kind != documents.Markdown || d.Modified() {
		t.Fatalf("after SaveAs: %+v", d)
	}
	if readFile(t, target) != "# Hola" {
		t.Fatalf("saved content = %q", readFile(t, target))
	}
	if err := w.SaveAs(d.ID, filepath.Join(dir, "nueva.rtf")); !errors.Is(err, documents.ErrUnsupportedExtension) {
		t.Fatalf("SaveAs unsupported error = %v", err)
	}
}

func TestConflictKeepsDraftUntilOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	writeFile(t, path, "original")
	w := New(appearance.Default())
	d, err := w.OpenPath(path)
	if err != nil {
		t.Fatal(err)
	}
	w.SetContent(d.ID, "mi borrador")

	// Another program changes the file.
	writeFile(t, path, "cambio externo")
	if !d.Modified() || !w.HasConflict(d) {
		t.Fatalf("expected conflict: modified=%v hasConflict=%v", d.Modified(), w.HasConflict(d))
	}
	if !w.RefreshConflicts() || !d.Conflict {
		t.Fatal("RefreshConflicts did not flag the dirty document")
	}
	if err := w.Save(d.ID, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save error = %v, want ErrConflict", err)
	}
	if readFile(t, path) != "cambio externo" {
		t.Fatalf("Save overwrote the external change: %q", readFile(t, path))
	}
	if d.Content != "mi borrador" || !d.Modified() {
		t.Fatalf("draft lost on conflict: %+v", d)
	}
	if err := w.Save(d.ID, true); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != "mi borrador" || d.Conflict || d.Modified() {
		t.Fatalf("forced save failed: file=%q doc=%+v", readFile(t, path), d)
	}
}

func TestRefreshConflictsIgnoresCleanDocuments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	writeFile(t, path, "original")
	w := New(appearance.Default())
	d, _ := w.OpenPath(path)
	writeFile(t, path, "otro")
	if w.RefreshConflicts() || d.Conflict {
		t.Fatal("clean document should not show a conflict badge")
	}
	// Saving it still asks before replacing the other program's version.
	if err := w.Save(d.ID, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save clean externally changed file error = %v", err)
	}
}

func TestCloseChoosesNeighborAndKeepsOneTab(t *testing.T) {
	w := New(appearance.Default())
	a := w.Active()
	b := w.NewUntitled(documents.Text)
	c := w.NewUntitled(documents.Markdown)
	if w.ActiveID() != c.ID {
		t.Fatalf("active = %s, want c", w.ActiveID())
	}
	w.SetActive(b.ID)
	w.Close(b.ID) // next to the right is c
	if w.ActiveID() != c.ID {
		t.Fatalf("closing active middle chose %s, want c", w.ActiveID())
	}
	w.SetActive(a.ID)
	w.Close(a.ID) // last becomes first remaining? a is index 0 of [a,c] -> next c
	if w.ActiveID() != c.ID {
		t.Fatalf("closing active first chose %s, want c", w.ActiveID())
	}
	w.NewUntitled(documents.Text)
	w.SetActive(c.ID)
	w.Close(c.ID) // index 0 of 2 -> next remains
	if w.ActiveID() != w.DocAt(0).ID {
		t.Fatalf("closing at index 0 chose %s", w.ActiveID())
	}
	for w.Len() > 1 {
		w.Close(w.DocAt(0).ID)
	}
	w.Close(w.DocAt(0).ID)
	if w.Len() != 1 || w.Active().Path != "" || w.Active().Content != "" {
		t.Fatalf("closing last tab left %+v", w.Active())
	}
}

func TestMoveTab(t *testing.T) {
	w := New(appearance.Default())
	a := w.Active()
	b := w.NewUntitled(documents.Text)
	c := w.NewUntitled(documents.Text)
	// Move c before a (from 2 to 0).
	if !w.MoveTab(2, 0) {
		t.Fatal("MoveTab returned false")
	}
	got := w.Docs()
	if got[0] != c || got[1] != a || got[2] != b {
		t.Fatalf("after move: %v", []string{got[0].ID, got[1].ID, got[2].ID})
	}
	// Move a to the end (from 1 to 3).
	if !w.MoveTab(1, 3) {
		t.Fatal("MoveTab to end returned false")
	}
	got = w.Docs()
	if got[0] != c || got[1] != b || got[2] != a {
		t.Fatalf("after move to end: %v", []string{got[0].ID, got[1].ID, got[2].ID})
	}
	// No-op moves are reported as unchanged.
	if w.MoveTab(0, 0) || w.MoveTab(0, 1) || w.MoveTab(9, 0) {
		t.Fatal("invalid or no-op move reported a change")
	}
}

func TestRestorePreservesTabsDraftsAndPreferences(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.md")
	writeFile(t, path, "guardado")
	w := New(appearance.State{Mode: appearance.Dark, FontSize: 19})
	blankID := w.ActiveID()
	d, _ := w.OpenPath(path)
	w.Close(blankID)
	w.SetViewMode(d.ID, documents.ViewPreview)
	w.SetContent(d.ID, "borrador")
	untitled := w.NewUntitled(documents.Text)
	w.SetContent(untitled.ID, "nota nueva")
	st := w.Snapshot()

	restored := New(appearance.Default())
	restored.Restore(st)
	if restored.Prefs() != (appearance.State{Mode: appearance.Dark, FontSize: 19}) {
		t.Fatalf("prefs = %+v", restored.Prefs())
	}
	if restored.ActiveID() != untitled.ID || restored.Len() != 2 {
		t.Fatalf("active=%s len=%d", restored.ActiveID(), restored.Len())
	}
	rd := restored.Doc(d.ID)
	if rd == nil || rd.Content != "borrador" || rd.SavedContent != "guardado" || !rd.Modified() ||
		rd.Kind != documents.Markdown || rd.ViewMode != documents.ViewPreview || rd.Conflict {
		t.Fatalf("restored file doc = %+v", rd)
	}
	ru := restored.Doc(untitled.ID)
	if ru == nil || ru.Content != "nota nueva" || ru.Path != "" || !ru.Modified() {
		t.Fatalf("restored untitled doc = %+v", ru)
	}
}

func TestRestoreAdoptsUpdatedCleanFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	writeFile(t, path, "viejo")
	w := New(appearance.Default())
	d, _ := w.OpenPath(path)
	st := w.Snapshot()
	writeFile(t, path, "nuevo")
	w.Restore(st)
	rd := w.Doc(d.ID)
	if rd.Content != "nuevo" || rd.SavedContent != "nuevo" || rd.Modified() || rd.Conflict {
		t.Fatalf("restored clean doc = %+v", rd)
	}
}

func TestRestoreKeepsDirtyDraftOnExternalChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	writeFile(t, path, "original")
	w := New(appearance.Default())
	d, _ := w.OpenPath(path)
	w.SetContent(d.ID, "draft")
	st := w.Snapshot()
	writeFile(t, path, "modificado por otro")
	w.Restore(st)
	rd := w.Doc(d.ID)
	if rd == nil || rd.Content != "draft" || rd.SavedContent != "original" || !rd.Conflict || !rd.Modified() {
		t.Fatalf("restored conflicted doc = %+v", rd)
	}
	if readFile(t, path) != "modificado por otro" {
		t.Fatal("restore wrote to the file")
	}
	if err := w.Save(rd.ID, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save error = %v, want ErrConflict", err)
	}
}

func TestRestoreMissingFileKeepsDraft(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	writeFile(t, path, "original")
	w := New(appearance.Default())
	d, _ := w.OpenPath(path)
	w.SetContent(d.ID, "draft")
	st := w.Snapshot()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.Restore(st)
	rd := w.Doc(d.ID)
	if rd == nil || rd.Content != "draft" || !rd.Conflict {
		t.Fatalf("restored deleted doc = %+v", rd)
	}
	if err := w.Save(rd.ID, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("Save error = %v, want ErrConflict", err)
	}
	if err := w.Save(rd.ID, true); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != "draft" {
		t.Fatalf("recreated file = %q", readFile(t, path))
	}
}

func TestRestoreEmptySessionCreatesUntitled(t *testing.T) {
	w := New(appearance.Default())
	w.Restore(session.State{})
	if w.Len() != 1 || w.Active() == nil || w.Prefs() != appearance.Default() {
		t.Fatalf("restored empty = %+v prefs=%+v", w.Docs(), w.Prefs())
	}
}

func TestSessionSnapshotIsIndependent(t *testing.T) {
	w := New(appearance.Default())
	w.SetContent(w.ActiveID(), "uno")
	st := w.Snapshot()
	w.SetContent(w.ActiveID(), "dos")
	if st.Tabs[0].Content != "uno" {
		t.Fatalf("snapshot changed with workspace: %q", st.Tabs[0].Content)
	}
}

func TestAppearanceMethods(t *testing.T) {
	w := New(appearance.Default())
	w.ZoomIn()
	if w.Prefs().FontSize != 15 {
		t.Fatalf("after zoom in: %v", w.Prefs().FontSize)
	}
	w.ZoomOut()
	w.ZoomOut()
	if w.Prefs().FontSize != 13 {
		t.Fatalf("after two zoom outs: %v", w.Prefs().FontSize)
	}
	w.ResetFont()
	w.SetTheme(appearance.Dark)
	if w.Prefs().Mode != appearance.Dark || w.Prefs().FontSize != appearance.DefaultFontSize {
		t.Fatalf("prefs = %+v", w.Prefs())
	}
	if !w.WordWrap() {
		t.Fatal("default WordWrap = false, want true")
	}
	if got := w.ToggleWordWrap(); got || w.WordWrap() {
		t.Fatalf("ToggleWordWrap = %v, WordWrap = %v", got, w.WordWrap())
	}
	w.SetWordWrap(true)
	if !w.WordWrap() {
		t.Fatal("SetWordWrap(true) did not enable wrap")
	}
}

func TestUniqueUntitledNames(t *testing.T) {
	w := New(appearance.Default())
	a := w.Active()
	b := w.NewUntitled(documents.Text)
	c := w.NewUntitled(documents.Markdown)
	if a.Title() != "Sin título" || b.Title() != "Sin título 2" || c.Title() != "Sin título 3" {
		t.Fatalf("titles = (%q, %q, %q)", a.Title(), b.Title(), c.Title())
	}
	w.Close(b.ID)
	d := w.NewUntitled(documents.Text)
	if d.Title() != "Sin título 2" {
		t.Fatalf("reused title = %q, want Sin título 2", d.Title())
	}
}
