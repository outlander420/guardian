package watch

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"guardian/internal/model"
)

type fakeScanner struct {
	mu     sync.Mutex
	result model.Result
	err    error
	calls  int
}

func (f *fakeScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return model.Result{}, f.err
	}
	return f.result, nil
}

func (f *fakeScanner) set(res model.Result) {
	f.mu.Lock()
	f.result = res
	f.mu.Unlock()
}

func (f *fakeScanner) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type fakeFixer struct {
	mu     sync.Mutex
	fixed  []string
	fail   bool
	status string
}

func (f *fakeFixer) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return model.Action{ID: "act-fail", ExposureID: exposureID, Status: model.ActionFailed, Title: "Couldn't close thing", Detail: "The router did not accept the change."}, nil
	}
	f.fixed = append(f.fixed, exposureID)
	status := model.ActionFixed
	if f.status != "" {
		status = f.status
	}
	return model.Action{ID: "act-" + exposureID, ExposureID: exposureID, Status: status, Verified: status == model.ActionFixed, Title: "Closed thing", Detail: "The router no longer shares port 554."}, nil
}

func (f *fakeFixer) fixedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.fixed...)
}

type fakeNotifier struct {
	mu  sync.Mutex
	got []model.Notification
}

func (f *fakeNotifier) Notify(ctx context.Context, n model.Notification) error {
	f.mu.Lock()
	f.got = append(f.got, n)
	f.mu.Unlock()
	return nil
}

func exposureResult() model.Result {
	r := model.Result{
		Devices: []model.Device{{ID: "d1", Name: "Camera", Kind: "camera", IP: "192.168.1.31", Services: []model.Service{}}},
		Exposures: []model.Exposure{{
			ID: "exp-tcp-554", Title: "Camera stream can be seen from the internet",
			Why: "Cameras often have weak passwords.", Severity: model.RiskHigh,
			Status: model.ExposureConfirmed, DeviceName: "Camera", DeviceIP: "192.168.1.31",
			InternalPort: 554, ExternalPort: 554, Protocol: "tcp", Fixable: true,
		}},
	}
	model.Normalize(&r)
	return r
}

func newTestWatcher(scanner Scanner, fixer Fixer, notifier Notifier) *Watcher {
	return New(Config{
		Scanner: scanner, Fixer: fixer, Notifier: notifier,
		Interval: 15 * time.Minute, AutoFix: true,
		Now: func() time.Time { return time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC) },
	})
}

func TestRunOnceAutoFixesNewExposure(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &fakeFixer{}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, fixer, notifier)
	// AutoFix is only set by Start; simulate a running watcher.
	w.mu.Lock()
	w.autoFix = true
	w.mu.Unlock()

	var got *model.Result
	err := w.RunOnce(context.Background(), func(res model.Result) { got = &res })
	if err != nil {
		t.Fatalf("run once: %v", err)
	}
	if ids := fixer.fixedIDs(); len(ids) != 1 || ids[0] != "exp-tcp-554" {
		t.Errorf("fixer calls = %v", ids)
	}
	if got == nil || len(got.Exposures) != 0 || got.Summary.ExposureCount != 0 {
		t.Errorf("result should have the fixed exposure removed: %+v", got)
	}
	status := w.Status()
	if status.Checks != 1 || status.LastChecked != "2026-12-20T14:00:00Z" {
		t.Errorf("unexpected status: %+v", status)
	}
	if len(status.Notifications) != 1 || status.Notifications[0].Tone != "success" || status.Notifications[0].Title != "Closed thing" {
		t.Errorf("unexpected notifications: %+v", status.Notifications)
	}
	if len(notifier.got) != 1 {
		t.Errorf("notifier got %d notifications", len(notifier.got))
	}
}

func TestRunOnceSeedSuppressesExistingFindings(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &fakeFixer{}
	w := newTestWatcher(scanner, fixer, nil)
	seed := exposureResult()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, &seed, time.Hour, true); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Errorf("seeded exposure must not be treated as new: %v", fixer.fixedIDs())
	}
	if notes := w.Status().Notifications; len(notes) != 0 {
		t.Errorf("no notifications expected for unchanged findings: %+v", notes)
	}
}

func TestRunOnceNonFixableNotifies(t *testing.T) {
	res := exposureResult()
	res.Exposures[0].Fixable = false
	res.Exposures[0].Status = model.ExposureConfirmed
	res.Exposures[0].Title = "Camera stream can be seen from the internet"
	scanner := &fakeScanner{result: res}
	fixer := &fakeFixer{}
	w := newTestWatcher(scanner, fixer, nil)
	w.mu.Lock()
	w.autoFix = true
	w.mu.Unlock()
	var got *model.Result
	if err := w.RunOnce(context.Background(), func(r model.Result) { got = &r }); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Errorf("non-fixable exposure must not be sent to the fixer")
	}
	if got == nil || len(got.Exposures) != 1 {
		t.Errorf("non-fixable exposure must stay in the result")
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "danger" || notes[0].Title != "Needs attention: Camera stream" || !contains(notes[0].Message, "manual step") {
		t.Errorf("unexpected notifications: %+v", notes)
	}
}

func TestRunOnceAutoFixOffNotifiesOnly(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &fakeFixer{}
	w := newTestWatcher(scanner, fixer, nil)
	w.mu.Lock()
	w.autoFix = false
	w.mu.Unlock()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Errorf("auto-fix off must not call fixer")
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "danger" || !contains(notes[0].Message, "can be seen from the internet") {
		t.Errorf("unexpected notifications: %+v", notes)
	}
}

func TestRunOnceFixFailureKeepsExposureAndDoesNotRepeat(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &fakeFixer{fail: true}
	w := newTestWatcher(scanner, fixer, nil)
	w.mu.Lock()
	w.autoFix = true
	w.mu.Unlock()
	var got *model.Result
	if err := w.RunOnce(context.Background(), func(r model.Result) { got = &r }); err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got.Exposures) != 1 {
		t.Errorf("failed fix must keep the exposure in the result")
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "danger" || !contains(notes[0].Message, "router did not accept") {
		t.Errorf("unexpected failure notification: %+v", notes)
	}
	// Second check with the same unchanged exposure must not alert again.
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := len(w.Status().Notifications); got != 1 {
		t.Errorf("unchanged exposure should not re-notify, got %d notifications", got)
	}
}

func TestRunOnceResolvedNotifies(t *testing.T) {
	empty := model.Result{Devices: []model.Device{}, Exposures: []model.Exposure{}}
	scanner := &fakeScanner{result: empty}
	w := newTestWatcher(scanner, &fakeFixer{}, nil)
	seed := exposureResult()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, &seed, time.Hour, true); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "success" || notes[0].Title != "No longer open" || !contains(notes[0].Message, "Camera stream is no longer open") {
		t.Errorf("unexpected resolved notification: %+v", notes)
	}
}

func TestRunOnceScanErrorNotifies(t *testing.T) {
	scanner := &fakeScanner{err: errors.New("no network")}
	w := newTestWatcher(scanner, nil, nil)
	if err := w.RunOnce(context.Background(), nil); err == nil {
		t.Fatal("expected scan error")
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "danger" || notes[0].Title != "Check did not finish" {
		t.Errorf("unexpected error notification: %+v", notes)
	}
	if w.Status().Checks != 1 || w.Status().LastChecked == "" {
		t.Errorf("status should record the failed attempt: %+v", w.Status())
	}
}

func TestRunOnceUnverifiedFixIsWarning(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &fakeFixer{status: model.ActionUnverified}
	w := newTestWatcher(scanner, fixer, nil)
	w.mu.Lock()
	w.autoFix = true
	w.mu.Unlock()
	var got *model.Result
	if err := w.RunOnce(context.Background(), func(r model.Result) { got = &r }); err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got.Exposures) != 0 {
		t.Errorf("unverified fix still removes the exposure")
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || notes[0].Tone != "warning" {
		t.Errorf("unverified fix should be a warning notification: %+v", notes)
	}
}

func TestStartStopTicker(t *testing.T) {
	scanner := &fakeScanner{result: model.Result{Devices: []model.Device{}, Exposures: []model.Exposure{}}}
	w := newTestWatcher(scanner, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	emptySeed := model.Result{Exposures: []model.Exposure{}}
	if err := w.Start(ctx, nil, &emptySeed, 15*time.Millisecond, true); err != nil {
		t.Fatal(err)
	}
	// Wait on completed checks (w.Status().Checks), not scans merely started:
	// scanner.callCount() increments on entry before w.checks is updated.
	deadline := time.Now().Add(3 * time.Second)
	for w.Status().Checks < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("ticker did not complete twice, checks=%d", w.Status().Checks)
		}
		time.Sleep(5 * time.Millisecond)
	}
	status := w.Status()
	if !status.Running || status.NextCheck == "" || status.Checks < 2 {
		t.Errorf("unexpected running status: %+v", status)
	}
	w.Stop()
	status = w.Status()
	if status.Running || status.NextCheck != "" {
		t.Errorf("stop should clear running/next check: %+v", status)
	}
	callsAfterStop := scanner.callCount()
	time.Sleep(40 * time.Millisecond)
	if scanner.callCount() != callsAfterStop {
		t.Errorf("ticker kept running after Stop")
	}
}

func TestStatusDefaultsAndStartRequiresScanner(t *testing.T) {
	w := New(Config{AutoFix: true})
	status := w.Status()
	if status.Running || status.IntervalSeconds != 900 || status.Checks != 0 || status.Notifications == nil || len(status.Notifications) != 0 {
		t.Errorf("unexpected default status: %+v", status)
	}
	if err := w.Start(context.Background(), nil, nil, 0, true); err == nil {
		t.Error("Start without a scanner must fail")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

type blockingScanner struct {
	started chan struct{}
}

func (b *blockingScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return model.Result{}, ctx.Err()
}

func TestStopDuringScanDoesNotAlert(t *testing.T) {
	scanner := &blockingScanner{started: make(chan struct{}, 4)}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, nil, notifier)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	emptySeed := model.Result{Exposures: []model.Exposure{}}
	if err := w.Start(ctx, nil, &emptySeed, 15*time.Millisecond, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-scanner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled scan did not start")
	}
	w.Stop()
	status := w.Status()
	if status.Checks != 0 {
		t.Errorf("cancelled scan must not count as a check: %+v", status)
	}
	if len(status.Notifications) != 0 {
		t.Errorf("stopping watch mid-scan must not create an alert: %+v", status.Notifications)
	}
	if len(notifier.got) != 0 {
		t.Errorf("cancelled scan must not push notifications: %+v", notifier.got)
	}
}

func TestScanErrorNotifiesPush(t *testing.T) {
	scanner := &fakeScanner{err: errors.New("no network")}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, nil, notifier)
	if err := w.RunOnce(context.Background(), nil); err == nil {
		t.Fatal("expected scan error")
	}
	if len(notifier.got) != 1 || notifier.got[0].Title != "Check did not finish" {
		t.Errorf("scan error should also reach the notifier: %+v", notifier.got)
	}
}

func TestStartWhileRunningReconfigures(t *testing.T) {
	scanner := &fakeScanner{result: model.Result{Devices: []model.Device{}, Exposures: []model.Exposure{}}}
	w := newTestWatcher(scanner, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, nil, time.Hour, true); err != nil {
		t.Fatal(err)
	}
	if err := w.Start(ctx, nil, nil, 30*time.Second, false); err != nil {
		t.Fatal(err)
	}
	status := w.Status()
	if !status.Running || status.IntervalSeconds != 30 || status.AutoFix {
		t.Errorf("Start while running should apply the new settings: %+v", status)
	}
	w.Stop()
	if w.Status().Running {
		t.Error("stop after reconfigure should stop the watcher")
	}
}

type cancelFixer struct {
	entered chan struct{}
}

func (f *cancelFixer) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	select {
	case f.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return model.Action{ExposureID: exposureID, Status: model.ActionFailed, Title: "Couldn't close thing", Detail: "cancelled during fix"}, nil
}

func TestStopDuringAutoFixDoesNotAlert(t *testing.T) {
	scanner := &fakeScanner{result: exposureResult()}
	fixer := &cancelFixer{entered: make(chan struct{}, 4)}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, fixer, notifier)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	emptySeed := model.Result{Exposures: []model.Exposure{}}
	if err := w.Start(ctx, nil, &emptySeed, 15*time.Millisecond, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fixer.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("auto-fix did not start")
	}
	done := make(chan struct{})
	go func() {
		w.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop hung while an auto-fix was in flight")
	}
	status := w.Status()
	if status.Checks != 0 {
		t.Errorf("cancelled auto-fix must not count as a check: %+v", status)
	}
	if len(status.Notifications) != 0 {
		t.Errorf("cancelled auto-fix must not create an alert: %+v", status.Notifications)
	}
	if len(notifier.got) != 0 {
		t.Errorf("cancelled auto-fix must not push notifications: %+v", notifier.got)
	}
}

func TestConcurrentLifecycleDoesNotHang(t *testing.T) {
	scanner := &blockingScanner{started: make(chan struct{}, 16)}
	w := newTestWatcher(scanner, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := w.Start(ctx, nil, nil, 15*time.Millisecond, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-scanner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("initial scan did not start")
	}

	// Two concurrent Start calls while running.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			interval := time.Duration(30+i) * time.Second
			errs[i] = w.Start(ctx, nil, nil, interval, i == 0)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("concurrent start %d failed: %v", i, err)
		}
	}

	stopDone := make(chan struct{})
	go func() {
		w.Stop()
		close(stopDone)
	}()
	select {
	case <-stopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop hung after concurrent Start calls")
	}
	if w.Status().Running {
		t.Error("watcher should be stopped")
	}

	// Start and Stop racing must leave the watcher stopped once both return.
	for i := 0; i < 5; i++ {
		var rw sync.WaitGroup
		rw.Add(2)
		go func() {
			defer rw.Done()
			_ = w.Start(ctx, nil, nil, time.Hour, true)
		}()
		go func() {
			defer rw.Done()
			w.Stop()
		}()
		rw.Wait()
		finalStop := make(chan struct{})
		go func() {
			w.Stop()
			close(finalStop)
		}()
		select {
		case <-finalStop:
		case <-time.After(2 * time.Second):
			t.Fatal("Stop hung after Start/Stop race")
		}
		if w.Status().Running {
			t.Fatal("watcher still running after Stop returned")
		}
	}
}

func TestRunOnceSkipsUnknownUPnPAndAllowedExposures(t *testing.T) {
	// Unknown medium-severity UPnP mapping (e.g. game console / Plex) must
	// alert rather than be silently auto-closed.
	unknown := model.Result{
		Exposures: []model.Exposure{{
			ID: "exp-tcp-3074", Title: "Something on your network can be seen from the internet",
			Severity: model.RiskMedium, Status: model.ExposureConfirmed,
			ExternalPort: 3074, InternalPort: 3074, Protocol: "tcp", Fixable: true,
		}},
	}
	model.Normalize(&unknown)
	scanner := &fakeScanner{result: unknown}
	fixer := &fakeFixer{}
	w := newTestWatcher(scanner, fixer, nil)
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Errorf("unknown UPnP mapping must not be auto-closed: %v", fixer.fixedIDs())
	}
	notes := w.Status().Notifications
	if len(notes) != 1 || !contains(notes[0].Message, "left it open") {
		t.Errorf("expected alert explaining why it was left open: %+v", notes)
	}

	// User-allowed (undone) high-risk exposure must never be auto-closed or re-alerted.
	high := exposureResult()
	scanner2 := &fakeScanner{result: high}
	fixer2 := &fakeFixer{}
	w2 := New(Config{
		Scanner: scanner2, Fixer: fixer2, AutoFix: true,
		Allowed: func(id string) bool { return id == "exp-tcp-554" },
	})
	if err := w2.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fixer2.fixedIDs()) != 0 {
		t.Errorf("user-allowed exposure must not be auto-closed: %v", fixer2.fixedIDs())
	}
	if len(w2.Status().Notifications) != 0 {
		t.Errorf("user-allowed exposure must not alert: %+v", w2.Status().Notifications)
	}
}

type syncBaselineScanner struct {
	started chan struct{}
	release chan struct{}
	result  model.Result
}

func (b *syncBaselineScanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	close(b.started)
	<-b.release
	return b.result, nil
}

func TestSyncBaselineDuringScanPreventsStaleOverwrite(t *testing.T) {
	bs := &syncBaselineScanner{
		started: make(chan struct{}),
		release: make(chan struct{}),
		result:  exposureResult(),
	}
	w := newTestWatcher(bs, nil, nil)
	done := make(chan error, 1)
	go func() {
		done <- w.RunOnce(context.Background(), nil)
	}()
	<-bs.started
	// User manually fixed exp-tcp-554 while the watch scan was in flight.
	empty := model.Result{}
	w.SyncBaseline(&empty)
	close(bs.release)
	if err := <-done; err != nil {
		t.Fatalf("run once: %v", err)
	}
	w.mu.Lock()
	_, stillPresent := w.prev["exp-tcp-554"]
	w.mu.Unlock()
	if stillPresent {
		t.Fatal("stale in-flight scan overwrote SyncBaseline")
	}
}

func TestAutoFixNeverTouchesUnconfirmedSuspectedExposure(t *testing.T) {
	res := exposureResult()
	res.Exposures[0].Status = model.ExposureSuspected
	res.Exposures[0].Severity = model.RiskHigh
	scanner := &fakeScanner{result: res}
	fixer := &fakeFixer{}
	w := newTestWatcher(scanner, fixer, nil)
	w.mu.Lock()
	w.autoFix = true
	w.mu.Unlock()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Fatalf("suspected exposure must never be auto-fixed: %v", fixer.fixedIDs())
	}
}

func TestStartNilSeedFirstRunEstablishesBaselineWithoutAutoFix(t *testing.T) {
	res := exposureResult()
	scanner := &fakeScanner{result: res}
	fixer := &fakeFixer{}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, fixer, notifier)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, nil, time.Hour, true); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()

	var published *model.Result
	if err := w.RunOnce(context.Background(), func(r model.Result) { published = &r }); err != nil {
		t.Fatal(err)
	}
	if len(fixer.fixedIDs()) != 0 {
		t.Fatalf("baseline-establishing pass must not auto-fix: %v", fixer.fixedIDs())
	}
	if len(notifier.got) != 0 {
		t.Fatalf("baseline-establishing pass must not send alerts: %+v", notifier.got)
	}
	if published == nil || len(published.Exposures) != 1 {
		t.Fatalf("baseline result should still be published to UI: %+v", published)
	}

	// A genuinely new exposure on the next tick IS auto-fixed.
	res2 := res
	res2.Exposures = append(append([]model.Exposure(nil), res.Exposures...), model.Exposure{
		ID: "exp-new-11434", Title: "Ollama can be seen from the internet", Severity: model.RiskHigh,
		Status: model.ExposureConfirmed, ExternalPort: 11434, InternalPort: 11434, Protocol: "tcp", Fixable: true,
	})
	scanner2 := &fakeScanner{result: res2}
	w.cfg.Scanner = scanner2
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	ids := fixer.fixedIDs()
	if len(ids) != 1 || ids[0] != "exp-new-11434" {
		t.Fatalf("only the new exposure should be auto-fixed after baseline: %v", ids)
	}
}

func TestStaleWatchScanSkipsPublishAndNotify(t *testing.T) {
	res := exposureResult()
	staleScan := &staleGenScanner{started: make(chan struct{}), release: make(chan struct{}), result: res}
	notifier := &fakeNotifier{}
	w := New(Config{Scanner: staleScan, Notifier: notifier, Interval: time.Hour, AutoFix: true})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, &res, time.Hour, true); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()

	done := make(chan error, 1)
	called := make(chan bool, 1)
	go func() {
		err := w.RunOnce(context.Background(), func(model.Result) { called <- true })
		done <- err
	}()
	<-staleScan.started
	w.SyncBaseline(&model.Result{})
	close(staleScan.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
		t.Fatal("stale scan must not overwrite server last result after SyncBaseline")
	default:
	}
	if len(notifier.got) != 0 {
		t.Fatalf("stale scan must not push notifications: %+v", notifier.got)
	}
}

type staleGenScanner struct {
	started chan struct{}
	release chan struct{}
	result  model.Result
}

func (b *staleGenScanner) Scan(ctx context.Context, _ func(model.Progress)) (model.Result, error) {
	close(b.started)
	select {
	case <-b.release:
	case <-ctx.Done():
		return model.Result{}, ctx.Err()
	}
	return b.result, nil
}

func TestRouterIncompleteSuppressesNoLongerOpenAlert(t *testing.T) {
	empty := model.Result{Exposures: []model.Exposure{}, RouterCheckIncomplete: true}
	scanner := &fakeScanner{result: empty}
	notifier := &fakeNotifier{}
	w := newTestWatcher(scanner, &fakeFixer{}, notifier)
	seed := exposureResult()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx, nil, &seed, time.Hour, false); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(w.Status().Notifications) != 0 {
		t.Fatalf("router miss must not announce 'no longer open': %+v", w.Status().Notifications)
	}
	w.mu.Lock()
	_, kept := w.prev["exp-tcp-554"]
	w.mu.Unlock()
	if !kept {
		t.Fatal("baseline entry must be carried forward across transient router miss")
	}
}

type failingNotifier struct{}

func (failingNotifier) Notify(ctx context.Context, n model.Notification) error {
	return errors.New("webhook down")
}

func TestFailedNotifierDeliveryRecordedInAlerts(t *testing.T) {
	res := exposureResult()
	res.Exposures[0].Fixable = false
	scanner := &fakeScanner{result: res}
	w := newTestWatcher(scanner, nil, failingNotifier{})
	w.mu.Lock()
	w.autoFix = false
	w.mu.Unlock()
	if err := w.RunOnce(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range w.Status().Notifications {
		if n.Title == "A message could not be sent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("delivery failure must surface in in-app alerts: %+v", w.Status().Notifications)
	}
}
