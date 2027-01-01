// Package probe calls the external reachability Worker: a small service that
// tries to connect to the caller's own public IP from the internet.
package probe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// MaxPorts is the most ports one check request may ask for.
const MaxPorts = 20

// ErrNotConfigured is returned when no external probe URL is configured or
// when the outside check is turned off by the user.
var ErrNotConfigured = errors.New("probe not configured")

// Result is one outside check.
type Result struct {
	ClientIP  string
	Open      map[int]bool
	Errors    map[int]string
	Reasons   map[int]string // "open", "refused" or "timeout" per reported port
	CheckedAt time.Time
}

type checkRequest struct {
	Ports []int  `json:"ports"`
	Nonce string `json:"nonce"`
}

type wireResult struct {
	Port   int    `json:"port"`
	Open   bool   `json:"open"`
	Error  string `json:"error,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type checkResponse struct {
	ClientIP  string       `json:"client_ip"`
	Nonce     string       `json:"nonce"`
	Results   []wireResult `json:"results"`
	CheckedAt string       `json:"checked_at"`
	Error     string       `json:"error"`
}

// Client talks to a deployed probe Worker (or a local mock with the same contract).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// Check asks the probe to test the caller's own public address on ports.
func (c *Client) Check(ctx context.Context, ports []int) (Result, error) {
	endpoint, err := checkEndpoint(c.BaseURL)
	if err != nil {
		return Result{}, err
	}
	cleaned := cleanPorts(ports)
	if len(cleaned) == 0 {
		return Result{}, errors.New("no ports to check")
	}
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		return Result{}, fmt.Errorf("generate nonce: %w", err)
	}
	nonceHex := hex.EncodeToString(nonce)
	payload, err := json.Marshal(checkRequest{Ports: cleaned, Nonce: nonceHex})
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Guardian-Probe-Client/0.1")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("probe request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return Result{}, fmt.Errorf("read probe response: %w", err)
	}
	var parsed checkResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Result{}, fmt.Errorf("probe returned invalid JSON (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		msg := parsed.Error
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return Result{}, fmt.Errorf("probe refused the request: %s", msg)
	}
	if parsed.ClientIP == "" {
		return Result{}, errors.New("probe response missing client address")
	}
	if parsed.Nonce != nonceHex {
		return Result{}, errors.New("probe response did not match this request")
	}
	result := Result{
		ClientIP: parsed.ClientIP,
		Open:     map[int]bool{},
		Errors:   map[int]string{},
		Reasons:  map[int]string{},
	}
	if ts, err := time.Parse(time.RFC3339, parsed.CheckedAt); err == nil {
		result.CheckedAt = ts.UTC()
	}
	wanted := map[int]bool{}
	for _, p := range cleaned {
		wanted[p] = true
	}
	for _, r := range parsed.Results {
		if !wanted[r.Port] {
			continue
		}
		result.Open[r.Port] = r.Open
		if r.Error != "" {
			result.Errors[r.Port] = r.Error
		}
		switch {
		case r.Open:
			result.Reasons[r.Port] = "open"
		case r.Reason == "timeout" || (r.Reason == "" && r.Error == "timeout"):
			// A timeout means packets did not get an answer in time; it is
			// not proof that nothing is listening (filtered firewall, sleep).
			result.Reasons[r.Port] = "timeout"
		default:
			result.Reasons[r.Port] = "refused"
		}
	}
	return result, nil
}

// checkEndpoint normalizes a probe base URL (or a full .../check URL) into
// the single POST endpoint, so pasting either form works.
func checkEndpoint(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrNotConfigured
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("invalid probe URL")
	}
	p := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(p, "/check") {
		p += "/check"
	}
	u.Path = p
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// cleanPorts dedupes, validates, sorts and caps the port list.
func cleanPorts(ports []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, p := range ports {
		if p < 1 || p > 65535 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Ints(out)
	if len(out) > MaxPorts {
		out = out[:MaxPorts]
	}
	return out
}
