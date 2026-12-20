package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"guardian/internal/discover"
	"guardian/internal/model"
	"guardian/internal/probe"
)

type pipeSelf struct {
	info discover.NetInfo
	err  error
}

func (p pipeSelf) Current() (discover.NetInfo, error) { return p.info, p.err }

type pipeNeighbors struct{ entries []discover.Neighbor }

func (p pipeNeighbors) Entries() ([]discover.Neighbor, error) { return p.entries, nil }

type pipeProber struct{}

func (p pipeProber) HTTP(ctx context.Context, ip string, port int, path string) (discover.HTTPResponse, error) {
	return discover.HTTPResponse{}, context.Canceled
}

func (p pipeProber) TCP(ctx context.Context, ip string, port int, send string) (string, error) {
	if ip == "192.168.1.31" && port == 554 {
		return "RTSP/1.0 200 OK\r\nCSeq: 1\r\n\r\n", nil
	}
	return "", context.Canceled
}

func (p pipeProber) Open(ctx context.Context, ip string, port int) (bool, error) {
	return false, context.Canceled
}

func TestPipelineEmitsFifthStepAndAudits(t *testing.T) {
	fixed := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	base := &discover.Scanner{
		Net: pipeSelf{info: discover.NetInfo{Interface: "wlan0", LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24", Gateway: "192.168.1.1"}},
		Neighbors: pipeNeighbors{entries: []discover.Neighbor{
			{IP: "192.168.1.1"}, {IP: "192.168.1.24"}, {IP: "192.168.1.31"},
		}},
		Prober:        pipeProber{},
		OpenClawPorts: []int{18789},
		Concurrency:   4,
		Now:           func() time.Time { return fixed },
	}
	gw := &fakeGateway{
		name:  "Home Router",
		extIP: "203.0.113.10",
		mappings: []PortMapping{
			{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Enabled: true},
		},
	}
	pr := &fakeProbe{result: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	pipeline := &Pipeline{
		Base:         base,
		FindGateways: func(ctx context.Context) []Gateway { return []Gateway{gw} },
		Probe:        pr,
		Now:          func() time.Time { return fixed },
	}

	var steps []model.Progress
	res, err := pipeline.Scan(context.Background(), func(p model.Progress) { steps = append(steps, p) })
	if err != nil {
		t.Fatalf("pipeline scan failed: %v", err)
	}
	if len(steps) != 5 {
		t.Fatalf("want 5 progress steps, got %d: %+v", len(steps), steps)
	}
	last := steps[4]
	if last.Step != 5 || last.Total != 5 || last.Label != "Checking what the internet can see…" {
		t.Errorf("unexpected fifth step: %+v", last)
	}
	if len(res.Exposures) != 1 {
		t.Fatalf("want 1 exposure, got %d: %+v", len(res.Exposures), res.Exposures)
	}
	exp := res.Exposures[0]
	if exp.Title != "Camera stream can be seen from the internet" || exp.Status != model.ExposureConfirmed || exp.DeviceName != "Camera" {
		t.Errorf("unexpected exposure: %+v", exp)
	}
	if res.Summary.ExposureCount != 1 || res.ExternalCheck.Status != model.CheckChecked {
		t.Errorf("unexpected summary/check: %+v %+v", res.Summary, res.ExternalCheck)
	}
	if len(pr.gotPorts) != 1 || pr.gotPorts[0] != 554 {
		t.Errorf("probe ports = %v, want [554]", pr.gotPorts)
	}
}

func TestPipelinePropagatesBaseError(t *testing.T) {
	base := &discover.Scanner{
		Net:       pipeSelf{err: errors.New("no network")},
		Neighbors: pipeNeighbors{},
		Prober:    pipeProber{},
	}
	pipeline := &Pipeline{Base: base}
	if _, err := pipeline.Scan(context.Background(), nil); err == nil {
		t.Fatal("expected base scan error to propagate")
	}
}
