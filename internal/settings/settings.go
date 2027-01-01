// Package settings persists user preferences for keep-watch mode next to the
// fix history (same per-user config directory).
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Interval bounds (seconds). The default matches the historical 15 minute
// keep-watch cadence.
const (
	DefaultIntervalSeconds = 900
	MinIntervalSeconds     = 1
	MaxIntervalSeconds     = 30 * 24 * 60 * 60
)

// Settings holds the persisted user settings.
type Settings struct {
	WatchEnabled         bool   `json:"watch_enabled"`
	WatchIntervalSeconds int    `json:"watch_interval_seconds"`
	DesktopNotifications bool   `json:"desktop_notifications"`
	NotifyURL            string `json:"notify_url"`
	OutsideCheckEnabled  bool   `json:"outside_check_enabled"`
	ProbeURL             string `json:"probe_url"`
	AutoFix              bool   `json:"auto_fix"`
}

// Defaults returns the settings used when no file exists or it cannot be read.
func Defaults() Settings {
	return Settings{
		WatchIntervalSeconds: DefaultIntervalSeconds,
		OutsideCheckEnabled:  true,
		AutoFix:              true,
	}
}

// Normalize clamps and trims settings into a valid shape.
func Normalize(s Settings) Settings {
	if s.WatchIntervalSeconds <= 0 {
		s.WatchIntervalSeconds = DefaultIntervalSeconds
	}
	if s.WatchIntervalSeconds > MaxIntervalSeconds {
		s.WatchIntervalSeconds = MaxIntervalSeconds
	}
	s.NotifyURL = strings.TrimSpace(s.NotifyURL)
	s.ProbeURL = strings.TrimSpace(s.ProbeURL)
	return s
}

// DefaultPath resolves the settings file next to the default fix history:
// <user config dir>/guardian/settings.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("resolve config directory: empty path")
	}
	return filepath.Join(dir, "guardian", "settings.json"), nil
}

// ResolvePath returns explicit when set, otherwise the default settings path.
func ResolvePath(explicit string) (string, error) {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed, nil
	}
	return DefaultPath()
}

// Load reads settings from path. A missing file yields defaults. Invalid JSON
// falls back to defaults rather than failing startup.
func Load(path string) (Settings, error) {
	if strings.TrimSpace(path) == "" {
		return Defaults(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Defaults(), nil
		}
		return Defaults(), fmt.Errorf("read settings: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return Defaults(), nil
	}
	loaded := Defaults()
	if err := json.Unmarshal(data, &loaded); err != nil {
		return Defaults(), nil
	}
	return Normalize(loaded), nil
}

// Save atomically writes settings to path with a 0600 file in a 0700 dir.
func Save(path string, s Settings) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("settings path is empty")
	}
	s = Normalize(s)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary settings file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("secure temporary settings file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write settings: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close settings: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}

// Manager serializes reads and writes of one settings file.
type Manager struct {
	mu      sync.Mutex
	path    string
	current Settings
}

// NewManager loads settings from path. An empty path creates an in-memory
// manager that never writes to disk.
func NewManager(path string) (*Manager, error) {
	loaded, err := Load(path)
	if err != nil {
		return nil, err
	}
	return &Manager{path: path, current: loaded}, nil
}

// NewMemoryManager returns a manager with defaults that never touches disk.
func NewMemoryManager() *Manager {
	return &Manager{current: Defaults()}
}

// Path returns the backing file path (empty when in-memory).
func (m *Manager) Path() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.path
}

// Get returns a copy of the current settings.
func (m *Manager) Get() Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}

// Update applies mutate under the manager lock, persists the result, and
// returns the saved settings. On save failure the previous settings remain
// active.
func (m *Manager) Update(mutate func(*Settings)) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := Normalize(m.current)
	if mutate != nil {
		mutate(&next)
	}
	next = Normalize(next)
	if strings.TrimSpace(m.path) != "" {
		if err := Save(m.path, next); err != nil {
			return m.current, err
		}
	}
	m.current = next
	return next, nil
}
