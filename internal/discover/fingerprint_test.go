package discover

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// hostPort splits an httptest URL into the ip/port pair Prober expects.
func hostPort(t *testing.T, rawURL string) (string, int) {
	t.Helper()
	host, portStr, err := net.SplitHostPort(strings.TrimPrefix(rawURL, "http://"))
	if err != nil {
		t.Fatalf("split host/port: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return host, port
}

func testProber() NetProber {
	return NetProber{DialTimeout: 500 * time.Millisecond, ReadTimeout: 400 * time.Millisecond}
}

func specByPortAndName(t *testing.T, port int, name string) ServiceSpec {
	t.Helper()
	for _, spec := range BuildSpecs([]int{18789}) {
		if spec.Port == port && spec.Name == name {
			return spec
		}
	}
	t.Fatalf("spec %s on port %d not found", name, port)
	return ServiceSpec{}
}

func TestOllamaFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"models":[{"name":"muse-glimmer"}]}`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 11434, "Ollama")
	evidence, tech, ok := spec.Detect(context.Background(), testProber(), ip, port)
	if !ok {
		t.Fatal("expected Ollama to be detected")
	}
	if evidence == "" || tech.Path != "/api/tags" {
		t.Errorf("unexpected evidence/tech: %q %+v", evidence, tech)
	}
	if spec.Category != "ai" || spec.PlainTitle != "AI server (Ollama)" {
		t.Errorf("unexpected spec metadata: %+v", spec)
	}
}

func TestOllamaNegativeOnWrongJSON(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"unrelated":true}`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 11434, "Ollama")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); ok {
		t.Fatal("must not detect Ollama without a models list")
	}
}

func TestOpenWebUIFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Open WebUI</title></head><body>chat</body></html>`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 8080, "Open WebUI")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); !ok {
		t.Fatal("expected Open WebUI to be detected")
	}
}

func TestLiteLLMFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health/liveliness" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `"I'm alive!"`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 4000, "LiteLLM")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); !ok {
		t.Fatal("expected LiteLLM to be detected")
	}
}

func TestJupyterFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"version":"7.0.0"}`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 8888, "Jupyter")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); !ok {
		t.Fatal("expected Jupyter to be detected")
	}
}

func TestComfyUIFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/system_stats" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"system":{"os":"linux"},"devices":[]}`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 8188, "ComfyUI")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); !ok {
		t.Fatal("expected ComfyUI to be detected")
	}
}

func TestOpenClawFingerprint(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>OpenClaw Control</title><body>Gateway</body></html>`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 18789, "OpenClaw")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); !ok {
		t.Fatal("expected OpenClaw to be detected")
	}
}

func TestAdminPageBasicAuth(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="router"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 80, "Device admin page")
	evidence, tech, ok := spec.Detect(context.Background(), testProber(), ip, port)
	if !ok {
		t.Fatal("expected basic-auth admin page to be detected")
	}
	if !strings.Contains(evidence, "Basic auth") || tech.Banner != "HTTP 401" {
		t.Errorf("unexpected evidence/tech: %q %+v", evidence, tech)
	}
}

func TestAdminPageDoesNotClaimOpenWebUI(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>Open WebUI</title><body>router chat</body></html>`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 8080, "Device admin page")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); ok {
		t.Fatal("Open WebUI page must not be flagged as a device admin page")
	}
}

func TestAdminPageNegativeForGenericSite(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>My blog</title><body>hello</body></html>`)
	}))
	defer ts.Close()
	ip, port := hostPort(t, ts.URL)
	spec := specByPortAndName(t, 80, "Device admin page")
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); ok {
		t.Fatal("generic page must not be flagged as a device admin page")
	}
}

func TestRTSPFingerprint(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 256)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("RTSP/1.0 200 OK\r\nCSeq: 1\r\n\r\n"))
	}()
	ip, port := hostPort(t, "http://"+ln.Addr().String())
	spec := specByPortAndName(t, 554, "RTSP camera")
	evidence, tech, ok := spec.Detect(context.Background(), testProber(), ip, port)
	if !ok {
		t.Fatal("expected RTSP camera to be detected")
	}
	if evidence != "Camera stream answered" || !strings.Contains(tech.Banner, "RTSP/1.0") {
		t.Errorf("unexpected evidence/tech: %q %+v", evidence, tech)
	}
}

func TestProbeClosedPortFailsFast(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	ip, port := hostPort(t, "http://"+addr)
	start := time.Now()
	ok, err := testProber().Open(context.Background(), ip, port)
	if err == nil && ok {
		t.Fatal("closed port must not report open")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("closed port probe took too long: %v", time.Since(start))
	}
}

func TestAdminPageIgnoresBasicAuthOn200AndBodyOnlyKeywords(t *testing.T) {
	// HTTP 200 with Basic challenge header (some proxies/apps do this) and a
	// title about a dashboard is not an admin login page.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="app"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><head><title>Team Dashboard</title></head><body>We monitor our router and camera here</body></html>"))
	}))
	defer ts.Close()
	spec := specByPortAndName(t, 8080, "Device admin page")
	ip, port := hostPort(t, ts.URL)
	if _, _, ok := spec.Detect(context.Background(), testProber(), ip, port); ok {
		t.Fatal("200 page with Basic header and body-only keywords must not be flagged as admin page")
	}
}
