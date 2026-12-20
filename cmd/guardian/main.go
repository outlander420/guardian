// Command guardian starts the local Guardian app (UI + API on 127.0.0.1).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"guardian/internal/audit"
	"guardian/internal/autostart"
	"guardian/internal/discover"
	"guardian/internal/fix"
	"guardian/internal/model"
	"guardian/internal/notify"
	"guardian/internal/probe"
	"guardian/internal/server"
	"guardian/internal/settings"
	"guardian/internal/singleinstance"
	"guardian/internal/watch"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("guardian", flag.ContinueOnError)
	noOpen := fs.Bool("no-open", false, "do not open the browser automatically")
	port := fs.Int("port", 8787, "local port on 127.0.0.1 (0 picks a free port)")
	fixture := fs.String("fixture", "", "replay a saved scan result JSON instead of scanning the network")
	openclawPorts := fs.String("openclaw-ports", "18789", "comma-separated ports to check for an OpenClaw gateway")
	probeURL := fs.String("probe-url", os.Getenv("GUARDIAN_PROBE_URL"), "external reachability probe URL (Cloudflare Worker); empty skips the outside check")
	stateFile := fs.String("state-file", "", "where to keep the fix history (default: user config dir; fixture mode defaults to memory only)")
	watchInterval := fs.Duration("watch-interval", 15*time.Minute, "how often keep-watch mode re-checks the network")
	notifyURL := fs.String("notify-url", os.Getenv("GUARDIAN_NOTIFY_URL"), "optional ntfy topic or webhook URL for keep-watch notifications")
	fs.Bool("autostart", false, "launched by the login entry (desktop builds; accepted for login entry compatibility)")
	smoke := fs.Bool("smoke", false, "open the native window, confirm the local UI loads, and exit (desktop CI smoke)")
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("guardian", version)
		return 0
	}
	lock, done, code := acquireInstanceLock()
	if done {
		return code
	}
	if lock != nil {
		defer lock.Release()
	}
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	settingsMgr := loadSettings()
	flagIntervalSet := visited["watch-interval"] && *watchInterval > 0
	if flagIntervalSet {
		if seconds := int((*watchInterval + time.Second - 1) / time.Second); seconds >= 1 {
			if _, err := settingsMgr.Update(func(s *settings.Settings) {
				s.WatchIntervalSeconds = seconds
			}); err != nil {
				fmt.Fprintf(os.Stderr, "guardian: could not save settings: %v\n", err)
			}
		}
	}
	effectiveInterval := time.Duration(settingsMgr.Get().WatchIntervalSeconds) * time.Second
	if flagIntervalSet {
		effectiveInterval = *watchInterval
	}

	var scanner server.Scanner
	var fixer server.Fixer
	if *fixture != "" {
		result, err := discover.LoadFixture(*fixture)
		if err != nil {
			fmt.Fprintf(os.Stderr, "guardian: %v\n", err)
			return 1
		}
		store := fix.NewMemoryStore()
		if strings.TrimSpace(*stateFile) != "" {
			if loaded, err := fix.NewStore(*stateFile); err == nil {
				store = loaded
			}
		}
		scanner = &fixtureFilterScanner{
			base:  &discover.FixtureScanner{Result: result, StepDelay: 300 * time.Millisecond},
			store: store,
		}
		fixer = &fix.Simulated{Store: store}
	} else {
		base := &discover.Scanner{
			Net:           discover.SystemSelfInfo{},
			Neighbors:     discover.SystemNeighborSource{},
			Prober:        discover.NetProber{},
			OpenClawPorts: parsePorts(*openclawPorts),
		}
		var prober audit.Prober
		if strings.TrimSpace(*probeURL) != "" {
			prober = &probe.Client{BaseURL: *probeURL}
		}
		findGateways := func(ctx context.Context) []audit.Gateway {
			return audit.FindGateways(ctx, 2*time.Second)
		}
		scanner = &audit.Pipeline{Base: base, FindGateways: findGateways, Probe: prober}
		store := historyStore(*stateFile)
		var fixProber fix.Prober
		if prober != nil {
			fixProber = prober
		}
		fixer = &fix.Manager{Gateways: findGateways, Probe: fixProber, Store: store}
	}

	notifier := &settingsNotifier{
		settings:    settingsMgr,
		overrideURL: strings.TrimSpace(*notifyURL),
		desktop:     &notify.Desktop{},
	}
	watcher := watch.New(watch.Config{
		Scanner:  scanner,
		Fixer:    fixer,
		Notifier: notifier,
		Interval: effectiveInterval,
		AutoFix:  true,
	})

	token := server.RandomToken()
	cfg := server.Config{
		Version:  version,
		Token:    token,
		Scanner:  scanner,
		Fixer:    fixer,
		Watcher:  watcher,
		Settings: settingsMgr,
	}
	var auto *autostart.Manager
	if desktopBuild {
		if manager, err := autostart.New(); err == nil {
			auto = manager
			cfg.Autostart = manager
			cfg.Desktop = true
		} else {
			fmt.Fprintf(os.Stderr, "guardian: start at login unavailable: %v\n", err)
		}
	}
	srv := server.New(cfg)

	ln, actualPort, err := listenLocal(*port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: cannot listen on 127.0.0.1: %v\n", err)
		return 1
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", actualPort)

	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.Serve(ln)
	}()
	defer watcher.Stop()
	if settingsMgr.Get().WatchEnabled {
		if err := srv.StartWatch(context.Background(), effectiveInterval, true); err != nil {
			fmt.Fprintf(os.Stderr, "guardian: could not start keep watching: %v\n", err)
		}
	}

	shutdown := func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}

	if desktopBuild {
		err := presentDesktop(ctx, desktopOptions{
			URL:       url,
			Autostart: auto,
			Smoke:     *smoke,
		})
		shutdown()
		if err != nil {
			fmt.Fprintf(os.Stderr, "guardian: %v\n", err)
			return 1
		}
		return 0
	}

	fmt.Printf("Guardian %s is running at %s\n", version, url)
	if !*noOpen {
		openBrowser(url)
	}

	select {
	case <-ctx.Done():
		shutdown()
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "guardian: %v\n", err)
			return 1
		}
		return 0
	}
}

// acquireInstanceLock stops a second Guardian process before it creates a
// tray icon or server. On success the lock stays held until process exit;
// done=true with the exit code means startup should stop.
func acquireInstanceLock() (*singleinstance.Lock, bool, int) {
	path, err := singleinstance.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: single-instance check unavailable: %v\n", err)
		return nil, false, 0
	}
	lock, err := singleinstance.Acquire(path)
	if errors.Is(err, singleinstance.ErrAlreadyRunning) {
		fmt.Println(singleinstance.Message)
		return nil, true, 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: single-instance check unavailable: %v\n", err)
		return nil, false, 0
	}
	return lock, false, 0
}

// loadSettings opens the persisted settings file, falling back to in-memory
// defaults when the config directory or file cannot be read.
func loadSettings() *settings.Manager {
	path, err := settings.ResolvePath("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: settings will not be saved: %v\n", err)
		return settings.NewMemoryManager()
	}
	mgr, err := settings.NewManager(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: could not read settings, using defaults: %v\n", err)
		return settings.NewMemoryManager()
	}
	return mgr
}

// settingsNotifier picks a delivery path per alert from the live settings. An
// explicit CLI/env webhook wins, then the saved webhook URL, then native
// desktop notifications when enabled.
type settingsNotifier struct {
	settings    *settings.Manager
	overrideURL string
	desktop     *notify.Desktop
}

func (n *settingsNotifier) Notify(ctx context.Context, note model.Notification) error {
	if n == nil || n.settings == nil {
		return nil
	}
	current := n.settings.Get()
	target := strings.TrimSpace(n.overrideURL)
	if target == "" {
		target = strings.TrimSpace(current.NotifyURL)
	}
	if target != "" {
		return (&notify.Webhook{URL: target}).Notify(ctx, note)
	}
	if current.DesktopNotifications && n.desktop != nil {
		return n.desktop.Notify(ctx, note)
	}
	return nil
}

// historyStore opens the persisted fix history, falling back to memory when
// the file cannot be used.
func historyStore(explicit string) *fix.Store {
	path := strings.TrimSpace(explicit)
	if path == "" {
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			path = filepath.Join(dir, "guardian", "history.json")
		}
	}
	if path == "" {
		return fix.NewMemoryStore()
	}
	store, err := fix.NewStore(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: could not read the fix history, starting a new one: %v\n", err)
		return fix.NewMemoryStore()
	}
	return store
}

// fixtureFilterScanner replays a fixture while hiding exposures that the
// simulated fixer already closed, so demo mode behaves like a real network
// (fixed openings stay closed; Undo brings them back).
type fixtureFilterScanner struct {
	base  *discover.FixtureScanner
	store *fix.Store
}

func (f *fixtureFilterScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	result, err := f.base.Scan(ctx, onProgress)
	if err != nil {
		return result, err
	}
	closed := map[string]bool{}
	for _, action := range f.store.List() {
		if _, seen := closed[action.ExposureID]; seen {
			continue
		}
		closed[action.ExposureID] = action.Status == model.ActionFixed || action.Status == model.ActionUnverified
	}
	kept := make([]model.Exposure, 0, len(result.Exposures))
	for _, exp := range result.Exposures {
		if !closed[exp.ID] {
			kept = append(kept, exp)
		}
	}
	result.Exposures = kept
	model.Normalize(&result)
	return result, nil
}

func parsePorts(raw string) []int {
	var ports []int
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > 65535 {
			continue
		}
		ports = append(ports, n)
	}
	return ports
}

// listenLocal binds 127.0.0.1, trying the next few ports when the default is busy.
func listenLocal(port int) (net.Listener, int, error) {
	if port == 0 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, 0, err
		}
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	var lastErr error
	for candidate := port; candidate < port+10 && candidate <= 65535; candidate++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", candidate))
		if err == nil {
			return ln, candidate, nil
		}
		lastErr = err
	}
	return nil, 0, lastErr
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
