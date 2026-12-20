package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"guardian/internal/model"
)

type capturedCall struct {
	name string
	args []string
}

func TestDesktopCommandPerOS(t *testing.T) {
	cases := []struct {
		goos       string
		wantName   string
		wantSubstr []string
	}{
		{"linux", "notify-send", []string{"--app-name=Guardian", "Needs attention", "Something is open."}},
		{"darwin", "osascript", []string{"display notification", `Something is \"open\".`, `with title "Needs attention"`}},
		{"windows", "powershell.exe", []string{"ShowBalloonTip", "Needs attention", "Something''s open."}},
	}
	for _, tc := range cases {
		t.Run(tc.goos, func(t *testing.T) {
			calls := make(chan capturedCall, 1)
			logs := make(chan string, 1)
			d := &Desktop{
				GOOS: tc.goos,
				Run: func(ctx context.Context, name string, args ...string) error {
					calls <- capturedCall{name: name, args: append([]string(nil), args...)}
					return nil
				},
				Logf: func(format string, args ...any) { logs <- format },
			}
			msg := "Something is open."
			if tc.goos == "darwin" {
				msg = `Something is "open".`
			}
			if tc.goos == "windows" {
				msg = "Something's open."
			}
			if err := d.Notify(context.Background(), model.Notification{Title: "Needs attention", Message: msg}); err != nil {
				t.Fatalf("Notify: %v", err)
			}
			select {
			case call := <-calls:
				if call.name != tc.wantName {
					t.Fatalf("command = %q, want %q", call.name, tc.wantName)
				}
				joined := strings.Join(call.args, " ")
				for _, want := range tc.wantSubstr {
					if !strings.Contains(joined, want) {
						t.Errorf("args %q missing %q", joined, want)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("notifier command was not run")
			}
			select {
			case msg := <-logs:
				t.Errorf("unexpected failure log: %s", msg)
			default:
			}
		})
	}
}

func TestDesktopLogsFailure(t *testing.T) {
	logs := make(chan string, 1)
	d := &Desktop{
		GOOS: "linux",
		Run: func(ctx context.Context, name string, args ...string) error {
			return errors.New("no display")
		},
		Logf: func(format string, args ...any) { logs <- format },
	}
	if err := d.Notify(context.Background(), model.Notification{Title: "Alert", Message: "Something changed."}); err != nil {
		t.Fatalf("Notify should not surface background failures: %v", err)
	}
	select {
	case msg := <-logs:
		if !strings.Contains(msg, "desktop notification failed") {
			t.Errorf("unexpected log message: %q", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("expected a failure log entry")
	}
}

func TestDesktopNeverBlocksScan(t *testing.T) {
	release := make(chan struct{})
	done := make(chan struct{})
	d := &Desktop{
		GOOS: "linux",
		Run: func(ctx context.Context, name string, args ...string) error {
			<-release
			close(done)
			return nil
		},
	}
	start := time.Now()
	if err := d.Notify(context.Background(), model.Notification{Title: "Alert", Message: "Slow notifier."}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("Notify blocked for %v", elapsed)
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("background command did not finish")
	}
}

func TestDesktopUnsupportedOS(t *testing.T) {
	logs := make(chan string, 1)
	ran := false
	d := &Desktop{
		GOOS: "plan9",
		Run: func(ctx context.Context, name string, args ...string) error {
			ran = true
			return nil
		},
		Logf: func(format string, args ...any) { logs <- format },
	}
	if err := d.Notify(context.Background(), model.Notification{Title: "Alert"}); err == nil {
		t.Fatal("unsupported OS should return an error")
	}
	if ran {
		t.Error("unsupported OS must not run a command")
	}
	select {
	case <-logs:
	case <-time.After(time.Second):
		t.Fatal("expected unsupported OS failure to be logged")
	}
}
