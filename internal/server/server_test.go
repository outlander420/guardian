package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"guardian/internal/discover"
	"guardian/internal/fix"
	"guardian/internal/model"
	"guardian/internal/settings"
)

func demoScanner(t *testing.T) *discover.FixtureScanner {
	t.Helper()
	result, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatalf("load demo fixture: %v", err)
	}
	return &discover.FixtureScanner{Result: result}
}

func newTestServer(t *testing.T, scanner Scanner) (*Server, *httptest.Server) {
	t.Helper()
	srv := New(Config{Version: "test", Token: "test-token", Scanner: scanner})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func getAuth(t *testing.T, url string) *http.Response {
	t.Helper()
	return get(t, url, map[string]string{"X-Guardian-Token": "test-token"})
}

func get(t *testing.T, url string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestIndexServesPlainLanguageUI(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	resp := get(t, ts.URL+"/", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status %d", resp.StatusCode)
	}
	body := readAll(t, resp)
	for _, want := range []string{
		"Check your home network",
		"Check my network",
		"I own this network or have permission to check it.",
		"What Guardian checks",
		"What happens during a check",
		"Nothing is changed until you press a button.",
		"What the internet can see",
		"Devices on your Wi-Fi",
		"Checking your router and openings",
		"Keep watching",
		"Watch this network",
		"How often",
		"Every 15 minutes",
		"Every hour",
		"Daily",
		"Send me a message when something changes",
		"Send to my own service (optional)",
		"What I did",
		"Runs on this computer",
		"port numbers and a random code",
		"Home network monitor",
		"Send feedback",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index missing %q", want)
		}
	}
	// The session token must never be embedded in the HTML served to GET /.
	if strings.Contains(body, "{{TOKEN}}") || strings.Contains(body, "test-token") || strings.Contains(body, "guardian-token") {
		t.Error("index must not embed the session token or placeholder")
	}
	// Primary HTML copy must stay jargon-free and free of em dashes.
	for _, banned := range []string{"UPnP", "NAT-PMP", "port mapping", "TCP", "CLI", "terminal", "localhost", "—"} {
		if strings.Contains(body, banned) {
			t.Errorf("index primary copy contains %q", banned)
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("missing CSP header, got %q", csp)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}
}

func TestAssetsServe(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	for _, path := range []string{"/style.css", "/app.js"} {
		resp := get(t, ts.URL+path, nil)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status %d", path, resp.StatusCode)
		}
		if body := readAll(t, resp); len(body) < 200 {
			t.Errorf("GET %s body too small (%d bytes)", path, len(body))
		}
	}
	css := readAll(t, get(t, ts.URL+"/style.css", nil))
	for _, want := range []string{".notice.tone-warning", ".notice.tone-success", ".notice.tone-error", ".tag-risky", ".lamp-orange", ".display-figure.tone-problem", ".display-figure.tone-clear", ".switch input:checked", ".watch-settings", ".select-input", ".text-input"} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing %q", want)
		}
	}
	if strings.Contains(css, "prefers-color-scheme") {
		t.Error("Braun single-scheme direction must not ship a dark-mode media query")
	}
	js := readAll(t, get(t, ts.URL+"/app.js", nil))
	for _, want := range []string{
		"Technical details", "Needs attention", "Worth a look", "This device",
		"Guardian didn't find anything running on it.", "Checked from the internet",
		"Not double-checked from outside", "None of the tested openings answer from outside. Keep watching can check again on a schedule.",
		"We couldn't check from outside this time.", "AI service",
		"Fix it for me", "Show me how", "How to close it yourself", "Undo",
		"Closing it…", "tone: \"error\"", "? \"success\" : \"warning\"",
		"Open router settings", "Open router settings in a new tab",
		"I closed it, check again",
		"routerHost", "noopener noreferrer", "http://${gateway}",
		"Watching every", "Not watching.", "toggleWatch",
		"/api/settings", "saveSettings", "watch_interval_seconds", "desktop_notifications", "notify_url",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	if strings.Contains(js, "window.open") {
		t.Error("router settings key must be a plain anchor, not window.open scripting")
	}
	if strings.Contains(js, "router_brand") || strings.Contains(js, "Guided steps for") {
		t.Error("app.js must not render brand-specific guided copy")
	}
	if strings.Contains(js, "—") {
		t.Error("app.js copy must not contain em dashes")
	}
	if strings.Count(js, "check.note") < 3 {
		t.Error("app.js should surface check.note in the exposures, all-clear and not-checked branches")
	}
	// API data must be rendered with textContent; innerHTML may only be used
	// for hard-coded static icon markup.
	for _, line := range strings.Split(js, "\n") {
		if !strings.Contains(line, "innerHTML") {
			continue
		}
		if strings.Contains(line, "${") || strings.Contains(line, "device.") || strings.Contains(line, "service.") || strings.Contains(line, "exp.") {
			t.Errorf("app.js assigns dynamic data via innerHTML: %s", strings.TrimSpace(line))
		}
	}
	for name, wantType := range map[string]string{
		"/fonts/schibsted-grotesk-var.woff2": "font/woff2",
		"/fonts/plex-mono-500.woff2":         "font/woff2",
	} {
		resp := get(t, ts.URL+name, nil)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status %d", name, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); ct != wantType {
			t.Errorf("GET %s content-type %q", name, ct)
		}
		if len(readAll(t, resp)) < 1000 {
			t.Errorf("GET %s body too small", name)
		}
	}
	for _, path := range []string{"/fonts/nope.woff2", "/fonts/..%2findex.html"} {
		if resp := get(t, ts.URL+path, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: want 404, got %d", path, resp.StatusCode)
		}
	}
}

func TestHealth(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	resp := get(t, ts.URL+"/api/health", nil)
	var payload map[string]any
	decode(t, resp, &payload)
	if payload["ok"] != true || payload["version"] != "test" {
		t.Errorf("unexpected health payload: %+v", payload)
	}
}

func TestHostHeaderAllowlist(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	port := strings.TrimPrefix(ts.URL, "http://127.0.0.1:")
	allowed := []string{
		"127.0.0.1:" + port,
		"localhost:" + port,
		"[::1]:" + port,
		"LOCALHOST:" + port,
		"127.0.0.1",
	}
	for _, host := range allowed {
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Host %q: %v", host, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("Host %q: want 200, got %d", host, resp.StatusCode)
		}
	}
	otherPort := "1"
	if port == "1" {
		otherPort = "2"
	}
	rejected := []string{
		"evil.example:" + port,
		"evil.example",
		"127.0.0.1:" + otherPort,
		"localhost:" + otherPort,
		"[::1]:" + otherPort,
		"0.0.0.0:" + port,
		"127.0.0.1.evil.example:" + port,
		"localhost:",
	}
	for _, host := range rejected {
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Host %q: %v", host, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("Host %q: want 403, got %d", host, resp.StatusCode)
		}
	}
}

func TestUnauthenticatedReadsRejected(t *testing.T) {
	srv := New(Config{Version: "test", Token: "test-token", Scanner: demoScanner(t), Fixer: &fix.Simulated{}})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	paths := []string{"/api/last", "/api/history", "/api/watch", "/api/settings", "/api/scan/abc"}
	for _, path := range paths {
		if resp := get(t, ts.URL+path, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without token: want 401, got %d", path, resp.StatusCode)
		}
		if resp := get(t, ts.URL+path, map[string]string{"X-Guardian-Token": "wrong"}); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s with wrong token: want 401, got %d", path, resp.StatusCode)
		}
		if resp := getAuth(t, ts.URL+path); resp.StatusCode == http.StatusUnauthorized {
			t.Errorf("GET %s with token must not be 401", path)
		}
	}
	if resp := get(t, ts.URL+"/api/health", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("GET /api/health without token: want 200, got %d", resp.StatusCode)
	}
}

func TestStartScanRequiresToken(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/scan", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST without token: want 401, got %d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/scan", nil)
	req.Header.Set("X-Guardian-Token", "wrong")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST with wrong token: want 401, got %d", resp2.StatusCode)
	}
}

func TestScanLifecycleAndLast(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))

	// Before any scan, /api/last is null.
	resp := getAuth(t, ts.URL+"/api/last")
	if body := strings.TrimSpace(readAll(t, resp)); body != "null" {
		t.Errorf("want null before first scan, got %q", body)
	}

	id := startScan(t, ts.URL)
	var state model.ScanState
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp := getAuth(t, ts.URL+"/api/scan/"+id)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET scan state status %d", resp.StatusCode)
		}
		decode(t, resp, &state)
		if state.Status == "done" || state.Status == "error" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("scan did not finish in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state.Status != "done" || state.Result == nil {
		t.Fatalf("unexpected final state: %+v", state)
	}
	if state.Progress == nil || state.Progress.Total != 5 || state.Progress.Step != 5 {
		t.Errorf("final progress = %+v, want step 5 of 5", state.Progress)
	}
	if state.Result.Summary.DeviceCount != 5 || state.Result.Summary.AICount != 1 || state.Result.Summary.RiskyCount != 2 {
		t.Errorf("unexpected result summary: %+v", state.Result.Summary)
	}
	if len(state.Result.Devices) != 5 {
		t.Errorf("want 5 devices, got %d", len(state.Result.Devices))
	}
	if state.Result.Summary.ExposureCount != 2 || len(state.Result.Exposures) != 2 {
		t.Errorf("want 2 exposures, got summary=%+v exposures=%d", state.Result.Summary, len(state.Result.Exposures))
	}
	if state.Result.Exposures[0].Title != "AI server (Ollama) can be seen from the internet" || state.Result.Exposures[0].Status != "confirmed" {
		t.Errorf("unexpected first exposure: %+v", state.Result.Exposures[0])
	}
	if state.Result.ExternalCheck.Status != "checked" {
		t.Errorf("unexpected external check: %+v", state.Result.ExternalCheck)
	}

	// /api/last now returns the same result.
	resp = getAuth(t, ts.URL+"/api/last")
	var last model.Result
	decode(t, resp, &last)
	if last.Summary.DeviceCount != 5 {
		t.Errorf("/api/last did not return the result: %+v", last.Summary)
	}

	// Unknown scan id -> 404.
	resp = getAuth(t, ts.URL+"/api/scan/does-not-exist")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown scan id: want 404, got %d", resp.StatusCode)
	}
}

func TestConcurrentScanReturnsSameID(t *testing.T) {
	blocker := &blockingScanner{started: make(chan struct{}), release: make(chan struct{})}
	_, ts := newTestServer(t, blocker)
	first := startScan(t, ts.URL)
	select {
	case <-blocker.started:
	case <-time.After(time.Second):
		t.Fatal("scanner did not start")
	}
	second := startScan(t, ts.URL)
	if first != second {
		t.Errorf("concurrent POST should reuse running scan: %q vs %q", first, second)
	}
	close(blocker.release)
}

func TestInitialProgressReportsFiveSteps(t *testing.T) {
	blocker := &blockingScanner{started: make(chan struct{}), release: make(chan struct{})}
	_, ts := newTestServer(t, blocker)
	id := startScan(t, ts.URL)
	select {
	case <-blocker.started:
	case <-time.After(time.Second):
		t.Fatal("scanner did not start")
	}
	resp := getAuth(t, ts.URL+"/api/scan/"+id)
	var state model.ScanState
	decode(t, resp, &state)
	if state.Progress == nil || state.Progress.Total != 5 || state.Progress.Step != 1 {
		t.Errorf("initial progress = %+v, want step 1 of 5", state.Progress)
	}
	close(blocker.release)
}

func TestScanErrorState(t *testing.T) {
	_, ts := newTestServer(t, failingScanner{})
	id := startScan(t, ts.URL)
	deadline := time.Now().Add(time.Second)
	for {
		resp := getAuth(t, ts.URL+"/api/scan/"+id)
		var state model.ScanState
		decode(t, resp, &state)
		if state.Status == "error" {
			if state.Result != nil {
				t.Error("error state must not include a result")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("scan never reached error state")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTokenIsRandomAndSafe(t *testing.T) {
	a := RandomToken()
	b := RandomToken()
	if len(a) != 32 || a == b || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(a) {
		t.Errorf("unexpected tokens: %q %q", a, b)
	}
}

type blockingScanner struct {
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (b *blockingScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return model.Result{Devices: []model.Device{}}, nil
}

type failingScanner struct{}

func (failingScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	return model.Result{}, context.DeadlineExceeded
}

func startScan(t *testing.T, baseURL string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/scan", nil)
	req.Header.Set("X-Guardian-Token", "test-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/scan: want 202, got %d", resp.StatusCode)
	}
	var payload struct {
		ScanID string `json:"scan_id"`
	}
	decode(t, resp, &payload)
	if payload.ScanID == "" {
		t.Fatal("empty scan_id")
	}
	return payload.ScanID
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			sb.Write(buf[:n])
		}
		if err != nil {
			break
		}
	}
	return sb.String()
}

func newFixServer(t *testing.T, result model.Result) *httptest.Server {
	t.Helper()
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: &discover.FixtureScanner{Result: result},
		Fixer:   &fix.Simulated{},
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func postJSON(t *testing.T, url, token string, body any) *http.Response {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = strings.NewReader(string(data))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequest(http.MethodPost, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Guardian-Token", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func waitDone(t *testing.T, baseURL, id string) model.ScanState {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp := getAuth(t, baseURL+"/api/scan/"+id)
		var state model.ScanState
		decode(t, resp, &state)
		if state.Status == "done" || state.Status == "error" {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatal("scan did not finish in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type fixResponse struct {
	Action model.Action `json:"action"`
	Result model.Result `json:"result"`
}

func TestFixUndoAndHistoryLifecycle(t *testing.T) {
	demo, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	ts := newFixServer(t, demo)
	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}

	// Fix requires the session token.
	resp := postJSON(t, ts.URL+"/api/fix", "", map[string]string{"exposure_id": "exp-tcp-11434"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/fix without token: want 401, got %d", resp.StatusCode)
	}

	// Fix the first finding.
	resp = postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "exp-tcp-11434"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/fix: want 200, got %d", resp.StatusCode)
	}
	var fixed fixResponse
	decode(t, resp, &fixed)
	if fixed.Action.Status != model.ActionFixed || !fixed.Action.Verified || fixed.Action.Title != "Closed AI server (Ollama)" {
		t.Errorf("unexpected fix action: %+v", fixed.Action)
	}
	if fixed.Result.Summary.ExposureCount != 1 || len(fixed.Result.Exposures) != 1 || fixed.Result.Exposures[0].ID != "exp-tcp-554" {
		t.Errorf("result should keep only the camera exposure: %+v", fixed.Result.Exposures)
	}

	// History lists the action.
	resp = getAuth(t, ts.URL+"/api/history")
	var history struct {
		Actions []model.Action `json:"actions"`
	}
	decode(t, resp, &history)
	if len(history.Actions) != 1 || history.Actions[0].ID != fixed.Action.ID || history.Actions[0].Status != model.ActionFixed {
		t.Errorf("unexpected history: %+v", history.Actions)
	}

	// Undo puts the exposure back and updates history.
	resp = postJSON(t, ts.URL+"/api/undo", "test-token", map[string]string{"action_id": fixed.Action.ID})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/undo: want 200, got %d", resp.StatusCode)
	}
	var undone fixResponse
	decode(t, resp, &undone)
	if undone.Action.Status != model.ActionUndone || undone.Action.Title != "Put back AI server (Ollama)" {
		t.Errorf("unexpected undo action: %+v", undone.Action)
	}
	if undone.Result.Summary.ExposureCount != 2 || len(undone.Result.Exposures) != 2 {
		t.Fatalf("undo should restore both exposures: %+v", undone.Result.Exposures)
	}
	if undone.Result.Exposures[0].ID != "exp-tcp-11434" || undone.Result.Exposures[1].ID != "exp-tcp-554" {
		t.Errorf("restored exposures should be sorted: %+v", undone.Result.Exposures)
	}

	resp = getAuth(t, ts.URL+"/api/history")
	decode(t, resp, &history)
	if len(history.Actions) != 1 || history.Actions[0].Status != model.ActionUndone {
		t.Errorf("history should show undone: %+v", history.Actions)
	}

	// Undoing again or undoing something unknown fails cleanly.
	resp = postJSON(t, ts.URL+"/api/undo", "test-token", map[string]string{"action_id": fixed.Action.ID})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("second undo: want 400, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/undo", "test-token", map[string]string{"action_id": "nope"})
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown undo: want 404, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "nope"})
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown fix: want 404, got %d", resp.StatusCode)
	}
}

func TestFixNotFixableAndBeforeScan(t *testing.T) {
	// Before any scan: conflict.
	ts0 := newFixServer(t, model.Result{})
	resp := postJSON(t, ts0.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "x"})
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("fix before scan: want 409, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts0.URL+"/api/undo", "test-token", map[string]string{"action_id": "x"})
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("undo before scan for unknown action: want 404, got %d", resp.StatusCode)
	}

	// A direct (non-fixable) finding needs a manual step.
	res := model.Result{
		Devices: []model.Device{{ID: "d1", Name: "Camera", Kind: "camera", IP: "192.168.1.31", Services: []model.Service{}}},
		Exposures: []model.Exposure{{
			ID: "exp-direct", Title: "Camera stream can be seen from the internet",
			Why: "Cameras often have weak passwords.", Severity: model.RiskHigh,
			Status: model.ExposureConfirmed, DeviceName: "Camera", DeviceIP: "192.168.1.31",
			InternalPort: 554, ExternalPort: 554, Protocol: "tcp", Fixable: false,
			Steps: []string{"Stop Camera stream, or set it so it only answers on this computer."},
		}},
	}
	ts := newFixServer(t, res)
	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}
	resp = postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "exp-direct"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("fix non-fixable: want 400, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": ""})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("missing exposure id: want 400, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/undo", "", map[string]string{"action_id": "x"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("undo without token: want 401, got %d", resp.StatusCode)
	}
}

func TestHistoryEmptyAndNoFixer(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	resp := getAuth(t, ts.URL+"/api/history")
	var history struct {
		Actions []model.Action `json:"actions"`
	}
	decode(t, resp, &history)
	if history.Actions == nil || len(history.Actions) != 0 {
		t.Errorf("want empty actions array, got %+v", history.Actions)
	}
	resp = postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "x"})
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("fix without fixer: want 501, got %d", resp.StatusCode)
	}
}

// blockingFixer lets tests hold a fix in flight while reading the shared
// result, to exercise concurrent fix requests under -race.
type blockingFixer struct {
	mu      sync.Mutex
	actions []model.Action
	entered chan string
	gate    chan struct{}
	undoErr error
}

func (f *blockingFixer) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	found := false
	for _, exp := range result.Exposures {
		if exp.ID == exposureID {
			found = true
			break
		}
	}
	if !found {
		return model.Action{}, fix.ErrNotFound
	}
	f.entered <- exposureID
	<-f.gate
	action := model.Action{
		ID: "act-" + exposureID, ExposureID: exposureID, Title: "Closed finding",
		Status: model.ActionFixed, Verified: true, At: time.Now().UTC(),
	}
	f.mu.Lock()
	f.actions = append(f.actions, action)
	f.mu.Unlock()
	return action, nil
}

func (f *blockingFixer) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	if f.undoErr != nil {
		return model.Action{}, f.undoErr
	}
	return model.Action{}, fix.ErrActionNotFound
}

func (f *blockingFixer) History() []model.Action {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]model.Action(nil), f.actions...)
}

func TestConcurrentFixRequestsAreSafe(t *testing.T) {
	demo, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	fixer := &blockingFixer{entered: make(chan string, 2), gate: make(chan struct{})}
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: &discover.FixtureScanner{Result: demo},
		Fixer:   fixer,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}

	ids := []string{"exp-tcp-11434", "exp-tcp-554"}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, expID := range ids {
		wg.Add(1)
		go func(i int, expID string) {
			defer wg.Done()
			payload, _ := json.Marshal(map[string]string{"exposure_id": expID})
			req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/fix", strings.NewReader(string(payload)))
			if err != nil {
				codes[i] = -1
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Guardian-Token", "test-token")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				codes[i] = -1
				return
			}
			_ = resp.Body.Close()
			codes[i] = resp.StatusCode
		}(i, expID)
	}
	// Wait until both handlers are inside Fix (holding the snapshot), then let them finish.
	for i := 0; i < 2; i++ {
		select {
		case <-fixer.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("fixers did not start concurrently")
		}
	}
	close(fixer.gate)
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("concurrent fix %s: want 200, got %d", ids[i], code)
		}
	}
	resp := getAuth(t, ts.URL+"/api/last")
	var last model.Result
	decode(t, resp, &last)
	if last.Summary.ExposureCount != 0 || len(last.Exposures) != 0 {
		t.Errorf("both exposures should be removed: %+v", last.Exposures)
	}
}

func TestUndoRouterErrorReturns502(t *testing.T) {
	demo, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	sim := &fix.Simulated{}
	failing := &undoFailingFixer{Simulated: sim}
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: &discover.FixtureScanner{Result: demo},
		Fixer:   failing,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}
	resp := postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": "exp-tcp-11434"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fix: want 200, got %d", resp.StatusCode)
	}
	var fixed fixResponse
	decode(t, resp, &fixed)
	resp = postJSON(t, ts.URL+"/api/undo", "test-token", map[string]string{"action_id": fixed.Action.ID})
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("undo router error: want 502, got %d", resp.StatusCode)
	}
	var payload map[string]string
	decode(t, resp, &payload)
	if !strings.Contains(payload["error"], "router did not accept") {
		t.Errorf("unexpected error payload: %+v", payload)
	}
	// The exposure must remain fixed after a failed undo.
	resp = getAuth(t, ts.URL+"/api/last")
	var last model.Result
	decode(t, resp, &last)
	if last.Summary.ExposureCount != 1 {
		t.Errorf("failed undo must not restore the exposure: %+v", last.Exposures)
	}
}

type undoFailingFixer struct {
	*fix.Simulated
}

func (u *undoFailingFixer) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	return model.Action{}, errors.New("the router did not accept the undo")
}

type fakeWatchController struct {
	mu       sync.Mutex
	running  bool
	interval time.Duration
	autoFix  bool
	started  int
	stopped  int
	seed     *model.Result
	onResult func(model.Result)
	notes    []model.Notification
}

func (f *fakeWatchController) Start(ctx context.Context, onResult func(model.Result), seed *model.Result, interval time.Duration, autoFix bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	f.running = true
	f.interval = interval
	f.autoFix = autoFix
	f.seed = seed
	f.onResult = onResult
	f.started++
	return nil
}

func (f *fakeWatchController) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	f.stopped++
}

func (f *fakeWatchController) Status() model.WatchStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return model.WatchStatus{
		Running:         f.running,
		IntervalSeconds: int(f.interval.Seconds()),
		AutoFix:         f.autoFix,
		Checks:          f.started,
		Notifications:   append([]model.Notification{}, f.notes...),
	}
}

func TestWatchEndpoints(t *testing.T) {
	demo, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	watchCtl := &fakeWatchController{}
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: &discover.FixtureScanner{Result: demo},
		Fixer:   &fix.Simulated{},
		Watcher: watchCtl,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Before a scan: status is idle, start requires token.
	resp := getAuth(t, ts.URL+"/api/watch")
	var status model.WatchStatus
	decode(t, resp, &status)
	if status.Running || status.Notifications == nil {
		t.Errorf("unexpected initial watch status: %+v", status)
	}
	resp = postJSON(t, ts.URL+"/api/watch/start", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("start without token: want 401, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/watch/stop", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("stop without token: want 401, got %d", resp.StatusCode)
	}

	// Run a scan so watch mode gets a seed result.
	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}

	// Start with default settings.
	resp = postJSON(t, ts.URL+"/api/watch/start", "test-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start watch: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &status)
	if !status.Running || status.IntervalSeconds != 900 || !status.AutoFix {
		t.Errorf("unexpected started status: %+v", status)
	}
	watchCtl.mu.Lock()
	seedLen := 0
	if watchCtl.seed != nil {
		seedLen = len(watchCtl.seed.Exposures)
	}
	onResult := watchCtl.onResult
	watchCtl.mu.Unlock()
	if seedLen != 2 {
		t.Errorf("watch should be seeded with the last result (2 exposures), got %d", seedLen)
	}

	// A watch tick updates the server's last result.
	updated := demo
	updated.Exposures = []model.Exposure{}
	updated.Summary.ExposureCount = 0
	if onResult == nil {
		t.Fatal("watcher did not receive an onResult callback")
	}
	onResult(updated)
	resp = getAuth(t, ts.URL+"/api/last")
	var last model.Result
	decode(t, resp, &last)
	if last.Summary.ExposureCount != 0 || len(last.Exposures) != 0 {
		t.Errorf("onResult should replace the last result: %+v", last.Exposures)
	}

	// Restart with custom interval and auto-fix off.
	resp = postJSON(t, ts.URL+"/api/watch/start", "test-token", map[string]any{"interval_seconds": 30, "auto_fix": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restart watch: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &status)
	if status.IntervalSeconds != 30 || status.AutoFix {
		t.Errorf("custom watch config not applied: %+v", status)
	}
	resp = postJSON(t, ts.URL+"/api/watch/start", "test-token", "not-an-object")
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid body: want 400, got %d", resp.StatusCode)
	}

	// Stop.
	resp = postJSON(t, ts.URL+"/api/watch/stop", "test-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop watch: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &status)
	if status.Running {
		t.Errorf("watch should be stopped: %+v", status)
	}
}

func TestWatchUnavailableWithoutController(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	resp := getAuth(t, ts.URL+"/api/watch")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status without watcher: want 200, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/watch/start", "test-token", nil)
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("start without watcher: want 501, got %d", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/watch/stop", "test-token", nil)
	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("stop without watcher: want 501, got %d", resp.StatusCode)
	}
}

func TestEmptySlicesEncodeAsArrays(t *testing.T) {
	demo, err := discover.LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: &discover.FixtureScanner{Result: demo},
		Fixer:   &fix.Simulated{},
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	id := startScan(t, ts.URL)
	if state := waitDone(t, ts.URL, id); state.Status != "done" {
		t.Fatalf("scan failed: %+v", state)
	}
	// Fix both exposures so the second response and /api/last have empty slices.
	ids := []string{"exp-tcp-11434", "exp-tcp-554"}
	for i, expID := range ids {
		resp := postJSON(t, ts.URL+"/api/fix", "test-token", map[string]string{"exposure_id": expID})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("fix %s: want 200, got %d", expID, resp.StatusCode)
		}
		body := readAll(t, resp)
		if i == len(ids)-1 {
			if !strings.Contains(body, `"exposures":[]`) || strings.Contains(body, `"exposures":null`) {
				t.Errorf("last fix response must encode empty exposures as []: %s", body[:300])
			}
		}
		if strings.Contains(body, `"exposures":null`) || strings.Contains(body, `"services":null`) {
			t.Errorf("fix %s response must not contain null slices: %s", expID, body[:300])
		}
	}
	last := readAll(t, getAuth(t, ts.URL+"/api/last"))
	if !strings.Contains(last, `"exposures":[]`) || strings.Contains(last, `"exposures":null`) {
		t.Errorf("/api/last must encode empty exposures as []: %s", last[:200])
	}
	if strings.Contains(last, `"services":null`) || strings.Contains(last, `"devices":null`) {
		t.Errorf("/api/last must not contain null slices: %s", last[:300])
	}
}

type fakeAutostart struct {
	available bool
	enabled   bool
	setErr    error
	lastSet   *bool
}

func (f *fakeAutostart) Available() bool { return f.available }
func (f *fakeAutostart) Enabled() (bool, error) {
	if f.setErr != nil && f.lastSet == nil {
		return false, f.setErr
	}
	return f.enabled, nil
}
func (f *fakeAutostart) Set(enabled bool) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.enabled = enabled
	f.lastSet = &enabled
	return nil
}

func TestDesktopAutostartEndpoints(t *testing.T) {
	ctl := &fakeAutostart{available: true}
	srv := New(Config{Version: "test", Token: "test-token", Scanner: demoScanner(t), Autostart: ctl, Desktop: true})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	if resp := get(t, ts.URL+"/api/desktop", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/desktop without token status %d, want 401", resp.StatusCode)
	}
	resp := get(t, ts.URL+"/api/desktop", map[string]string{"X-Guardian-Token": "test-token"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/desktop status %d", resp.StatusCode)
	}
	var state map[string]any
	decode(t, resp, &state)
	if state["desktop"] != true || state["autostart_available"] != true || state["autostart_enabled"] != false {
		t.Fatalf("unexpected desktop state: %+v", state)
	}

	if resp := postJSON(t, ts.URL+"/api/autostart", "", map[string]any{"enabled": true}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/autostart without token status %d, want 401", resp.StatusCode)
	}
	if resp := postJSON(t, ts.URL+"/api/autostart", "test-token", map[string]any{}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST /api/autostart missing enabled status %d, want 400", resp.StatusCode)
	}
	resp = postJSON(t, ts.URL+"/api/autostart", "test-token", map[string]any{"enabled": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/autostart enable status %d", resp.StatusCode)
	}
	decode(t, resp, &state)
	if state["autostart_enabled"] != true || ctl.lastSet == nil || !*ctl.lastSet {
		t.Fatalf("autostart not enabled: state=%+v ctl=%+v", state, ctl)
	}
	resp = postJSON(t, ts.URL+"/api/autostart", "test-token", map[string]any{"enabled": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/autostart disable status %d", resp.StatusCode)
	}
	decode(t, resp, &state)
	if state["autostart_enabled"] != false || ctl.enabled {
		t.Fatalf("autostart not disabled: state=%+v ctl=%+v", state, ctl)
	}

	ctl.setErr = errors.New("disk full")
	if resp := postJSON(t, ts.URL+"/api/autostart", "test-token", map[string]any{"enabled": true}); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("POST /api/autostart error status %d, want 500", resp.StatusCode)
	}
}

func TestDesktopEndpointsUnavailable(t *testing.T) {
	srv := New(Config{Version: "test", Token: "test-token", Scanner: demoScanner(t)})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	resp := get(t, ts.URL+"/api/desktop", map[string]string{"X-Guardian-Token": "test-token"})
	var state map[string]any
	decode(t, resp, &state)
	if state["desktop"] != false || state["autostart_available"] != false {
		t.Fatalf("browser dev state should be unavailable: %+v", state)
	}
	if resp := postJSON(t, ts.URL+"/api/autostart", "test-token", map[string]any{"enabled": true}); resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("POST /api/autostart without controller status %d, want 501", resp.StatusCode)
	}
}

func postRaw(t *testing.T, url, token, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Guardian-Token", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestSettingsEndpoints(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guardian", "settings.json")
	mgr, err := settings.NewManager(path)
	if err != nil {
		t.Fatalf("settings manager: %v", err)
	}
	watchCtl := &fakeWatchController{}
	srv := New(Config{
		Version:  "test",
		Token:    "test-token",
		Scanner:  demoScanner(t),
		Watcher:  watchCtl,
		Settings: mgr,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Token protection.
	if resp := get(t, ts.URL+"/api/settings", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/settings without token: want 401, got %d", resp.StatusCode)
	}
	if resp := postJSON(t, ts.URL+"/api/settings", "", map[string]any{"watch_enabled": true}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/settings without token: want 401, got %d", resp.StatusCode)
	}

	// Defaults.
	resp := get(t, ts.URL+"/api/settings", map[string]string{"X-Guardian-Token": "test-token"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/settings: want 200, got %d", resp.StatusCode)
	}
	var got settings.Settings
	decode(t, resp, &got)
	if got != settings.Defaults() {
		t.Fatalf("initial settings = %+v, want %+v", got, settings.Defaults())
	}

	// Malformed and out-of-range updates are rejected.
	badBodies := []string{
		"",
		"not json",
		"[]",
		"null",
		`{"watch_interval_seconds":0}`,
		`{"watch_interval_seconds":-1}`,
		`{"watch_interval_seconds":99999999}`,
		`{"watch_interval_seconds":"soon"}`,
		`{"notify_url":"ftp://example.com/hook"}`,
		`{"notify_url":"not a url"}`,
		`{"notify_url":123}`,
		`{"watch_enabled":"yes"}`,
		`{"notify_url":"` + strings.Repeat("a", 5000) + `"}`,
	}
	for _, body := range badBodies {
		resp := postRaw(t, ts.URL+"/api/settings", "test-token", body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /api/settings %q: want 400, got %d", body, resp.StatusCode)
		}
	}
	if status := mgr.Get(); status != settings.Defaults() {
		t.Fatalf("invalid updates changed settings: %+v", status)
	}

	// Partial update persists and round-trips.
	resp = postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{"watch_interval_seconds": 3600})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST interval: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &got)
	if got.WatchIntervalSeconds != 3600 || got.DesktopNotifications || got.NotifyURL != "" || got.WatchEnabled {
		t.Fatalf("unexpected settings after interval update: %+v", got)
	}
	resp = postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{
		"desktop_notifications": true,
		"notify_url":            "  https://example.com/hook  ",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST notify switch: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &got)
	if !got.DesktopNotifications || got.NotifyURL != "https://example.com/hook" || got.WatchIntervalSeconds != 3600 {
		t.Fatalf("unexpected settings after notify update: %+v", got)
	}
	resp = get(t, ts.URL+"/api/settings", map[string]string{"X-Guardian-Token": "test-token"})
	decode(t, resp, &got)
	if !got.DesktopNotifications || got.NotifyURL != "https://example.com/hook" || got.WatchIntervalSeconds != 3600 {
		t.Fatalf("GET /api/settings did not reflect update: %+v", got)
	}

	// watch_enabled through settings starts the watcher; interval changes
	// while running restart it, and disabling stops it.
	resp = postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{"watch_enabled": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST watch_enabled: want 200, got %d", resp.StatusCode)
	}
	decode(t, resp, &got)
	if !got.WatchEnabled {
		t.Fatalf("watch_enabled not saved: %+v", got)
	}
	if status := watchCtl.Status(); !status.Running || status.IntervalSeconds != 3600 {
		t.Fatalf("watch_enabled should start watcher at saved interval: %+v", status)
	}
	resp = postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{"watch_interval_seconds": 86400})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST interval while running: want 200, got %d", resp.StatusCode)
	}
	if status := watchCtl.Status(); !status.Running || status.IntervalSeconds != 86400 {
		t.Fatalf("interval change should restart watcher: %+v", status)
	}
	resp = postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{"watch_enabled": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST watch_enabled false: want 200, got %d", resp.StatusCode)
	}
	if status := watchCtl.Status(); status.Running {
		t.Fatalf("watch_enabled false should stop watcher: %+v", status)
	}

	// The on-disk file matches the final state.
	reloaded, err := settings.NewManager(path)
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	want := settings.Settings{
		WatchEnabled:         false,
		WatchIntervalSeconds: 86400,
		DesktopNotifications: true,
		NotifyURL:            "https://example.com/hook",
		OutsideCheckEnabled:  true,
		AutoFix:              true,
	}
	if reloaded.Get() != want {
		t.Fatalf("persisted settings = %+v, want %+v", reloaded.Get(), want)
	}
	if info, err := os.Stat(path); err != nil {
		t.Fatalf("stat settings: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode = %o, want 600", info.Mode().Perm())
	}
}

func TestWatchPersistsEnabledState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	mgr, err := settings.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Update(func(s *settings.Settings) { s.WatchIntervalSeconds = 1800 }); err != nil {
		t.Fatal(err)
	}
	watchCtl := &fakeWatchController{}
	srv := New(Config{
		Version:  "test",
		Token:    "test-token",
		Scanner:  demoScanner(t),
		Watcher:  watchCtl,
		Settings: mgr,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Starting without a body uses the saved cadence.
	resp := postJSON(t, ts.URL+"/api/watch/start", "test-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start watch: want 200, got %d", resp.StatusCode)
	}
	var status model.WatchStatus
	decode(t, resp, &status)
	if !status.Running || status.IntervalSeconds != 1800 {
		t.Fatalf("start should use saved interval 1800: %+v", status)
	}
	if !mgr.Get().WatchEnabled {
		t.Fatal("watch start must persist watch_enabled=true")
	}
	reloaded, err := settings.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Get().WatchEnabled || reloaded.Get().WatchIntervalSeconds != 1800 {
		t.Fatalf("persisted start settings = %+v", reloaded.Get())
	}

	resp = postJSON(t, ts.URL+"/api/watch/stop", "test-token", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stop watch: want 200, got %d", resp.StatusCode)
	}
	if mgr.Get().WatchEnabled {
		t.Fatal("watch stop must persist watch_enabled=false")
	}
	reloaded, err = settings.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Get().WatchEnabled {
		t.Fatal("persisted watch_enabled should be false after stop")
	}
}

func TestUndoWorksBeforeScanAndValidationGuards(t *testing.T) {
	store := fix.NewMemoryStore()
	_ = store.Append(model.Action{
		ID: "persisted-1", ExposureID: "exp-tcp-554", Subject: "Camera stream",
		Status: model.ActionFixed, ExternalPort: 554, InternalPort: 554, Protocol: "tcp",
		Title: "Closed Camera stream",
	})
	srv := New(Config{
		Version: "test",
		Token:   "test-token",
		Scanner: demoScanner(t),
		Fixer:   &fix.Simulated{Store: store},
		Watcher: &fakeWatchController{},
		OpenURL: func(string) error { return nil },
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Undo persisted history entry before running any scan.
	resp := postJSON(t, ts.URL+"/api/undo", "test-token", map[string]string{"action_id": "persisted-1"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("undo persisted action before scan: want 200, got %d", resp.StatusCode)
	}
	var payload struct {
		Action model.Action `json:"action"`
	}
	decode(t, resp, &payload)
	if payload.Action.Status != model.ActionUndone {
		t.Fatalf("expected undone status, got %+v", payload.Action)
	}

	// Out-of-range watch interval must be rejected with 400.
	resp = postJSON(t, ts.URL+"/api/watch/start", "test-token", map[string]any{"interval_seconds": 999999999})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("out-of-range interval: want 400, got %d", resp.StatusCode)
	}

	// Cloud metadata IP must never be opened as router settings.
	srv.mu.Lock()
	srv.last = &model.Result{Network: model.Network{Gateway: "169.254.169.254"}}
	srv.mu.Unlock()
	resp = postJSON(t, ts.URL+"/api/open-router", "test-token", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("metadata gateway must be rejected with 409, got %d", resp.StatusCode)
	}
}
