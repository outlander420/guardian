package discover

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

type fakeWarmWriter struct {
	calls       int
	timeoutAt   int // 0 means never time out
	deadlineSet bool
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "write timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func (f *fakeWarmWriter) SetWriteDeadline(t time.Time) error {
	f.deadlineSet = true
	return nil
}

func (f *fakeWarmWriter) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	f.calls++
	if f.timeoutAt > 0 && f.calls >= f.timeoutAt {
		return 0, timeoutErr{}
	}
	return len(b), nil
}

func TestSendWarmDatagramsStopsOnBackpressure(t *testing.T) {
	w := &fakeWarmWriter{timeoutAt: 3}
	sendWarmDatagrams(context.Background(), w, SubnetHosts("192.168.1.0/24", "192.168.1.5"), 50*time.Millisecond)
	if !w.deadlineSet {
		t.Fatal("send burst must set a write deadline")
	}
	if w.calls != 3 {
		t.Fatalf("expected send loop to stop at first write timeout (3 calls), got %d", w.calls)
	}
	w2 := &fakeWarmWriter{}
	sendWarmDatagrams(context.Background(), w2, SubnetHosts("192.168.1.0/24", "192.168.1.5"), 50*time.Millisecond)
	if w2.calls != 253 {
		t.Fatalf("expected all 253 non-self hosts on normal send, got %d", w2.calls)
	}
}

type countingProber struct {
	mu    sync.Mutex
	calls map[string]int
}

func (p *countingProber) HTTP(ctx context.Context, ip string, port int, path string) (HTTPResponse, error) {
	p.mu.Lock()
	p.calls[ip+":"+itoaInt(port)]++
	p.mu.Unlock()
	if port == 8080 {
		return HTTPResponse{Status: 200, Headers: httpHeader(), Body: "<html><title>Open WebUI</title></html>"}, nil
	}
	return HTTPResponse{}, errors.New("closed")
}

func httpHeader() http.Header { return http.Header{} }

func (p *countingProber) TCP(ctx context.Context, ip string, port int, send string) (string, error) {
	p.mu.Lock()
	p.calls[ip+":"+itoaInt(port)]++
	p.mu.Unlock()
	return "", errors.New("closed")
}

func (p *countingProber) Open(ctx context.Context, ip string, port int) (bool, error) {
	p.mu.Lock()
	p.calls[ip+":"+itoaInt(port)]++
	p.mu.Unlock()
	return false, errors.New("closed")
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestSinglePassSharedPortOnceAndAIPriority(t *testing.T) {
	p := &countingProber{calls: map[string]int{}}
	s := &Scanner{
		Net:    fakeSelf{info: NetInfo{Interface: "eth0", LocalIP: "192.168.1.10", Subnet: "192.168.1.10/24", Gateway: "192.168.1.1"}},
		Prober: p,
	}
	res, err := s.Scan(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Port 8080 may legitimately get a path probe then root probe on a single Detect,
	// but it must never run a second Detect pass from a separate non-AI wave. Check AI name & single 8080 service.
	foundAny := false
	for _, d := range res.Devices {
		n8080 := 0
		name8080 := ""
		for _, svc := range d.Services {
			if svc.Port == 8080 {
				n8080++
				name8080 = svc.Name
			}
		}
		if n8080 > 1 {
			t.Fatalf("device %s got %d entries on shared port 8080 (must be deduped to 1): %+v", d.IP, n8080, d.Services)
		}
		if n8080 == 1 {
			if name8080 != "Open WebUI" {
				t.Fatalf("shared 8080 should be Open WebUI, got %s", name8080)
			}
			foundAny = true
		}
	}
	if !foundAny {
		t.Fatal("expected mock Open WebUI service on port 8080")
	}
}
