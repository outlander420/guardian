// Package singleinstance keeps Guardian to one running process per user.
//
// On Linux and macOS the per-user lock is an advisory flock() on a lock file;
// on Windows it is an exclusive LockFileEx() lock on the same kind of file.
// The operating system releases the lock when the process exits, so a stale
// lock file left on disk never blocks the next launch.
package singleinstance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrAlreadyRunning reports that another Guardian process holds the lock.
var ErrAlreadyRunning = errors.New("guardian is already running")

// Message is the plain-language notice shown to a second launch.
const Message = "Guardian is already running."

// DefaultPath returns the per-user lock file next to the settings file.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("could not find the user config folder")
	}
	return filepath.Join(dir, "guardian", "guardian.lock"), nil
}

// Lock is a held single-instance lock. Release it when Guardian exits.
type Lock struct {
	release func() error
}

// Acquire takes an exclusive lock on path. If another process already holds
// the lock, Acquire returns ErrAlreadyRunning.
func Acquire(path string) (*Lock, error) {
	if path == "" {
		return nil, errors.New("single-instance lock path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create lock folder: %w", err)
	}
	release, err := lockFile(path)
	if err != nil {
		return nil, err
	}
	return &Lock{release: release}, nil
}

// Release drops the lock. It is safe to call more than once.
func (l *Lock) Release() error {
	if l == nil || l.release == nil {
		return nil
	}
	release := l.release
	l.release = nil
	return release()
}
