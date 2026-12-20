// Package server exposes the local-only API and serves the embedded UI.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"guardian/internal/discover"
	"guardian/internal/model"
	"guardian/ui"
)

// Scanner is anything that can run one scan and report progress.
type Scanner interface {
	Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error)
}

// Config holds the server dependencies.
type Config struct {
	Version string
	Token   string
	Scanner Scanner
	Timeout time.Duration // overall scan timeout; defaults to 3 minutes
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

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
}

const contentSecurityPolicy = "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'"

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	raw, err := ui.Files.ReadFile("index.html")
	if err != nil {
		http.Error(w, "ui unavailable", http.StatusInternalServerError)
		return
	}
	page := strings.ReplaceAll(string(raw), "{{TOKEN}}", s.cfg.Token)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(page))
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

// allowedFonts is the fixed allow-list of bundled font files.
var allowedFonts = map[string]bool{
	"bitter-latin.woff2":        true,
	"atkinson-next-latin.woff2": true,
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	writeJSON(w, http.StatusOK, s.last)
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
