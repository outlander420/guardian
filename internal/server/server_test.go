package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"guardian/internal/discover"
	"guardian/internal/model"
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
		`name="guardian-token" content="test-token"`,
		"See what your home shows the internet.",
		"Check my network",
		"I own this network or have permission to check it.",
		"What the internet can see",
		"Devices on your Wi-Fi",
		"Checking what the internet can see",
		"Guardian runs on this computer",
		"port numbers and a random code",
		"Dark mode",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index missing %q", want)
		}
	}
	// The token placeholder must never leak to the page.
	if strings.Contains(body, "{{TOKEN}}") {
		t.Error("index still contains {{TOKEN}} placeholder")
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
	js := readAll(t, get(t, ts.URL+"/app.js", nil))
	for _, want := range []string{
		"Show technical details", "Needs attention", "Worth a look", "This device",
		"Nothing notable is running here.", "Checked from the internet",
		"Not double-checked from outside", "Nothing on your network can be seen from the internet.",
		"We couldn't check from the internet this time.", "AI service", "Dark mode", "Light mode",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js missing %q", want)
		}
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
	for name, contentType := range map[string]string{
		"/fonts/bitter-latin.woff2":        "font/woff2",
		"/fonts/atkinson-next-latin.woff2": "font/woff2",
	} {
		resp := get(t, ts.URL+name, nil)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status %d", name, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); ct != contentType {
			t.Errorf("GET %s content-type %q", name, ct)
		}
		if len(readAll(t, resp)) < 1000 {
			t.Errorf("GET %s body too small", name)
		}
	}
	for _, path := range []string{"/fonts/unknown.woff2", "/fonts/..%2findex.html"} {
		resp := get(t, ts.URL+path, nil)
		if resp.StatusCode != http.StatusNotFound {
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
	resp := get(t, ts.URL+"/api/last", nil)
	if body := strings.TrimSpace(readAll(t, resp)); body != "null" {
		t.Errorf("want null before first scan, got %q", body)
	}

	id := startScan(t, ts.URL)
	var state model.ScanState
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp := get(t, ts.URL+"/api/scan/"+id, nil)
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
	resp = get(t, ts.URL+"/api/last", nil)
	var last model.Result
	decode(t, resp, &last)
	if last.Summary.DeviceCount != 5 {
		t.Errorf("/api/last did not return the result: %+v", last.Summary)
	}

	// Unknown scan id -> 404.
	resp = get(t, ts.URL+"/api/scan/does-not-exist", nil)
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
	resp := get(t, ts.URL+"/api/scan/"+id, nil)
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
		resp := get(t, ts.URL+"/api/scan/"+id, nil)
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
