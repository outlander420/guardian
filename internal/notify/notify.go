// Package notify sends keep-watch notifications to a free push service
// (ntfy.sh) or a generic JSON webhook.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"guardian/internal/model"
)

// Webhook posts notifications to an ntfy topic URL or a JSON webhook.
type Webhook struct {
	URL  string
	HTTP *http.Client
}

// Notify sends one notification. An empty URL is a no-op.
func (w *Webhook) Notify(ctx context.Context, n model.Notification) error {
	target := strings.TrimSpace(w.URL)
	if target == "" {
		return nil
	}
	client := w.HTTP
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	var req *http.Request
	var err error
	if IsNtfy(target) {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(n.Message))
		if err != nil {
			return err
		}
		req.Header.Set("Title", n.Title)
		req.Header.Set("Tags", toneTag(n.Tone))
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		payload, merr := json.Marshal(map[string]any{
			"title": n.Title, "message": n.Message, "tone": n.Tone, "at": n.At,
		})
		if merr != nil {
			return merr
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "Guardian-Watch/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("notification service returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// IsNtfy reports whether raw points at an ntfy service.
func IsNtfy(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(u.Hostname()), "ntfy")
}

func toneTag(tone string) string {
	switch tone {
	case "success":
		return "white_check_mark"
	case "warning":
		return "warning"
	case "danger":
		return "rotating_light"
	default:
		return "information_source"
	}
}
