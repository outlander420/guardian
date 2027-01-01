package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	got := Defaults()
	if got.WatchEnabled {
		t.Error("watch_enabled default must be false")
	}
	if got.WatchIntervalSeconds != 900 {
		t.Errorf("watch_interval_seconds default = %d, want 900", got.WatchIntervalSeconds)
	}
	if got.DesktopNotifications {
		t.Error("desktop_notifications default must be false")
	}
	if got.NotifyURL != "" {
		t.Errorf("notify_url default = %q, want empty", got.NotifyURL)
	}
	if !got.OutsideCheckEnabled {
		t.Error("outside_check_enabled default must be true")
	}
	if got.ProbeURL != "" {
		t.Errorf("probe_url default = %q, want empty", got.ProbeURL)
	}

	// Missing file also yields defaults.
	missing := filepath.Join(t.TempDir(), "guardian", "settings.json")
	loaded, err := Load(missing)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if loaded != Defaults() {
		t.Errorf("Load missing = %+v, want %+v", loaded, Defaults())
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guardian", "settings.json")
	want := Settings{
		WatchEnabled:         true,
		WatchIntervalSeconds: 3600,
		DesktopNotifications: true,
		NotifyURL:            "https://example.com/hook",
		OutsideCheckEnabled:  true,
		ProbeURL:             "https://probe.example.com",
	}
	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}

	// Permissions: file 0600 and its new guardian directory 0700.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat settings: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("settings file mode = %o, want 600", mode)
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat settings dir: %v", err)
	}
	if mode := dirInfo.Mode().Perm(); mode != 0o700 {
		t.Errorf("settings dir mode = %o, want 700", mode)
	}

	// Manager round-trip and persistence across instances.
	mgr, err := NewManager(path)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if mgr.Get() != want {
		t.Errorf("manager Get = %+v, want %+v", mgr.Get(), want)
	}
	updated, err := mgr.Update(func(s *Settings) {
		s.DesktopNotifications = false
		s.WatchIntervalSeconds = 86400
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.DesktopNotifications || updated.WatchIntervalSeconds != 86400 || !updated.WatchEnabled {
		t.Errorf("unexpected updated settings: %+v", updated)
	}
	reloaded, err := NewManager(path)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	if reloaded.Get() != updated {
		t.Errorf("reloaded = %+v, want %+v", reloaded.Get(), updated)
	}
}

func TestAtomicSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	first := Settings{WatchEnabled: true, WatchIntervalSeconds: 900, DesktopNotifications: true, NotifyURL: "https://one.example/hook"}
	if err := Save(path, first); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	second := Settings{WatchEnabled: false, WatchIntervalSeconds: 86400, DesktopNotifications: false, NotifyURL: "", OutsideCheckEnabled: true}
	if err := Save(path, second); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	// Only the final settings file remains; no temp files are left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Errorf("leftover files after atomic save: %v", names)
	}
	if info, err := os.Stat(path); err != nil {
		t.Fatalf("stat settings: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Errorf("replaced settings mode = %o, want 600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var decoded Settings
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("settings file is not valid JSON: %v", err)
	}
	if decoded != second {
		t.Errorf("stored settings = %+v, want %+v", decoded, second)
	}

	// A failed replacement cleans up its temp file and leaves the directory
	// as it was (path is a directory, so rename must fail).
	blocked := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Save(blocked, second); err == nil {
		t.Fatal("Save over a directory should fail")
	}
	blockedDir := filepath.Dir(blocked)
	entries, err = os.ReadDir(blockedDir)
	if err != nil {
		t.Fatalf("read blocked dir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporary file left behind after failed save: %s", e.Name())
		}
	}
}

func TestInvalidJSONFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load invalid JSON returned error: %v", err)
	}
	if loaded != Defaults() {
		t.Errorf("Load invalid JSON = %+v, want defaults %+v", loaded, Defaults())
	}
	mgr, err := NewManager(path)
	if err != nil {
		t.Fatalf("NewManager invalid JSON: %v", err)
	}
	if mgr.Get() != Defaults() {
		t.Errorf("NewManager invalid JSON = %+v, want defaults", mgr.Get())
	}

	// Out of range values normalize to safe defaults.
	if err := os.WriteFile(path, []byte(`{"watch_interval_seconds":-5,"notify_url":"  https://example.com/x  "}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = Load(path)
	if err != nil {
		t.Fatalf("Load negative interval: %v", err)
	}
	if loaded.WatchIntervalSeconds != DefaultIntervalSeconds {
		t.Errorf("negative interval = %d, want %d", loaded.WatchIntervalSeconds, DefaultIntervalSeconds)
	}
	if loaded.NotifyURL != "https://example.com/x" {
		t.Errorf("notify_url = %q, want trimmed URL", loaded.NotifyURL)
	}
}

func TestPathResolver(t *testing.T) {
	if got, err := ResolvePath("/tmp/custom-settings.json"); err != nil || got != "/tmp/custom-settings.json" {
		t.Errorf("ResolvePath explicit = %q, %v", got, err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	got, err := ResolvePath("")
	if err != nil {
		t.Fatalf("ResolvePath default: %v", err)
	}
	if !strings.HasSuffix(got, filepath.Join("guardian", "settings.json")) {
		t.Errorf("default path = %q, want guardian/settings.json under config dir", got)
	}
}

func TestAutoFixDefaultsTrueWhenKeyAbsent(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(p1, []byte(`{"watch_interval_seconds": 900}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(p1)
	if err != nil || !s.AutoFix {
		t.Fatalf("legacy settings without auto_fix must default AutoFix=true: %+v %v", s, err)
	}
	p2 := filepath.Join(dir, "explicit.json")
	if err := os.WriteFile(p2, []byte(`{"auto_fix": false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(p2)
	if err != nil || s2.AutoFix {
		t.Fatalf("explicit auto_fix=false must be kept: %+v %v", s2, err)
	}
}
