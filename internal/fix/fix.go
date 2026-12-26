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

	// Find the exact mapping that produced this finding. Prefer an exact
	// RemoteHost match; fall back when exp.RemoteHost is empty (older results
	// or fixtures that did not record RemoteHost).
	var gw audit.Gateway
	var found *audit.PortMapping
	var fallbackGW audit.Gateway
	var fallbackMapping *audit.PortMapping
	if m.Gateways != nil {
		for _, candidate := range m.Gateways(ctx) {
			if candidate == nil {
				continue
			}
			mappings, err := candidate.Mappings(ctx)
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

	action = m.verify(ctx, action)
	if err := m.store().Append(action); err != nil {
		log.Printf("guardian: could not save fix history: %v", err)
	}
	return action, nil
}

// verify re-checks the closed port from outside when a probe is configured.
func (m *Manager) verify(ctx context.Context, action model.Action) model.Action {
	subject := action.Subject
	port := action.ExternalPort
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
		action.Title = "Couldn't close " + subject
		action.Detail = fmt.Sprintf("The router accepted the change, but port %d still answers from the internet.", port)
		action.Error = action.Detail
	case checked && !open:
		action.Status = model.ActionFixed
		action.Verified = true
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d. Checked from the internet.", port)
	default:
		action.Status = model.ActionUnverified
		action.Title = "Closed " + subject
		action.Detail = fmt.Sprintf("The router no longer shares port %d, but the outside check did not confirm it.", port)
	}
	return action
}

// Undo restores the router mapping that Fix removed.
func (m *Manager) Undo(ctx context.Context, result *model.Result, actionID string) (model.Action, error) {
	action, ok := m.store().Find(actionID)
	if !ok {
		return model.Action{}, ErrActionNotFound
	}
	if action.Status == model.ActionUndone || (action.Status != model.ActionFixed && action.Status != model.ActionUnverified && !action.Deleted) {
		return model.Action{}, ErrNotUndoable
	}
	var gateways []audit.Gateway
	if m.Gateways != nil {
		gateways = m.Gateways(ctx)
	}
	var gw audit.Gateway
	if action.RouterLocation != "" {
		for _, candidate := range gateways {
			if ug, ok := candidate.(*audit.UPnPGateway); ok && ug.Location == action.RouterLocation {
				gw = candidate
				break
			}
		}
	}
	if gw == nil {
		for _, candidate := range gateways {
			if candidate != nil && candidate.Name() == action.Router {
				gw = candidate
				break
			}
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
	if err := gw.AddMapping(ctx, mapping); err != nil {
		return model.Action{}, errors.New("the router did not accept the undo")
	}
	action.Status = model.ActionUndone
	action.Deleted = false
	action.Verified = false
	action.Title = "Put back " + action.Subject
	action.Detail = fmt.Sprintf("Your router shares port %d again.", action.ExternalPort)
	action.Error = ""
	action.At = m.now().UTC()
	if err := m.store().Update(action); err != nil {
		log.Printf("guardian: could not update fix history: %v", err)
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
	if action.Status != model.ActionFixed && action.Status != model.ActionUnverified {
		return model.Action{}, ErrNotUndoable
	}
	action.Status = model.ActionUndone
	action.Deleted = false
	action.Verified = false
	action.Title = "Put back " + action.Subject
	action.Detail = fmt.Sprintf("Your router shares port %d again.", action.ExternalPort)
	action.Error = ""
	action.At = s.now().UTC()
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
