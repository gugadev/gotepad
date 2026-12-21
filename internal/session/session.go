// Package session persists the editor session: open tabs, their recovery
// drafts and the user's appearance preferences. Writes are atomic so a
// crash while saving leaves the previous complete session on disk.
package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
)

// Version is the format written by this build.
const Version = 1

// Tab is the persisted form of one editor tab.
type Tab struct {
	ID           string             `json:"id"`
	Path         string             `json:"path,omitempty"`
	Kind         documents.Kind     `json:"kind"`
	Content      string             `json:"content"`
	SavedContent string             `json:"savedContent"`
	DiskHash     string             `json:"diskHash,omitempty"`
	ViewMode     documents.ViewMode `json:"viewMode,omitempty"`
	// Preview is the legacy field from sessions before view modes; Restore
	// promotes Preview=true to split view.
	Preview bool `json:"preview,omitempty"`
}

// State is everything kept between runs. SavedContent and DiskHash let
// the next run tell an unsaved draft from an externally changed file.
type State struct {
	Version    int              `json:"version"`
	Tabs       []Tab            `json:"tabs"`
	Active     string           `json:"active,omitempty"`
	Appearance appearance.State `json:"appearance"`
}

// Store reads and writes session.json in a directory.
type Store struct {
	Path string
}

// NewStore returns a store whose file is dir/session.json.
func NewStore(dir string) *Store {
	return &Store{Path: filepath.Join(dir, "session.json")}
}

// MaxSize guards against reading an unbounded or corrupted file.
const maxSessionBytes = 64 << 20

// Load reads the session. A missing file is not an error: it returns the
// zero State so a fresh install starts with defaults. Malformed JSON or a
// session written by a newer, unknown format returns an error.
func (s *Store) Load() (State, error) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, err
	}
	if len(data) > maxSessionBytes {
		return State{}, fmt.Errorf("sesión demasiado grande (%d bytes)", len(data))
	}
	// Tolerate a UTF-8 BOM in files written or edited by other Windows tools.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("sesión dañada: %w", err)
	}
	if st.Version > Version {
		return State{}, fmt.Errorf("la sesión usa la versión %d, más nueva que la admitida (%d)", st.Version, Version)
	}
	st.Appearance = st.Appearance.Normalized()
	return st, nil
}

// BackupCorrupt moves an unreadable or newer session aside so the app can
// start with a fresh session without overwriting the only copy of drafts
// that might still be recoverable by hand. It returns the backup path.
func (s *Store) BackupCorrupt() (string, error) {
	if _, err := os.Stat(s.Path); err != nil {
		return "", err
	}
	dest := s.Path + ".corrupt-" + time.Now().UTC().Format("20060102-150405") + ".bak"
	if err := os.Rename(s.Path, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Save writes st atomically with owner-only permissions since drafts may
// contain private text.
func (s *Store) Save(st State) error {
	st.Version = Version
	st.Appearance = st.Appearance.Normalized()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := documents.WriteFileAtomic(s.Path, data, 0o600); err != nil {
		return fmt.Errorf("guardar sesión: %w", err)
	}
	return nil
}
