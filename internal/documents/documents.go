// Package documents holds the file-level model: supported text formats,
// document state, atomic writes and fingerprints used to detect changes
// made by other programs.
package documents

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind identifies how a document is displayed.
type Kind string

const (
	// Text is plain text, .txt/.text/.log.
	Text Kind = "txt"
	// Markdown is Markdown with an optional preview, .md/.markdown/.mdown/.mkd.
	Markdown Kind = "md"
)

// ErrUnsupportedExtension is returned for files that do not have a supported
// text or Markdown extension.
var ErrUnsupportedExtension = errors.New("extensión no admitida: solo se abren archivos de texto o Markdown (.txt, .text, .log, .md, .markdown, .mdown, .mkd)")

// KindForPath returns the document kind for a supported file name.
func KindForPath(path string) (Kind, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".text", ".log":
		return Text, true
	case ".md", ".markdown", ".mdown", ".mkd":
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
// UntitledName is the fallback name shown on an unsaved tab. When the
// document has a custom untitled name (such as "Sin título 2"), it is used.
type Document struct {
	ID           string `json:"id"`
	Path         string `json:"path,omitempty"`
	UntitledName string `json:"untitledName,omitempty"`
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
		if d.UntitledName != "" {
			return d.UntitledName
		}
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

// DecodeTextFile decodes UTF-8 (with or without BOM) and UTF-16 LE/BE with
// a BOM, matching the Rust/GPUI version and Windows Notepad files. Saving
// always writes UTF-8 without a BOM.
func DecodeTextFile(data []byte) (string, error) {
	if rest, ok := bytes.CutPrefix(data, []byte{0xEF, 0xBB, 0xBF}); ok {
		if !utf8.Valid(rest) {
			return "", errors.New("el archivo no es texto UTF-8 válido")
		}
		return string(rest), nil
	}
	if rest, ok := bytes.CutPrefix(data, []byte{0xFF, 0xFE}); ok {
		return decodeUTF16(rest, binary.LittleEndian)
	}
	if rest, ok := bytes.CutPrefix(data, []byte{0xFE, 0xFF}); ok {
		return decodeUTF16(rest, binary.BigEndian)
	}
	if !utf8.Valid(data) {
		return "", errors.New("el archivo no es UTF-8 ni UTF-16 con BOM")
	}
	return string(data), nil
}

func decodeUTF16(data []byte, order binary.ByteOrder) (string, error) {
	if len(data)%2 != 0 {
		return "", errors.New("el archivo UTF-16 está truncado")
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[i*2 : i*2+2])
	}
	var b strings.Builder
	for _, r := range utf16.Decode(units) {
		b.WriteRune(r)
	}
	return b.String(), nil
}

// Open reads path into a document. Only supported text and Markdown files are
// accepted. UTF-8 (with or without BOM) and UTF-16 LE/BE with BOM are
// decoded automatically.
func Open(id, path string) (*Document, error) {
	kind, ok := KindForPath(path)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedExtension, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text, err := DecodeTextFile(data)
	if err != nil {
		return nil, err
	}
	return &Document{
		ID:           id,
		Path:         path,
		Kind:         kind,
		Content:      text,
		SavedContent: text,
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
