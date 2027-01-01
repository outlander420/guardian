// Package watch implements keep-watch mode: re-scan on a schedule, close new
// openings automatically where possible, and report in plain words.
package watch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"guardian/internal/model"
)

// Scanner runs one scan (the discovery + audit pipeline).
type Scanner interface {
	Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error)
}

// Fixer closes one exposure and records the action.
type Fixer interface {
	Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error)
}

// Notifier sends a notification somewhere (ntfy, webhook). Optional.
type Notifier interface {
	Notify(ctx context.Context, n model.Notification) error
}

// Config holds the watcher dependencies and defaults.
type Config struct {
	Scanner          Scanner
	Fixer            Fixer
	Notifier         Notifier
	Allowed          func(exposureID string) bool // returns true if user explicitly kept this exposure open (e.g. via Undo)
	Interval         time.Duration                // default 15 minutes
	AutoFix          bool                         // default true when constructed via New
	MaxNotifications int                          // default 20
	Now              func() time.Time
}

// Watcher owns the keep-watch loop and its status.
type Watcher struct {
	cfg Config

	// lifeMu serializes Start/Stop (including loop teardown); mu guards the
	// state fields and is never held across wg.Wait.
	lifeMu sync.Mutex

	mu              sync.Mutex
	running         bool
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	interval        time.Duration
	autoFix         bool
	lastChecked     time.Time
	nextCheck       time.Time
	checks          int
	notifications   []model.Notification
	prev            map[string]string // exposure id -> title at the last check
	baselineGen     uint64
	baselinePending bool // next RunOnce seeds baseline only (no auto-fix/alerts)
}

// New creates a watcher with sane defaults.
func New(cfg Config) *Watcher {
	if cfg.Interval <= 0 {
		cfg.Interval = 15 * time.Minute
	}
	if cfg.MaxNotifications <= 0 {
		cfg.MaxNotifications = 20
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Watcher{cfg: cfg, interval: cfg.Interval, autoFix: cfg.AutoFix}
}

func (w *Watcher) now() time.Time { return w.cfg.Now() }

// Start begins the scheduled loop. seed (usually the result of the last manual
// scan) sets the baseline so existing findings are not reported as new. When
// seed is nil (for example auto-resume on app launch), the first check only
// establishes the baseline and reports results without auto-fixing or alerting
// on pre-existing openings.
// An empty interval keeps the configured default. Calling Start while already
// running restarts the loop with the requested settings.
func (w *Watcher) Start(parent context.Context, onResult func(model.Result), seed *model.Result, interval time.Duration, autoFix bool) error {
	w.lifeMu.Lock()
	defer w.lifeMu.Unlock()

	if w.cfg.Scanner == nil {
		return fmt.Errorf("watch mode is not available")
	}

	w.mu.Lock()
	running := w.running
	cancelOld := w.cancel
	if running {
		w.running = false
		w.cancel = nil
		w.nextCheck = time.Time{}
	}
	w.mu.Unlock()
	if running {
		if cancelOld != nil {
			cancelOld()
		}
		w.wg.Wait()
	}

	if interval <= 0 {
		interval = w.cfg.Interval
	}
	ctx, cancel := context.WithCancel(parent)
	prev := map[string]string{}
	if seed != nil {
		for _, exp := range seed.Exposures {
			prev[exp.ID] = exp.Title
		}
	}

	w.mu.Lock()
	w.running = true
	w.cancel = cancel
	w.interval = interval
	w.autoFix = autoFix
	w.prev = prev
	w.baselinePending = seed == nil
	w.nextCheck = w.now().Add(interval)
	w.mu.Unlock()

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = w.RunOnce(ctx, onResult)
			}
		}
	}()
	return nil
}

// Stop ends the scheduled loop and waits for it to exit.
func (w *Watcher) Stop() {
	w.lifeMu.Lock()
	defer w.lifeMu.Unlock()

	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	cancel := w.cancel
	w.running = false
	w.cancel = nil
	w.nextCheck = time.Time{}
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
}

// SyncBaseline updates the watcher's known-exposures baseline after a manual
// fix or undo so keep-watch mode does not emit redundant alerts or fight Undo.
func (w *Watcher) SyncBaseline(res *model.Result) {
	if w == nil || res == nil {
		return
	}
	next := make(map[string]string, len(res.Exposures))
	for _, exp := range res.Exposures {
		next[exp.ID] = exp.Title
	}
	w.mu.Lock()
	w.prev = next
	w.baselineGen++
	w.mu.Unlock()
}

// shouldAutoFix enforces Hard Constraint 3: background auto-fix only closes
// high-risk or recognized risky/AI exposures, never unknown UPnP mappings
// (such as gaming consoles, VoIP, or media servers).
func shouldAutoFix(exp model.Exposure) bool {
	if !exp.Fixable || exp.Status != model.ExposureConfirmed {
		return false
	}
	if exp.Severity == model.RiskHigh {
		return true
	}
	return exp.ServiceName != "" && exp.Severity != model.RiskLow
}

// Status returns a snapshot for the UI.
func (w *Watcher) Status() model.WatchStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	status := model.WatchStatus{
		Running:         w.running,
		IntervalSeconds: int(w.interval.Seconds()),
		AutoFix:         w.autoFix,
		Checks:          w.checks,
		Notifications:   append([]model.Notification{}, w.notifications...),
	}
	if !w.lastChecked.IsZero() {
		status.LastChecked = w.lastChecked.UTC().Format(time.RFC3339)
	}
	if w.running && !w.nextCheck.IsZero() {
		status.NextCheck = w.nextCheck.UTC().Format(time.RFC3339)
	}
	if status.Notifications == nil {
		status.Notifications = []model.Notification{}
	}
	return status
}

// RunOnce performs one scheduled check. It is exported so tests and the
// first tick share the same code path.
func (w *Watcher) RunOnce(ctx context.Context, onResult func(model.Result)) error {
	w.mu.Lock()
	scanner := w.cfg.Scanner
	fixer := w.cfg.Fixer
	notifier := w.cfg.Notifier
	autoFix := w.autoFix
	startGen := w.baselineGen
	baselineOnly := w.baselinePending
	if baselineOnly {
		w.baselinePending = false
	}
	prev := make(map[string]string, len(w.prev))
	for id, title := range w.prev {
		prev[id] = title
	}
	w.mu.Unlock()
	if scanner == nil {
		return fmt.Errorf("watch mode is not available")
	}

	now := w.now().UTC()
	result, err := scanner.Scan(ctx, nil)
	if err != nil {
		// A scan cancelled by Stop() is not a failure: record nothing.
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return err
		}
		note := model.Notification{
			ID: newID(), At: now, Tone: "danger",
			Title: "Check did not finish", Message: "Guardian could not finish a scheduled check. It will try again next time.",
		}
		w.record(now, []model.Notification{note}, prev, nil, false, startGen)
		if notifier != nil {
			if nerr := notifier.Notify(ctx, note); nerr != nil && !w.isStale(startGen) {
				w.noteDeliveryIssue(now)
			}
		}
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	model.Normalize(&result)

	if baselineOnly {
		// Fresh app start without a prior manual scan: learn what is already
		// open first so existing user-approved rules are never auto-deleted.
		current := make(map[string]string, len(result.Exposures))
		for _, exp := range result.Exposures {
			current[exp.ID] = exp.Title
		}
		w.record(now, nil, current, &result, true, startGen)
		if !w.isStale(startGen) && onResult != nil {
			onResult(result)
		}
		return nil
	}

	// New exposures compared with the previous check.
	var newOnes []model.Exposure
	for _, exp := range result.Exposures {
		if _, seen := prev[exp.ID]; !seen {
			newOnes = append(newOnes, exp)
		}
	}

	var notes []model.Notification
	for _, exp := range newOnes {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		subject := shortName(exp.Title)
		userAllowed := w.cfg.Allowed != nil && w.cfg.Allowed(exp.ID)
		if autoFix && !userAllowed && shouldAutoFix(exp) && fixer != nil {
			action, ferr := fixer.Fix(ctx, &result, exp.ID)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if ferr == nil && (action.Status == model.ActionFixed || action.Status == model.ActionUnverified) {
				removeExposure(&result, exp.ID)
				tone := "success"
				if action.Status == model.ActionUnverified {
					tone = "warning"
				}
				notes = append(notes, model.Notification{
					ID: newID(), At: now, Tone: tone, Title: action.Title, Message: action.Detail,
				})
				continue
			}
			msg := fmt.Sprintf("%s is open to the internet. Guardian could not close it automatically.", subject)
			if ferr == nil && action.Detail != "" {
				msg = action.Detail
			}
			notes = append(notes, model.Notification{
				ID: newID(), At: now, Tone: "danger", Title: "Needs attention: " + subject, Message: msg,
			})
			continue
		}
		if userAllowed {
			continue
		}
		msg := fmt.Sprintf("%s can be seen from the internet.", subject)
		if !exp.Fixable {
			msg += " This one needs a manual step."
		} else if autoFix && !shouldAutoFix(exp) {
			if exp.Status != model.ExposureConfirmed {
				msg += " Guardian left it open because outside reachability is not confirmed yet. Open Guardian to review it."
			} else {
				msg += " Guardian left it open so it won't interrupt an app you use. Open Guardian to close it if you don't recognise it."
			}
		}
		notes = append(notes, model.Notification{
			ID: newID(), At: now, Tone: "danger", Title: "Needs attention: " + subject, Message: msg,
		})
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Exposures that are no longer present.
	current := map[string]string{}
	for _, exp := range result.Exposures {
		current[exp.ID] = exp.Title
	}
	for id, title := range prev {
		if _, still := current[id]; !still {
			if result.RouterCheckIncomplete && strings.HasPrefix(id, "exp-") && !strings.HasPrefix(id, "exp-direct-") {
				// Router discovery/listing failed this round: do not announce a
				// false "no longer open" closure or drop the baseline entry.
				current[id] = title
				continue
			}
			notes = append(notes, model.Notification{
				ID: newID(), At: now, Tone: "success", Title: "No longer open",
				Message: shortName(title) + " is no longer open in the latest check.",
			})
		}
	}

	// Re-check baseline generation right before recording: if SyncBaseline
	// ran (user Fix/Undo) during this scan, do not clobber w.prev with stale data.
	model.Normalize(&result)
	w.record(now, notes, current, &result, true, startGen)
	if w.isStale(startGen) {
		// A manual Fix/Undo updated the baseline while this scan ran: the
		// scan's result and notifications are stale, do not publish them.
		return nil
	}
	if notifier != nil {
		failed := 0
		for _, n := range notes {
			if nerr := notifier.Notify(ctx, n); nerr != nil {
				failed++
			}
		}
		if failed > 0 {
			w.noteDeliveryIssue(now)
		}
	}
	if onResult != nil {
		onResult(result)
	}
	return nil
}

func (w *Watcher) noteDeliveryIssue(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	item := model.Notification{
		ID: newID(), At: now, Tone: "warning",
		Title:   "A message could not be sent",
		Message: "Guardian could not deliver its alert notification. Check your computer's notification permission or your custom alert address.",
	}
	w.notifications = append([]model.Notification{item}, w.notifications...)
	if w.cfg.MaxNotifications > 0 && len(w.notifications) > w.cfg.MaxNotifications {
		w.notifications = w.notifications[:w.cfg.MaxNotifications]
	}
}

func (w *Watcher) isStale(startGen uint64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.baselineGen != startGen
}

// record updates the watcher state after a check.
func (w *Watcher) record(now time.Time, notes []model.Notification, current map[string]string, result *model.Result, ok bool, startGen uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(notes) > 0 {
		w.notifications = append(append([]model.Notification{}, notes...), w.notifications...)
		if len(w.notifications) > w.cfg.MaxNotifications {
			w.notifications = w.notifications[:w.cfg.MaxNotifications]
		}
	}
	w.checks++
	w.lastChecked = now
	if ok && current != nil && w.baselineGen == startGen {
		w.prev = current
	}
	if w.running {
		w.nextCheck = now.Add(w.interval)
	}
}

func removeExposure(result *model.Result, exposureID string) {
	kept := make([]model.Exposure, 0, len(result.Exposures))
	for _, exp := range result.Exposures {
		if exp.ID != exposureID {
			kept = append(kept, exp)
		}
	}
	result.Exposures = kept
}

func shortName(title string) string {
	for _, suffix := range []string{" can be seen from the internet", " may be seen from the internet"} {
		if strings.HasSuffix(title, suffix) {
			return strings.TrimSuffix(title, suffix)
		}
	}
	return title
}

func newID() string {
	buf := make([]byte, 5)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("ntf-%d", time.Now().UnixNano())
	}
	return "ntf-" + hex.EncodeToString(buf)
}
