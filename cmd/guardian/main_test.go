package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"guardian/internal/model"
	"guardian/internal/notify"
	"guardian/internal/settings"
)

func TestParsePorts(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"18789", []int{18789}},
		{"18789, 18790", []int{18789, 18790}},
		{"", nil},
		{"0,70000,abc,443", []int{443}},
	}
	for _, tc := range cases {
		got := parsePorts(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("parsePorts(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parsePorts(%q) = %v, want %v", tc.in, got, tc.want)
				break
			}
		}
	}
}

func TestSettingsNotifierSelection(t *testing.T) {
	hits := 0
	gotTitle := ""
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotTitle, _ = payload["title"].(string)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	desktopCalls := make(chan string, 4)
	desktop := &notify.Desktop{
		GOOS: "linux",
		Run: func(ctx context.Context, name string, args ...string) error {
			desktopCalls <- name
			return nil
		},
	}
	mgr := settings.NewMemoryManager()
	n := &settingsNotifier{settings: mgr, desktop: desktop}
	note := model.Notification{Title: "Alert", Message: "Something changed.", Tone: "danger", At: time.Now()}

	// Defaults are quiet.
	if err := n.Notify(context.Background(), note); err != nil {
		t.Fatalf("quiet notify: %v", err)
	}
	if hits != 0 {
		t.Fatalf("webhook should not fire by default, hits=%d", hits)
	}
	select {
	case <-desktopCalls:
		t.Fatal("desktop notifier should not run by default")
	default:
	}

	// Desktop notifications when enabled.
	if _, err := mgr.Update(func(s *settings.Settings) { s.DesktopNotifications = true }); err != nil {
		t.Fatal(err)
	}
	if err := n.Notify(context.Background(), note); err != nil {
		t.Fatalf("desktop notify: %v", err)
	}
	select {
	case name := <-desktopCalls:
		if name != "notify-send" {
			t.Fatalf("desktop command = %q, want notify-send", name)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop notifier did not run")
	}

	// When both a saved webhook and desktop notifications are enabled, both fire.
	if _, err := mgr.Update(func(s *settings.Settings) { s.NotifyURL = hook.URL }); err != nil {
		t.Fatal(err)
	}
	if err := n.Notify(context.Background(), note); err != nil {
		t.Fatalf("webhook + desktop notify: %v", err)
	}
	if hits != 1 || gotTitle != "Alert" {
		t.Fatalf("webhook hits=%d title=%q, want 1/Alert", hits, gotTitle)
	}
	select {
	case name := <-desktopCalls:
		if name != "notify-send" {
			t.Fatalf("desktop command = %q, want notify-send", name)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop notifier should still run alongside webhook when enabled")
	}

	// An explicit CLI/env override wins even when saved settings are empty.
	override := &settingsNotifier{settings: settings.NewMemoryManager(), overrideURL: hook.URL, desktop: desktop}
	if err := override.Notify(context.Background(), note); err != nil {
		t.Fatalf("override notify: %v", err)
	}
	if hits != 2 {
		t.Fatalf("override webhook hits=%d, want 2", hits)
	}
}

func TestSettingsProberFlagPrecedence(t *testing.T) {
	mgr := settings.NewMemoryManager()
	_, _ = mgr.Update(func(s *settings.Settings) { s.ProbeURL = "http://saved.local" })

	// Explicit --probe-url flag wins over saved setting.
	p := &settingsProber{settings: mgr, overrideURL: "http://flag.local", flagOverride: true}
	if got := p.target(mgr.Get()); got != "http://flag.local" {
		t.Errorf("flag target = %q, want flag URL", got)
	}

	// Without explicit flag, saved setting beats compiled/env default.
	p2 := &settingsProber{settings: mgr, overrideURL: "http://default.local", flagOverride: false}
	if got := p2.target(mgr.Get()); got != "http://saved.local" {
		t.Errorf("saved target = %q, want saved URL", got)
	}
	_, _ = mgr.Update(func(s *settings.Settings) { s.ProbeURL = "" })
	if got := p2.target(mgr.Get()); got != "http://default.local" {
		t.Errorf("fallback target = %q, want default URL", got)
	}
}
