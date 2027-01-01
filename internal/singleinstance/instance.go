// Package singleinstance keeps Guardian to one running process per user.
//
// On Linux and macOS the per-user lock is an advisory flock() on a lock file;
// on Windows it is an exclusive LockFileEx() lock on the same kind of file.
// The operating system releases the lock when the process exits, so a stale
// lock file left on disk never blocks the next launch.
package singleinstance

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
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

type endpointInfo struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func endpointPath(lockPath string) string {
	return filepath.Join(filepath.Dir(lockPath), "focus.json")
}

// WriteEndpoint records the running instance's local URL and token so a second
// launch can ask it to bring its window to the front.
func WriteEndpoint(lockPath, localURL, token string) error {
	if lockPath == "" || localURL == "" || token == "" {
		return nil
	}
	data, err := json.Marshal(endpointInfo{URL: localURL, Token: token})
	if err != nil {
		return err
	}
	path := endpointPath(lockPath)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".focus-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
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
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func readEndpoint(lockPath string) (endpointInfo, *url.URL, bool) {
	var ep endpointInfo
	if lockPath == "" {
		return ep, nil, false
	}
	data, err := os.ReadFile(endpointPath(lockPath))
	if err != nil {
		return ep, nil, false
	}
	if err := json.Unmarshal(data, &ep); err != nil {
		return ep, nil, false
	}
	parsed, err := url.Parse(ep.URL)
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" || parsed.Port() == "" || ep.Token == "" {
		return ep, nil, false
	}
	return ep, parsed, true
}

// EndpointURL returns the running instance's UI URL with its token in the URL
// fragment (never sent over HTTP). Only callers with filesystem permission to
// read the per-user focus file can obtain it.
func EndpointURL(lockPath string) string {
	ep, parsed, ok := readEndpoint(lockPath)
	if !ok {
		return ""
	}
	parsed.Fragment = "token=" + ep.Token
	return parsed.String()
}

// ClearEndpoint removes the focus endpoint file on shutdown.
func ClearEndpoint(lockPath string) {
	if lockPath == "" {
		return
	}
	_ = os.Remove(endpointPath(lockPath))
}

// NotifyRunning asks an already-running Guardian instance to focus its window.
func NotifyRunning(lockPath string) bool {
	if lockPath == "" {
		return false
	}
	ep, parsed, ok := readEndpoint(lockPath)
	if !ok {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+parsed.Port()+"/api/focus", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Guardian-Token", ep.Token)
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
