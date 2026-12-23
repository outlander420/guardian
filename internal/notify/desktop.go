package notify

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"guardian/internal/model"
)

const defaultDesktopTimeout = 10 * time.Second

// Desktop sends best-effort native OS notifications without any external
// service or dependency: notify-send on Linux, osascript on macOS and a
// PowerShell balloon on Windows. Commands run in the background so a slow or
// missing notifier never blocks a scan; failures are logged.
type Desktop struct {
	GOOS    string
	Timeout time.Duration
	// Run executes one notifier command. It is injectable for tests.
	Run func(ctx context.Context, name string, args ...string) error
	// Logf records failures; defaults to log.Printf.
	Logf func(format string, args ...any)
}

func (d *Desktop) goos() string {
	if d != nil && d.GOOS != "" {
		return d.GOOS
	}
	return runtime.GOOS
}

func (d *Desktop) timeout() time.Duration {
	if d != nil && d.Timeout > 0 {
		return d.Timeout
	}
	return defaultDesktopTimeout
}

func (d *Desktop) run(ctx context.Context, name string, args ...string) error {
	if d != nil && d.Run != nil {
		return d.Run(ctx, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	hideCmdWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (d *Desktop) logf(format string, args ...any) {
	if d != nil && d.Logf != nil {
		d.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// Notify schedules one native notification and returns immediately.
func (d *Desktop) Notify(ctx context.Context, n model.Notification) error {
	name, args, err := desktopCommand(d.goos(), n.Title, n.Message)
	if err != nil {
		d.logf("guardian: desktop notification failed: %v", err)
		return err
	}
	timeout := d.timeout()
	go func() {
		cmdCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := d.run(cmdCtx, name, args...); err != nil {
			d.logf("guardian: desktop notification failed: %v", err)
		}
	}()
	return nil
}

func desktopCommand(goos, title, message string) (string, []string, error) {
	title = cleanText(title)
	if title == "" {
		title = "Guardian"
	}
	message = cleanText(message)
	switch goos {
	case "linux":
		return "notify-send", []string{"--app-name=Guardian", "--", title, message}, nil
	case "darwin":
		script := `display notification "` + escapeAppleScript(message) + `" with title "` + escapeAppleScript(title) + `"`
		return "osascript", []string{"-e", script}, nil
	case "windows":
		return "powershell.exe", []string{"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsScript(title, message)}, nil
	default:
		return "", nil, fmt.Errorf("desktop notifications are not supported on %s", goos)
	}
}

func cleanText(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", " ")
	raw = strings.ReplaceAll(raw, "\n", " ")
	raw = strings.ReplaceAll(raw, "\r", " ")
	return strings.TrimSpace(raw)
}

func escapeAppleScript(raw string) string {
	raw = strings.ReplaceAll(raw, `\`, `\\`)
	raw = strings.ReplaceAll(raw, `"`, `\"`)
	return raw
}

func windowsScript(title, message string) string {
	quote := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	return "Add-Type -AssemblyName System.Windows.Forms; " +
		"$n = New-Object System.Windows.Forms.NotifyIcon; " +
		"$n.Icon = [System.Drawing.SystemIcons]::Information; " +
		"$n.Visible = $true; " +
		"$n.ShowBalloonTip(5000, '" + quote(title) + "', '" + quote(message) + "', [System.Windows.Forms.ToolTipIcon]::Info); " +
		"Start-Sleep -Milliseconds 3000; $n.Dispose()"
}
