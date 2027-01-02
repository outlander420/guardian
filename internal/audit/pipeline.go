package audit

import (
	"context"
	"time"

	"guardian/internal/discover"
	"guardian/internal/model"
)

// Pipeline runs discovery (steps 1-4) and then the exposure audit (step 5).
type Pipeline struct {
	Base         *discover.Scanner
	FindGateways func(ctx context.Context) []Gateway
	Probe        Prober
	Now          func() time.Time
}

// Scan emits the fifth progress step, runs the audit and returns the result.
func (p *Pipeline) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	// SSDP router discovery is independent of local device probing: run them
	// concurrently so slow/absent SSDP replies overlap with LAN port checks.
	// Buffered channel guarantees the goroutine never blocks on exit.
	gwCh := make(chan []Gateway, 1)
	if p.FindGateways != nil {
		go func() {
			gwCh <- p.FindGateways(ctx)
		}()
	}

	result, err := p.Base.Scan(ctx, onProgress)
	if err != nil {
		return model.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return model.Result{}, err
	}
	if onProgress != nil {
		onProgress(model.Progress{Step: discover.ScanSteps, Total: discover.ScanSteps, Label: "Checking what the internet can see…"})
	}
	var gateways []Gateway
	if p.FindGateways != nil {
		select {
		case gateways = <-gwCh:
		case <-ctx.Done():
			return model.Result{}, ctx.Err()
		}
	}
	Audit(ctx, &result, Options{Gateways: gateways, Probe: p.Probe, Now: p.Now})
	if err := ctx.Err(); err != nil {
		return model.Result{}, err
	}
	model.Normalize(&result)
	return result, nil
}
