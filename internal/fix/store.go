package fix

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"guardian/internal/model"
)

// Store keeps the action history in memory and, when path is set, in a JSON
// file on this computer.
type Store struct {
	mu      sync.Mutex
	path    string
	actions []model.Action
	seq     uint64
}

// NewMemoryStore returns a store that lives only for this run.
func NewMemoryStore() *Store {
	return &Store{}
}

// NewStore loads history from path (a missing file is an empty history).
func NewStore(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("read history: %w", err)
	}
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.actions); err != nil {
		// Quarantine a corrupt file and keep a working persistent store on the
		// same path rather than dropping to memory-only for the whole session.
		backup := fmt.Sprintf("%s.corrupt-%d", path, time.Now().Unix())
		if renameErr := os.Rename(path, backup); renameErr == nil {
			log.Printf("guardian: moved unreadable fix history to %s: %v", backup, err)
			return s, nil
		}
		return nil, fmt.Errorf("parse history: %w", err)
	}
	for i := range s.actions {
		if s.actions[i].Revision == 0 {
			s.actions[i].Revision = uint64(i + 1)
		}
		if s.actions[i].Revision > s.seq {
			s.seq = s.actions[i].Revision
		}
	}
	return s, nil
}

const maxStoredActions = 200

// Append adds an action (oldest first internally) and caps history size.
// In-memory state changes only after the file write succeeds.
func (s *Store) Append(action model.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	action.Revision = s.seq + 1
	next := append(append([]model.Action(nil), s.actions...), action)
	if len(next) > maxStoredActions {
		next = append([]model.Action(nil), next[len(next)-maxStoredActions:]...)
	}
	if err := s.saveActionsLocked(next); err != nil {
		return err
	}
	s.actions = next
	s.seq = action.Revision
	return nil
}

// Update replaces the action with the same id (persisted before memory update).
func (s *Store) Update(action model.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.actions {
		if s.actions[i].ID == action.ID {
			action.Revision = s.seq + 1
			next := append([]model.Action(nil), s.actions...)
			next[i] = action
			if err := s.saveActionsLocked(next); err != nil {
				return err
			}
			s.actions = next
			s.seq = action.Revision
			return nil
		}
	}
	return ErrActionNotFound
}

// Find returns one action by id.
func (s *Store) Find(id string) (model.Action, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, action := range s.actions {
		if action.ID == id {
			return action, true
		}
	}
	return model.Action{}, false
}

// IsAllowed reports whether the user most recently undid a fix for exposureID,
// signalling that keep-watch mode should not automatically close it again.
func (s *Store) IsAllowed(exposureID string) bool {
	if s == nil || exposureID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	var bestRevision uint64
	latestUndone := false
	for _, action := range s.actions {
		if action.ExposureID != exposureID {
			continue
		}
		if !found || action.Revision >= bestRevision {
			found = true
			bestRevision = action.Revision
			latestUndone = action.Status == model.ActionUndone
		}
	}
	return latestUndone
}

// List returns a copy of the actions, newest first by time (ties keep the
// most recently recorded action first).
func (s *Store) List() []model.Action {
	s.mu.Lock()
	defer s.mu.Unlock()
	type indexed struct {
		action model.Action
		order  int
	}
	items := make([]indexed, len(s.actions))
	for i, action := range s.actions {
		items[i] = indexed{action: action, order: i}
	}
	sort.SliceStable(items, func(i, j int) bool {
		ti, tj := items[i].action.At, items[j].action.At
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return items[i].order > items[j].order
	})
	out := make([]model.Action, len(items))
	for i, item := range items {
		out[i] = item.action
	}
	return out
}

func (s *Store) saveActionsLocked(actions []model.Action) error {
	if s.path == "" {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(actions, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".history-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
