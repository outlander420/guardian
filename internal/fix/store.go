package fix

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"guardian/internal/model"
)

// Store keeps the action history in memory and, when path is set, in a JSON
// file on this computer.
type Store struct {
	mu      sync.Mutex
	path    string
	actions []model.Action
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
		return nil, fmt.Errorf("parse history: %w", err)
	}
	return s, nil
}

const maxStoredActions = 200

// Append adds an action (oldest first internally) and caps history size.
func (s *Store) Append(action model.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = append(s.actions, action)
	if len(s.actions) > maxStoredActions {
		s.actions = append([]model.Action(nil), s.actions[len(s.actions)-maxStoredActions:]...)
	}
	return s.saveLocked()
}

// Update replaces the action with the same id.
func (s *Store) Update(action model.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.actions {
		if s.actions[i].ID == action.ID {
			s.actions[i] = action
			return s.saveLocked()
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
	for _, action := range s.List() {
		if action.ExposureID == exposureID {
			return action.Status == model.ActionUndone
		}
	}
	return false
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

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.actions, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
