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
	UntitledName string             `json:"untitledName,omitempty"`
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
	Generation uint64           `json:"generation,omitempty"`
	Tabs       []Tab            `json:"tabs"`
	Active     string           `json:"active,omitempty"`
	Appearance appearance.State `json:"appearance"`
}

// Recovery summarizes the outcome of loading the main session and its rolling
// backup copy.
type Recovery struct {
	State    State
	Warnings []string
}

// Store reads and writes session.json (and rolling backup session.json.bak)
// in a directory.
type Store struct {
	Path       string
	BackupPath string
	gen        uint64
}

// NewStore returns a store whose file is dir/session.json and whose backup
// copy is dir/session.json.bak.
func NewStore(dir string) *Store {
	p := filepath.Join(dir, "session.json")
	return &Store{Path: p, BackupPath: p + ".bak"}
}

// MaxSize guards against reading an unbounded or corrupted file.
const maxSessionBytes = 64 << 20

func parseSession(data []byte) (State, error) {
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

// LoadLatest reads session.json and session.json.bak, returning the newest
// valid generation along with user-facing warnings if recovery was needed.
func (s *Store) LoadLatest() Recovery {
	var rec Recovery
	var mainSt *State
	var mainErr error

	if data, err := os.ReadFile(s.Path); err == nil {
		if parsed, perr := parseSession(data); perr == nil {
			mainSt = &parsed
		} else {
			mainErr = perr
			rec.Warnings = append(rec.Warnings, fmt.Sprintf("El borrador principal estaba dañado (%v); se intentó recuperar la copia de seguridad.", perr))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		mainErr = err
		rec.Warnings = append(rec.Warnings, fmt.Sprintf("No se pudo leer el borrador principal: %v", err))
	}

	var backupSt *State
	if s.BackupPath != "" {
		if data, err := os.ReadFile(s.BackupPath); err == nil {
			if parsed, perr := parseSession(data); perr == nil {
				backupSt = &parsed
			} else if mainSt == nil {
				rec.Warnings = append(rec.Warnings, fmt.Sprintf("La copia de seguridad también estaba dañada (%v).", perr))
			}
		} else if !errors.Is(err, os.ErrNotExist) && mainSt == nil {
			rec.Warnings = append(rec.Warnings, fmt.Sprintf("No se pudo leer la copia de seguridad: %v", err))
		}
	}

	switch {
	case mainSt != nil && backupSt != nil:
		if mainSt.Generation >= backupSt.Generation {
			rec.State = *mainSt
		} else {
			rec.State = *backupSt
			rec.Warnings = append(rec.Warnings, "Se recuperó la copia de seguridad porque era más reciente.")
		}
	case mainSt != nil:
		rec.State = *mainSt
	case backupSt != nil:
		rec.State = *backupSt
		rec.Warnings = append(rec.Warnings, "Se recuperó el borrador desde la copia de seguridad.")
	default:
		_ = mainErr
	}

	if rec.State.Generation > s.gen {
		s.gen = rec.State.Generation
	}
	return rec
}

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
	st, err := parseSession(data)
	if err != nil {
		return State{}, err
	}
	if st.Generation > s.gen {
		s.gen = st.Generation
	}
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

// Save rotates the previous valid session.json to session.json.bak and writes
// st atomically with owner-only permissions since drafts may contain private
// text. A corrupt session.json never overwrites a good backup.
func (s *Store) Save(st State) error {
	st.Version = Version
	s.gen++
	st.Generation = s.gen
	st.Appearance = st.Appearance.Normalized()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	// Rotate the previous valid generation into BackupPath before replacing Path.
	if s.BackupPath != "" {
		if prev, rerr := os.ReadFile(s.Path); rerr == nil {
			if _, perr := parseSession(prev); perr == nil {
				_ = documents.WriteFileAtomic(s.BackupPath, prev, 0o600)
			}
		}
	}

	if err := documents.WriteFileAtomic(s.Path, data, 0o600); err != nil {
		return fmt.Errorf("guardar sesión: %w", err)
	}
	return nil
}
