// Package autostart turns Guardian on at login for the current user.
//
// It uses only the standard library: an XDG autostart entry on Linux, a
// per-user LaunchAgent on macOS and the HKCU Run key on Windows.
package autostart

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	appName      = "Guardian"
	macLabel     = "com.guardian.desktop"
	winRunKey    = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	winValue     = "Guardian"
	autostartArg = "--autostart"
)

// Manager reads and writes the current user's start-at-login entry.
type Manager struct {
	GOOS      string
	HomeDir   string
	ConfigDir string
	Binary    string

	// run is injectable so Windows registry behavior can be tested off-Windows.
	run func(name string, args ...string) ([]byte, error)
}

// New returns a Manager for the running binary and current user.
func New() (*Manager, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	config, _ := os.UserConfigDir()
	return &Manager{
		GOOS:      runtime.GOOS,
		HomeDir:   home,
		ConfigDir: config,
		Binary:    exe,
		run:       defaultRun,
	}, nil
}

func defaultRun(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	hideCmdWindow(cmd)
	return cmd.CombinedOutput()
}

func (m *Manager) runner() func(name string, args ...string) ([]byte, error) {
	if m.run != nil {
		return m.run
	}
	return defaultRun
}

// Available reports whether start-at-login can be configured on this OS.
func (m *Manager) Available() bool {
	switch m.GOOS {
	case "linux", "darwin", "windows":
		return m.Binary != ""
	default:
		return false
	}
}

// Enabled reports whether the login entry exists.
func (m *Manager) Enabled() (bool, error) {
	if !m.Available() {
		return false, nil
	}
	switch m.GOOS {
	case "linux":
		return fileExists(m.linuxPath())
	case "darwin":
		return fileExists(m.macPath())
	case "windows":
		out, err := m.runner()("reg", "query", winRunKey, "/v", winValue)
		if err != nil {
			// reg.exe exits non-zero when the value does not exist.
			if strings.Contains(strings.ToLower(string(out)), "unable to find") ||
				strings.Contains(strings.ToLower(string(out)), "cannot find") ||
				len(bytes.TrimSpace(out)) == 0 {
				return false, nil
			}
			return false, fmt.Errorf("query login entry: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return strings.Contains(string(out), winValue), nil
	}
	return false, nil
}

// Set creates or removes the login entry.
func (m *Manager) Set(enabled bool) error {
	if !m.Available() {
		return errors.New("start at login is not supported on this system")
	}
	switch m.GOOS {
	case "linux":
		return m.setLinux(enabled)
	case "darwin":
		if enabled && (strings.Contains(m.Binary, "/AppTranslocation/") || strings.HasPrefix(m.Binary, "/Volumes/")) {
			return errors.New("Move Guardian to the Applications folder first, then turn on Start at login")
		}
		return m.setMac(enabled)
	case "windows":
		return m.setWindows(enabled)
	}
	return errors.New("start at login is not supported on this system")
}

func (m *Manager) linuxPath() string {
	dir := m.ConfigDir
	if dir == "" {
		dir = filepath.Join(m.HomeDir, ".config")
	}
	return filepath.Join(dir, "autostart", "guardian.desktop")
}

func (m *Manager) setLinux(enabled bool) error {
	path := m.linuxPath()
	if !enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	exec := quoteDesktopExec(m.Binary)
	entry := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + appName + "\n" +
		"Comment=Home network monitor\n" +
		"Exec=" + exec + " " + autostartArg + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(path, []byte(entry), 0o644)
}

func quoteDesktopExec(path string) string {
	path = strings.ReplaceAll(path, "\r", "")
	path = strings.ReplaceAll(path, "\n", "")
	replacer := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$", "%", "%%")
	return "\"" + replacer.Replace(path) + "\""
}

func (m *Manager) macPath() string {
	home := m.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, "Library", "LaunchAgents", macLabel+".plist")
}

func (m *Manager) setMac(enabled bool) error {
	path := m.macPath()
	if !enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	b.WriteString("<key>Label</key>\n<string>" + macLabel + "</string>\n")
	b.WriteString("<key>ProgramArguments</key>\n<array>\n")
	for _, arg := range []string{m.Binary, autostartArg} {
		var escaped bytes.Buffer
		_ = xml.EscapeText(&escaped, []byte(arg))
		b.WriteString("<string>" + escaped.String() + "</string>\n")
	}
	b.WriteString("</array>\n")
	b.WriteString("<key>RunAtLoad</key>\n<true/>\n")
	b.WriteString("<key>KeepAlive</key>\n<false/>\n")
	b.WriteString("</dict>\n</plist>\n")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func (m *Manager) setWindows(enabled bool) error {
	run := m.runner()
	if !enabled {
		out, err := run("reg", "delete", winRunKey, "/v", winValue, "/f")
		if err != nil {
			lower := strings.ToLower(string(out))
			if strings.Contains(lower, "unable to find") || strings.Contains(lower, "cannot find") || len(bytes.TrimSpace(out)) == 0 {
				return nil
			}
			return fmt.Errorf("remove login entry: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	data := `"` + m.Binary + `" ` + autostartArg
	out, err := run("reg", "add", winRunKey, "/v", winValue, "/t", "REG_SZ", "/d", data, "/f")
	if err != nil {
		return fmt.Errorf("write login entry: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}
