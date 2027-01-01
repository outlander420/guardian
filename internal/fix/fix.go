// Package fix closes exposures automatically, re-checks them from outside,
// and keeps a small undoable history of what it did.
package fix

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"guardian/internal/audit"
	"guardian/internal/model"
	"guardian/internal/probe"
)

var (
	// ErrNotFound means the exposure id is not part of the current result.
	ErrNotFound = errors.New("exposure not found")
	// ErrNotFixable means this finding needs a manual step instead.
	ErrNotFixable = errors.New("this finding cannot be closed automatically")
	// ErrActionNotFound means the action id is not in the history.
	ErrActionNotFound = errors.New("action not found")
	// ErrNotUndoable means the action is not in a state that can be undone.
	ErrNotUndoable = errors.New("action cannot be undone")
)

// Prober is the outside reachability check used to verify a fix.
type Prober interface {
	Check(ctx context.Context, ports []int) (probe.Result, error)
}

// Manager performs real fixes through UPnP gateways and the probe.
type Manager struct {
	Gateways func(ctx context.Context) []audit.Gateway
	Probe    Prober
	Store    *Store
	Now      func() time.Time

	mu   sync.Mutex
	once sync.Once
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) store() *Store {
	m.once.Do(func() {
		if m.Store == nil {
			m.Store = NewMemoryStore()
		}
	})
	return m.Store
}

// Fix removes the router mapping behind an exposure, verifies it from
// outside and records the action. Router-side failures are returned as a
// failed Action (not an error) so the UI can explain them in plain words.
func (m *Manager) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if result == nil {
		return model.Action{}, ErrNotFound
	}
	idx := -1
	for i := range result.Exposures {
		if result.Exposures[i].ID == exposureID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.Action{}, ErrNotFound
	}
	exp := result.Exposures[idx]
	if !exp.Fixable {
		return model.Action{}, ErrNotFixable
	}

	subject := shortName(exp)
	action := model.Action{
		ID:             newID(),
		ExposureID:     exp.ID,
		Subject:        subject,
		Method:         "router",
		At:             m.now().UTC(),
		ExternalPort:   exp.ExternalPort,
		InternalPort:   exp.InternalPort,
		Protocol:       strings.ToLower(exp.Protocol),
		InternalClient: exp.DeviceIP,
		Exposure:       &exp,
	}

	// Find the exact mapping that produced this finding, restricted to the
	// originating gateway when its location is known. Bound router discovery
	// and listing so DeleteMapping and outside verify still have budget.
	var gw audit.Gateway
	var found *audit.PortMapping
	var fallbackGW audit.Gateway
	var fallbackMapping *audit.PortMapping
	if m.Gateways != nil {
		lctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		gateways := m.Gateways(lctx)
		for _, candidate := range gateways {
			if candidate == nil {
				continue
			}
			if exp.GatewayLocation != "" {
				ug, ok := candidate.(*audit.UPnPGateway)
				if !ok || ug.Location != exp.GatewayLocation {
					continue
				}
			}
			mappings, err := candidate.Mappings(lctx)
			if err != nil {
				continue
			}
			for i := range mappings {
				mp := mappings[i]
				if mp.ExternalPort != exp.ExternalPort ||
					!strings.EqualFold(mp.Protocol, exp.Protocol) ||
					mp.InternalClient != exp.DeviceIP ||
					mp.InternalPort != exp.InternalPort {
					continue
				}
				if mp.RemoteHost == exp.RemoteHost {
					gw = candidate
					copied := mp
					found = &copied
					break
				}
				if exp.RemoteHost == "" && fallbackMapping == nil {
					fallbackGW = candidate
					copied := mp
					fallbackMapping = &copied
				}
			}
			if found != nil {
				break
			}
		}
		cancel()
	}
	if found == nil && fallbackMapping != nil {
		gw = fallbackGW
		found = fallbackMapping
	}
	if gw == nil || found == nil {
		action.Status = model.ActionFailed
		action.Title = "Couldn't close " + subject
		action.Detail = "Guardian could not find this port on the router any more. It may already be closed. Press Check again to see."
		action.Error = action.Detail
		if err := m.store().Append(action); err != nil {
			log.Printf("guardian: could not save fix history: %v", err)
		}
		return action, nil
	}
	action.Router = gw.Name()
	if ug, ok := gw.(*audit.UPnPGateway); ok && ug.Location != "" {
		action.RouterLocation = ug.Location
	}
	action.InternalClient = found.InternalClient
	action.Description = found.Description
	action.LeaseDuration = found.LeaseDuration
	action.RemoteHost = found.RemoteHost

	if err := gw.DeleteMapping(ctx, action.Protocol, action.ExternalPort, action.RemoteHost); err != nil {
		action.Status = model.ActionFailed
		action.Title = "Couldn't close " + subject
		action.Detail = "The router did not accept the change. You can close it by hand with the steps shown."
		action.Error = action.Detail
		if err := m.store().Append(action); err != nil {
			log.Printf("guardian: could not save fix history: %v", err)
		}
		return action, nil
	}
	action.Deleted = true

	// Re-read the router's mapping table to confirm the rule is actually gone;
	// external non-answer alone cannot distinguish a closed port from a drop.
	goneOnRouter := false
	routerConfirmed := false
	mctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	remaining, rerr := gw.Mappings(mctx)
	cancel()
	if rerr == nil {
		routerConfirmed = true
		stillListed := false
		for _, rm := range remaining {
			if rm.ExternalPort == action.ExternalPort && strings.EqualFold(rm.Protocol, action.Protocol) &&
				(action.InternalClient == "" || rm.InternalClient == action.InternalClient) &&
				(action.RemoteHost == "" || rm.RemoteHost == action.RemoteHost) {
				stillListed = true
				break
			}
		}
		goneOnRouter = !stillListed
	}

	action = m.verify(ctx, action, routerConfirmed, goneOnRouter)
	if err := m.store().Append(action); err != nil {
		log.Printf("guardian: could not save fix history: %v", err)
		action.Detail += " (Guardian could not save Undo history on this computer.)"
	}
	return action, nil
}

// verify re-checks the closed port from outside when a probe is configured.
func (m *Manager) verify(ctx context.Context, action model.Action, routerConfirmed, goneOnRouter bool) model.Action {
	subject := action.Subject
	port := action.ExternalPort
	if routerConfirmed && !goneOnRouter {
		action.Status = model.ActionFailed
		action.Title = "Router still lists this rule"
		action.Detail = fmt.Sprintf("Guardian asked the router to remove port %d, but the router still lists it. You can Undo or close it by hand.", port)
		action.Error = action.Detail
		return action
	}
	if strings.EqualFold(action.Protocol, "udp") {
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d. UDP ports cannot be double-checked from outside.", port)
		return action
	}
	if m.Probe == nil {
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d. The outside check is not set up, so it was not double-checked.", port)
		return action
	}
	pr, err := m.Probe.Check(ctx, []int{port})
	if errors.Is(err, probe.ErrNotConfigured) {
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d. The outside check is not set up, so it was not double-checked.", port)
		return action
	}
	if err != nil {
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d, but Guardian could not double-check from outside.", port)
		return action
	}
	open, checked := pr.Open[port]
	switch {
	case checked && open:
		action.Status = model.ActionFailed
		action.Title = "Closed the router rule, but still open"
		action.Detail = fmt.Sprintf("The router rule was removed, but port %d still answers from the internet. Another rule or setting may also forward it. You can Undo to put the rule back.", port)
		action.Error = action.Detail
	case checked && !open && (goneOnRouter || (pr.Reasons[port] != "timeout" && pr.Errors[port] != "timeout")):
		action.Status = model.ActionFixed
		action.Verified = true
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d, and it did not answer from outside.", port)
	default:
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d, but the outside check did not confirm it.", port)
	}
	return action
}

// Undo restores the router mapping that Fix removed.
func (m *Manager) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	action, ok := m.store().Find(actionID)
	if !ok {
		return model.Action{}, ErrActionNotFound
	}
	if action.Status == model.ActionUndone || (action.Status != model.ActionFixed && action.Status != model.ActionUnverified && !action.Deleted) {
		return model.Action{}, ErrNotUndoable
	}
	lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var gateways []audit.Gateway
	if m.Gateways != nil {
		gateways = m.Gateways(lctx)
	}
	var gw audit.Gateway
	if action.RouterLocation != "" {
		for _, candidate := range gateways {
			if ug, ok := candidate.(*audit.UPnPGateway); ok && ug.Location == action.RouterLocation {
				gw = candidate
				break
			}
		}
	} else {
		// Legacy entries without a recorded router location: only restore when
		// a single gateway matches by name (never guess between routers).
		nameMatches := 0
		for _, candidate := range gateways {
			if candidate != nil && candidate.Name() == action.Router {
				gw = candidate
				nameMatches++
			}
		}
		if nameMatches != 1 {
			gw = nil
		}
	}
	if gw == nil {
		return model.Action{}, errors.New("That router isn't reachable any more.")
	}
	mapping := audit.PortMapping{
		ExternalPort:   action.ExternalPort,
		Protocol:       action.Protocol,
		InternalPort:   action.InternalPort,
		InternalClient: action.InternalClient,
		RemoteHost:     action.RemoteHost,
		Description:    action.Description,
		Enabled:        true,
		LeaseDuration:  action.LeaseDuration,
	}
	if err := gw.AddMapping(lctx, mapping); err != nil {
		return model.Action{}, errors.New("the router did not accept the undo")
	}
	action.Status = model.ActionUndone
	action.Deleted = false
	action.Verified = false
	action.Title = "Put back " + action.Subject
	action.Detail = fmt.Sprintf("Your router shares port %d again.", action.ExternalPort)
	action.Error = ""
	action.UndoneAt = m.now().UTC()
	if err := m.store().Update(action); err != nil {
		return model.Action{}, errors.New("the router accepted the undo, but Guardian could not update its history")
	}
	return action, nil
}

// History lists actions newest first.
func (m *Manager) History() []model.Action {
	return m.store().List()
}

// Simulated behaves like Manager for demo/fixture mode: it reports fixes as
// done without touching a router or the network.
type Simulated struct {
	Store *Store
	Now   func() time.Time

	once sync.Once
}

func (s *Simulated) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Simulated) store() *Store {
	s.once.Do(func() {
		if s.Store == nil {
			s.Store = NewMemoryStore()
		}
	})
	return s.Store
}

// Fix records a simulated successful fix.
func (s *Simulated) Fix(ctx context.Context, result *model.Result, exposureID string) (model.Action, error) {
	if result == nil {
		return model.Action{}, ErrNotFound
	}
	idx := -1
	for i := range result.Exposures {
		if result.Exposures[i].ID == exposureID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.Action{}, ErrNotFound
	}
	exp := result.Exposures[idx]
	if !exp.Fixable {
		return model.Action{}, ErrNotFixable
	}
	subject := shortName(exp)
	action := model.Action{
		ID:             newID(),
		ExposureID:     exp.ID,
		Subject:        subject,
		Title:          "Closed " + subject,
		Detail:         fmt.Sprintf("The router no longer shares port %d. Checked from the internet.", exp.ExternalPort),
		Status:         model.ActionFixed,
		Verified:       true,
		Method:         "router",
		At:             s.now().UTC(),
		Router:         "Home Router",
		ExternalPort:   exp.ExternalPort,
		InternalPort:   exp.InternalPort,
		Protocol:       strings.ToLower(exp.Protocol),
		InternalClient: exp.DeviceIP,
		Exposure:       &exp,
	}
	_ = s.store().Append(action)
	return action, nil
}

// Undo records a simulated undo.
func (s *Simulated) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	action, ok := s.store().Find(actionID)
	if !ok {
		return model.Action{}, ErrActionNotFound
	}
	if action.Status == model.ActionUndone || (action.Status != model.ActionFixed && action.Status != model.ActionUnverified && !action.Deleted) {
		return model.Action{}, ErrNotUndoable
	}
	action.Status = model.ActionUndone
	action.Deleted = false
	action.Verified = false
	action.Title = "Put back " + action.Subject
	action.Detail = fmt.Sprintf("Your router shares port %d again.", action.ExternalPort)
	action.Error = ""
	action.UndoneAt = s.now().UTC()
	_ = s.store().Update(action)
	return action, nil
}

// History lists simulated actions newest first.
func (s *Simulated) History() []model.Action {
	return s.store().List()
}

// shortName turns "Camera stream can be seen from the internet" into
// "Camera stream".
func shortName(exp model.Exposure) string {
	for _, suffix := range []string{" can be seen from the internet", " may be seen from the internet"} {
		if strings.HasSuffix(exp.Title, suffix) {
			return strings.TrimSuffix(exp.Title, suffix)
		}
	}
	if exp.Title != "" {
		return exp.Title
	}
	return "this opening"
}

func newID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("act-%d", time.Now().UnixNano())
	}
	return "act-" + hex.EncodeToString(buf)
}
