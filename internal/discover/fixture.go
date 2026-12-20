package discover

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"guardian/internal/model"
)

// LoadFixture reads a saved scan result for demo and test mode.
func LoadFixture(path string) (model.Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Result{}, err
	}
	var result model.Result
	if err := json.Unmarshal(data, &result); err != nil {
		return model.Result{}, fmt.Errorf("parse fixture: %w", err)
	}
	model.Normalize(&result)
	return result, nil
}

// FixtureScanner replays a saved result with the same progress steps as a
// real scan. Used by --fixture mode, tests and the L3 demo.
type FixtureScanner struct {
	Result    model.Result
	StepDelay time.Duration
	Now       func() time.Time
}

// Scan emits the five plain-language progress steps and returns the fixture result.
func (f *FixtureScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	result := f.Result
	model.Normalize(&result)
	if result.ScannedAt.IsZero() {
		now := time.Now
		if f.Now != nil {
			now = f.Now
		}
		result.ScannedAt = now().UTC()
	}
	labels := []string{
		"Looking at your Wi-Fi…",
		fmt.Sprintf("Found %d devices…", len(result.Devices)),
		"Checking what's running on them…",
		"Checking for AI servers…",
		"Checking what the internet can see…",
	}
	for i, label := range labels {
		if f.StepDelay > 0 {
			select {
			case <-ctx.Done():
				return model.Result{}, ctx.Err()
			case <-time.After(f.StepDelay):
			}
		}
		if onProgress != nil {
			onProgress(model.Progress{Step: i + 1, Total: len(labels), Label: label})
		}
	}
	return result, nil
}
