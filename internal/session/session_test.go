package session

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	want := State{
		Tabs: []Tab{{
			ID: "a", Path: "/tmp/nota.md", Kind: documents.Markdown,
			Content: "# Borrador", SavedContent: "# Guardado", DiskHash: "abc", ViewMode: documents.ViewSplit,
		}, {
			ID: "b", Kind: documents.Text, Content: "sin guardar",
		}},
		Active:     "b",
		Appearance: appearance.State{Mode: appearance.Dark, FontSize: 18},
	}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != Version || got.Active != want.Active || got.Appearance != want.Appearance {
		t.Fatalf("loaded state = %+v", got)
	}
	if len(got.Tabs) != 2 || got.Tabs[0] != want.Tabs[0] || got.Tabs[1] != want.Tabs[1] {
		t.Fatalf("loaded tabs = %+v", got.Tabs)
	}
	info, err := os.Stat(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("session permissions = %v, want owner-only", info.Mode().Perm())
	}
}

func TestMissingIsEmpty(t *testing.T) {
	store := NewStore(t.TempDir())
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Tabs) != 0 {
		t.Fatalf("unexpected tabs: %+v", st.Tabs)
	}
	if def := st.Appearance.Normalized(); def != appearance.Default() {
		t.Fatalf("zero appearance normalizes to %+v", def)
	}
}

func TestCorruptSessionErrors(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := os.WriteFile(store.Path, []byte(`{"tabs": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), "dañada") {
		t.Fatalf("Load corrupt error = %v", err)
	}
}

func TestBackupCorruptPreservesFile(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	original := `{"version":1,"tabs":[`
	if err := os.WriteFile(store.Path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	backup, err := store.BackupCorrupt()
	if err != nil {
		t.Fatal(err)
	}
	if backup == store.Path || !strings.Contains(filepath.Base(backup), ".corrupt-") {
		t.Fatalf("backup path = %q", backup)
	}
	if _, err := os.Stat(store.Path); !os.IsNotExist(err) {
		t.Fatalf("original still at session path: %v", err)
	}
	data, err := os.ReadFile(backup)
	if err != nil || string(data) != original {
		t.Fatalf("backup content = %q, %v", data, err)
	}
}

func TestFutureVersionRejected(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := os.WriteFile(store.Path, []byte(`{"version":99,"tabs":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), "versión 99") {
		t.Fatalf("Load future version error = %v", err)
	}
}

func TestSaveIsAtomicAndKeepsOldFileOnBadTarget(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	first := State{Tabs: []Tab{{ID: "a", Kind: documents.Text, Content: "primero"}}}
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	// A leftover temp file from an interrupted write must not replace or
	// corrupt the last complete session.
	leftover := filepath.Join(dir, ".session.json.tmp-interrupted")
	if err := os.WriteFile(leftover, []byte(`{"version":1,"tabs":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("leftover temp file broke Load: %v", err)
	}
	if len(got.Tabs) != 1 || got.Tabs[0].Content != "primero" {
		t.Fatalf("session changed: %+v", got)
	}
	// Saving to a path blocked by a directory reports an error and leaves
	// the old file intact.
	blocked := NewStore(filepath.Join(dir, "blocked"))
	if err := os.MkdirAll(blocked.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := blocked.Save(first); err == nil {
		t.Fatal("Save into a directory succeeded")
	}
	got, err = store.Load()
	if err != nil || len(got.Tabs) != 1 || got.Tabs[0].Content != "primero" {
		t.Fatalf("old session damaged: %+v, %v", got, err)
	}
}

func TestLoadLatestRecoversFromBackup(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := store.Save(State{Tabs: []Tab{{ID: "a", Kind: documents.Text, Content: "primera"}}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(State{Tabs: []Tab{{ID: "a", Kind: documents.Text, Content: "segunda"}}}); err != nil {
		t.Fatal(err)
	}

	rec := store.LoadLatest()
	if len(rec.Warnings) != 0 || len(rec.State.Tabs) != 1 || rec.State.Tabs[0].Content != "segunda" {
		t.Fatalf("LoadLatest clean = %+v", rec)
	}

	// Corrupt the main session file; LoadLatest must recover the backup.
	if err := os.WriteFile(store.Path, []byte("basura"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = store.LoadLatest()
	if len(rec.Warnings) == 0 || len(rec.State.Tabs) != 1 || rec.State.Tabs[0].Content != "primera" {
		t.Fatalf("LoadLatest recovery = %+v", rec)
	}

	// Saving again must NOT overwrite the valid backup with the corrupt main file.
	if err := store.Save(State{Tabs: []Tab{{ID: "a", Kind: documents.Text, Content: "tercera"}}}); err != nil {
		t.Fatal(err)
	}
	bakData, err := os.ReadFile(store.BackupPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bakData), "primera") {
		t.Fatalf("backup was overwritten by corrupt main file: %s", string(bakData))
	}
}
