package fix

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"guardian/internal/audit"
	"guardian/internal/model"
	"guardian/internal/probe"
)

type fakeGateway struct {
	name          string
	mappings      []audit.PortMapping
	deleted       []string
	deletedRemote []string
	added         []audit.PortMapping
	delErr        error
	addErr        error
}

func (g *fakeGateway) Name() string { return g.name }

func (g *fakeGateway) ExternalIP(ctx context.Context) (string, error) { return "", nil }

func (g *fakeGateway) Mappings(ctx context.Context) ([]audit.PortMapping, error) {
	return append([]audit.PortMapping(nil), g.mappings...), nil
}

func (g *fakeGateway) DeleteMapping(ctx context.Context, protocol string, externalPort int, remoteHost string) error {
	g.deleted = append(g.deleted, protocol+":"+itoa(externalPort))
	g.deletedRemote = append(g.deletedRemote, remoteHost)
	if g.delErr != nil {
		return g.delErr
	}
	kept := g.mappings[:0]
	for _, m := range g.mappings {
		if !(m.ExternalPort == externalPort && strings.EqualFold(m.Protocol, protocol)) {
			kept = append(kept, m)
		}
	}
	g.mappings = kept
	return nil
}

func (g *fakeGateway) AddMapping(ctx context.Context, m audit.PortMapping) error {
	g.added = append(g.added, m)
	if g.addErr != nil {
		return g.addErr
	}
	g.mappings = append(g.mappings, m)
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

type fakeProbe struct {
	res probe.Result
	err error
	got []int
}

func (p *fakeProbe) Check(ctx context.Context, ports []int) (probe.Result, error) {
	p.got = append([]int(nil), ports...)
	return p.res, p.err
}

func cameraResult() model.Result {
	r := model.Result{
		Exposures: []model.Exposure{
			{
				ID: "exp-tcp-554", Title: "Camera stream can be seen from the internet",
				Why: "Cameras often have weak passwords.", Severity: model.RiskHigh,
				Status: model.ExposureConfirmed, DeviceName: "Camera", DeviceIP: "192.168.1.31",
				ServiceName: "RTSP camera", PlainService: "Camera stream",
				InternalPort: 554, ExternalPort: 554, Protocol: "tcp",
				Evidence: "Your router shares this port", Fixable: true,
			},
		},
	}
	model.Normalize(&r)
	return r
}

func cameraGateway() *fakeGateway {
	return &fakeGateway{
		name: "Home Router",
		mappings: []audit.PortMapping{
			{ExternalPort: 554, Protocol: "TCP", InternalPort: 554, InternalClient: "192.168.1.31", Description: "camera", Enabled: true, LeaseDuration: 0},
			{ExternalPort: 8080, Protocol: "TCP", InternalPort: 8080, InternalClient: "192.168.1.24", Description: "other", Enabled: true},
		},
	}
}

func TestFixClosesVerifiesAndPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	gw := cameraGateway()
	pr := &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}}
	fixedAt := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	m := &Manager{
		Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} },
		Probe:    pr,
		Store:    store,
		Now:      func() time.Time { return fixedAt },
	}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatalf("fix failed: %v", err)
	}
	if action.Status != model.ActionFixed || !action.Verified {
		t.Errorf("unexpected action status: %+v", action)
	}
	if action.Title != "Closed Camera stream" {
		t.Errorf("title = %q", action.Title)
	}
	if !strings.Contains(action.Detail, "port 554") || !strings.Contains(action.Detail, "Checked from the internet") {
		t.Errorf("unexpected detail: %q", action.Detail)
	}
	if action.Router != "Home Router" || action.ExposureID != "exp-tcp-554" || action.Exposure == nil {
		t.Errorf("missing action metadata: %+v", action)
	}
	if len(gw.deleted) != 1 || gw.deleted[0] != "tcp:554" {
		t.Errorf("delete calls = %v", gw.deleted)
	}
	if len(gw.deletedRemote) != 1 || gw.deletedRemote[0] != "" {
		t.Errorf("delete remote host calls = %v, want empty", gw.deletedRemote)
	}
	if len(gw.mappings) != 1 || gw.mappings[0].ExternalPort != 8080 {
		t.Errorf("only the matching mapping should be removed: %+v", gw.mappings)
	}
	if len(pr.got) != 1 || pr.got[0] != 554 {
		t.Errorf("probe ports = %v, want [554]", pr.got)
	}
	// The result is not mutated by the manager; the server updates it.
	if len(res.Exposures) != 1 {
		t.Errorf("manager must not mutate result exposures")
	}
	// Persisted to disk and reloadable.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.Find(action.ID); !ok || got.Status != model.ActionFixed {
		t.Errorf("action not persisted: %+v ok=%v", got, ok)
	}
	if list := m.History(); len(list) != 1 || list[0].ID != action.ID {
		t.Errorf("history = %+v", list)
	}
}

func TestFixWithoutProbeIsUnverified(t *testing.T) {
	gw := cameraGateway()
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionUnverified || action.Verified {
		t.Errorf("want unverified, got %+v", action)
	}
	if !strings.Contains(action.Detail, "not double-checked") {
		t.Errorf("detail should explain the missing outside check: %q", action.Detail)
	}
}

func TestFixProbeErrorIsUnverified(t *testing.T) {
	gw := cameraGateway()
	pr := &fakeProbe{err: errors.New("probe down")}
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }, Probe: pr}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionUnverified || action.Verified {
		t.Errorf("want unverified on probe error, got %+v", action)
	}
}

func TestFixStillOpenIsFailed(t *testing.T) {
	gw := cameraGateway()
	pr := &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }, Probe: pr}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionFailed || action.Verified {
		t.Errorf("want failed when still open, got %+v", action)
	}
	if action.Title != "Couldn't close Camera stream" || !strings.Contains(action.Detail, "still answers") {
		t.Errorf("unexpected failed copy: %q %q", action.Title, action.Detail)
	}
}

func TestFixRouterErrorsAndMissingMapping(t *testing.T) {
	gw := cameraGateway()
	gw.delErr = errors.New("soap 501")
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionFailed || !strings.Contains(action.Detail, "router did not accept") {
		t.Errorf("unexpected router error action: %+v", action)
	}

	empty := &fakeGateway{name: "Home Router"}
	m2 := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{empty} }}
	res2 := cameraResult()
	action2, err := m2.Fix(context.Background(), &res2, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action2.Status != model.ActionFailed || !strings.Contains(action2.Detail, "could not find this port") {
		t.Errorf("unexpected missing-mapping action: %+v", action2)
	}
	if len(empty.deleted) != 0 {
		t.Errorf("must not delete anything without a matching mapping: %v", empty.deleted)
	}

	// No gateways at all.
	m3 := &Manager{}
	action3, err := m3.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil || action3.Status != model.ActionFailed {
		t.Errorf("no gateways should fail softly: %+v %v", action3, err)
	}
}

func TestFixRejectsUnknownAndNotFixable(t *testing.T) {
	m := &Manager{}
	res := cameraResult()
	if _, err := m.Fix(context.Background(), &res, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	if _, err := m.Fix(context.Background(), nil, "exp-tcp-554"); !errors.Is(err, ErrNotFound) {
		t.Errorf("nil result should be ErrNotFound, got %v", err)
	}
	direct := model.Result{Exposures: []model.Exposure{{ID: "exp-direct", Title: "Camera stream can be seen from the internet", Fixable: false}}}
	if _, err := m.Fix(context.Background(), &direct, "exp-direct"); !errors.Is(err, ErrNotFixable) {
		t.Errorf("want ErrNotFixable, got %v", err)
	}
}

func TestUndoRestoresMappingAndErrors(t *testing.T) {
	gw := cameraGateway()
	pr := &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}}
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }, Probe: pr}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	undone, err := m.Undo(context.Background(), &res, action.ID)
	if err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	if undone.Status != model.ActionUndone || undone.Verified {
		t.Errorf("unexpected undone action: %+v", undone)
	}
	if undone.Title != "Put back Camera stream" || !strings.Contains(undone.Detail, "port 554 again") {
		t.Errorf("unexpected undo copy: %q %q", undone.Title, undone.Detail)
	}
	if len(gw.added) != 1 {
		t.Fatalf("want 1 AddMapping call, got %d", len(gw.added))
	}
	added := gw.added[0]
	if added.ExternalPort != 554 || added.InternalPort != 554 || added.InternalClient != "192.168.1.31" || added.Protocol != "tcp" || added.Description != "camera" || !added.Enabled {
		t.Errorf("unexpected restored mapping: %+v", added)
	}
	if got, ok := m.Store.Find(action.ID); !ok || got.Status != model.ActionUndone {
		t.Errorf("store not updated: %+v", got)
	}
	if _, err := m.Undo(context.Background(), &res, action.ID); !errors.Is(err, ErrNotUndoable) {
		t.Errorf("second undo should be ErrNotUndoable, got %v", err)
	}
	if _, err := m.Undo(context.Background(), &res, "missing"); !errors.Is(err, ErrActionNotFound) {
		t.Errorf("unknown action should be ErrActionNotFound, got %v", err)
	}

	// Router refuses the undo: error and action stays fixed.
	gw2 := cameraGateway()
	m2 := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw2} }}
	res2 := cameraResult()
	a2, _ := m2.Fix(context.Background(), &res2, "exp-tcp-554")
	gw2.addErr = errors.New("soap 501")
	if _, err := m2.Undo(context.Background(), &res2, a2.ID); err == nil || !strings.Contains(err.Error(), "did not accept") {
		t.Errorf("want undo router error, got %v", err)
	}
	if got, _ := m2.Store.Find(a2.ID); got.Status != model.ActionUnverified {
		t.Errorf("failed undo must not change action status: %+v", got)
	}
}

func TestUndoRefusesMissingRecordedRouter(t *testing.T) {
	gw := cameraGateway()
	current := []audit.Gateway{gw}
	m := &Manager{
		Gateways: func(ctx context.Context) []audit.Gateway { return current },
		Probe:    &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}},
	}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	other := &fakeGateway{name: "Other Router"}
	current = []audit.Gateway{other}
	if _, err := m.Undo(context.Background(), &res, action.ID); err == nil || !strings.Contains(err.Error(), "That router isn't reachable any more.") {
		t.Fatalf("want plain-language router-missing error, got %v", err)
	}
	if len(other.added) != 0 {
		t.Errorf("undo must not restore onto a different router: %+v", other.added)
	}
	if got, _ := m.Store.Find(action.ID); got.Status != model.ActionFixed {
		t.Errorf("failed undo must keep action fixed: %+v", got)
	}
	current = nil
	if _, err := m.Undo(context.Background(), &res, action.ID); err == nil || !strings.Contains(err.Error(), "That router isn't reachable any more.") {
		t.Errorf("no reachable routers should also refuse undo, got %v", err)
	}
}

func TestFixPreservesAndRestoresRemoteHost(t *testing.T) {
	gw := cameraGateway()
	gw.mappings[0].RemoteHost = "203.0.113.5"
	m := &Manager{
		Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} },
		Probe:    &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}},
	}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.RemoteHost != "203.0.113.5" {
		t.Errorf("action RemoteHost = %q, want 203.0.113.5", action.RemoteHost)
	}
	if len(gw.deletedRemote) != 1 || gw.deletedRemote[0] != "203.0.113.5" {
		t.Errorf("delete RemoteHost calls = %v", gw.deletedRemote)
	}
	if _, err := m.Undo(context.Background(), &res, action.ID); err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	if len(gw.added) != 1 || gw.added[0].RemoteHost != "203.0.113.5" {
		t.Fatalf("undo did not restore RemoteHost: %+v", gw.added)
	}
}

func TestSimulatedFixAndUndo(t *testing.T) {
	s := &Simulated{Now: func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }}
	res := cameraResult()
	action, err := s.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionFixed || !action.Verified || action.Title != "Closed Camera stream" {
		t.Errorf("unexpected simulated action: %+v", action)
	}
	if len(s.History()) != 1 {
		t.Errorf("history = %+v", s.History())
	}
	undone, err := s.Undo(context.Background(), &res, action.ID)
	if err != nil || undone.Status != model.ActionUndone || undone.Title != "Put back Camera stream" {
		t.Errorf("unexpected simulated undo: %+v %v", undone, err)
	}
	if _, err := s.Fix(context.Background(), &res, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
	direct := model.Result{Exposures: []model.Exposure{{ID: "d", Title: "X", Fixable: false}}}
	if _, err := s.Fix(context.Background(), &direct, "d"); !errors.Is(err, ErrNotFixable) {
		t.Errorf("want ErrNotFixable, got %v", err)
	}
	if _, err := s.Undo(context.Background(), &res, "missing"); !errors.Is(err, ErrActionNotFound) {
		t.Errorf("want ErrActionNotFound, got %v", err)
	}
	if _, err := s.Undo(context.Background(), &res, action.ID); !errors.Is(err, ErrNotUndoable) {
		t.Errorf("want ErrNotUndoable, got %v", err)
	}
}

func TestStoreListOrderAndErrors(t *testing.T) {
	store := NewMemoryStore()
	t1 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	a := model.Action{ID: "a1", Status: model.ActionFixed, At: t1}
	b := model.Action{ID: "a2", Status: model.ActionFixed, At: t1.Add(time.Minute)}
	if err := store.Append(a); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(b); err != nil {
		t.Fatal(err)
	}
	list := store.List()
	if len(list) != 2 || list[0].ID != "a2" || list[1].ID != "a1" {
		t.Errorf("list should be newest first: %+v", list)
	}
	// Updating an older action with a newer time moves it to the top.
	a.Status = model.ActionUndone
	a.At = t1.Add(2 * time.Minute)
	if err := store.Update(a); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Find("a1"); got.Status != model.ActionUndone {
		t.Errorf("update failed: %+v", got)
	}
	if list = store.List(); list[0].ID != "a1" || list[1].ID != "a2" {
		t.Errorf("list should follow At time, newest first: %+v", list)
	}
	// Zero-time actions fall back to insertion order, newest first.
	zero := NewMemoryStore()
	_ = zero.Append(model.Action{ID: "z1"})
	_ = zero.Append(model.Action{ID: "z2"})
	if zl := zero.List(); zl[0].ID != "z2" || zl[1].ID != "z1" {
		t.Errorf("zero-time actions should be newest-inserted first: %+v", zl)
	}
	if err := store.Update(model.Action{ID: "missing"}); !errors.Is(err, ErrActionNotFound) {
		t.Errorf("want ErrActionNotFound, got %v", err)
	}
	bad, err := NewStore(filepath.Join(t.TempDir(), "history.json"))
	if err != nil || bad == nil {
		t.Errorf("missing history file should load empty: %v", err)
	}
}

func TestShortName(t *testing.T) {
	cases := map[string]string{
		"Camera stream can be seen from the internet":      "Camera stream",
		"AI server (Ollama) may be seen from the internet": "AI server (Ollama)",
		"Something else": "Something else",
		"":               "this opening",
	}
	for in, want := range cases {
		if got := shortName(model.Exposure{Title: in}); got != want {
			t.Errorf("shortName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUndoAllowedWhenDeletedEvenIfStillOpen(t *testing.T) {
	gw := cameraGateway()
	pr := &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: true}}}
	m := &Manager{Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} }, Probe: pr}
	res := cameraResult()
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != model.ActionFailed || !action.Deleted {
		t.Fatalf("expected failed-after-delete action, got %+v", action)
	}
	undone, err := m.Undo(context.Background(), &res, action.ID)
	if err != nil {
		t.Fatalf("undo should succeed when Deleted=true: %v", err)
	}
	if undone.Status != model.ActionUndone || undone.Deleted {
		t.Fatalf("expected undone with Deleted=false, got %+v", undone)
	}
	if _, err := m.Undo(context.Background(), &res, action.ID); !errors.Is(err, ErrNotUndoable) {
		t.Errorf("second undo must return ErrNotUndoable, got %v", err)
	}
}

func TestFixDisambiguatesByRemoteHost(t *testing.T) {
	gw := &fakeGateway{
		name: "Home Router",
		mappings: []audit.PortMapping{
			{ExternalPort: 554, Protocol: "tcp", InternalPort: 554, InternalClient: "192.168.1.31", RemoteHost: "198.51.100.1", Description: "cam-a", Enabled: true},
			{ExternalPort: 554, Protocol: "tcp", InternalPort: 554, InternalClient: "192.168.1.31", RemoteHost: "203.0.113.5", Description: "cam-b", Enabled: true},
		},
	}
	m := &Manager{
		Gateways: func(ctx context.Context) []audit.Gateway { return []audit.Gateway{gw} },
		Probe:    &fakeProbe{res: probe.Result{ClientIP: "203.0.113.10", Open: map[int]bool{554: false}}},
	}
	res := cameraResult()
	res.Exposures[0].RemoteHost = "203.0.113.5"
	action, err := m.Fix(context.Background(), &res, "exp-tcp-554")
	if err != nil {
		t.Fatal(err)
	}
	if action.RemoteHost != "203.0.113.5" || action.Description != "cam-b" {
		t.Fatalf("fixed wrong mapping: %+v", action)
	}
	if len(gw.deletedRemote) != 1 || gw.deletedRemote[0] != "203.0.113.5" {
		t.Fatalf("deleted wrong remote host: %v", gw.deletedRemote)
	}
}
