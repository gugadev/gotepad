package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	"notepad-go/internal/notepad"
	"notepad-go/internal/session"
)

const autosaveDelay = 350 * time.Millisecond

// docUI is the editing state of one open document: its shared core
// document, the editor buffer/state and the signals the view binds.
type docUI struct {
	core        *documents.Document
	buf         *editor.Buffer
	st          *editor.State
	kindSeg     *ui.Signal[int]
	viewSeg     *ui.Signal[int]
	previewText *ui.Signal[string]
}

type tabItem struct {
	ID       string
	Title    string
	Tooltip  string
	Dirty    bool
	Active   bool
	Conflict bool
}

// app is the UI shell around the workspace. Signals are created before the
// window's view runs so the window can be built from restored state.
type app struct {
	ws    *notepad.Workspace
	store *session.Store
	win   *mygo.Window
	ctx   *ui.Context
	docs  map[string]*docUI

	rev           *ui.Signal[int]
	activeIndex   *ui.Signal[int]
	fontSize      *ui.Signal[float32]
	wordWrap      *ui.Signal[bool]
	themeMode     *ui.Signal[string]
	splitPercent  *ui.Signal[float32]
	autosaved     *ui.Signal[bool]
	autosaveError *ui.Signal[string]

	noticeKind   *ui.Signal[string]
	noticeTitle  *ui.Signal[string]
	noticeDetail *ui.Signal[string]

	// Main-thread-only dialog context.
	pendingCloseID   string
	closeAfterSaveID string
	conflictDocID    string
	deferMessages    bool
	pendingMessages  []messageRequest

	saveCancel func()

	// applySystemTheme syncs the OS-level appearance (title bars, menus and
	// the native UI's dark/light mode). Nil in headless tests.
	applySystemTheme func(appearance.Mode)

	// File choosers and message dialogs are fields so tests can supply
	// deterministic answers without blocking on a native window.
	openChooser   func() ([]string, error)
	saveChooser   func(defaultPath string) (string, error)
	messageDialog func(mygo.MessageOptions) (mygo.MessageResult, error)

	menu       *mygo.Menu
	themeItems map[appearance.Mode]*mygo.MenuItem
	iconPNG    []byte
}

type messageRequest struct {
	opts     mygo.MessageOptions
	onResult func(mygo.MessageResult, error)
}

func newApp(ws *notepad.Workspace, store *session.Store, applyTheme func(appearance.Mode)) *app {
	prefs := ws.Prefs().Normalized()
	a := &app{
		ws:               ws,
		store:            store,
		docs:             make(map[string]*docUI),
		rev:              ui.NewSignal(0),
		activeIndex:      ui.NewSignal(ws.ActiveIndex()),
		fontSize:         ui.NewSignal(prefs.FontSize),
		wordWrap:         ui.NewSignal(prefs.WordWrap()),
		themeMode:        ui.NewSignal(string(prefs.Mode)),
		splitPercent:     ui.NewSignal[float32](50),
		autosaved:        ui.NewSignal(true),
		autosaveError:    ui.NewSignal(""),
		noticeKind:       ui.NewSignal(""),
		noticeTitle:      ui.NewSignal(""),
		noticeDetail:     ui.NewSignal(""),
		applySystemTheme: applyTheme,
		themeItems:       make(map[appearance.Mode]*mygo.MenuItem),
	}
	for _, core := range ws.Docs() {
		a.ensureUIDoc(core)
	}
	a.openChooser = func() ([]string, error) {
		return mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.win,
			Title:    "Abrir",
			Filters:  openFilters(),
			Multiple: true,
		})
	}
	a.saveChooser = func(defaultPath string) (string, error) {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "Guardar como",
			DefaultPath: defaultPath,
			Filters:     saveFilters(),
		})
	}
	a.messageDialog = func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.Dialog.Message(opts)
	}
	return a
}

func openFilters() []mygo.FileFilter {
	return []mygo.FileFilter{
		{Name: "Documentos de texto y Markdown", Extensions: []string{"txt", "text", "log", "md", "markdown", "mdown", "mkd"}},
		{Name: "Texto sin formato (*.txt, *.text, *.log)", Extensions: []string{"txt", "text", "log"}},
		{Name: "Markdown (*.md, *.markdown)", Extensions: []string{"md", "markdown", "mdown", "mkd"}},
	}
}

func saveFilters() []mygo.FileFilter {
	return []mygo.FileFilter{
		{Name: "Texto sin formato (*.txt)", Extensions: []string{"txt", "text", "log"}},
		{Name: "Markdown (*.md)", Extensions: []string{"md", "markdown", "mdown", "mkd"}},
	}
}

// ensureUIDoc returns the UI editing state for core, creating it on first
// sight and reusing any existing buffer afterwards.
func (a *app) ensureUIDoc(core *documents.Document) *docUI {
	if d, ok := a.docs[core.ID]; ok {
		d.core = core
		return d
	}
	buf := editor.NewBuffer(core.Content)
	st := &editor.State{
		Buffer:         buf,
		Font:           editor.Font{Size: a.ws.Prefs().FontSize},
		SoftWrap:       a.ws.WordWrap(),
		LineNumbers:    editor.LineNumbersOff,
		NoFolding:      true,
		NoStickyScroll: true,
		NoAutoClose:    true,
		NoActiveLine:   true,
		Label:          "Editor de texto",
	}
	d := &docUI{
		core:        core,
		buf:         buf,
		st:          st,
		kindSeg:     ui.NewSignal(kindIndex(core.Kind)),
		viewSeg:     ui.NewSignal(int(documents.NormalizeViewMode(core.ViewMode))),
		previewText: ui.NewSignal(buf.String()),
	}
	a.setLanguage(d, core.Kind)
	a.docs[core.ID] = d
	return d
}

func (a *app) setLanguage(d *docUI, _ documents.Kind) {
	// Keep the editor monochrome like a classic notepad; Markdown is
	// highlighted in the rendered preview instead of colouring the source.
	d.buf.SetLanguage(nil)
}

func bufferRawText(buf *editor.Buffer) string {
	var b strings.Builder
	if _, err := buf.Snapshot().WriteTo(&b); err != nil {
		return buf.String()
	}
	return b.String()
}

func (a *app) syncDocContent(id string) {
	d := a.docs[id]
	if d == nil {
		return
	}
	raw := bufferRawText(d.buf)
	if a.ws.SetContent(id, raw) {
		d.previewText.Set(d.buf.String())
	}
}

func (a *app) syncBuffersToWorkspace() {
	for _, core := range a.ws.Docs() {
		if d := a.docs[core.ID]; d != nil {
			a.ws.SetContent(core.ID, bufferRawText(d.buf))
		}
	}
}

func (a *app) touch() {
	a.rev.Update(func(n int) int { return n + 1 })
	a.updateWindowTitle()
}

func (a *app) windowTitle() string {
	d := a.ws.Active()
	if d == nil {
		return "Bloc de notas"
	}
	title := d.Title()
	if d.Modified() {
		title = "*" + title
	}
	return title + " - Bloc de notas"
}

func (a *app) updateWindowTitle() {
	if a.win != nil {
		a.win.SetTitle(a.windowTitle())
	}
}

// flushSession persists all valid buffers and the session state immediately.
// It returns true when the session is synced to disk (or no store is configured).
func (a *app) flushSession() bool {
	if a.saveCancel != nil {
		a.saveCancel()
		a.saveCancel = nil
	}
	a.syncBuffersToWorkspace()
	if a.store == nil {
		a.autosaved.Set(true)
		a.autosaveError.Set("")
		return true
	}
	if err := a.store.Save(a.ws.Snapshot()); err != nil {
		log.Printf("notepad-go: no se pudo guardar la sesión: %v", err)
		a.autosaved.Set(false)
		a.autosaveError.Set(err.Error())
		return false
	}
	a.autosaved.Set(true)
	a.autosaveError.Set("")
	return true
}

func (a *app) retrySaveNow() {
	a.saveNow()
}

func (a *app) showNotice(kind, title, detail string) {
	a.noticeKind.Set(kind)
	a.noticeTitle.Set(title)
	a.noticeDetail.Set(detail)
}

func (a *app) dismissNotice() {
	a.noticeKind.Set("")
	a.noticeTitle.Set("")
	a.noticeDetail.Set("")
}

func (a *app) scheduleAutosave() {
	if a.ctx == nil || a.store == nil {
		return
	}
	a.autosaved.Set(false)
	if a.saveCancel != nil {
		a.saveCancel()
	}
	a.saveCancel = a.ctx.After(autosaveDelay, func() {
		a.saveCancel = nil
		a.flushSession()
	})
}

func (a *app) saveNow() {
	if a.saveCancel != nil {
		a.saveCancel()
		a.saveCancel = nil
	}
	a.flushSession()
}

// ---- Theme and font ----

func (a *app) applyThemeMode(mode appearance.Mode, updateSignal bool) {
	norm := appearance.State{Mode: mode}.Normalized().Mode
	if a.ws.Prefs().Mode != norm {
		a.ws.SetTheme(norm)
		a.touch()
		a.saveNow()
	}
	if updateSignal && a.themeMode.Peek() != string(norm) {
		a.themeMode.Set(string(norm))
	}
	a.applyUITheme(norm)
	if a.applySystemTheme != nil {
		a.applySystemTheme(norm)
	}
	a.syncMenuTheme(norm)
}

// applyUITheme applies the chosen appearance to the native UI window right
// away. Following the system uses SetThemes; the fixed modes lock the
// window with SetTheme, because OS-level appearance overrides do not all
// notify already-open native windows on every platform.
func (a *app) applyUITheme(mode appearance.Mode) {
	if a.win != nil {
		switch mode {
		case appearance.Light:
			a.win.SetWindowButtonsTheme(mygo.ThemeLight)
		case appearance.Dark:
			a.win.SetWindowButtonsTheme(mygo.ThemeDark)
		default:
			a.win.SetWindowButtonsTheme(mygo.ThemeSystem)
		}
	}
	if a.ctx == nil {
		return
	}
	switch mode {
	case appearance.Light:
		a.ctx.SetTheme(appearance.Theme(false))
	case appearance.Dark:
		a.ctx.SetTheme(appearance.Theme(true))
	default:
		a.ctx.SetThemes(appearance.Theme(false), appearance.Theme(true))
	}
}

func (a *app) setThemeMode(mode appearance.Mode) {
	norm := appearance.State{Mode: mode}.Normalized().Mode
	if a.themeMode.Peek() != string(norm) {
		a.themeMode.Set(string(norm))
	}
	a.applyThemeMode(norm, false)
}

func (a *app) setFontSize(size float32) {
	size = appearance.RoundFontSize(size)
	if a.ws.Prefs().FontSize == size {
		return
	}
	a.ws.SetFontSize(size)
	a.fontSize.Set(size)
	a.touch()
	a.saveNow()
}

func (a *app) zoomIn()    { a.setFontSize(appearance.ZoomIn(a.fontSize.Peek())) }
func (a *app) zoomOut()   { a.setFontSize(appearance.ZoomOut(a.fontSize.Peek())) }
func (a *app) resetFont() { a.setFontSize(appearance.ResetFont()) }

func (a *app) setWordWrap(wrap bool) {
	if a.ws.WordWrap() == wrap && a.wordWrap.Peek() == wrap {
		return
	}
	a.ws.SetWordWrap(wrap)
	a.wordWrap.Set(wrap)
	for _, d := range a.docs {
		d.st.SoftWrap = wrap
		d.st.Refresh()
	}
	a.touch()
	a.saveNow()
}

func (a *app) toggleWordWrap() {
	a.setWordWrap(!a.ws.WordWrap())
}

func (a *app) syncMenuTheme(mode appearance.Mode) {
	for m, item := range a.themeItems {
		if item != nil {
			item.SetChecked(m == mode)
		}
	}
}

// ---- Tabs and documents ----

func (a *app) newTab() {
	core := a.ws.NewUntitled(documents.Text)
	a.ensureUIDoc(core)
	a.activeIndex.Set(a.ws.ActiveIndex())
	a.touch()
	a.scheduleAutosave()
}

func (a *app) openPath(path string) error {
	core, err := a.ws.OpenPath(path)
	if err != nil {
		return err
	}
	a.ensureUIDoc(core)
	a.activeIndex.Set(a.ws.ActiveIndex())
	a.touch()
	a.scheduleAutosave()
	a.addRecent(core.Path)
	return nil
}

func (a *app) openPaths(paths []string) []error {
	var errs []error
	for _, p := range paths {
		if err := a.openPath(p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
		}
	}
	return errs
}

func (a *app) addRecent(path string) {
	if path == "" || a.win == nil {
		return
	}
	_ = mygo.App.AddRecentDocument(path)
}

func (a *app) forceCloseTab(id string) {
	if a.ws.Doc(id) == nil {
		return
	}
	delete(a.docs, id)
	a.ws.Close(id)
	a.activeIndex.Set(a.ws.ActiveIndex())
	a.touch()
	a.saveNow()
}

func (a *app) closeTabByID(id string) {
	a.syncDocContent(id)
	d := a.ws.Doc(id)
	if d == nil {
		return
	}
	if d.Modified() {
		a.openClosePrompt(d)
		return
	}
	a.forceCloseTab(id)
}

func (a *app) closeActiveTab() {
	if id := a.ws.ActiveID(); id != "" {
		a.closeTabByID(id)
	}
}

func (a *app) closeTabFromTabs(index int) {
	docs := a.ws.Docs()
	if index < 0 || index >= len(docs) {
		return
	}
	d := docs[index]
	a.syncDocContent(d.ID)
	if core := a.ws.Doc(d.ID); core != nil && core.Modified() {
		a.openClosePrompt(core)
		// TabsBase chooses a neighbor when OnClose returns; the tab stays
		// open while the prompt is shown, so restore its selection.
		if a.ctx != nil {
			a.ctx.Post(func() { a.activeIndex.Set(a.ws.ActiveIndex()) })
		}
		return
	}
	a.forceCloseTab(d.ID)
}

func (a *app) openClosePrompt(d *documents.Document) {
	a.pendingCloseID = d.ID
	a.showMessage(mygo.MessageOptions{
		Type:               mygo.MessageWarning,
		Title:              "Bloc de notas",
		Message:            fmt.Sprintf("¿Guardar cambios en “%s”?", d.Title()),
		Detail:             "Si descartas los cambios se perderán. Si guardas, se escribirán en el archivo.",
		Buttons:            []string{"Guardar", "Descartar", "Cancelar"},
		DefaultButton:      0,
		CancelButton:       2,
		DestructiveButtons: []int{1},
	}, func(res mygo.MessageResult, err error) {
		if err != nil {
			a.cancelClose()
			a.showError("No se pudo mostrar el diálogo", err.Error())
			return
		}
		switch res.Button {
		case 0:
			a.savePendingClose()
		case 1:
			a.discardClose()
		default:
			a.cancelClose()
		}
	})
}

func (a *app) cancelClose() {
	a.pendingCloseID = ""
	a.closeAfterSaveID = ""
}

func (a *app) discardClose() {
	id := a.pendingCloseID
	a.pendingCloseID = ""
	a.closeAfterSaveID = ""
	if id != "" {
		a.forceCloseTab(id)
	}
}

func (a *app) savePendingClose() {
	id := a.pendingCloseID
	if id == "" {
		return
	}
	a.closeAfterSaveID = id
	a.saveDoc(id)
}

func kindIndex(kind documents.Kind) int {
	if documents.NormalizeKind(kind) == documents.Markdown {
		return 1
	}
	return 0
}

// setDocKind applies the document type chosen in the toolbar or a menu.
func (a *app) setDocKind(d *docUI, kind documents.Kind) {
	kind = documents.NormalizeKind(kind)
	if d.kindSeg.Peek() != kindIndex(kind) {
		d.kindSeg.Set(kindIndex(kind))
	}
	if a.ws.SetKind(d.core.ID, kind) {
		a.setLanguage(d, d.core.Kind)
		d.viewSeg.Set(int(d.core.ViewMode))
		a.touch()
		a.scheduleAutosave()
	}
}

// setDocViewMode applies editor, split or preview-only for a Markdown tab.
func (a *app) setDocViewMode(d *docUI, mode documents.ViewMode) {
	mode = documents.NormalizeViewMode(mode)
	if d.viewSeg.Peek() != int(mode) {
		d.viewSeg.Set(int(mode))
	}
	if a.ws.SetViewMode(d.core.ID, mode) {
		a.touch()
		a.scheduleAutosave()
	}
}

func (a *app) setActiveViewMode(mode documents.ViewMode) {
	id := a.ws.ActiveID()
	core := a.ws.Doc(id)
	if core == nil || core.Kind != documents.Markdown {
		return
	}
	if d := a.docs[id]; d != nil {
		a.setDocViewMode(d, mode)
	}
}

// ---- Saving ----

func (a *app) saveActive() {
	if id := a.ws.ActiveID(); id != "" {
		a.saveDoc(id)
	}
}

func (a *app) saveAsActive() {
	if id := a.ws.ActiveID(); id != "" {
		a.startSaveAs(id)
	}
}

func (a *app) saveDoc(id string) {
	a.syncDocContent(id)
	core := a.ws.Doc(id)
	if core == nil {
		return
	}
	err := a.ws.Save(id, false)
	switch {
	case err == nil:
		a.afterDocSaved(id)
	case errors.Is(err, notepad.ErrNoPath):
		a.startSaveAs(id)
	case errors.Is(err, notepad.ErrConflict):
		core.Conflict = true
		a.conflictDocID = id
		a.touch()
		a.showConflictPrompt(core)
	default:
		a.closeAfterSaveID = ""
		a.pendingCloseID = ""
		a.showError("No se pudo guardar", err.Error())
	}
}

func (a *app) afterDocSaved(id string) {
	if d := a.docs[id]; d != nil {
		d.buf.MarkSaved()
		a.setLanguage(d, d.core.Kind)
		if d.kindSeg.Peek() != kindIndex(d.core.Kind) {
			d.kindSeg.Set(kindIndex(d.core.Kind))
		}
		if d.viewSeg.Peek() != int(d.core.ViewMode) {
			d.viewSeg.Set(int(d.core.ViewMode))
		}
	}
	a.touch()
	a.saveNow()
	if a.closeAfterSaveID == id {
		a.closeAfterSaveID = ""
		if a.pendingCloseID == id {
			a.pendingCloseID = ""
		}
		a.forceCloseTab(id)
		return
	}
	a.pendingCloseID = ""
}

func (a *app) conflictOverwrite() {
	id := a.conflictDocID
	a.conflictDocID = ""
	if id == "" {
		return
	}
	if err := a.ws.Save(id, true); err != nil {
		a.closeAfterSaveID = ""
		a.pendingCloseID = ""
		a.showError("No se pudo guardar", err.Error())
		return
	}
	a.afterDocSaved(id)
}

func (a *app) conflictSaveAs() {
	id := a.conflictDocID
	a.conflictDocID = ""
	if id == "" {
		return
	}
	a.startSaveAs(id)
}

func (a *app) cancelConflict() {
	a.conflictDocID = ""
	a.closeAfterSaveID = ""
	a.pendingCloseID = ""
}

func (a *app) startSaveAs(id string) {
	core := a.ws.Doc(id)
	if core == nil {
		return
	}
	defaultName := core.SuggestedSaveName()
	save := a.saveChooser
	go func() {
		path, err := save(defaultName)
		if err != nil {
			a.dispatch(func() {
				a.closeAfterSaveID = ""
				a.pendingCloseID = ""
				a.showError("No se pudo guardar", err.Error())
			})
			return
		}
		if path == "" {
			a.dispatch(func() {
				a.closeAfterSaveID = ""
				a.pendingCloseID = ""
				a.conflictDocID = ""
			})
			return
		}
		a.dispatch(func() { a.finishSaveAs(id, path) })
	}()
}

func (a *app) finishSaveAs(id, path string) {
	core := a.ws.Doc(id)
	if core == nil {
		return
	}
	if filepath.Ext(path) == "" {
		path += documents.Extension(core.Kind)
	}
	if _, ok := documents.KindForPath(path); !ok {
		a.closeAfterSaveID = ""
		a.pendingCloseID = ""
		a.showError("Extensión no admitida", "Guarda el documento con extensión .txt o .md.")
		return
	}
	if err := a.ws.SaveAs(id, path); err != nil {
		a.closeAfterSaveID = ""
		a.pendingCloseID = ""
		a.showError("No se pudo guardar", err.Error())
		return
	}
	a.addRecent(core.Path)
	a.afterDocSaved(id)
}

// ---- File dialogs ----

func (a *app) dispatch(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *app) openDialog() {
	choose := a.openChooser
	go func() {
		paths, err := choose()
		if err != nil {
			a.dispatch(func() { a.showError("No se pudo abrir", err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.dispatch(func() {
			for _, p := range paths {
				if err := a.openPath(p); err != nil {
					a.showError("No se pudo abrir", err.Error())
				}
			}
		})
	}()
}

func (a *app) showConflictPrompt(core *documents.Document) {
	a.showMessage(mygo.MessageOptions{
		Type:               mygo.MessageWarning,
		Title:              "Bloc de notas",
		Message:            "El archivo cambió en otro programa",
		Detail:             fmt.Sprintf("“%s” cambió en el disco después de abrirlo. Tu borrador se conservó; elige cómo continuar.", core.Title()),
		Buttons:            []string{"Guardar como…", "Sobrescribir", "Cancelar"},
		DefaultButton:      0,
		CancelButton:       2,
		DestructiveButtons: []int{1},
	}, func(res mygo.MessageResult, err error) {
		if err != nil {
			a.cancelConflict()
			a.showError("No se pudo mostrar el diálogo", err.Error())
			return
		}
		switch res.Button {
		case 0:
			a.conflictSaveAs()
		case 1:
			a.conflictOverwrite()
		default:
			a.cancelConflict()
		}
	})
}

func (a *app) showMessage(opts mygo.MessageOptions, onResult func(mygo.MessageResult, error)) {
	if a.deferMessages {
		a.pendingMessages = append(a.pendingMessages, messageRequest{opts: opts, onResult: onResult})
		return
	}
	opts.Parent = a.win
	show := a.messageDialog
	if show == nil {
		return
	}
	done := func(res mygo.MessageResult, err error) {
		if onResult != nil {
			onResult(res, err)
		}
	}
	if a.win == nil {
		res, err := show(opts)
		done(res, err)
		return
	}
	go func() {
		res, err := show(opts)
		a.dispatch(func() { done(res, err) })
	}()
}

func (a *app) flushPendingMessages() {
	if len(a.pendingMessages) == 0 {
		return
	}
	pending := a.pendingMessages
	a.pendingMessages = nil
	for _, req := range pending {
		a.showMessage(req.opts, req.onResult)
	}
}

func (a *app) showError(title, detail string) {
	a.showMessage(mygo.MessageOptions{
		Type:          mygo.MessageError,
		Title:         "Bloc de notas",
		Message:       title,
		Detail:        detail,
		Buttons:       []string{"Aceptar"},
		DefaultButton: 0,
		CancelButton:  0,
	}, nil)
}

// refreshConflicts runs when the window becomes active again, marking
// drafts whose files another program changed.
func (a *app) refreshConflicts() {
	if a.ws.RefreshConflicts() {
		a.touch()
	}
}
