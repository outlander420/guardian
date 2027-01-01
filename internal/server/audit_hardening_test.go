package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"guardian/internal/model"
	"guardian/internal/settings"
	"guardian/ui"
)

type hardeningFixer struct {
	action model.Action
	err    error
}

func (f *hardeningFixer) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	return f.action, f.err
}

func (f *hardeningFixer) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	return f.action, f.err
}

func (f *hardeningFixer) History() []model.Action { return nil }

func TestCrossSiteAndSiblingOriginRequestsRejected(t *testing.T) {
	_, ts := newTestServer(t, demoScanner(t))
	u, _ := url.Parse(ts.URL)
	port := u.Port()

	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"evil origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"sibling localhost port origin", map[string]string{"Origin": "http://127.0.0.1:1"}, http.StatusForbidden},
		{"cross-site fetch metadata", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"same-site cross-port fetch metadata", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"same origin", map[string]string{"Origin": "http://127.0.0.1:" + port, "Sec-Fetch-Site": "same-origin"}, http.StatusAccepted},
		{"local non-browser client", map[string]string{}, http.StatusAccepted},
	}
	for _, tc := range cases {
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/scan", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Guardian-Token", "test-token")
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}

func TestUnverifiedFixDoesNotLeaveCleanCheckedHero(t *testing.T) {
	for _, tc := range []struct {
		name       string
		action     model.Action
		wantStatus string
	}{
		{"verified tcp closure stays checked", model.Action{ExposureID: "exp-1", Status: model.ActionFixed, Verified: true, Deleted: true}, model.CheckChecked},
		{"unverified router closure becomes partial", model.Action{ExposureID: "exp-1", Status: model.ActionUnverified, Deleted: true}, model.CheckPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixer := &hardeningFixer{action: tc.action}
			srv := New(Config{Token: "test-token", Fixer: fixer, Settings: settings.NewMemoryManager()})
			srv.last = &model.Result{
				Exposures:     []model.Exposure{{ID: "exp-1", Title: "Camera", Fixable: true}},
				ExternalCheck: model.ExternalCheck{Status: model.CheckChecked},
				Summary:       model.Summary{ExposureCount: 1},
			}
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/fix", strings.NewReader(`{"exposure_id":"exp-1"}`))
			req.Header.Set("X-Guardian-Token", "test-token")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			var body struct {
				Result model.Result `json:"result"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if len(body.Result.Exposures) != 0 {
				t.Fatalf("router-removed exposure should be removed from list: %+v", body.Result.Exposures)
			}
			if body.Result.ExternalCheck.Status != tc.wantStatus {
				t.Fatalf("external_check.status = %q, want %q (note: %+v)", body.Result.ExternalCheck.Status, tc.wantStatus, body.Result.ExternalCheck)
			}
		})
	}
}

func TestAutoFixPreferencePersistsAcrossRestartsAndToggles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	mgr, err := settings.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	watchCtl := &fakeWatchController{}
	srv := New(Config{Token: "test-token", Settings: mgr, Watcher: watchCtl})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp := postJSON(t, ts.URL+"/api/watch/start", "test-token", map[string]any{"auto_fix": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("watch start status = %d", resp.StatusCode)
	}
	reloaded, err := settings.NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Get().AutoFix || !reloaded.Get().WatchEnabled {
		t.Fatalf("auto_fix=false must persist to disk: %+v", reloaded.Get())
	}

	// Stop then re-enable via settings: must use persisted AutoFix=false, not true.
	if r := postJSON(t, ts.URL+"/api/watch/stop", "test-token", map[string]any{}); r.StatusCode != http.StatusOK {
		t.Fatalf("stop status %d", r.StatusCode)
	}
	r2 := postJSON(t, ts.URL+"/api/settings", "test-token", map[string]any{"watch_enabled": true})
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("settings watch_enabled status %d", r2.StatusCode)
	}
	if st := watchCtl.Status(); !st.Running || st.AutoFix {
		t.Fatalf("watch restarted with autoFix=%v, want false", st.AutoFix)
	}
}

func TestEmbeddedFontLicensesPresent(t *testing.T) {
	for _, name := range []string{"fonts/OFL-SchibstedGrotesk.txt", "fonts/OFL-IBMPlexMono.txt"} {
		b, err := ui.Files.ReadFile(name)
		if err != nil || len(b) < 500 {
			t.Fatalf("expected embedded OFL license %s: %v", name, err)
		}
	}
}

func TestOpenLinkAllowlistAndAuth(t *testing.T) {
	var opened []string
	srv := New(Config{
		Token:   "test-token",
		OpenURL: func(u string) error { opened = append(opened, u); return nil },
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// No token -> 401
	r := postJSON(t, ts.URL+"/api/open-link", "", map[string]string{"url": "https://github.com/outlander420/guardian/discussions/1"})
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without token want 401, got %d", r.StatusCode)
	}

	for _, bad := range []string{
		"https://evil.example/outlander420/guardian",
		"https://github.com/other/repo",
		"https://github.com/outlander420/guardian-evil",
		"https://user:pass@github.com/outlander420/guardian",
		"http://github.com/outlander420/guardian/discussions/1",
		"file:///etc/passwd",
		"javascript:alert(1)",
	} {
		resp := postJSON(t, ts.URL+"/api/open-link", "test-token", map[string]string{"url": bad})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("url %q: status = %d, want 400", bad, resp.StatusCode)
		}
	}
	if len(opened) != 0 {
		t.Fatalf("rejected links must not be opened: %v", opened)
	}

	okURL := "https://github.com/outlander420/guardian/discussions/1"
	resp := postJSON(t, ts.URL+"/api/open-link", "test-token", map[string]string{"url": okURL})
	if resp.StatusCode != http.StatusOK || len(opened) != 1 || opened[0] != okURL {
		t.Fatalf("allowed link failed: status=%d opened=%v", resp.StatusCode, opened)
	}

	// When OpenURL is unavailable -> 501
	srv2 := New(Config{Token: "test-token"})
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	r2 := postJSON(t, ts2.URL+"/api/open-link", "test-token", map[string]string{"url": okURL})
	if r2.StatusCode != http.StatusNotImplemented {
		t.Fatalf("nil OpenURL want 501, got %d", r2.StatusCode)
	}
}
