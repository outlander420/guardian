package audit

import (
	"context"
	"sync"
	"testing"
	"time"

	"guardian/internal/discover"
	"guardian/internal/model"
)

type gateProber struct {
	probeStarted chan struct{}
	gwCalled     chan struct{}
	once         sync.Once
}

func (g *gateProber) started() { g.once.Do(func() { close(g.probeStarted) }) }

func (g *gateProber) HTTP(ctx context.Context, ip string, port int, path string) (discover.HTTPResponse, error) {
	g.started()
	<-g.gwCalled
	return discover.HTTPResponse{}, context.Canceled
}

func (g *gateProber) TCP(ctx context.Context, ip string, port int, send string) (string, error) {
	g.started()
	<-g.gwCalled
	return "", context.Canceled
}

func (g *gateProber) Open(ctx context.Context, ip string, port int) (bool, error) {
	g.started()
	<-g.gwCalled
	return false, context.Canceled
}

func TestPipelineRunsGatewayDiscoveryDuringBaseScan(t *testing.T) {
	gp := &gateProber{probeStarted: make(chan struct{}), gwCalled: make(chan struct{})}
	base := &discover.Scanner{
		Net:       pipeSelf{info: discover.NetInfo{Interface: "wlan0", LocalIP: "192.168.1.24", Subnet: "192.168.1.24/24", Gateway: "192.168.1.1"}},
		Neighbors: pipeNeighbors{entries: []discover.Neighbor{{IP: "192.168.1.31"}}},
		Prober:    gp,
		Warm:      nil,
	}
	p := &Pipeline{
		Base: base,
		FindGateways: func(ctx context.Context) []Gateway {
			close(gp.gwCalled)
			return nil
		},
	}
	start := time.Now()
	_, err := p.Scan(context.Background(), func(model.Progress) {})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	// Sequential discovery-after-scan would only close gwCalled after Base.Scan
	// finished (or after long timeouts); overlapping finishes quickly.
	if elapsed > 3*time.Second {
		t.Fatalf("gateway discovery did not overlap with base scan: took %v", elapsed)
	}
	select {
	case <-gp.probeStarted:
	default:
		t.Fatal("base probe never ran")
	}
}
