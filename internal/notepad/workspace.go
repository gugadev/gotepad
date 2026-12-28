// Package notepad is the workspace model behind the UI: open documents,
// their drafts, file operations and session restore. It has no UI
// dependency, so its crash-recovery and conflict rules are tested
// directly.
package notepad

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	"notepad-go/internal/session"
)

var (
	// ErrConflict means the file changed on disk since it was loaded.
	ErrConflict = errors.New("el archivo cambió en el disco")
	// ErrNoPath means the document has not been saved yet.
	ErrNoPath = errors.New("el documento todavía no tiene archivo")
	// ErrNotFound means no document has that ID.
	ErrNotFound = errors.New("documento no encontrado")
)

// Workspace holds the open documents in tab order, the active document and
// the appearance preferences. It is meant to be used on the main thread;
// session snapshots are plain values safe to hand to a writer.
type Workspace struct {
	docs   []*documents.Document
	active string
	prefs  appearance.State
}

var fallbackID atomic.Uint64

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%x%x", time.Now().UnixNano(), fallbackID.Add(1))
}

// New returns a workspace with one empty plain-text tab.
func New(prefs appearance.State) *Workspace {
	w := &Workspace{prefs: prefs.Normalized()}
	w.NewUntitled(documents.Text)
	return w
}

// Prefs returns the current appearance preferences.
func (w *Workspace) Prefs() appearance.State { return w.prefs }

// SetTheme changes the appearance mode, normalizing the state.
func (w *Workspace) SetTheme(mode appearance.Mode) {
	w.prefs.Mode = mode
	w.prefs = w.prefs.Normalized()
}

// SetFontSize changes the editor font size, clamped to the supported range.
func (w *Workspace) SetFontSize(size float32) {
	w.prefs.FontSize = size
	w.prefs = w.prefs.Normalized()
}

// ZoomIn enlarges the font one step.
func (w *Workspace) ZoomIn() { w.SetFontSize(appearance.ZoomIn(w.prefs.FontSize)) }

// ZoomOut reduces the font one step.
func (w *Workspace) ZoomOut() { w.SetFontSize(appearance.ZoomOut(w.prefs.FontSize)) }

// ResetFont restores the default font size.
func (w *Workspace) ResetFont() { w.SetFontSize(appearance.ResetFont()) }

// WordWrap reports whether soft line wrapping is enabled.
func (w *Workspace) WordWrap() bool { return w.prefs.WordWrap() }

// SetWordWrap turns soft line wrapping on or off.
func (w *Workspace) SetWordWrap(wrap bool) {
	w.prefs.NoWordWrap = !wrap
	w.prefs = w.prefs.Normalized()
}

// ToggleWordWrap flips soft line wrapping and returns the new value.
func (w *Workspace) ToggleWordWrap() bool {
	next := !w.WordWrap()
	w.SetWordWrap(next)
	return next
}

// Docs returns the documents in tab order. The slice is a copy; the
// documents themselves are the workspace's live documents.
func (w *Workspace) Docs() []*documents.Document {
	return append([]*documents.Document(nil), w.docs...)
}

// Len returns the number of open documents.
func (w *Workspace) Len() int { return len(w.docs) }

// Doc returns the document with id, or nil.
func (w *Workspace) Doc(id string) *documents.Document {
	for _, d := range w.docs {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// DocAt returns the document at index i, or nil.
func (w *Workspace) DocAt(i int) *documents.Document {
	if i < 0 || i >= len(w.docs) {
		return nil
	}
	return w.docs[i]
}

// IndexOf returns the position of id, or -1.
func (w *Workspace) IndexOf(id string) int {
	for i, d := range w.docs {
		if d.ID == id {
			return i
		}
	}
	return -1
}

// ActiveID returns the ID of the active document.
func (w *Workspace) ActiveID() string { return w.active }

// ActiveIndex returns the tab index of the active document.
func (w *Workspace) ActiveIndex() int {
	if i := w.IndexOf(w.active); i >= 0 {
		return i
	}
	return 0
}

// Active returns the active document, or nil if there is none.
func (w *Workspace) Active() *documents.Document { return w.Doc(w.active) }

// SetActive activates a document by ID.
func (w *Workspace) SetActive(id string) bool {
	if w.Doc(id) == nil {
		return false
	}
	changed := w.active != id
	w.active = id
	return changed
}

// SetActiveIndex activates the document at tab position i.
func (w *Workspace) SetActiveIndex(i int) bool {
	if i < 0 || i >= len(w.docs) {
		return false
	}
	return w.SetActive(w.docs[i].ID)
}

func (w *Workspace) nextUntitledName() string {
	for i := 1; ; i++ {
		name := "Sin título"
		if i > 1 {
			name = fmt.Sprintf("Sin título %d", i)
		}
		taken := false
		for _, d := range w.docs {
			if d.Path == "" && d.Title() == name {
				taken = true
				break
			}
		}
		if !taken {
			return name
		}
	}
}

// NewUntitled appends an empty tab of kind and activates it.
func (w *Workspace) NewUntitled(kind documents.Kind) *documents.Document {
	d := documents.CreateUntitled(newID(), kind)
	d.UntitledName = w.nextUntitledName()
	w.docs = append(w.docs, d)
	w.active = d.ID
	return d
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func absPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path), nil
	}
	return abs, nil
}

// OpenPath opens a .txt or .md file in a new tab and activates it. If the
// file is already open, its existing tab is activated and returned without
// reloading it, so an in-memory draft is never discarded.
func (w *Workspace) OpenPath(path string) (*documents.Document, error) {
	abs, err := absPath(path)
	if err != nil {
		return nil, err
	}
	for _, d := range w.docs {
		if d.Path != "" && samePath(d.Path, abs) {
			w.active = d.ID
			return d, nil
		}
	}
	d, err := documents.Open(newID(), abs)
	if err != nil {
		return nil, err
	}
	w.docs = append(w.docs, d)
	w.active = d.ID
	return d, nil
}

// SetContent replaces a document's draft text. It returns whether the text
// changed. The saved baseline is untouched, so Modified tracks the draft.
func (w *Workspace) SetContent(id, content string) bool {
	d := w.Doc(id)
	if d == nil || d.Content == content {
		return false
	}
	d.Content = content
	return true
}

// SetViewMode selects editor, split or preview. Plain text documents always
// stay in editor mode.
func (w *Workspace) SetViewMode(id string, mode documents.ViewMode) bool {
	d := w.Doc(id)
	if d == nil {
		return false
	}
	if d.Kind != documents.Markdown {
		mode = documents.ViewEdit
	} else {
		mode = documents.NormalizeViewMode(mode)
	}
	if d.ViewMode == mode {
		return false
	}
	d.ViewMode = mode
	return true
}

// SetKind switches the document between plain text and Markdown. Markdown
// opens in split view when switched on; plain text returns to the editor.
func (w *Workspace) SetKind(id string, kind documents.Kind) bool {
	d := w.Doc(id)
	if d == nil {
		return false
	}
	kind = documents.NormalizeKind(kind)
	if d.Kind == kind {
		return false
	}
	d.Kind = kind
	if kind == documents.Markdown {
		d.ViewMode = documents.ViewSplit
	} else {
		d.ViewMode = documents.ViewEdit
	}
	return true
}

// Close removes the tab with id. Closing the active tab activates its
// neighbor to the right, or the one to the left at the end. Closing the
// last tab leaves a fresh untitled tab so the window always has an editor.
func (w *Workspace) Close(id string) bool {
	i := w.IndexOf(id)
	if i < 0 {
		return false
	}
	wasActive := w.active == id
	w.docs = append(w.docs[:i], w.docs[i+1:]...)
	if len(w.docs) == 0 {
		d := documents.CreateUntitled(newID(), documents.Text)
		d.UntitledName = "Sin título"
		w.docs = []*documents.Document{d}
		w.active = d.ID
		return true
	}
	if wasActive {
		if i < len(w.docs) {
			w.active = w.docs[i].ID
		} else {
			w.active = w.docs[len(w.docs)-1].ID
		}
	} else if w.Doc(w.active) == nil {
		w.active = w.docs[0].ID
	}
	return true
}

// MoveTab moves the tab at from so that it sits before the item that was at
// to (0..Len, Len meaning the end), matching ui.MoveItems and drag reorder.
func (w *Workspace) MoveTab(from, to int) bool {
	n := len(w.docs)
	if from < 0 || from >= n || to < 0 || to > n {
		return false
	}
	if to == from || to == from+1 {
		return false
	}
	moved := w.docs[from]
	rest := make([]*documents.Document, 0, n-1)
	for i, d := range w.docs {
		if i != from {
			rest = append(rest, d)
		}
	}
	at := to
	if to > from {
		at--
	}
	at = max(0, min(at, len(rest)))
	out := make([]*documents.Document, 0, n)
	out = append(out, rest[:at]...)
	out = append(out, moved)
	out = append(out, rest[at:]...)
	w.docs = out
	return true
}

// HasConflict reports whether the file on disk differs from the version the
// document last loaded or saved. Untitled documents never conflict.
func (w *Workspace) HasConflict(d *documents.Document) bool {
	if d == nil || d.Path == "" || d.DiskHash == "" {
		return false
	}
	hash, err := documents.HashFile(d.Path)
	if err != nil {
		return true
	}
	return hash != d.DiskHash
}

// RefreshConflicts updates each document's Conflict flag for drafts whose
// file changed on disk. It returns whether any flag changed.
func (w *Workspace) RefreshConflicts() bool {
	changed := false
	for _, d := range w.docs {
		want := d.Path != "" && d.Modified() && w.HasConflict(d)
		if d.Conflict != want {
			d.Conflict = want
			changed = true
		}
	}
	return changed
}

// Save writes the document's draft to its existing path. Without force it
// refuses when another program changed the file since it was opened or
// last saved, keeping the draft intact for the user to decide.
func (w *Workspace) Save(id string, force bool) error {
	d := w.Doc(id)
	if d == nil {
		return ErrNotFound
	}
	if d.Path == "" {
		return ErrNoPath
	}
	if _, ok := documents.KindForPath(d.Path); !ok {
		return documents.ErrUnsupportedExtension
	}
	if !force && w.HasConflict(d) {
		d.Conflict = true
		return ErrConflict
	}
	if err := documents.WriteFileAtomic(d.Path, []byte(d.Content), 0o644); err != nil {
		return err
	}
	d.SavedContent = d.Content
	d.DiskHash = documents.HashBytes([]byte(d.Content))
	d.Conflict = false
	return nil
}

// SaveAs writes the draft to path, which must end in .txt or .md. The
// document adopts the new path and kind. Choosing a path through the system
// Save dialog is itself the confirmation to replace an existing file there.
func (w *Workspace) SaveAs(id, path string) error {
	d := w.Doc(id)
	if d == nil {
		return ErrNotFound
	}
	abs, err := absPath(path)
	if err != nil {
		return err
	}
	kind, ok := documents.KindForPath(abs)
	if !ok {
		return documents.ErrUnsupportedExtension
	}
	if err := documents.WriteFileAtomic(abs, []byte(d.Content), 0o644); err != nil {
		return err
	}
	wasMarkdown := d.Kind == documents.Markdown
	d.Path = abs
	d.Kind = kind
	if kind == documents.Markdown {
		if !wasMarkdown {
			d.ViewMode = documents.ViewSplit
		} else {
			d.ViewMode = documents.NormalizeViewMode(d.ViewMode)
		}
	} else {
		d.ViewMode = documents.ViewEdit
	}
	d.SavedContent = d.Content
	d.DiskHash = documents.HashBytes([]byte(d.Content))
	d.Conflict = false
	return nil
}

// Snapshot returns the persistable session: tab order, active tab, drafts,
// saved baselines and preferences.
func (w *Workspace) Snapshot() session.State {
	st := session.State{
		Version:    session.Version,
		Active:     w.active,
		Appearance: w.prefs.Normalized(),
	}
	for _, d := range w.docs {
		st.Tabs = append(st.Tabs, session.Tab{
			ID:           d.ID,
			Path:         d.Path,
			UntitledName: d.UntitledName,
			Kind:         d.Kind,
			Content:      d.Content,
			SavedContent: d.SavedContent,
			DiskHash:     d.DiskHash,
			ViewMode:     d.ViewMode,
		})
	}
	return st
}

// Restore replaces the workspace with the session's tabs. A draft whose file
// changed or disappeared while the app was closed is preserved and marked
// in conflict; a clean tab simply picks up the file's current content.
func (w *Workspace) Restore(st session.State) {
	w.docs = nil
	w.active = ""
	seen := map[string]bool{}
	for _, tab := range st.Tabs {
		id := tab.ID
		if id == "" || seen[id] {
			id = newID()
		}
		seen[id] = true
		kind := documents.NormalizeKind(tab.Kind)
		if tab.Kind != documents.Text && tab.Kind != documents.Markdown {
			kind = "" // infer from the path below
		}
		path := ""
		if tab.Path != "" {
			if abs, err := absPath(tab.Path); err == nil {
				if k, ok := documents.KindForPath(abs); ok {
					path = abs
					if kind == "" {
						kind = k
					}
				}
			}
		}
		kind = documents.NormalizeKind(kind)
		mode := documents.NormalizeViewMode(tab.ViewMode)
		if tab.Preview && mode == documents.ViewEdit {
			mode = documents.ViewSplit
		}
		if kind != documents.Markdown {
			mode = documents.ViewEdit
		}
		d := &documents.Document{
			ID:           id,
			Path:         path,
			UntitledName: tab.UntitledName,
			Kind:         kind,
			Content:      tab.Content,
			SavedContent: tab.SavedContent,
			DiskHash:     tab.DiskHash,
			ViewMode:     mode,
		}
		if d.Path != "" {
			hash, err := documents.HashFile(d.Path)
			switch {
			case err == nil && d.DiskHash != "" && hash == d.DiskHash:
				// The file is as it was saved; keep any draft.
			case err == nil && d.Content == d.SavedContent:
				// No pending draft: pick up the file's current version.
				if data, rerr := os.ReadFile(d.Path); rerr == nil {
					d.Content = string(data)
					d.SavedContent = d.Content
					d.DiskHash = hash
				}
			case err == nil:
				// There is a draft and the file changed underneath it.
				d.Conflict = true
			default:
				// The file was deleted or is unreadable. Keep the draft.
				d.Conflict = d.DiskHash != "" || d.Modified()
			}
		} else {
			d.DiskHash = ""
		}
		w.docs = append(w.docs, d)
	}
	if len(w.docs) == 0 {
		w.NewUntitled(documents.Text)
	} else if w.Doc(st.Active) != nil {
		w.active = st.Active
	} else {
		w.active = w.docs[0].ID
	}
	w.prefs = st.Appearance.Normalized()
}
