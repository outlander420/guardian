package discover

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"guardian/internal/model"
)

type fakeSelf struct {
	info NetInfo
	err  error
}

func (f fakeSelf) Current() (NetInfo, error) { return f.info, f.err }

type fakeNeighbors struct {
	entries []Neighbor
	err     error
}

func (f fakeNeighbors) Entries() ([]Neighbor, error) { return f.entries, f.err }

// fakeProber answers per ip:port from scripted maps and records every probed IP.
type fakeProber struct {
	mu     sync.Mutex
	probed []string
	http   map[string]HTTPResponse // key: ip:port:path
	tcp    map[string]string       // key: ip:port
	open   map[string]bool         // key: ip:port
}

func (f *fakeProber) record(ip string, port int) {
	f.mu.Lock()
	f.probed = append(f.probed, ip)
	f.mu.Unlock()
}

func key(ip string, port int) string { return ip + ":" + strconvItoa(port) }

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (f *fakeProber) HTTP(ctx context.Context, ip string, port int, path string) (HTTPResponse, error) {
	f.record(ip, port)
	if resp, ok := f.http[key(ip, port)+":"+path]; ok {
		return resp, nil
	}
	return HTTPResponse{}, context.Canceled
}

func (f *fakeProber) TCP(ctx context.Context, ip string, port int, send string) (string, error) {
	f.record(ip, port)
	if banner, ok := f.tcp[key(ip, port)]; ok {
		return banner, nil
	}
	return "", context.Canceled
}

func (f *fakeProber) Open(ctx context.Context, ip string, port int) (bool, error) {
	f.record(ip, port)
	if open, ok := f.open[key(ip, port)]; ok {
		return open, nil
	}
	return false, context.Canceled
}

func TestScannerDetectsServicesAndNamesCamera(t *testing.T) {
	prober := &fakeProber{
		http: map[string]HTTPResponse{
			"192.168.1.24:11434:/api/tags": {Status: 200, Body: `{"models":[{"name":"muse"}]}`},
			"192.168.1.40:80:/":            {Status: 401, Headers: http.Header{"Www-Authenticate": []string{`Basic realm="cam"`}}},
		},
		tcp: map[string]string{
			"192.168.1.31:554": "RTSP/1.0 200 OK\r\nCSeq: 1\r\n\r\n",
		},
	}
	scanner := &Scanner{
		Net: fakeSelf{info: NetInfo{Interface: "wlan0", LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24", Gateway: "192.168.1.1"}},
		Neighbors: fakeNeighbors{entries: []Neighbor{
			{IP: "192.168.1.1", MAC: "a4:2b:8c:11:02:10"},
			{IP: "192.168.1.24", MAC: "3c:22:fb:9a:44:01"},
			{IP: "192.168.1.31", MAC: "b0:4e:26:71:aa:09"},
			{IP: "192.168.1.40", MAC: "00:1a:79:5c:2d:11"},
			{IP: "10.0.0.9", MAC: "aa:bb:cc:dd:ee:01"},
		}},
		Prober:        prober,
		OpenClawPorts: []int{18789},
		Concurrency:   4,
	}
	result, err := scanner.Scan(context.Background(), nil)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	byIP := map[string]model.Device{}
	for _, d := range result.Devices {
		byIP[d.IP] = d
	}
	self := byIP["192.168.1.24"]
	if len(self.Services) != 1 || self.Services[0].PlainTitle != "AI server (Ollama)" || self.Services[0].Category != "ai" {
		t.Errorf("expected Ollama service on self, got %+v", self.Services)
	}
	cam := byIP["192.168.1.31"]
	if cam.Name != "Camera" || cam.Kind != "camera" {
		t.Errorf("camera device not named: %+v", cam)
	}
	if len(cam.Services) != 1 || cam.Services[0].PlainTitle != "Camera stream" || cam.Services[0].Category != "risky" {
		t.Errorf("expected RTSP service on camera, got %+v", cam.Services)
	}
	admin := byIP["192.168.1.40"]
	if len(admin.Services) != 1 || admin.Services[0].PlainTitle != "Device control page" {
		t.Errorf("expected admin page service, got %+v", admin.Services)
	}
	if result.Summary.DeviceCount != 4 || result.Summary.AICount != 1 || result.Summary.RiskyCount != 2 || result.Summary.InfoCount != 0 {
		t.Errorf("unexpected summary: %+v", result.Summary)
	}
	// A private address on a different subnet (e.g. a VPN neighbour) is never probed or listed.
	for _, ip := range prober.probed {
		if ip == "10.0.0.9" {
			t.Fatal("neighbour outside the local subnet must not be probed")
		}
	}
	for _, d := range result.Devices {
		if d.IP == "10.0.0.9" {
			t.Fatal("neighbour outside the local subnet must not be listed")
		}
	}
}

func TestInLocalSubnet(t *testing.T) {
	info := NetInfo{LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24"}
	cases := map[string]bool{
		"192.168.1.24":  true,
		"192.168.1.1":   true,
		"192.168.1.255": true,
		"192.168.2.5":   false,
		"10.0.0.1":      false,
		"8.8.8.8":       false,
	}
	for ip, want := range cases {
		if got := inLocalSubnet(info, ip); got != want {
			t.Errorf("inLocalSubnet(%s) = %v, want %v", ip, got, want)
		}
	}
	if inLocalSubnet(NetInfo{LocalIP: "192.168.1.24"}, "192.168.1.1") {
		t.Error("unknown subnet must only allow the machine's own address")
	}
}

func TestScannerBuildsPlainLanguageResult(t *testing.T) {
	// A local HTTP server that answers like Ollama on 11434 is not possible on
	// a privileged test port; use the fake prober via a tiny adapter instead.
	// We exercise the real fingerprints against httptest in fingerprint_test.go;
	// here we check orchestration, naming, safety and summary counts.
	prober := &fakeProber{}
	scanner := &Scanner{
		Net: fakeSelf{info: NetInfo{Interface: "wlan0", LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24", Gateway: "192.168.1.1"}},
		Neighbors: fakeNeighbors{entries: []Neighbor{
			{IP: "192.168.1.1", MAC: "a4:2b:8c:11:02:10"},
			{IP: "192.168.1.24", MAC: "3c:22:fb:9a:44:01"},
			{IP: "192.168.1.31", MAC: "b0:4e:26:71:aa:09"},
			{IP: "8.8.8.8", MAC: "aa:bb:cc:dd:ee:ff"},
		}},
		Prober:        prober,
		OpenClawPorts: []int{18789},
		Concurrency:   4,
		Now:           func() time.Time { return time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC) },
	}
	var steps []model.Progress
	result, err := scanner.Scan(context.Background(), func(p model.Progress) { steps = append(steps, p) })
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}

	// Four plain-language discovery steps in order (the fifth outside-check
	// step is emitted by the audit pipeline).
	if len(steps) != 4 {
		t.Fatalf("want 4 progress steps, got %d: %+v", len(steps), steps)
	}
	if steps[0].Total != ScanSteps {
		t.Errorf("progress total = %d, want %d", steps[0].Total, ScanSteps)
	}
	if steps[0].Label != "Looking at your Wi-Fi…" || steps[1].Label != "Found 3 devices…" ||
		steps[2].Label != "Checking what's running on them…" || steps[3].Label != "Checking for AI servers…" {
		t.Errorf("unexpected progress labels: %+v", steps)
	}

	// Public IPs are never probed and never listed.
	for _, ip := range prober.probed {
		if ip == "8.8.8.8" {
			t.Fatal("public IP must never be probed")
		}
	}
	if len(result.Devices) != 3 {
		t.Fatalf("want 3 local devices, got %d", len(result.Devices))
	}
	names := map[string]string{}
	for _, d := range result.Devices {
		names[d.IP] = d.Name
	}
	if names["192.168.1.24"] != "This computer" || names["192.168.1.1"] != "Router" || names["192.168.1.31"] != "Unknown device" {
		t.Errorf("unexpected friendly names: %+v", names)
	}
	for _, d := range result.Devices {
		if d.IP == "192.168.1.24" && !d.IsSelf {
			t.Error("self device must be marked is_self")
		}
	}
	if result.Summary.DeviceCount != 3 {
		t.Errorf("unexpected summary: %+v", result.Summary)
	}
	if !result.ScannedAt.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected scanned_at: %v", result.ScannedAt)
	}
}

func TestScannerSkipsNeighborErrors(t *testing.T) {
	scanner := &Scanner{
		Net:       fakeSelf{info: NetInfo{LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24", Gateway: "192.168.1.1"}},
		Neighbors: fakeNeighbors{err: context.DeadlineExceeded},
		Prober:    &fakeProber{},
	}
	result, err := scanner.Scan(context.Background(), nil)
	if err != nil {
		t.Fatalf("neighbour error must not fail the scan: %v", err)
	}
	if len(result.Devices) != 2 {
		t.Errorf("want self + gateway, got %d devices", len(result.Devices))
	}
}

func TestScannerFailsWithoutLocalIP(t *testing.T) {
	scanner := &Scanner{Net: fakeSelf{info: NetInfo{}}, Neighbors: fakeNeighbors{}, Prober: &fakeProber{}}
	if _, err := scanner.Scan(context.Background(), nil); err == nil {
		t.Fatal("expected an error when no local IP is available")
	}
}

func TestFixtureScannerEmitsFiveSteps(t *testing.T) {
	scanner := &FixtureScanner{
		Result: model.Result{Devices: []model.Device{{ID: "d1", Name: "This computer", IP: "192.168.1.24", IsSelf: true}}},
		Now:    func() time.Time { return time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC) },
	}
	var steps []model.Progress
	res, err := scanner.Scan(context.Background(), func(p model.Progress) { steps = append(steps, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 5 || steps[1].Label != "Found 1 devices…" || steps[4].Label != "Checking what the internet can see…" {
		t.Errorf("unexpected fixture progress: %+v", steps)
	}
	if !res.ScannedAt.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("fixture scanned_at not filled: %v", res.ScannedAt)
	}
	if res.Summary.DeviceCount != 1 {
		t.Errorf("fixture summary not normalised: %+v", res.Summary)
	}
	if !strings.Contains(steps[0].Label, "Wi-Fi") {
		t.Errorf("unexpected first label: %q", steps[0].Label)
	}
}

func TestLoadFixtureDemo(t *testing.T) {
	res, err := LoadFixture("../../docs/fixtures/demo.json")
	if err != nil {
		t.Fatalf("load demo fixture: %v", err)
	}
	if len(res.Devices) != 5 {
		t.Fatalf("want 5 demo devices, got %d", len(res.Devices))
	}
	if res.Summary.AICount != 1 || res.Summary.RiskyCount != 2 || res.Summary.InfoCount != 1 {
		t.Errorf("unexpected demo summary: %+v", res.Summary)
	}
}
