package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	"notepad-go/internal/notepad"
	"notepad-go/internal/session"
)

type testEnv struct {
	app        *app
	ws         *notepad.Workspace
	store      *session.Store
	dir        string
	tt         *ui.Tester
	theme      []appearance.Mode
	lastMsg    mygo.MessageOptions
	msgCount   int
	nextButton int
}

func newTestEnv(t *testing.T, ws *notepad.Workspace) *testEnv {
	t.Helper()
	dir := t.TempDir()
	store := session.NewStore(dir)
	env := &testEnv{ws: ws, store: store, dir: dir}
	env.app = newApp(ws, store, func(m appearance.Mode) {
		env.theme = append(env.theme, m)
	})
	env.app.messageDialog = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		env.lastMsg = opts
		env.msgCount++
		return mygo.MessageResult{Button: env.nextButton}, nil
	}
	env.tt = ui.NewTester(env.app.view, 1000, 700)
	return env
}

func (e *testEnv) replyButton(t *testing.T, label string) int {
	t.Helper()
	for i, b := range e.lastMsg.Buttons {
		if b == label {
			return i
		}
	}
	t.Fatalf("button %q not found in %q", label, e.lastMsg.Buttons)
	return -1
}

func newDefaultEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnv(t, notepad.New(appearance.Default()))
}

func (e *testEnv) focusEditor(t *testing.T) {
	t.Helper()
	if err := e.tt.Click("Editor de texto"); err != nil {
		t.Fatalf("focus editor: %v (texts %q)", err, e.tt.Texts())
	}
}

func (e *testEnv) typeText(s string) {
	e.tt.Type(s)
	e.tt.Frame()
}

func (e *testEnv) closeTabUI(t *testing.T, title string) {
	t.Helper()
	if err := e.tt.Hover(title); err != nil {
		t.Fatalf("hover tab %q: %v", title, err)
	}
	if err := e.tt.Click("Cerrar pestaña"); err != nil {
		t.Fatalf("click close tab: %v (texts %q)", err, e.tt.Texts())
	}
	e.tt.Frame()
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInitialView(t *testing.T) {
	e := newDefaultEnv(t)
	if !e.tt.HasText("Sin título") {
		t.Errorf("initial texts = %q", e.tt.Texts())
	}
	if !e.tt.HasText("100 %") {
		t.Errorf("default zoom not shown: %q", e.tt.Texts())
	}
	if !e.tt.HasText("Autoguardado") || !e.tt.HasText("UTF-8") || !e.tt.HasText("Texto sin formato") {
		t.Errorf("status texts = %q", e.tt.Texts())
	}
	if !e.tt.HasText("Archivo") || !e.tt.HasText("Editar") || !e.tt.HasText("Ver") {
		t.Errorf("toolbar menus missing: %q", e.tt.Texts())
	}
	if e.tt.HasText("Solo vista previa") || e.tt.HasText("Vista dividida") {
		t.Error("plain text tab should not show Markdown view controls")
	}
	if len(e.theme) == 0 || e.theme[0] != appearance.System {
		t.Errorf("initial system theme calls = %v", e.theme)
	}
	if got := e.tt.Untracked(); len(got) > 0 {
		t.Errorf("untracked reads: %v", got)
	}
	if got := e.tt.StaticEffects(); len(got) > 0 {
		t.Errorf("static effects: %v", got)
	}
}

func TestTabsTypeAndAutosaveSurviveRestart(t *testing.T) {
	e := newDefaultEnv(t)
	if err := e.tt.Click("Nueva pestaña"); err != nil {
		t.Fatal(err)
	}
	if e.ws.Len() != 2 {
		t.Fatalf("tabs after new = %d, want 2", e.ws.Len())
	}
	e.focusEditor(t)
	e.typeText("hola mundo")
	if got := e.ws.Active().Content; got != "hola mundo" {
		t.Fatalf("workspace content = %q", got)
	}
	if !e.tt.HasText("Guardando…") {
		t.Errorf("pending autosave status missing: %q", e.tt.Texts())
	}

	// Nothing is persisted until the debounce elapses.
	if _, err := os.Stat(e.store.Path); !os.IsNotExist(err) {
		t.Fatalf("session written before debounce: %v", err)
	}
	e.tt.Advance(autosaveDelay + 50*time.Millisecond)
	st, err := e.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Tabs) != 2 || st.Active != e.ws.ActiveID() {
		t.Fatalf("session tabs = %+v active=%s", st.Tabs, st.Active)
	}
	if st.Tabs[1].Content != "hola mundo" || st.Tabs[1].Path != "" {
		t.Fatalf("draft tab = %+v", st.Tabs[1])
	}

	// Simulate closing and reopening the application.
	restarted := notepad.New(appearance.Default())
	restarted.Restore(st)
	e2 := newTestEnv(t, restarted)
	if e2.ws.Len() != 2 || e2.ws.Active().Content != "hola mundo" {
		t.Fatalf("restored workspace active=%+v len=%d", e2.ws.Active(), e2.ws.Len())
	}
	d := e2.app.docs[e2.ws.ActiveID()]
	if d == nil || d.buf.String() != "hola mundo" {
		t.Fatalf("restored editor buffer = %+v", d)
	}
	if !d.core.Modified() || !e2.tt.HasText("Autoguardado") {
		t.Errorf("restored draft not shown as autosaved")
	}
	// The original workspace was not modified by the restart.
	if e.ws.Active().Content != "hola mundo" {
		t.Errorf("old workspace changed")
	}
}

func (e *testEnv) clickViewMenu(t *testing.T, labels ...string) {
	t.Helper()
	if err := e.tt.Click("Ver"); err != nil {
		t.Fatalf("open Ver menu: %v (texts %q)", err, e.tt.Texts())
	}
	if err := e.tt.ChooseMenuItem(labels...); err != nil {
		t.Fatalf("menu item %q: %v", labels, err)
	}
}

func TestFontSizeControlsAndPersistence(t *testing.T) {
	e := newDefaultEnv(t)
	e.clickViewMenu(t, "Aumentar tamaño de fuente")
	e.tt.Frame()
	if got := e.ws.Prefs().FontSize; got != 15 {
		t.Fatalf("font size = %v, want 15", got)
	}
	if !e.tt.HasText("107 %") {
		t.Errorf("107 %% not shown: %q", e.tt.Texts())
	}
	st, err := e.store.Load()
	if err != nil || st.Appearance.FontSize != 15 {
		t.Fatalf("persisted font size = %v, %v", st.Appearance.FontSize, err)
	}
	if d := e.app.docs[e.ws.ActiveID()]; d.st.Font.Size != 15 {
		t.Errorf("editor font = %v, want 15", d.st.Font.Size)
	}

	e.clickViewMenu(t, "Reducir tamaño de fuente")
	e.tt.Frame()
	if got := e.ws.Prefs().FontSize; got != 14 {
		t.Fatalf("font size after zoom out = %v", got)
	}
	e.app.setFontSize(appearance.MinFontSize - 10)
	e.tt.Frame()
	if got := e.ws.Prefs().FontSize; got != appearance.MinFontSize {
		t.Fatalf("clamped font size = %v, want %v", got, appearance.MinFontSize)
	}
	e.app.resetFont()
	e.tt.Frame()
	if got := e.ws.Prefs().FontSize; got != appearance.DefaultFontSize || !e.tt.HasText("100 %") {
		t.Fatalf("reset font = %v, texts %q", got, e.tt.Texts())
	}
}

func TestThemeSelectUpdatesPreferenceAndSystemAppearance(t *testing.T) {
	e := newDefaultEnv(t)
	e.clickViewMenu(t, "Tema", "Oscuro")
	e.tt.Frame()
	if got := e.ws.Prefs().Mode; got != appearance.Dark {
		t.Fatalf("mode = %q, want dark", got)
	}
	if e.app.themeMode.Peek() != "dark" {
		t.Errorf("theme signal = %q", e.app.themeMode.Peek())
	}
	if len(e.theme) == 0 || e.theme[len(e.theme)-1] != appearance.Dark {
		t.Errorf("system theme calls = %v", e.theme)
	}
	st, err := e.store.Load()
	if err != nil || st.Appearance.Mode != appearance.Dark {
		t.Fatalf("persisted mode = %q, %v", st.Appearance.Mode, err)
	}

	// System remains available again after choosing a fixed mode.
	e.clickViewMenu(t, "Tema", "Sistema")
	e.tt.Frame()
	if e.ws.Prefs().Mode != appearance.System || e.theme[len(e.theme)-1] != appearance.System {
		t.Errorf("mode=%q theme=%v", e.ws.Prefs().Mode, e.theme)
	}
}

func brightness(c color.RGBA) int {
	return int(c.R)*3 + int(c.G)*6 + int(c.B)
}

func TestFixedThemeOverridesSystemAppearance(t *testing.T) {
	e := newDefaultEnv(t)
	e.tt.SetDark(true)
	e.tt.Frame()
	dark := e.tt.Image().RGBAAt(500, 350)

	e.clickViewMenu(t, "Tema", "Claro")
	e.tt.Frame()
	light := e.tt.Image().RGBAAt(500, 350)
	if brightness(light) <= brightness(dark) {
		t.Fatalf("light theme did not override dark system: dark=%08x light=%08x", dark, light)
	}
	// The operating system's appearance changing again must not override a
	// fixed choice.
	e.tt.SetDark(false)
	e.tt.Frame()
	e.tt.SetDark(true)
	e.tt.Frame()
	stillLight := e.tt.Image().RGBAAt(500, 350)
	if brightness(stillLight) <= brightness(dark) {
		t.Fatalf("fixed light theme followed the system: dark=%08x stillLight=%08x", dark, stillLight)
	}

	// Back to System: it follows the dark desktop again.
	e.clickViewMenu(t, "Tema", "Sistema")
	e.tt.Frame()
	sys := e.tt.Image().RGBAAt(500, 350)
	if brightness(sys) >= brightness(light) {
		t.Fatalf("system mode did not follow dark desktop: sys=%08x light=%08x", sys, light)
	}
}

func TestMarkdownPreviewModes(t *testing.T) {
	ws := notepad.New(appearance.Default())
	blank := ws.ActiveID()
	md := ws.NewUntitled(documents.Markdown)
	ws.Close(blank)
	ws.SetContent(md.ID, "# Hola\n\nTexto **negrita**.")
	e := newTestEnv(t, ws)
	if !e.tt.HasText("Texto sin formato") || !e.tt.HasText("Markdown") {
		t.Fatalf("mode control missing: %q", e.tt.Texts())
	}
	if !e.tt.HasText("Solo editor") || !e.tt.HasText("Vista dividida") || !e.tt.HasText("Solo vista previa") {
		t.Fatalf("markdown view buttons missing: %q", e.tt.Texts())
	}
	// Markdown opens side by side, with both source and rendered preview.
	if e.ws.Active().ViewMode != documents.ViewSplit {
		t.Fatalf("initial view mode = %v, want split", e.ws.Active().ViewMode)
	}
	if !e.tt.HasText("Hola") || !e.tt.HasText("negrita") {
		t.Errorf("split preview did not render markdown: %q", e.tt.Texts())
	}
	if err := e.tt.Click("Solo vista previa"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Active().ViewMode != documents.ViewPreview {
		t.Fatalf("view mode = %v, want preview", e.ws.Active().ViewMode)
	}
	if !e.tt.HasText("Hola") || !e.tt.HasText("negrita") {
		t.Errorf("preview-only did not render markdown: %q", e.tt.Texts())
	}
	if !e.tt.HasText("Markdown") || !e.tt.HasText("UTF-8") {
		t.Errorf("markdown status missing: %q", e.tt.Texts())
	}
	// View mode is persisted in the session.
	e.tt.Advance(autosaveDelay + 20*time.Millisecond)
	st, err := e.store.Load()
	if err != nil || len(st.Tabs) != 1 || st.Tabs[0].ViewMode != documents.ViewPreview {
		t.Fatalf("view mode not persisted: %+v, %v", st.Tabs, err)
	}
	if err := e.tt.Click("Solo editor"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Active().ViewMode != documents.ViewEdit {
		t.Fatalf("view mode = %v, want editor", e.ws.Active().ViewMode)
	}
	// Switching the tab to plain text hides Markdown controls and the preview.
	if err := e.tt.Click("Texto sin formato"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Active().Kind != documents.Text || e.ws.Active().ViewMode != documents.ViewEdit {
		t.Fatalf("after plain text mode: %+v", e.ws.Active())
	}
	if e.tt.HasText("Solo vista previa") || e.tt.HasText("Vista dividida") {
		t.Errorf("view mode buttons still shown for plain text: %q", e.tt.Texts())
	}
	if err := e.tt.Click("Markdown"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Active().Kind != documents.Markdown || e.ws.Active().ViewMode != documents.ViewSplit {
		t.Fatalf("after Markdown mode: %+v", e.ws.Active())
	}
}

func TestDirtyClosePromptCancelAndDiscard(t *testing.T) {
	e := newDefaultEnv(t)
	e.focusEditor(t)
	e.typeText("borrador")

	e.nextButton = 2 // Cancelar
	e.closeTabUI(t, "Sin título")
	if e.msgCount != 1 {
		t.Fatalf("expected 1 native dialog, got %d", e.msgCount)
	}
	if e.lastMsg.Type != mygo.MessageWarning || e.lastMsg.Message != "¿Guardar cambios en “Sin título”?" {
		t.Fatalf("unexpected close dialog: %+v", e.lastMsg)
	}
	if e.replyButton(t, "Guardar") != 0 || e.replyButton(t, "Descartar") != 1 || e.replyButton(t, "Cancelar") != 2 {
		t.Fatalf("unexpected buttons: %q", e.lastMsg.Buttons)
	}
	if e.ws.Len() != 1 || e.ws.Active().Content != "borrador" {
		t.Fatalf("cancel lost the draft: len=%d content=%q", e.ws.Len(), e.ws.Active().Content)
	}
	if e.app.activeIndex.Peek() != 0 {
		t.Errorf("active tab index after cancel = %d", e.app.activeIndex.Peek())
	}

	e.nextButton = 1 // Descartar
	e.closeTabUI(t, "Sin título")
	if e.msgCount != 2 {
		t.Fatalf("expected 2 native dialogs, got %d", e.msgCount)
	}
	if e.ws.Len() != 1 || e.ws.Active().Content != "" {
		t.Fatalf("discard left: len=%d content=%q", e.ws.Len(), e.ws.Active().Content)
	}
	st, err := e.store.Load()
	if err != nil || len(st.Tabs) != 1 || st.Tabs[0].Content != "" {
		t.Fatalf("discarded draft still in session: %+v, %v", st.Tabs, err)
	}
}

func TestClosePromptSavesToExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	if err := os.WriteFile(path, []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := notepad.New(appearance.Default())
	blank := ws.ActiveID()
	if _, err := ws.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	ws.Close(blank)
	e := newTestEnv(t, ws)
	e.focusEditor(t)
	e.typeText(" mundo")
	e.nextButton = 0 // Guardar
	e.closeTabUI(t, "nota.txt")
	if e.msgCount != 1 {
		t.Fatalf("expected 1 native dialog, got %d", e.msgCount)
	}
	if got := readFileString(t, path); got != "hola mundo" {
		t.Fatalf("saved file = %q", got)
	}
	if e.ws.Len() != 1 || e.ws.Active().Path != "" {
		t.Fatalf("tab did not close to a new untitled: %+v", e.ws.Active())
	}
}

func TestConflictDialogKeepsDraftThenOverwrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := notepad.New(appearance.Default())
	blank := ws.ActiveID()
	if _, err := ws.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	ws.Close(blank)
	e := newTestEnv(t, ws)
	e.focusEditor(t)
	e.typeText(" mío")
	if err := os.WriteFile(path, []byte("externo"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.app.refreshConflicts()
	e.tt.Frame()
	if !e.tt.HasText("Conflicto") {
		t.Fatalf("conflict status not shown: %q", e.tt.Texts())
	}

	// Canceling leaves both the external file and the draft untouched.
	e.nextButton = 2 // Cancelar
	e.app.saveActive()
	e.tt.Frame()
	if e.msgCount != 1 || e.lastMsg.Message != "El archivo cambió en otro programa" {
		t.Fatalf("conflict dialog not shown: count=%d msg=%+v", e.msgCount, e.lastMsg)
	}
	if e.replyButton(t, "Guardar como…") != 0 || e.replyButton(t, "Sobrescribir") != 1 || e.replyButton(t, "Cancelar") != 2 {
		t.Fatalf("unexpected conflict buttons: %q", e.lastMsg.Buttons)
	}
	if got := readFileString(t, path); got != "externo" {
		t.Fatalf("external file overwritten on cancel: %q", got)
	}
	if e.ws.Active().Content != "original mío" || !e.ws.Active().Modified() {
		t.Fatalf("draft lost: %+v", e.ws.Active())
	}

	e.nextButton = 1 // Sobrescribir
	e.app.saveActive()
	e.tt.Frame()
	if e.msgCount != 2 {
		t.Fatalf("expected 2 native dialogs, got %d", e.msgCount)
	}
	if got := readFileString(t, path); got != "original mío" {
		t.Fatalf("overwrite wrote %q", got)
	}
	if e.ws.Active().Conflict || e.ws.Active().Modified() {
		t.Fatalf("doc after overwrite: %+v", e.ws.Active())
	}
	if !e.tt.HasText("Autoguardado") {
		t.Errorf("autosaved status missing: %q", e.tt.Texts())
	}
}

func TestUntitledSaveAsWritesMarkdownAndUpdatesUI(t *testing.T) {
	e := newDefaultEnv(t)
	e.focusEditor(t)
	e.typeText("# Borrador")
	target := filepath.Join(e.dir, "elegido.md")
	// Tests have no native window; finishSaveAs is what the chooser callback
	// runs through dispatch once a path is picked.
	e.app.finishSaveAs(e.ws.ActiveID(), target)
	e.tt.Frame()
	if e.ws.Active().Path != target || e.ws.Active().Kind != documents.Markdown {
		t.Fatalf("after Save As: %+v", e.ws.Active())
	}
	if got := readFileString(t, target); got != "# Borrador" {
		t.Fatalf("saved content = %q", got)
	}
	if !e.tt.HasText("Vista dividida") || !e.tt.HasText("Solo vista previa") {
		t.Errorf("Markdown controls not shown after Save As: %q", e.tt.Texts())
	}
}

func TestSaveAsAddsExtensionWhenMissing(t *testing.T) {
	e := newDefaultEnv(t)
	e.focusEditor(t)
	e.typeText("contenido")
	target := filepath.Join(e.dir, "sinextension")
	e.app.finishSaveAs(e.ws.ActiveID(), target)
	e.tt.Frame()
	want := target + ".txt"
	if e.ws.Active().Path != want {
		t.Fatalf("path = %q, want %q", e.ws.Active().Path, want)
	}
	if got := readFileString(t, want); got != "contenido" {
		t.Fatalf("file = %q", got)
	}
}

func TestInvalidExtensionShowsErrorDialog(t *testing.T) {
	e := newDefaultEnv(t)
	e.app.finishSaveAs(e.ws.ActiveID(), filepath.Join(e.dir, "archivo.rtf"))
	e.tt.Frame()
	if e.msgCount != 1 || e.lastMsg.Type != mygo.MessageError || e.lastMsg.Message != "Extensión no admitida" {
		t.Fatalf("error dialog not shown: count=%d msg=%+v", e.msgCount, e.lastMsg)
	}
	if e.replyButton(t, "Aceptar") != 0 {
		t.Fatalf("unexpected error dialog buttons: %q", e.lastMsg.Buttons)
	}
	if e.ws.Active().Path != "" {
		t.Fatalf("document adopted invalid path: %q", e.ws.Active().Path)
	}
}

func TestOpenPathAddsTabAndActivatesIt(t *testing.T) {
	e := newDefaultEnv(t)
	path := filepath.Join(e.dir, "nueva.md")
	if err := os.WriteFile(path, []byte("# Nueva"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.app.openPath(path); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Len() != 2 || e.ws.Active().Path != path {
		t.Fatalf("open path: len=%d active=%+v", e.ws.Len(), e.ws.Active())
	}
	if !e.tt.HasText("nueva.md") || !e.tt.HasText("Vista dividida") {
		t.Errorf("opened markdown tab not shown: %q", e.tt.Texts())
	}
	// Reopening the same path activates the existing tab instead of duplicating it.
	e.app.activeIndex.Set(0)
	e.tt.Frame()
	if err := e.app.openPath(path); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if e.ws.Len() != 2 || e.ws.Active().Path != path {
		t.Fatalf("reopen duplicated tab: len=%d active=%+v", e.ws.Len(), e.ws.Active())
	}
}
