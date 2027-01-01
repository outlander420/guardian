// Package server exposes the local-only API and serves the embedded UI.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"guardian/internal/audit"
	"guardian/internal/discover"
	"guardian/internal/fix"
	"guardian/internal/model"
	"guardian/internal/settings"
	"guardian/ui"
)

// Scanner is anything that can run one scan and report progress.
type Scanner interface {
	Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error)
}

// Fixer closes exposures and keeps the undo history.
type Fixer interface {
	Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error)
	Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error)
	History() []model.Action
}

// WatchController is keep-watch mode (start/stop/status).
type WatchController interface {
	Start(ctx context.Context, onResult func(model.Result), seed *model.Result, interval time.Duration, autoFix bool) error
	Stop()
	Status() model.WatchStatus
}

// AutostartController configures whether Guardian opens at login.
type AutostartController interface {
	Available() bool
	Enabled() (bool, error)
	Set(enabled bool) error
}

// Config holds the server dependencies.
type Config struct {
	Version           string
	Token             string
	Scanner           Scanner
	Fixer             Fixer
	Watcher           WatchController
	Autostart         AutostartController
	Desktop           bool               // true when running inside the native desktop shell
	Timeout           time.Duration      // overall scan timeout; defaults to 3 minutes
	Settings          *settings.Manager  // persisted user settings; defaults to in-memory
	OpenURL           func(string) error // opens a URL in the user's system browser
	OnFocus           func()             // brings the desktop window to the front
	OnAutostartChange func(bool)         // keeps the tray checkbox in sync with the UI
}

type runState struct {
	id       string
	status   string
	progress *model.Progress
	result   *model.Result
	errMsg   string
}

// Server owns scan state and serves the UI + API.
type Server struct {
	cfg Config

	mu      sync.Mutex
	current *runState
	last    *model.Result
}

// New creates a Server. A random token is generated when Config.Token is empty.
func New(cfg Config) *Server {
	if cfg.Token == "" {
		cfg.Token = RandomToken()
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Minute
	}
	if cfg.Settings == nil {
		cfg.Settings = settings.NewMemoryManager()
	}
	return &Server{cfg: cfg}
}

// Token returns the per-session token required on POST requests.
func (s *Server) Token() string { return s.cfg.Token }

// RandomToken returns 32 hex characters from crypto/rand.
func RandomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(buf)
}

// Handler builds the HTTP routes with security headers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /style.css", s.handleAsset("style.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /app.js", s.handleAsset("app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /fonts/{name}", s.handleFont)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/scan", s.handleStartScan)
	mux.HandleFunc("GET /api/scan/{id}", s.handleScanState)
	mux.HandleFunc("GET /api/last", s.handleLast)
	mux.HandleFunc("POST /api/fix", s.handleFix)
	mux.HandleFunc("POST /api/undo", s.handleUndo)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("GET /api/watch", s.handleWatchStatus)
	mux.HandleFunc("POST /api/watch/start", s.handleWatchStart)
	mux.HandleFunc("POST /api/watch/stop", s.handleWatchStop)
	mux.HandleFunc("GET /api/settings", s.handleSettingsGet)
	mux.HandleFunc("POST /api/settings", s.handleSettingsUpdate)
	mux.HandleFunc("GET /api/desktop", s.handleDesktop)
	mux.HandleFunc("POST /api/autostart", s.handleAutostart)
	mux.HandleFunc("POST /api/open-router", s.handleOpenRouter)
	mux.HandleFunc("POST /api/open-link", s.handleOpenLink)
	mux.HandleFunc("POST /api/focus", s.handleFocus)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if !hostAllowed(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden host"})
			return
		}
		if !sameOriginAllowed(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-site request rejected"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// hostAllowed accepts only loopback Host headers (127.0.0.1, localhost or
// [::1]); when a port is present it must match the bound listener. This blocks
// DNS-rebinding requests that carry an attacker-controlled Host name.
func hostAllowed(r *http.Request) bool {
	host, port, ok := parseHostHeader(r.Host)
	if !ok {
		return false
	}
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	if port == "" {
		return true
	}
	bound := requestLocalPort(r)
	return bound != "" && port == bound
}

func parseHostHeader(raw string) (host, port string, ok bool) {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n/@\\") {
		return "", "", false
	}
	if strings.HasPrefix(raw, "[") {
		h, p, err := net.SplitHostPort(raw)
		if err != nil || p == "" {
			return "", "", false
		}
		return h, p, true
	}
	if strings.Contains(raw, ":") {
		h, p, err := net.SplitHostPort(raw)
		if err != nil || p == "" {
			return "", "", false
		}
		return h, p, true
	}
	return raw, "", true
}

func requestLocalPort(r *http.Request) string {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || addr == nil {
		return ""
	}
	if tcp, ok := addr.(*net.TCPAddr); ok {
		return strconv.Itoa(tcp.Port)
	}
	_, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return ""
	}
	return port
}

const contentSecurityPolicy = "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'"

// sameOriginAllowed blocks browser cross-site and cross-port (same-site)
// requests to the local API. Non-browser local callers (such as a second
// instance posting /api/focus) send neither Sec-Fetch-Site nor Origin and must
// still present the per-session token on API routes.
func sameOriginAllowed(r *http.Request) bool {
	switch strings.ToLower(r.Header.Get("Sec-Fetch-Site")) {
	case "cross-site", "same-site":
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	bound := requestLocalPort(r)
	return bound != "" && u.Port() == bound
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	// Serve HTML without embedding the session token: any local process could
	// otherwise GET / and take full control of the API. The token travels only
	// in the URL fragment (#token=...) which browsers never send over HTTP.
	raw, err := ui.Files.ReadFile("index.html")
	if err != nil {
		http.Error(w, "ui unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (s *Server) handleAsset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(ui.Files, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

// allowedFonts is the fixed allow-list of bundled Schibsted Grotesk and IBM Plex Mono font files.
var allowedFonts = map[string]bool{
	"schibsted-grotesk-var.woff2": true,
	"plex-mono-400.woff2":         true,
	"plex-mono-500.woff2":         true,
	"plex-mono-600.woff2":         true,
}

func (s *Server) handleFont(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !allowedFonts[name] {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(ui.Files, "fonts/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.cfg.Version})
}

func (s *Server) tokenOK(r *http.Request) bool {
	got := r.Header.Get("X-Guardian-Token")
	if got == "" || s.cfg.Token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) == 1
}

func (s *Server) handleStartScan(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	s.mu.Lock()
	if s.current != nil && s.current.status == "running" {
		id := s.current.id
		s.mu.Unlock()
		writeJSON(w, http.StatusAccepted, map[string]string{"scan_id": id})
		return
	}
	run := &runState{
		id:       newScanID(),
		status:   "running",
		progress: &model.Progress{Step: 1, Total: discover.ScanSteps, Label: "Looking at your Wi-Fi…"},
	}
	s.current = run
	s.mu.Unlock()

	go s.execute(run)
	writeJSON(w, http.StatusAccepted, map[string]string{"scan_id": run.id})
}

func (s *Server) execute(run *runState) {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Timeout)
	defer cancel()

	result, err := s.cfg.Scanner.Scan(ctx, func(p model.Progress) {
		cp := p
		s.mu.Lock()
		run.progress = &cp
		s.mu.Unlock()
	})

	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		run.status = "error"
		run.errMsg = "scan failed"
		return
	}
	model.Normalize(&result)
	run.status = "done"
	run.result = &result
	cp := result
	s.last = &cp
}

func (s *Server) handleScanState(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.id != id {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	state := model.ScanState{
		ID:     s.current.id,
		Status: s.current.status,
		Result: s.current.result,
		Error:  s.current.errMsg,
	}
	if s.current.progress != nil {
		cp := *s.current.progress
		state.Progress = &cp
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleLast(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	writeJSON(w, http.StatusOK, s.last)
}

// cloneResult returns a deep-enough copy for handing to a Fixer or encoding
// a response without sharing mutable slices with the live last result.
func cloneResult(r *model.Result) *model.Result {
	if r == nil {
		return nil
	}
	out := *r
	// Non-nil empty slices keep JSON as [] rather than null.
	out.Exposures = append([]model.Exposure{}, r.Exposures...)
	out.Devices = make([]model.Device, len(r.Devices))
	for i, d := range r.Devices {
		dc := d
		dc.Services = append([]model.Service{}, d.Services...)
		out.Devices[i] = dc
	}
	if r.ExternalCheck.CheckedPorts != nil {
		out.ExternalCheck.CheckedPorts = append([]int{}, r.ExternalCheck.CheckedPorts...)
	}
	model.Normalize(&out)
	return &out
}

// removeExposure returns a new slice without exposureID (never rewrites in place).
func removeExposure(result *model.Result, exposureID string) {
	if result == nil {
		return
	}
	kept := make([]model.Exposure, 0, len(result.Exposures))
	for _, exp := range result.Exposures {
		if exp.ID != exposureID {
			kept = append(kept, exp)
		}
	}
	result.Exposures = kept
}

func (s *Server) handleFix(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Fixer == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "fixing is not available"})
		return
	}
	var body struct {
		ExposureID string `json:"exposure_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.ExposureID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing exposure"})
		return
	}
	s.mu.Lock()
	snapshot := cloneResult(s.last)
	s.mu.Unlock()
	if snapshot == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Run a check first."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	action, err := s.cfg.Fixer.Fix(ctx, snapshot, body.ExposureID)
	if err != nil {
		switch {
		case errors.Is(err, fix.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "That finding is no longer part of the last check."})
		case errors.Is(err, fix.ErrNotFixable):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This one needs a manual step."})
		default:
			msg := "Could not close this one."
			if action.Deleted {
				msg = "Guardian removed the router rule, but could not save its Undo history."
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": msg})
		}
		return
	}
	s.mu.Lock()
	if s.last != nil && (action.Status == model.ActionFixed || action.Status == model.ActionUnverified) {
		removeExposure(s.last, action.ExposureID)
		model.Normalize(s.last)
		if action.Status == model.ActionUnverified {
			s.markUnverifiedFixLocked()
		}
	}
	updated := cloneResult(s.last)
	s.mu.Unlock()
	if syncer, ok := s.cfg.Watcher.(interface{ SyncBaseline(*model.Result) }); ok && updated != nil {
		syncer.SyncBaseline(updated)
	}
	writeJSON(w, http.StatusOK, map[string]any{"action": action, "result": updated})
}

// markUnverifiedFixLocked prevents an unconfirmed router change from leaving
// the hero in a green "checked from outside" state. Caller holds s.mu.
func (s *Server) markUnverifiedFixLocked() {
	if s.last == nil {
		return
	}
	s.last.ExternalCheck.Status = model.CheckPartial
	note := "A router rule was removed, but the outside check did not confirm it."
	if s.last.ExternalCheck.Note == "" {
		s.last.ExternalCheck.Note = note
	} else if !strings.Contains(s.last.ExternalCheck.Note, note) {
		s.last.ExternalCheck.Note += " " + note
	}
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Fixer == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "fixing is not available"})
		return
	}
	var body struct {
		ActionID string `json:"action_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.ActionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing action"})
		return
	}
	s.mu.Lock()
	snapshot := cloneResult(s.last)
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	action, err := s.cfg.Fixer.Undo(ctx, snapshot, body.ActionID)
	if err != nil {
		switch {
		case errors.Is(err, fix.ErrActionNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "That change is no longer in the history."})
		case errors.Is(err, fix.ErrNotUndoable):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "That change cannot be put back."})
		default:
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return
	}
	s.mu.Lock()
	if s.last != nil && action.Exposure != nil {
		exists := false
		for _, exp := range s.last.Exposures {
			if exp.ID == action.Exposure.ID {
				exists = true
				break
			}
		}
		if !exists {
			restored := append([]model.Exposure(nil), s.last.Exposures...)
			restored = append(restored, *action.Exposure)
			audit.SortExposures(restored)
			s.last.Exposures = restored
			model.Normalize(s.last)
		}
	}
	updated := cloneResult(s.last)
	s.mu.Unlock()
	if syncer, ok := s.cfg.Watcher.(interface{ SyncBaseline(*model.Result) }); ok && updated != nil {
		syncer.SyncBaseline(updated)
	}
	writeJSON(w, http.StatusOK, map[string]any{"action": action, "result": updated})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	actions := []model.Action{}
	if s.cfg.Fixer != nil {
		if list := s.cfg.Fixer.History(); list != nil {
			actions = list
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": actions})
}

func (s *Server) handleWatchStatus(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Watcher == nil {
		writeJSON(w, http.StatusOK, model.WatchStatus{Notifications: []model.Notification{}})
		return
	}
	status := s.cfg.Watcher.Status()
	if status.Notifications == nil {
		status.Notifications = []model.Notification{}
	}
	writeJSON(w, http.StatusOK, status)
}

// StartWatch starts keep-watch mode seeded from the last scan result. An
// interval <= 0 uses the saved watch cadence setting. It is shared by the
// startup auto-start path and POST /api/watch/start.
func (s *Server) StartWatch(ctx context.Context, interval time.Duration, autoFix bool) error {
	if s.cfg.Watcher == nil {
		return errors.New("watch mode is not available")
	}
	if interval <= 0 {
		interval = time.Duration(s.cfg.Settings.Get().WatchIntervalSeconds) * time.Second
	}
	s.mu.Lock()
	seed := cloneResult(s.last)
	s.mu.Unlock()
	onResult := func(result model.Result) {
		cp := cloneResult(&result)
		s.mu.Lock()
		s.last = cp
		s.mu.Unlock()
	}
	return s.cfg.Watcher.Start(ctx, onResult, seed, interval, autoFix)
}

func (s *Server) setWatchEnabled(enabled bool) error {
	_, err := s.cfg.Settings.Update(func(st *settings.Settings) {
		st.WatchEnabled = enabled
	})
	return err
}

func (s *Server) handleWatchStart(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Watcher == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "watch mode is not available"})
		return
	}
	var body struct {
		IntervalSeconds int   `json:"interval_seconds"`
		AutoFix         *bool `json:"auto_fix"`
	}
	// An empty body is fine: use the saved cadence and auto-fix.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if body.IntervalSeconds != 0 && (body.IntervalSeconds < settings.MinIntervalSeconds || body.IntervalSeconds > settings.MaxIntervalSeconds) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Check interval is out of range."})
		return
	}
	autoFix := s.cfg.Settings.Get().AutoFix
	if body.AutoFix != nil {
		autoFix = *body.AutoFix
	}
	interval := time.Duration(body.IntervalSeconds) * time.Second
	if err := s.StartWatch(context.Background(), interval, autoFix); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not start keep-watch mode."})
		return
	}
	if _, err := s.cfg.Settings.Update(func(st *settings.Settings) {
		st.WatchEnabled = true
		st.AutoFix = autoFix
	}); err != nil {
		s.cfg.Watcher.Stop()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save settings."})
		return
	}
	status := s.cfg.Watcher.Status()
	if status.Notifications == nil {
		status.Notifications = []model.Notification{}
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleWatchStop(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Watcher == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "watch mode is not available"})
		return
	}
	s.cfg.Watcher.Stop()
	if err := s.setWatchEnabled(false); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save settings."})
		return
	}
	status := s.cfg.Watcher.Status()
	if status.Notifications == nil {
		status.Notifications = []model.Notification{}
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Settings.Get())
}

func (s *Server) handleSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	var body struct {
		WatchEnabled         *bool   `json:"watch_enabled"`
		WatchIntervalSeconds *int    `json:"watch_interval_seconds"`
		DesktopNotifications *bool   `json:"desktop_notifications"`
		NotifyURL            *string `json:"notify_url"`
		OutsideCheckEnabled  *bool   `json:"outside_check_enabled"`
		ProbeURL             *string `json:"probe_url"`
		AutoFix              *bool   `json:"auto_fix"`
	}
	if err := json.Unmarshal(trimmed, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if body.WatchIntervalSeconds != nil {
		v := *body.WatchIntervalSeconds
		if v < settings.MinIntervalSeconds || v > settings.MaxIntervalSeconds {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Check interval is out of range."})
			return
		}
	}
	var notifyURL string
	if body.NotifyURL != nil {
		notifyURL = strings.TrimSpace(*body.NotifyURL)
		if notifyURL != "" {
			u, err := url.Parse(notifyURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a web address starting with http:// or https://."})
				return
			}
		}
	}
	var probeURL string
	if body.ProbeURL != nil {
		probeURL = strings.TrimSpace(*body.ProbeURL)
		if probeURL != "" {
			u, err := url.Parse(probeURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a web address starting with http:// or https://."})
				return
			}
		}
	}
	updated, err := s.cfg.Settings.Update(func(st *settings.Settings) {
		if body.WatchEnabled != nil {
			st.WatchEnabled = *body.WatchEnabled
		}
		if body.WatchIntervalSeconds != nil {
			st.WatchIntervalSeconds = *body.WatchIntervalSeconds
		}
		if body.DesktopNotifications != nil {
			st.DesktopNotifications = *body.DesktopNotifications
		}
		if body.NotifyURL != nil {
			st.NotifyURL = notifyURL
		}
		if body.OutsideCheckEnabled != nil {
			st.OutsideCheckEnabled = *body.OutsideCheckEnabled
		}
		if body.ProbeURL != nil {
			st.ProbeURL = probeURL
		}
		if body.AutoFix != nil {
			st.AutoFix = *body.AutoFix
		}
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save settings."})
		return
	}
	if s.cfg.Watcher != nil {
		status := s.cfg.Watcher.Status()
		wantRunning := status.Running
		if body.WatchEnabled != nil {
			wantRunning = *body.WatchEnabled
		}
		intervalChanged := body.WatchIntervalSeconds != nil && updated.WatchIntervalSeconds != status.IntervalSeconds
		switch {
		case !wantRunning:
			if status.Running {
				s.cfg.Watcher.Stop()
			}
		case !status.Running:
			if err := s.StartWatch(context.Background(), 0, updated.AutoFix); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not start keep-watch mode."})
				return
			}
		case intervalChanged || updated.AutoFix != status.AutoFix:
			if err := s.StartWatch(context.Background(), time.Duration(updated.WatchIntervalSeconds)*time.Second, updated.AutoFix); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not restart keep-watch mode."})
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) desktopState() map[string]any {
	state := map[string]any{
		"desktop":             s.cfg.Desktop,
		"autostart_available": false,
		"autostart_enabled":   false,
	}
	if s.cfg.Autostart != nil && s.cfg.Autostart.Available() {
		state["autostart_available"] = true
		if on, err := s.cfg.Autostart.Enabled(); err == nil {
			state["autostart_enabled"] = on
		}
	}
	return state
}

func (s *Server) handleDesktop(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, s.desktopState())
}

func (s *Server) handleAutostart(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.Autostart == nil || !s.cfg.Autostart.Available() {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "Start at login is not available in this build."})
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if err := s.cfg.Autostart.Set(*body.Enabled); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update the start-at-login setting."})
		return
	}
	if s.cfg.OnAutostartChange != nil {
		s.cfg.OnAutostartChange(*body.Enabled)
	}
	writeJSON(w, http.StatusOK, s.desktopState())
}

func (s *Server) handleOpenRouter(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.OpenURL == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "Opening the router page is not available here."})
		return
	}
	s.mu.Lock()
	gw := ""
	if s.last != nil {
		gw = strings.TrimSpace(s.last.Network.Gateway)
	}
	s.mu.Unlock()
	ip := net.ParseIP(gw).To4()
	if ip == nil || ip.Equal(net.IPv4(169, 254, 169, 254)) || (!ip.IsPrivate() && !ip.IsLinkLocalUnicast()) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Guardian could not find your router address."})
		return
	}
	if err := s.cfg.OpenURL("http://" + ip.String()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not open your browser."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "url": "http://" + ip.String()})
}

// handleOpenLink opens an allowlisted Guardian project link in the system
// browser (so desktop webview users never navigate away from the app).
func (s *Server) handleOpenLink(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.OpenURL == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "Opening links in a browser is not available here."})
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	u, err := url.Parse(strings.TrimSpace(body.URL))
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Hostname(), "github.com") ||
		(u.Port() != "" && u.Port() != "443") ||
		(u.Path != "/outlander420/guardian" && !strings.HasPrefix(u.Path, "/outlander420/guardian/")) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "link is not an allowed Guardian link"})
		return
	}
	clean := "https://github.com" + u.EscapedPath()
	if u.RawQuery != "" {
		clean += "?" + u.RawQuery
	}
	if err := s.cfg.OpenURL(clean); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not open your browser."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleFocus(w http.ResponseWriter, r *http.Request) {
	if !s.tokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if s.cfg.OnFocus != nil {
		s.cfg.OnFocus()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func newScanID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("scan-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
