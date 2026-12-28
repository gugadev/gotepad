package documents

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestKindForPath(t *testing.T) {
	tests := []struct {
		path string
		kind Kind
		ok   bool
	}{
		{"notes.txt", Text, true},
		{"notes.TXT", Text, true},
		{"readme.md", Markdown, true},
		{"README.MD", Markdown, true},
		{"notes.markdown", Markdown, true},
		{"notes.mdown", Markdown, true},
		{"notes.mkd", Markdown, true},
		{"notes.text", Text, true},
		{"notes.log", Text, true},
		{"notes", "", false},
		{"notes.docx", "", false},
	}
	for _, tt := range tests {
		kind, ok := KindForPath(tt.path)
		if kind != tt.kind || ok != tt.ok {
			t.Errorf("KindForPath(%q) = (%q, %v), want (%q, %v)", tt.path, kind, ok, tt.kind, tt.ok)
		}
	}
}

func TestOpenRejectsUnsupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.rtf")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open("id", path); !errors.Is(err, ErrUnsupportedExtension) {
		t.Fatalf("Open(.rtf) error = %v, want ErrUnsupportedExtension", err)
	}
}

func TestOpenAndFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readme.md")
	const content = "# Hola\r\nmundo\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Open("doc-1", path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Kind != Markdown || doc.Content != content || doc.SavedContent != content {
		t.Fatalf("unexpected document: %+v", doc)
	}
	if doc.Modified() || doc.Title() != "readme.md" || doc.DiskHash != HashBytes([]byte(content)) {
		t.Fatalf("bad metadata: %+v", doc)
	}
	doc.Content += "cambio"
	if !doc.Modified() {
		t.Fatal("Modified() = false after an edit")
	}
}

func TestUntitled(t *testing.T) {
	doc := CreateUntitled("1", Text)
	if doc.Title() != "Sin título" || doc.SuggestedSaveName() != "Sin título.txt" || doc.Modified() {
		t.Fatalf("unexpected untitled doc: %+v", doc)
	}
	md := CreateUntitled("2", Markdown)
	if md.SuggestedSaveName() != "Sin título.md" {
		t.Fatalf("markdown suggested name = %q", md.SuggestedSaveName())
	}
}

func TestWriteFileAtomicReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	if err := os.WriteFile(path, []byte("primero"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("segundo"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "segundo" {
		t.Fatalf("content = %q", data)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Errorf("mode = %v, want preserved 0640", info.Mode().Perm())
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "nota.txt" {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestWriteFileAtomicFailedTargetKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nota.txt")
	if err := os.WriteFile(path, []byte("viejo"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A directory at the target makes the final rename fail after the temp
	// file was written, exercising cleanup.
	blocked := filepath.Join(dir, "bloqueado")
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(blocked, []byte("nuevo"), 0o644); err == nil {
		t.Fatal("WriteFileAtomic over a directory succeeded")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "viejo" {
		t.Fatalf("old file changed: %q, %v", data, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "nota.txt" && e.Name() != "bloqueado" {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
}

func TestDecodeTextFile(t *testing.T) {
	// Plain UTF-8
	got, err := DecodeTextFile([]byte("hola mundo"))
	if err != nil || got != "hola mundo" {
		t.Fatalf("utf8 = (%q, %v)", got, err)
	}
	// UTF-8 with BOM
	got, err = DecodeTextFile([]byte{0xEF, 0xBB, 0xBF, 'o', 'l', 'a'})
	if err != nil || got != "ola" {
		t.Fatalf("utf8 bom = (%q, %v)", got, err)
	}
	// UTF-16 LE with BOM: "café"
	le := []byte{0xFF, 0xFE, 'c', 0, 'a', 0, 'f', 0, 0xE9, 0}
	got, err = DecodeTextFile(le)
	if err != nil || got != "café" {
		t.Fatalf("utf16 le = (%q, %v)", got, err)
	}
	// UTF-16 BE with BOM: "café"
	be := []byte{0xFE, 0xFF, 0, 'c', 0, 'a', 0, 'f', 0, 0xE9}
	got, err = DecodeTextFile(be)
	if err != nil || got != "café" {
		t.Fatalf("utf16 be = (%q, %v)", got, err)
	}
	// Truncated UTF-16
	if _, err := DecodeTextFile([]byte{0xFF, 0xFE, 'A'}); err == nil {
		t.Fatal("truncated UTF-16 should error")
	}
	// Invalid UTF-8
	if _, err := DecodeTextFile([]byte{0xC3, 0x28}); err == nil {
		t.Fatal("invalid UTF-8 should error")
	}
}
