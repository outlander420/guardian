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
	"sync"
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

var (
	version         = "0.2.1-dev"
	defaultProbeURL = ""
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("guardian", flag.ContinueOnError)
	noOpen := fs.Bool("no-open", false, "do not open the browser automatically")
	port := fs.Int("port", 8787, "local port on 127.0.0.1 (0 picks a free port)")
	fixture := fs.String("fixture", "", "replay a saved scan result JSON instead of scanning the network")
	openclawPorts := fs.String("openclaw-ports", "18789", "comma-separated ports to check for an OpenClaw gateway")
	probeDefault := os.Getenv("GUARDIAN_PROBE_URL")
	if strings.TrimSpace(probeDefault) == "" {
		probeDefault = defaultProbeURL
	}
	probeURL := fs.String("probe-url", probeDefault, "external reachability probe URL (Cloudflare Worker); empty skips the outside check")
	stateFile := fs.String("state-file", "", "where to keep the fix history (default: user config dir; fixture mode defaults to memory only)")
	watchInterval := fs.Duration("watch-interval", 15*time.Minute, "how often keep-watch mode re-checks the network")
	notifyURL := fs.String("notify-url", os.Getenv("GUARDIAN_NOTIFY_URL"), "optional ntfy topic or webhook URL for keep-watch notifications")
	autostartLaunch := fs.Bool("autostart", false, "launched by the login entry (desktop builds start hidden in the tray)")
	smoke := fs.Bool("smoke", false, "open the native window, confirm the local UI loads, and exit (desktop CI smoke)")
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("guardian", version)
		return 0
	}
	lock, lockPath, done, code := acquireInstanceLock()
	if done {
		return code
	}
	if lock != nil {
		defer func() {
			singleinstance.ClearEndpoint(lockPath)
			_ = lock.Release()
		}()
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
	var store *fix.Store
	if *fixture != "" {
		result, err := discover.LoadFixture(*fixture)
		if err != nil {
			fmt.Fprintf(os.Stderr, "guardian: %v\n", err)
			return 1
		}
		store = fix.NewMemoryStore()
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
			Warm:          discover.WarmARP,
			OpenClawPorts: parsePorts(*openclawPorts),
		}
		prober := &settingsProber{
			settings:     settingsMgr,
			overrideURL:  strings.TrimSpace(*probeURL),
			flagOverride: visited["probe-url"],
		}
		findGateways := func(ctx context.Context) []audit.Gateway {
			return audit.FindGateways(ctx, 1300*time.Millisecond)
		}
		scanner = &audit.Pipeline{Base: base, FindGateways: findGateways, Probe: prober}
		store = historyStore(*stateFile)
		fixer = &fix.Manager{Gateways: findGateways, Probe: prober, Store: store}
	}

	notifier := &settingsNotifier{
		settings:    settingsMgr,
		overrideURL: strings.TrimSpace(*notifyURL),
		desktop:     &notify.Desktop{},
	}
	// Serialize manual and watch scans on the shared pipeline so a slow watch
	// scan can never race a manual Check again.
	scanner = &lockedScanner{mu: &sync.Mutex{}, inner: scanner}

	watcher := watch.New(watch.Config{
		Scanner:  scanner,
		Fixer:    fixer,
		Notifier: notifier,
		Allowed:  store.IsAllowed,
		Interval: effectiveInterval,
		AutoFix:  settingsMgr.Get().AutoFix,
	})

	focusCh := make(chan struct{}, 2)
	autostartCh := make(chan bool, 4)

	token := server.RandomToken()
	cfg := server.Config{
		Version:  version,
		Token:    token,
		Scanner:  scanner,
		Fixer:    fixer,
		Watcher:  watcher,
		Settings: settingsMgr,
		OpenURL:  openBrowser,
		OnFocus: func() {
			select {
			case focusCh <- struct{}{}:
			default:
			}
		},
		OnAutostartChange: func(enabled bool) {
			select {
			case autostartCh <- enabled:
			default:
			}
		},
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
		reportFatal(fmt.Sprintf("Guardian could not open its local connection: %v", err))
		return 1
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	appURL := url + "#token=" + token
	_ = singleinstance.WriteEndpoint(lockPath, url, token)

	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second,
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
		if err := srv.StartWatch(context.Background(), effectiveInterval, settingsMgr.Get().AutoFix); err != nil {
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
			URL:         appURL,
			Autostart:   auto,
			Smoke:       *smoke,
			StartHidden: *autostartLaunch,
			FocusCh:     focusCh,
			AutostartCh: autostartCh,
		})
		shutdown()
		if err != nil {
			reportFatal(fmt.Sprintf("Guardian could not open its window: %v", err))
			return 1
		}
		return 0
	}

	fmt.Printf("Guardian %s is running at %s\n", version, appURL)
	if !*noOpen {
		openBrowser(appURL)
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
func acquireInstanceLock() (*singleinstance.Lock, string, bool, int) {
	path, err := singleinstance.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: single-instance check unavailable: %v\n", err)
		return nil, "", false, 0
	}
	lock, err := singleinstance.Acquire(path)
	if errors.Is(err, singleinstance.ErrAlreadyRunning) {
		focused := desktopBuild && singleinstance.NotifyRunning(path)
		if !focused {
			if existingURL := singleinstance.EndpointURL(path); existingURL != "" {
				_ = openBrowser(existingURL)
				fmt.Printf("Guardian is already running: %s\n", existingURL)
			} else {
				fmt.Println(singleinstance.Message)
			}
		}
		return nil, path, true, 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "guardian: single-instance check unavailable: %v\n", err)
		return nil, "", false, 0
	}
	return lock, path, false, 0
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

// settingsProber resolves the live outside-check setting and probe URL on
// each check so toggling or changing the URL takes effect without a restart.
type settingsProber struct {
	settings     *settings.Manager
	overrideURL  string
	flagOverride bool
}

func (p *settingsProber) target(current settings.Settings) string {
	if p.flagOverride {
		if v := strings.TrimSpace(p.overrideURL); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(current.ProbeURL); v != "" {
		return v
	}
	return strings.TrimSpace(p.overrideURL)
}

type lockedScanner struct {
	mu    *sync.Mutex
	inner server.Scanner
}

func (l *lockedScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Scan(ctx, onProgress)
}

func (p *settingsProber) Enabled() bool {
	if p == nil {
		return false
	}
	var current settings.Settings
	if p.settings != nil {
		current = p.settings.Get()
		if !current.OutsideCheckEnabled {
			return false
		}
	}
	return p.target(current) != ""
}

func (p *settingsProber) Check(ctx context.Context, ports []int) (probe.Result, error) {
	if p == nil {
		return probe.Result{}, probe.ErrNotConfigured
	}
	var current settings.Settings
	if p.settings != nil {
		current = p.settings.Get()
		if !current.OutsideCheckEnabled {
			return probe.Result{}, probe.ErrNotConfigured
		}
	}
	target := p.target(current)
	if target == "" {
		return probe.Result{}, probe.ErrNotConfigured
	}
	return (&probe.Client{BaseURL: target}).Check(ctx, ports)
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
	var firstErr error
	target := strings.TrimSpace(n.overrideURL)
	if target == "" {
		target = strings.TrimSpace(current.NotifyURL)
	}
	if target != "" {
		if err := (&notify.Webhook{URL: target}).Notify(ctx, note); err != nil {
			firstErr = err
		}
	}
	if current.DesktopNotifications && n.desktop != nil {
		if err := n.desktop.Notify(ctx, note); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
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

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the launcher child so it never stays as a zombie process.
	go func() { _ = cmd.Wait() }()
	return nil
}
