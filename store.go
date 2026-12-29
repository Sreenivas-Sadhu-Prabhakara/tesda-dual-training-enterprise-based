package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/tesda-dual-training-enterprise-based/internal/ebet"
)

// Store keeps the programme workspace in memory and on disk in one plain JSON
// file. Writes go to a temporary file in the same directory, which is then
// renamed over the old one, so a crash or a full disk leaves the previous good
// file intact rather than half of a new one.
type Store struct {
	mu   sync.RWMutex
	path string
	ws   *ebet.Workspace
}

// OpenStore loads the data file, or starts a new workspace if there is none.
// It does not create the file until something is saved. An empty or
// unreadable file is refused: opening it as a new workspace would hide the loss.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, ws: ebet.New()}
	s.ws.Normalise()

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new workspace", absolute)
	}
	loaded := &ebet.Workspace{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is damaged or cut off (%v): put your backup copy in its place; the tool will not open it as empty", absolute, err)
	}
	if loaded.Version == 0 { // every file this tool writes says version 1; "null" or "{}" would open as an empty workspace
		return nil, fmt.Errorf("the data file %s is not a workspace written by this tool: put your backup copy in its place; the tool will not open it as empty", absolute)
	}
	loaded.Normalise()
	s.ws = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the interface.
func (s *Store) Path() string { return s.path }

// Read runs fn against the workspace under a read lock. fn must not keep the pointer.
func (s *Store) Read(fn func(w *ebet.Workspace)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.ws)
}

// Write runs fn against a copy, saves the copy, and only then makes it the
// workspace. If fn or the save fails, memory and disk both keep what they had.
func (s *Store) Write(fn func(w *ebet.Workspace) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.ws)
	if err != nil {
		return fmt.Errorf("could not copy the workspace: %w", err)
	}
	next := &ebet.Workspace{}
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the workspace: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.ws = next
	return nil
}

func (s *Store) save(ws *ebet.Workspace) error {
	raw, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the workspace: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The file holds trainees' names, birth dates and pay: readable by its owner only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
