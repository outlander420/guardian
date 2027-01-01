package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"guardian/internal/model"
	"guardian/internal/probe"
)

type fakeGateway struct {
	name      string
	extIP     string
	mappings  []PortMapping
	mapErr    error
	extIPErr  error
	extIPCall int
	deleted   []string
	added     []PortMapping
	delErr    error
	addErr    error
}

func (g *fakeGateway) DeleteMapping(ctx context.Context, protocol string, externalPort int, remoteHost string) error {
	g.deleted = append(g.deleted, protocol+":"+fmt.Sprint(externalPort))
	return g.delErr
}

func (g *fakeGateway) AddMapping(ctx context.Context, m PortMapping) error {
	g.added = append(g.added, m)
	return g.addErr
}

func (g *fakeGateway) Name() string {
	if g.name == "" {
		return "Test Router"
	}
	return g.name
}

func (g *fakeGateway) ExternalIP(ctx context.Context) (string, error) {
	g.extIPCall++
	return g.extIP, g.extIPErr
}

func (g *fakeGateway) Mappings(ctx context.Context) ([]PortMapping, error) {
	return g.mappings, g.mapErr
}

type fakeProbe struct {
	result   probe.Result
	err      error
	gotPorts []int
	calls    int
}

func (p *fakeProbe) Check(ctx context.Context, ports []int) (probe.Result, error) {
	p.calls++
	p.gotPorts = append([]int(nil), ports...)
	return p.result, p.err
}

func demoResult() model.Result {
	r := model.Result{
		ScannedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
		Devices: []model.Device{
			{ID: "dev-router", Name: "Router", Kind: "router", IP: "192.168.1.1", Services: []model.Service{}},
			{ID: "dev-self", Name: "This computer", Kind: "computer", IP: "192.168.1.24", IsSelf: true, Services: []model.Service{
				{Port: 11434, Protocol: "tcp", Name: "Ollama", PlainTitle: "AI server (Ollama)", Category: model.CategoryAI, Risk: model.RiskHigh,
					Why: "This computer is running an AI service.", Evidence: "GET /api/tags returned a model list", Tech: model.TechInfo{Banner: "HTTP 200", Path: "/api/tags"}},
				{Port: 22, Protocol: "tcp", Name: "SSH", PlainTitle: "Remote login (SSH)", Category: model.CategoryInfo, Risk: model.RiskLow, Why: "Remote login is switched on."},
			}},
			{ID: "dev-cam", Name: "Camera", Kind: "camera", IP: "192.168.1.31", Services: []model.Service{
				{Port: 554, Protocol: "tcp", Name: "RTSP camera", PlainTitle: "Camera stream", Category: model.CategoryRisky, Risk: model.RiskHigh,
					Why: "Cameras often have weak passwords.", Evidence: "Camera stream answered", Tech: model.TechInfo{Banner: "RTSP/1.0 200 OK"}},
			}},
			{ID: "dev-admin", Name: "Unknown device", Kind: "unknown", IP: "192.168.1.40", Services: []model.Service{
				{Port: 80, Protocol: "tcp", Name: "Device admin page", PlainTitle: "Device control page", Category: model.CategoryRisky, Risk: model.RiskMedium,
					Why: "This looks like a control page for a device.", Evidence: "Login prompt (Basic auth)"},
			}},
		},
	}
	model.Normalize(&r)
	return r
}

func TestAuditConfirmedMappingExposures(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{
		name:  "Home Router",
		extIP: "203.0.113.10",
		mappings: []PortMapping{
			{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
			{ExternalPort: 11434, Protocol: "TCP", InternalPort: 11434, InternalClient: "192.168.1.24", Enabled: true},
			{ExternalPort: 80, Protocol: "TCP", InternalPort: 80, InternalClient: "192.168.1.40", Enabled: true},
		},
	}
	pr := &fakeProbe{result: probe.Result{
		ClientIP: "203.0.113.10",
		Open:     map[int]bool{554: true, 11434: true, 80: false},
	}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr, Now: func() time.Time { return time.Date(2026, 12, 20, 10, 5, 0, 0, time.UTC) }})

	if len(res.Exposures) != 2 {
		t.Fatalf("want 2 exposures (closed port 80 skipped), got %d: %+v", len(res.Exposures), res.Exposures)
	}
	// Sorted high severity first, then by title.
	if res.Exposures[0].Title != "AI server (Ollama) can be seen from the internet" {
		t.Errorf("unexpected first title: %q", res.Exposures[0].Title)
	}
	if res.Exposures[1].Title != "Camera stream can be seen from the internet" {
		t.Errorf("unexpected second title: %q", res.Exposures[1].Title)
	}
	cam := res.Exposures[1]
	if cam.Status != model.ExposureConfirmed || cam.Severity != model.RiskHigh || !cam.Fixable {
		t.Errorf("unexpected camera exposure: %+v", cam)
	}
	if cam.DeviceName != "Camera" || cam.DeviceIP != "192.168.1.31" || cam.InternalPort != 554 || cam.ExternalPort != 554 || cam.Protocol != "tcp" {
		t.Errorf("unexpected camera fields: %+v", cam)
	}
	if cam.Tech.Extra["Router"] != "Home Router" || cam.Tech.Extra["Inside address"] != "192.168.1.31:554" {
		t.Errorf("unexpected camera tech: %+v", cam.Tech)
	}
	if cam.Tech.Banner != "RTSP/1.0 200 OK" || cam.Evidence == "" {
		t.Errorf("missing banner/evidence: %+v", cam)
	}
	if cam.Why != "Cameras often have weak passwords." {
		t.Errorf("unexpected confirmed why: %q", cam.Why)
	}
	if len(cam.Steps) != 3 || !strings.Contains(cam.Steps[1], "port 554") {
		t.Errorf("unexpected manual steps: %+v", cam.Steps)
	}
	if res.ExternalCheck.Status != model.CheckChecked || res.ExternalCheck.PublicIP != "203.0.113.10" {
		t.Errorf("unexpected external check: %+v", res.ExternalCheck)
	}
	if res.ExternalCheck.CheckedAt != "2026-12-20T10:05:00Z" {
		t.Errorf("unexpected checked_at: %q", res.ExternalCheck.CheckedAt)
	}
	if res.Network.PublicIP != "203.0.113.10" {
		t.Errorf("network public ip not filled: %q", res.Network.PublicIP)
	}
	if res.Summary.ExposureCount != 2 {
		t.Errorf("exposure_count = %d, want 2", res.Summary.ExposureCount)
	}
	// Probed ports are sorted, deduped, and include service ports even without mappings.
	if got := len(pr.gotPorts); got != 3 {
		t.Errorf("probe called with %v, want [80 554 11434]", pr.gotPorts)
	}
	if res.ExternalCheck.Note != "" {
		t.Errorf("unexpected note when IPs match: %q", res.ExternalCheck.Note)
	}
}

func TestAuditSuspectedWithoutProbe(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
		{ExternalPort: 9000, Protocol: "TCP", InternalPort: 9000, InternalClient: "192.168.1.99", Enabled: false},
	}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}})
	if len(res.Exposures) != 1 {
		t.Fatalf("want 1 suspected exposure (disabled mapping ignored), got %d: %+v", len(res.Exposures), res.Exposures)
	}
	exp := res.Exposures[0]
	if exp.Status != model.ExposureSuspected {
		t.Errorf("status = %q, want suspected", exp.Status)
	}
	if exp.Title != "Camera stream may be seen from the internet" {
		t.Errorf("unexpected suspected title: %q", exp.Title)
	}
	if !strings.Contains(exp.Why, "couldn't check from outside") {
		t.Errorf("suspected why should explain the missing outside check: %q", exp.Why)
	}
	if res.ExternalCheck.Status != model.CheckNotConfigured {
		t.Errorf("external check status = %q", res.ExternalCheck.Status)
	}
	if res.Summary.ExposureCount != 1 {
		t.Errorf("exposure_count = %d, want 1", res.Summary.ExposureCount)
	}
}

func TestAuditProbeClosedSkipsMapping(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 0 {
		t.Fatalf("closed mapping must not be an exposure: %+v", res.Exposures)
	}
	if res.Exposures == nil {
		t.Error("exposures must be an empty slice, not nil")
	}
	if res.ExternalCheck.Status != model.CheckChecked || res.Summary.ExposureCount != 0 {
		t.Errorf("unexpected state: %+v %+v", res.ExternalCheck, res.Summary)
	}
}

func TestAuditDirectExposureWhenProbeOpen(t *testing.T) {
	res := demoResult()
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true, 80: true}}}
	Audit(context.Background(), &res, Options{Probe: pr})
	if len(res.Exposures) != 2 {
		t.Fatalf("want 2 direct exposures, got %d: %+v", len(res.Exposures), res.Exposures)
	}
	byTitle := map[string]model.Exposure{}
	for _, e := range res.Exposures {
		byTitle[e.Title] = e
	}
	cam, ok := byTitle["Camera stream can be seen from the internet"]
	if !ok {
		t.Fatalf("missing camera direct exposure: %+v", res.Exposures)
	}
	if cam.Status != model.ExposureConfirmed || cam.Fixable || cam.Evidence != "It answered from the internet" {
		t.Errorf("unexpected direct exposure: %+v", cam)
	}
	if cam.DeviceName != "Camera" || cam.DeviceIP != "192.168.1.31" || cam.InternalPort != 554 || cam.ExternalPort != 554 {
		t.Errorf("unexpected direct exposure fields: %+v", cam)
	}
	if len(cam.Steps) != 4 || !strings.Contains(cam.Steps[0], "camera's stream sharing") ||
		!strings.Contains(cam.Steps[0], "RTSP") || !strings.Contains(cam.Steps[2], "DMZ") ||
		!strings.Contains(cam.Steps[2], "port 554 (RTSP)") || !strings.Contains(cam.Steps[3], "I closed it, check again") {
		t.Errorf("unexpected direct manual steps: %+v", cam.Steps)
	}
	admin, ok := byTitle["Device control page can be seen from the internet"]
	if !ok || admin.Severity != model.RiskMedium {
		t.Errorf("unexpected admin exposure: %+v", admin)
	}
	if admin.Fixable || len(admin.Steps) != 4 || !strings.Contains(admin.Steps[0], "remote admin") ||
		!strings.Contains(admin.Steps[2], "port 80") {
		t.Errorf("unexpected admin direct steps: %+v", admin.Steps)
	}
}

func TestAuditMappingTakesPrecedenceOverDirect(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 2554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{2554: true, 554: false}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 1 {
		t.Fatalf("want 1 exposure, got %d: %+v", len(res.Exposures), res.Exposures)
	}
	exp := res.Exposures[0]
	if exp.ExternalPort != 2554 || exp.InternalPort != 554 || exp.DeviceName != "Camera" {
		t.Errorf("unexpected mapped exposure: %+v", exp)
	}
	if exp.Tech.Extra["External port"] != "2554/tcp" {
		t.Errorf("unexpected external port tech: %+v", exp.Tech.Extra)
	}
}

func TestAuditProbeErrorAndMismatchNote(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{err: errors.New("probe down")}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if res.ExternalCheck.Status != model.CheckError {
		t.Errorf("status = %q, want error", res.ExternalCheck.Status)
	}
	if len(res.Exposures) != 1 || res.Exposures[0].Status != model.ExposureSuspected {
		t.Errorf("mapping should be suspected on probe error: %+v", res.Exposures)
	}

	res2 := demoResult()
	gw2 := &fakeGateway{extIP: "198.51.100.4", mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr2 := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	Audit(context.Background(), &res2, Options{Gateways: []Gateway{gw2}, Probe: pr2})
	if !strings.Contains(res2.ExternalCheck.Note, "shares your address") {
		t.Errorf("expected mismatch note, got %q", res2.ExternalCheck.Note)
	}
	if len(res2.Exposures) != 1 || res2.Exposures[0].Status != model.ExposureSuspected || res2.ExternalCheck.Status != model.CheckPartial {
		t.Errorf("open on a mismatched public IP must stay suspected/partial: %+v %+v", res2.Exposures, res2.ExternalCheck)
	}
	res3 := demoResult()
	pr3 := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}}
	Audit(context.Background(), &res3, Options{Gateways: []Gateway{gw2}, Probe: pr3})
	if len(res3.Exposures) != 1 || res3.Exposures[0].Status != model.ExposureSuspected {
		t.Errorf("closed on a mismatched public IP must not clear the router mapping: %+v", res3.Exposures)
	}
}

func TestAuditUnknownMappingAndMappingErrors(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 9000, Protocol: "TCP", InternalPort: 9000, InternalClient: "192.168.1.99", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{9000: true}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 1 {
		t.Fatalf("want 1 unknown mapping exposure, got %d: %+v", len(res.Exposures), res.Exposures)
	}
	exp := res.Exposures[0]
	if exp.Title != "Something on your network can be seen from the internet" {
		t.Errorf("unexpected title: %q", exp.Title)
	}
	if exp.Severity != model.RiskMedium || exp.DeviceName != "Unknown device" || !exp.Fixable {
		t.Errorf("unexpected unknown mapping exposure: %+v", exp)
	}

	res2 := demoResult()
	Audit(context.Background(), &res2, Options{Gateways: []Gateway{&fakeGateway{mapErr: errors.New("soap failed")}, nil}})
	if len(res2.Exposures) != 0 || res2.ExternalCheck.Status != model.CheckNotConfigured {
		t.Errorf("mapping error must be tolerated: %+v %+v", res2.Exposures, res2.ExternalCheck)
	}
}

func TestAuditNoProbeNoMappings(t *testing.T) {
	res := demoResult()
	Audit(context.Background(), &res, Options{})
	if len(res.Exposures) != 0 || res.Exposures == nil {
		t.Errorf("want empty non-nil exposures: %+v", res.Exposures)
	}
	if res.ExternalCheck.Status != model.CheckNotConfigured {
		t.Errorf("status = %q", res.ExternalCheck.Status)
	}
	if res.Summary.ExposureCount != 0 {
		t.Errorf("exposure_count = %d, want 0", res.Summary.ExposureCount)
	}
}

func TestExposureSubjectMapping(t *testing.T) {
	cases := map[string]string{
		"RTSP camera":       "Camera stream",
		"Ollama":            "AI server (Ollama)",
		"Open WebUI":        "AI chat server (Open WebUI)",
		"LiteLLM":           "AI gateway (LiteLLM)",
		"Jupyter":           "Notebook server (Jupyter)",
		"ComfyUI":           "AI image server (ComfyUI)",
		"OpenClaw":          "AI agent gateway (OpenClaw)",
		"Device admin page": "Device control page",
	}
	for name, want := range cases {
		svc := &model.Service{Name: name, PlainTitle: "Plain " + name}
		if got := exposureSubject(svc); got != want {
			t.Errorf("exposureSubject(%q) = %q, want %q", name, got, want)
		}
	}
	if got := exposureSubject(&model.Service{Name: "FTP", PlainTitle: "File sharing (FTP)"}); got != "File sharing (FTP)" {
		t.Errorf("default plain title = %q", got)
	}
	if got := exposureSubject(&model.Service{Name: "Unknown", PlainTitle: ""}); got != "Something on your network" {
		t.Errorf("empty fallback = %q", got)
	}
	if got := exposureWhy(nil, model.ExposureSuspected); !strings.Contains(got, "couldn't double-check") {
		t.Errorf("unexpected unknown suspected why: %q", got)
	}
	if got := exposureWhy(nil, model.ExposureConfirmed); !strings.Contains(got, "open to the internet") {
		t.Errorf("unexpected unknown confirmed why: %q", got)
	}
}

func TestAuditMoreThanTwentyMappingsStillReported(t *testing.T) {
	res := demoResult()
	var mappings []PortMapping
	for i := 0; i < 21; i++ {
		mappings = append(mappings, PortMapping{
			ExternalPort: 2000 + i, Protocol: "TCP", InternalPort: 9000,
			InternalClient: "192.168.1.99", Enabled: true,
		})
	}
	open := map[int]bool{}
	for i := 0; i < 20; i++ {
		open[2000+i] = true
	}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: open}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{&fakeGateway{mappings: mappings}}, Probe: pr})

	if len(res.Exposures) != 21 {
		t.Fatalf("want 21 exposures (20 confirmed + 1 unprobed suspected), got %d", len(res.Exposures))
	}
	confirmed, suspected := 0, 0
	for _, e := range res.Exposures {
		switch e.Status {
		case model.ExposureConfirmed:
			confirmed++
		case model.ExposureSuspected:
			suspected++
		}
		if e.ExternalPort == 2020 && e.Status != model.ExposureSuspected {
			t.Errorf("unprobed mapping 2020 must stay suspected, got %+v", e)
		}
	}
	if confirmed != 20 || suspected != 1 {
		t.Errorf("confirmed=%d suspected=%d, want 20/1", confirmed, suspected)
	}
	// Mapping ports are prioritized; service ports (80, 554, 11434) must not
	// displace known mapping ports under the 20-port probe cap.
	if len(pr.gotPorts) != 20 {
		t.Fatalf("probe got %d ports, want 20", len(pr.gotPorts))
	}
	for _, p := range pr.gotPorts {
		if p < 2000 || p > 2019 {
			t.Errorf("service port %d displaced a mapping port", p)
		}
	}
}

func TestAuditUDPMappingStaysSuspectedWithTCPProbe(t *testing.T) {
	cases := []struct {
		name string
		open map[int]bool
	}{
		{name: "probed closed", open: map[int]bool{5353: false}},
		{name: "probed open", open: map[int]bool{5353: true}},
		{name: "unprobed", open: map[int]bool{9999: false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := demoResult()
			gw := &fakeGateway{mappings: []PortMapping{
				{ExternalPort: 5353, Protocol: "UDP", InternalPort: 5353, InternalClient: "192.168.1.31", Enabled: true},
			}}
			pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: tc.open}}
			Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
			if len(res.Exposures) != 1 {
				t.Fatalf("UDP mapping must never be dropped: got %d exposures: %+v", len(res.Exposures), res.Exposures)
			}
			exp := res.Exposures[0]
			if exp.Status != model.ExposureSuspected {
				t.Errorf("UDP mapping must stay suspected, got %q", exp.Status)
			}
			if exp.Protocol != "udp" || exp.ExternalPort != 5353 {
				t.Errorf("unexpected exposure fields: %+v", exp)
			}
			if strings.Contains(exp.Title, "can be seen") || !strings.Contains(exp.Title, "may be seen") {
				t.Errorf("UDP mapping must use cautious title, got %q", exp.Title)
			}
		})
	}
}

func TestAuditMissingProbeResultStaysSuspected(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	// Probe answered, but omitted port 554 from its results.
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{11434: false}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 1 || res.Exposures[0].Status != model.ExposureSuspected {
		t.Fatalf("mapping whose port was not in the probe response must stay suspected, got %+v", res.Exposures)
	}
	if res.Exposures[0].ExternalPort != 554 {
		t.Errorf("unexpected exposure: %+v", res.Exposures[0])
	}
}

func TestDirectStepsAreServiceAware(t *testing.T) {
	cases := []struct {
		name      string
		service   model.Service
		subject   string
		port      int
		wantStep0 []string
		wantPort  string
	}{
		{
			name: "FTP", service: model.Service{Name: "FTP", Port: 21, Category: model.CategoryRisky},
			subject: "File sharing (FTP)", port: 21,
			wantStep0: []string{"FTP", "file sharing", "FTP Server"}, wantPort: "port 21 (FTP)",
		},
		{
			name: "Telnet", service: model.Service{Name: "Telnet", Port: 23, Category: model.CategoryRisky},
			subject: "Old remote login (Telnet)", port: 23,
			wantStep0: []string{"Telnet", "remote login", "Remote Management"}, wantPort: "port 23 (Telnet)",
		},
		{
			name: "RTSP camera", service: model.Service{Name: "RTSP camera", Port: 554, Category: model.CategoryRisky},
			subject: "Camera stream", port: 554,
			wantStep0: []string{"camera", "stream sharing", "RTSP"}, wantPort: "port 554 (RTSP)",
		},
		{
			name: "SMB", service: model.Service{Name: "SMB", Port: 445, Category: model.CategoryRisky},
			subject: "File sharing (SMB)", port: 445,
			wantStep0: []string{"SMB", "file sharing", "Windows"}, wantPort: "port 445 (SMB)",
		},
		{
			name: "Device admin page", service: model.Service{Name: "Device admin page", Port: 8080, Category: model.CategoryRisky},
			subject: "Device control page", port: 8080,
			wantStep0: []string{"remote admin", "Remote Management"}, wantPort: "port 8080",
		},
		{
			name: "other risky service", service: model.Service{Name: "Custom service", Port: 9001, Category: model.CategoryRisky},
			subject: "Something risky", port: 9001,
			wantStep0: []string{"Stop Something risky", "only answers on this computer"}, wantPort: "port 9001",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := directSteps(&tc.service, tc.subject, tc.port)
			if len(steps) != 4 {
				t.Fatalf("want 4 guided steps, got %d: %+v", len(steps), steps)
			}
			for _, want := range tc.wantStep0 {
				if !strings.Contains(steps[0], want) {
					t.Errorf("step 1 %q missing %q", steps[0], want)
				}
			}
			if !strings.Contains(steps[1], "router's settings page") {
				t.Errorf("step 2 should point to router settings: %q", steps[1])
			}
			if !strings.Contains(steps[2], tc.wantPort) || !strings.Contains(steps[2], "DMZ") || !strings.Contains(steps[2], "Port Forwarding") {
				t.Errorf("step 3 should name DMZ/Port Forwarding and %q: %q", tc.wantPort, steps[2])
			}
			if !strings.Contains(steps[3], "I closed it, check again") {
				t.Errorf("last step should offer the card check key: %q", steps[3])
			}
		})
	}
	// Nil service falls back safely without panicking.
	if steps := directSteps(nil, "Something", 1234); len(steps) != 4 || !strings.Contains(steps[0], "Stop Something") {
		t.Errorf("unexpected nil-service fallback: %+v", steps)
	}
}

func TestGuidedStepsAreRouterAgnostic(t *testing.T) {
	// Router-agnostic wording: steps must not mention a router brand or
	// brand-specific menu path, even when the gateway name contains one.
	banned := []string{
		"tp-link", "tplink", "archer", "netgear", "nighthawk", "orbi",
		"asus", "zenwifi", "linksys", "velop", "xfinity", "comcast",
		"nat forwarding", "advanced setup", "at a glance", "apps and gaming",
	}
	check := func(label string, steps []string) {
		t.Helper()
		joined := strings.ToLower(strings.Join(steps, " "))
		for _, word := range banned {
			if strings.Contains(joined, word) {
				t.Errorf("%s contains brand-specific wording %q: %+v", label, word, steps)
			}
		}
	}

	direct := directSteps(&model.Service{Name: "FTP", Port: 21}, "File sharing (FTP)", 21)
	if len(direct) != 4 {
		t.Fatalf("want 4 guided steps, got %d: %+v", len(direct), direct)
	}
	if !strings.Contains(direct[2], "Port Forwarding") || !strings.Contains(direct[2], "Virtual Servers") || !strings.Contains(direct[2], "port 21 (FTP)") {
		t.Errorf("generic router step changed: %q", direct[2])
	}
	check("direct steps", direct)

	mapping := manualSteps("File sharing (FTP)", 21, false)
	if len(mapping) != 3 || !strings.Contains(mapping[1], "Port Forwarding") || !strings.Contains(mapping[1], "Virtual Servers") || !strings.Contains(mapping[1], "port 21") {
		t.Errorf("generic mapping steps wrong: %+v", mapping)
	}
	check("mapping steps", mapping)
}

func TestAuditDirectExposureStepsStayGeneric(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{name: "TP-Link Archer AX21"}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 1 {
		t.Fatalf("want 1 direct exposure, got %d: %+v", len(res.Exposures), res.Exposures)
	}
	exp := res.Exposures[0]
	if exp.Fixable {
		t.Fatalf("direct exposure must stay non-fixable: %+v", exp)
	}
	if strings.Contains(strings.Join(exp.Steps, " "), "Open UPnP") {
		t.Fatalf("direct manual-forward steps must not point to UPnP table only: %+v", exp.Steps)
	}
	if len(exp.Steps) != 4 || !strings.Contains(exp.Steps[1], "router's settings page") ||
		!strings.Contains(exp.Steps[2], "Port Forwarding") || !strings.Contains(exp.Steps[2], "Virtual Servers") ||
		!strings.Contains(exp.Steps[2], "port 554 (RTSP)") {
		t.Errorf("generic direct steps not applied: %+v", exp.Steps)
	}
	joined := strings.ToLower(strings.Join(exp.Steps, " "))
	for _, word := range []string{"tp-link", "archer", "nat forwarding"} {
		if strings.Contains(joined, word) {
			t.Errorf("direct exposure steps must not include brand wording %q: %+v", word, exp.Steps)
		}
	}
	payload, err := json.Marshal(exp)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "router_brand") {
		t.Errorf("exposure JSON must not include router_brand: %s", payload)
	}
}

func TestAuditUDPMappingDoesNotMatchTCPServiceOrSuppressDirect(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "UDP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})

	var udpExp, tcpDirect *model.Exposure
	for i := range res.Exposures {
		e := &res.Exposures[i]
		if e.Protocol == "udp" && e.ExternalPort == 554 {
			udpExp = e
		}
		if e.Protocol == "tcp" && !e.Fixable && e.ExternalPort == 554 {
			tcpDirect = e
		}
	}
	if udpExp == nil {
		t.Fatalf("expected UDP mapping exposure, got %+v", res.Exposures)
	}
	if udpExp.ServiceName != "" || udpExp.Severity == model.RiskHigh {
		t.Errorf("UDP mapping must not inherit TCP RTSP service or high severity: %+v", udpExp)
	}
	if tcpDirect == nil {
		t.Fatalf("UDP mapping must not suppress direct TCP exposure on same port: %+v", res.Exposures)
	}
}

func TestAuditTruncatedPortsAddsNote(t *testing.T) {
	res := demoResult()
	var mappings []PortMapping
	for i := 0; i < 22; i++ {
		mappings = append(mappings, PortMapping{
			ExternalPort: 3000 + i, Protocol: "TCP", InternalPort: 9000,
			InternalClient: "192.168.1.99", Enabled: true,
		})
	}
	open := map[int]bool{}
	for i := 0; i < 20; i++ {
		open[3000+i] = true
	}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: open}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{&fakeGateway{mappings: mappings}}, Probe: pr})
	if !strings.Contains(res.ExternalCheck.Note, "Only the first 20 ports were checked") {
		t.Errorf("expected truncation note, got %q", res.ExternalCheck.Note)
	}
}

func TestAuditTimeoutClearsOnlyWhenProbedOnMatchingIP(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}, Errors: map[int]string{554: "timeout"}, Reasons: map[int]string{554: "timeout"}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 0 || res.ExternalCheck.Status != model.CheckChecked {
		t.Fatalf("non-answering TCP mapping on matching IP should clear: %+v %+v", res.Exposures, res.ExternalCheck)
	}
	res2 := demoResult()
	pr2 := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{}}}
	Audit(context.Background(), &res2, Options{Gateways: []Gateway{gw}, Probe: pr2})
	if len(res2.Exposures) != 1 || res2.Exposures[0].Status != model.ExposureSuspected {
		t.Fatalf("mapping missing from probe results must stay suspected: %+v", res2.Exposures)
	}
}

func TestAuditRefusedClearsMappingCleanly(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}, Errors: map[int]string{554: "connection refused"}, Reasons: map[int]string{554: "refused"}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 0 || res.ExternalCheck.Status != model.CheckChecked {
		t.Fatalf("clean refusal should clear TCP mapping and mark checked: %+v %+v", res.Exposures, res.ExternalCheck)
	}
}

func TestAuditEmptyCandidatesNeverReportChecked(t *testing.T) {
	res := model.Result{}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{}}}
	Audit(context.Background(), &res, Options{Probe: pr})
	if pr.calls != 0 {
		t.Fatalf("probe must not be called with zero ports, got %d calls", pr.calls)
	}
	if res.ExternalCheck.Status == model.CheckChecked {
		t.Fatalf("zero-port check must never be marked checked: %+v", res.ExternalCheck)
	}
	if !res.RouterCheckIncomplete || res.ExternalCheck.Note == "" {
		t.Fatalf("empty audit must flag incomplete router state and note: %+v", res)
	}
}

func TestAuditDirectExposureNotMisattributedByExternalMapping(t *testing.T) {
	res := model.Result{Devices: []model.Device{
		{IP: "192.168.1.50", Name: "Host A", Services: []model.Service{{Port: 80, Protocol: "tcp", Name: "Web", Category: model.CategoryInfo}}},
		{IP: "192.168.1.51", Name: "Host B", Services: []model.Service{{Port: 8080, Protocol: "tcp", Name: "Ollama", Category: model.CategoryAI, PlainTitle: "AI server (Ollama)"}}},
	}}
	gw := &fakeGateway{mappings: []PortMapping{
		{ExternalPort: 8080, Protocol: "TCP", InternalPort: 80, InternalClient: "192.168.1.50", Enabled: true},
	}}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{8080: true}}}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}, Probe: pr})
	if len(res.Exposures) != 1 {
		t.Fatalf("external 8080 goes to host A:80, must not also claim host B:8080: %+v", res.Exposures)
	}
	if res.Exposures[0].DeviceIP != "192.168.1.50" || res.Exposures[0].InternalPort != 80 {
		t.Fatalf("unexpected exposure target: %+v", res.Exposures[0])
	}
}

func TestMappingExposureIDUnique(t *testing.T) {
	m := PortMapping{ExternalPort: 8080, Protocol: "TCP", InternalPort: 80, InternalClient: "192.168.1.50"}
	a := mappingExposureID("http://192.168.1.1/desc.xml", m)
	b := mappingExposureID("http://192.168.1.2/desc.xml", m)
	m2 := m
	m2.InternalClient = "192.168.1.60"
	c := mappingExposureID("http://192.168.1.1/desc.xml", m2)
	if a == b || a == c || b == c {
		t.Fatalf("exposure IDs must differ by gateway and internal target: %s %s %s", a, b, c)
	}
	if a != mappingExposureID("http://192.168.1.1/desc.xml", m) {
		t.Fatal("exposure ID must be deterministic")
	}
}

func TestAuditPartialMappingsErrorRetainsRows(t *testing.T) {
	res := demoResult()
	gw := &fakeGateway{
		mappings: []PortMapping{{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true}},
		mapErr:   errors.New("index 2 timed out"),
	}
	Audit(context.Background(), &res, Options{Gateways: []Gateway{gw}})
	if len(res.Exposures) != 1 || !res.RouterCheckIncomplete || res.ExternalCheck.Note == "" {
		t.Fatalf("partial mapping error must keep rows and flag incomplete: %+v", res)
	}
}
