package discover

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// HTTPResponse is the small slice of an HTTP response fingerprints need.
type HTTPResponse struct {
	Status  int
	Headers http.Header
	Body    string
}

// Prober performs the network operations used by service fingerprints.
// Implementations must honour ctx and short timeouts.
type Prober interface {
	HTTP(ctx context.Context, ip string, port int, path string) (HTTPResponse, error)
	// TCP connects, optionally sends payload, and reads whatever banner arrives.
	// A read timeout after a successful connect is not an error (returns "", nil).
	TCP(ctx context.Context, ip string, port int, send string) (string, error)
	// Open reports whether a TCP connection can be established.
	Open(ctx context.Context, ip string, port int) (bool, error)
}

// NetProber is the real network implementation with short timeouts.
type NetProber struct {
	DialTimeout time.Duration
	ReadTimeout time.Duration
	MaxBody     int64
}

const (
	defaultDialTimeout = 350 * time.Millisecond
	defaultReadTimeout = 450 * time.Millisecond
	defaultMaxBody     = 32 << 10
)

func (p NetProber) dialTimeout() time.Duration {
	if p.DialTimeout > 0 {
		return p.DialTimeout
	}
	return defaultDialTimeout
}

func (p NetProber) readTimeout() time.Duration {
	if p.ReadTimeout > 0 {
		return p.ReadTimeout
	}
	return defaultReadTimeout
}

func (p NetProber) maxBody() int64 {
	if p.MaxBody > 0 {
		return p.MaxBody
	}
	return defaultMaxBody
}

func (p NetProber) HTTP(ctx context.Context, ip string, port int, path string) (HTTPResponse, error) {
	dialer := &net.Dialer{Timeout: p.dialTimeout()}
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: p.dialTimeout(),
		Proxy:               nil,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   p.dialTimeout() + p.readTimeout(),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer transport.CloseIdleConnections()

	url := "http://" + net.JoinHostPort(ip, strconv.Itoa(port)) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return HTTPResponse{}, err
	}
	req.Header.Set("User-Agent", "Guardian-LAN-Check/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return HTTPResponse{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, p.maxBody()))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return HTTPResponse{}, err
	}
	return HTTPResponse{Status: resp.StatusCode, Headers: resp.Header, Body: string(body)}, nil
}

func (p NetProber) TCP(ctx context.Context, ip string, port int, send string) (string, error) {
	dialer := &net.Dialer{Timeout: p.dialTimeout()}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(p.readTimeout() * 2))
	}
	if send != "" {
		if _, err := conn.Write([]byte(send)); err != nil {
			return "", nil
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(p.readTimeout()))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if n > 0 {
		return string(buf[:n]), nil
	}
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return "", nil
		}
		if errors.Is(err, io.EOF) {
			return "", nil
		}
	}
	return "", nil
}

func (p NetProber) Open(ctx context.Context, ip string, port int) (bool, error) {
	dialer := &net.Dialer{Timeout: p.dialTimeout()}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return false, err
	}
	_ = conn.Close()
	return true, nil
}

// firstLine returns a short single-line snippet for evidence/banners.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}
