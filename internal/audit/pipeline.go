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
		gateways = p.FindGateways(ctx)
	}
	Audit(ctx, &result, Options{Gateways: gateways, Probe: p.Probe, Now: p.Now})
	if err := ctx.Err(); err != nil {
		return model.Result{}, err
	}
	model.Normalize(&result)
	return result, nil
}
