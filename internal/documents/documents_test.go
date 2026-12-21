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
		{"notes.markdown", "", false},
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
