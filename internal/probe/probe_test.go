package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckMapsResults(t *testing.T) {
	var got checkRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/check" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("unexpected content type %q", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_ip":  "203.0.113.10",
			"nonce":      got.Nonce,
			"checked_at": "2026-12-20T10:00:00Z",
			"results": []map[string]any{
				{"port": 554, "open": true},
				{"port": 11434, "open": false, "error": "timeout"},
				{"port": 9999, "open": true}, // not requested: must be ignored
			},
		})
	}))
	defer ts.Close()

	client := &Client{BaseURL: ts.URL + "/"}
	res, err := client.Check(context.Background(), []int{11434, 554, 554, 0, 70000})
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if res.ClientIP != "203.0.113.10" {
		t.Errorf("client ip = %q", res.ClientIP)
	}
	if !res.Open[554] || res.Open[11434] {
		t.Errorf("unexpected open map: %+v", res.Open)
	}
	if res.Errors[11434] != "timeout" {
		t.Errorf("unexpected errors map: %+v", res.Errors)
	}
	if _, ok := res.Open[9999]; ok {
		t.Error("unrequested port must not appear in results")
	}
	if !res.CheckedAt.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected checked_at: %v", res.CheckedAt)
	}
	if fmt.Sprint(got.Ports) != "[554 11434]" {
		t.Errorf("ports sent = %v, want [554 11434]", got.Ports)
	}
	if got.Nonce == "" {
		t.Error("request must include a nonce")
	}
}

func TestCheckErrors(t *testing.T) {
	if _, err := (&Client{}).Check(context.Background(), []int{80}); err == nil {
		t.Error("empty base URL must fail")
	}
	if _, err := (&Client{BaseURL: "http://example.invalid"}).Check(context.Background(), []int{0}); err == nil {
		t.Error("no valid ports must fail")
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "third-party addresses are not allowed"})
	}))
	defer ts.Close()
	_, err := (&Client{BaseURL: ts.URL}).Check(context.Background(), []int{80})
	if err == nil || !strings.Contains(err.Error(), "third-party addresses") {
		t.Errorf("expected refusal error, got %v", err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer bad.Close()
	if _, err := (&Client{BaseURL: bad.URL}).Check(context.Background(), []int{80}); err == nil {
		t.Error("invalid JSON must fail")
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_ip": "", "results": []any{}})
	}))
	defer empty.Close()
	if _, err := (&Client{BaseURL: empty.URL}).Check(context.Background(), []int{80}); err == nil {
		t.Error("missing client_ip must fail")
	}

	echo := func(nonce string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"client_ip": "203.0.113.10", "nonce": nonce, "results": []any{}})
		}
	}
	missing := httptest.NewServer(echo(""))
	defer missing.Close()
	if _, err := (&Client{BaseURL: missing.URL}).Check(context.Background(), []int{80}); err == nil || !strings.Contains(err.Error(), "did not match") {
		t.Errorf("missing nonce echo must fail, got %v", err)
	}
	wrong := httptest.NewServer(echo("not-the-nonce"))
	defer wrong.Close()
	if _, err := (&Client{BaseURL: wrong.URL}).Check(context.Background(), []int{80}); err == nil || !strings.Contains(err.Error(), "did not match") {
		t.Errorf("wrong nonce echo must fail, got %v", err)
	}
}

func TestCleanPortsCapsAtMax(t *testing.T) {
	var ports []int
	for i := 1; i <= 40; i++ {
		ports = append(ports, i)
	}
	got := cleanPorts(ports)
	if len(got) != MaxPorts {
		t.Errorf("len = %d, want %d", len(got), MaxPorts)
	}
	if got[0] != 1 || got[len(got)-1] != MaxPorts {
		t.Errorf("unexpected capped ports: %v", got)
	}
}

func TestCheckEndpointAcceptsFullCheckURLAndSetsReasons(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/check" || r.URL.RawQuery != "" {
			t.Errorf("unexpected endpoint %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		var req checkRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_ip": "203.0.113.10",
			"nonce":     req.Nonce,
			"results": []map[string]any{
				{"port": 80, "open": true},
				{"port": 443, "open": false, "error": "timeout"},
				{"port": 8080, "open": false, "error": "connection refused", "reason": "refused"},
			},
		})
	}))
	defer ts.Close()
	for _, base := range []string{ts.URL, ts.URL + "/check", ts.URL + "/check/"} {
		res, err := (&Client{BaseURL: base}).Check(context.Background(), []int{80, 443, 8080})
		if err != nil {
			t.Fatalf("base %q failed: %v", base, err)
		}
		if res.Reasons[80] != "open" || res.Reasons[443] != "timeout" || res.Reasons[8080] != "refused" {
			t.Fatalf("unexpected reasons for %q: %+v", base, res.Reasons)
		}
	}
}
