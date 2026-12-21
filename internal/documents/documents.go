// Package documents holds the file-level model: supported text formats,
// document state, atomic writes and fingerprints used to detect changes
// made by other programs.
package documents

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Kind identifies how a document is displayed.
type Kind string

const (
	// Text is plain text, .txt.
	Text Kind = "txt"
	// Markdown is Markdown with an optional preview, .md.
	Markdown Kind = "md"
)

// ErrUnsupportedExtension is returned for files that are neither .txt nor
// .md.
var ErrUnsupportedExtension = errors.New("extensión no admitida: solo se abren archivos .txt y .md")

// KindForPath returns the document kind for a supported file name.
func KindForPath(path string) (Kind, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt":
		return Text, true
	case ".md":
		return Markdown, true
	default:
		return "", false
	}
}

// Extension returns the customary extension, with its dot, for kind.
func Extension(kind Kind) string {
	if kind == Markdown {
		return ".md"
	}
	return ".txt"
}

// NormalizeKind returns a valid kind, defaulting to plain text.
func NormalizeKind(kind Kind) Kind {
	if kind == Markdown {
		return Markdown
	}
	return Text
}

// ViewMode is how a document uses its content area. Markdown documents can
// show the editor, a side-by-side preview, or only the rendered preview.
type ViewMode int

const (
	// ViewEdit shows only the editor.
	ViewEdit ViewMode = iota
	// ViewSplit shows the editor and the Markdown preview side by side.
	ViewSplit
	// ViewPreview shows only the rendered Markdown preview.
	ViewPreview
)

// NormalizeViewMode clamps a value to a supported view mode.
func NormalizeViewMode(mode ViewMode) ViewMode {
	switch mode {
	case ViewEdit, ViewSplit, ViewPreview:
		return mode
	default:
		return ViewEdit
	}
}

// DefaultViewMode returns how a new document of kind opens: Markdown opens
// in side-by-side split view, plain text in the editor.
func DefaultViewMode(kind Kind) ViewMode {
	if NormalizeKind(kind) == Markdown {
		return ViewSplit
	}
	return ViewEdit
}

// Document is one open editor tab. Content is the working draft and
// SavedContent is the version last read from or written to Path. An
// untitled document has an empty Path.
type Document struct {
	ID           string `json:"id"`
	Path         string `json:"path,omitempty"`
	Kind         Kind   `json:"kind"`
	Content      string `json:"content"`
	SavedContent string `json:"savedContent"`
	// DiskHash is the SHA-256 of the file when it was opened or last saved.
	// It is empty for a document that has never been written to disk.
	DiskHash string `json:"diskHash,omitempty"`
	// ViewMode selects editor, split or preview for Markdown documents.
	ViewMode ViewMode `json:"viewMode,omitempty"`
	// Conflict marks a draft whose file changed on disk since it was loaded.
	Conflict bool `json:"-"`
}

// Title is the name shown on the tab and in the window title.
func (d *Document) Title() string {
	if d.Path == "" {
		return "Sin título"
	}
	base := filepath.Base(d.Path)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "Sin título"
	}
	return base
}

// Modified reports whether the draft differs from the saved version.
func (d *Document) Modified() bool { return d.Content != d.SavedContent }

// SuggestedSaveName is the default file name shown by Save As.
func (d *Document) SuggestedSaveName() string {
	if d.Path != "" {
		return filepath.Base(d.Path)
	}
	return "Sin título" + Extension(d.Kind)
}

// CreateUntitled makes an empty draft of kind, without touching the disk.
func CreateUntitled(id string, kind Kind) *Document {
	kind = NormalizeKind(kind)
	return &Document{ID: id, Kind: kind, ViewMode: DefaultViewMode(kind)}
}

// Open reads path into a document. Only .txt and .md files are accepted.
func Open(id, path string) (*Document, error) {
	kind, ok := KindForPath(path)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedExtension, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Document{
		ID:           id,
		Path:         path,
		Kind:         kind,
		Content:      string(data),
		SavedContent: string(data),
		DiskHash:     HashBytes(data),
		ViewMode:     DefaultViewMode(kind),
	}, nil
}

// HashBytes returns the SHA-256 fingerprint of data as lowercase hex.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashFile returns the SHA-256 fingerprint of the file at path.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// WriteFileAtomic writes data to path through a temporary file in the same
// directory, syncing it before replacing the target. A failed or
// interrupted write leaves the previous file untouched.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		mode = info.Mode().Perm()
	}
	if mode == 0 {
		mode = 0o644
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		return err
	}
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	// Syncing the directory makes the rename durable where the OS supports
	// it. Windows does not allow opening directories for sync, so this is
	// best effort.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
