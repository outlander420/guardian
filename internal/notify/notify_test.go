package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"guardian/internal/model"
)

func TestIsNtfy(t *testing.T) {
	if !IsNtfy("https://ntfy.sh/my-home-topic") {
		t.Error("ntfy.sh should be detected")
	}
	if IsNtfy("http://127.0.0.1:9000/hook") {
		t.Error("local webhook is not ntfy")
	}
	if IsNtfy("::bad") {
		t.Error("invalid URL is not ntfy")
	}
}

// rewriteTransport sends requests for a fake host to a local test server.
type rewriteTransport struct{ target string }

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = strings.TrimPrefix(rt.target, "http://")
	return http.DefaultTransport.RoundTrip(clone)
}

func TestWebhookNtfy(t *testing.T) {
	var gotPath, gotTitle, gotTags, gotBody, gotMethod string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		gotTitle = r.Header.Get("Title")
		gotTags = r.Header.Get("Tags")
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	w := &Webhook{
		URL:  "https://ntfy.sh/my-home-topic",
		HTTP: &http.Client{Transport: rewriteTransport{target: ts.URL}},
	}
	n := model.Notification{Title: "Closed Camera stream", Message: "The router no longer shares port 554.", Tone: "success", At: time.Now()}
	if err := w.Notify(context.Background(), n); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/my-home-topic" {
		t.Errorf("unexpected request %s %s", gotMethod, gotPath)
	}
	if gotTitle != n.Title || gotTags != "white_check_mark" || gotBody != n.Message {
		t.Errorf("unexpected ntfy payload: title=%q tags=%q body=%q", gotTitle, gotTags, gotBody)
	}
}

func TestWebhookJSON(t *testing.T) {
	var got map[string]any
	var gotCT string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()
	w := &Webhook{URL: ts.URL + "/hook"}
	n := model.Notification{Title: "Needs attention", Message: "Something is open.", Tone: "danger", At: time.Now()}
	if err := w.Notify(context.Background(), n); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if gotCT != "application/json" {
		t.Errorf("content type = %q", gotCT)
	}
	if got["title"] != n.Title || got["message"] != n.Message || got["tone"] != "danger" {
		t.Errorf("unexpected JSON payload: %+v", got)
	}
}

func TestWebhookErrorsAndEmptyURL(t *testing.T) {
	if err := (&Webhook{}).Notify(context.Background(), model.Notification{}); err != nil {
		t.Errorf("empty URL should be a no-op, got %v", err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if err := (&Webhook{URL: bad.URL}).Notify(context.Background(), model.Notification{Title: "x"}); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("want HTTP 500 error, got %v", err)
	}
	if err := (&Webhook{URL: "http://127.0.0.1:1/hook"}).Notify(context.Background(), model.Notification{Title: "x"}); err == nil {
		t.Error("unreachable webhook must fail")
	}
}
