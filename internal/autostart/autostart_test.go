package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxEntry(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{GOOS: "linux", HomeDir: dir, ConfigDir: filepath.Join(dir, "config"), Binary: "/opt/Guardian App/guardian"}
	if !m.Available() {
		t.Fatal("linux should be available")
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("fresh Enabled() = %v, %v; want false, nil", on, err)
	}
	if err := m.Set(true); err != nil {
		t.Fatalf("Set(true): %v", err)
	}
	on, err := m.Enabled()
	if err != nil || !on {
		t.Fatalf("Enabled() after Set(true) = %v, %v; want true, nil", on, err)
	}
	raw, err := os.ReadFile(m.linuxPath())
	if err != nil {
		t.Fatal(err)
	}
	entry := string(raw)
	for _, want := range []string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Guardian",
		`Exec="/opt/Guardian App/guardian" --autostart`,
		"Terminal=false",
		"X-GNOME-Autostart-enabled=true",
	} {
		if !strings.Contains(entry, want) {
			t.Errorf("desktop entry missing %q:\n%s", want, entry)
		}
	}
	if err := m.Set(false); err != nil {
		t.Fatalf("Set(false): %v", err)
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("Enabled() after Set(false) = %v, %v; want false, nil", on, err)
	}
	if err := m.Set(false); err != nil {
		t.Fatalf("second Set(false) should be idempotent: %v", err)
	}
}

func TestMacLaunchAgent(t *testing.T) {
	home := t.TempDir()
	m := &Manager{GOOS: "darwin", HomeDir: home, Binary: "/Applications/Guardian.app/Contents/MacOS/guardian"}
	if err := m.Set(true); err != nil {
		t.Fatalf("Set(true): %v", err)
	}
	on, err := m.Enabled()
	if err != nil || !on {
		t.Fatalf("Enabled() = %v, %v; want true, nil", on, err)
	}
	raw, err := os.ReadFile(m.macPath())
	if err != nil {
		t.Fatal(err)
	}
	plist := string(raw)
	for _, want := range []string{
		"<string>" + macLabel + "</string>",
		"<string>/Applications/Guardian.app/Contents/MacOS/guardian</string>",
		"<string>--autostart</string>",
		"<key>RunAtLoad</key>",
		"<true/>",
		"<key>KeepAlive</key>",
		"<false/>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist missing %q:\n%s", want, plist)
		}
	}
	if err := m.Set(false); err != nil {
		t.Fatalf("Set(false): %v", err)
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("Enabled() after Set(false) = %v, %v; want false, nil", on, err)
	}
}

func TestWindowsRegistry(t *testing.T) {
	var calls [][]string
	present := false
	m := &Manager{
		GOOS:   "windows",
		Binary: `C:\Program Files\Guardian\guardian.exe`,
		run: func(name string, args ...string) ([]byte, error) {
			calls = append(calls, append([]string{name}, args...))
			if len(args) < 2 {
				return nil, errors.New("unexpected reg call")
			}
			switch args[0] {
			case "query":
				if !present {
					return []byte("ERROR: The system was unable to find the specified registry key or value."), errors.New("exit status 1")
				}
				return []byte("    Guardian    REG_SZ    \"C:\\Program Files\\Guardian\\guardian.exe\" --autostart\n"), nil
			case "add":
				present = true
				for i := 0; i+1 < len(args); i++ {
					if args[i] == "/d" {
						if args[i+1] != `"C:\Program Files\Guardian\guardian.exe" --autostart` {
							t.Errorf("registry data = %q", args[i+1])
						}
					}
				}
				return []byte("The operation completed successfully."), nil
			case "delete":
				if !present {
					return []byte("ERROR: The system was unable to find the specified registry key or value."), errors.New("exit status 1")
				}
				present = false
				return []byte("The operation completed successfully."), nil
			}
			return nil, errors.New("unexpected reg call")
		},
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("fresh Enabled() = %v, %v; want false, nil", on, err)
	}
	if err := m.Set(true); err != nil {
		t.Fatalf("Set(true): %v", err)
	}
	on, err := m.Enabled()
	if err != nil || !on {
		t.Fatalf("Enabled() = %v, %v; want true, nil", on, err)
	}
	if err := m.Set(false); err != nil {
		t.Fatalf("Set(false): %v", err)
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("Enabled() after Set(false) = %v, %v; want false, nil", on, err)
	}
	if err := m.Set(false); err != nil {
		t.Fatalf("second Set(false) should be idempotent: %v", err)
	}
	if len(calls) < 5 {
		t.Fatalf("expected reg calls, got %d", len(calls))
	}
}

func TestUnsupportedOS(t *testing.T) {
	m := &Manager{GOOS: "plan9", Binary: "/bin/guardian"}
	if m.Available() {
		t.Fatal("plan9 should not be available")
	}
	if err := m.Set(true); err == nil {
		t.Fatal("Set on unsupported OS should fail")
	}
	if on, err := m.Enabled(); err != nil || on {
		t.Fatalf("Enabled() on unsupported OS = %v, %v; want false, nil", on, err)
	}
}

func TestQuoteDesktopExecEscapesPercentAndNewlines(t *testing.T) {
	got := quoteDesktopExec("/opt/100% app\nEvil=true/guardian")
	want := `"/opt/100%% appEvil=true/guardian"`
	if got != want {
		t.Fatalf("quoteDesktopExec = %q, want %q", got, want)
	}
}

func TestDarwinAutostartRejectsDMGAndTranslocatedPaths(t *testing.T) {
	dir := t.TempDir()
	for _, bin := range []string{
		"/Volumes/Guardian/Guardian.app/Contents/MacOS/guardian",
		"/private/var/folders/ab/cd/T/AppTranslocation/UUID/d/Guardian.app/Contents/MacOS/guardian",
	} {
		m := &Manager{GOOS: "darwin", HomeDir: dir, ConfigDir: dir, Binary: bin}
		if err := m.Set(true); err == nil {
			t.Errorf("Set(true) must refuse ephemeral binary path %q", bin)
		}
		if _, err := os.Stat(m.macPath()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("no LaunchAgent plist should be written for %q", bin)
		}
	}
}
