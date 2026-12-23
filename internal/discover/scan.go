package discover

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"guardian/internal/model"
)

// Scanner performs a full discovery pass on the local network.
type Scanner struct {
	Net           SelfInfo
	Neighbors     NeighborSource
	Prober        Prober
	Warm          func(ctx context.Context, info NetInfo)
	OpenClawPorts []int
	Concurrency   int
	Now           func() time.Time
}

func (s *Scanner) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Scanner) concurrency() int {
	if s.Concurrency > 0 {
		return s.Concurrency
	}
	return 8
}

// ScanSteps is the total number of progress steps in a full scan (the last
// step, the outside check, is emitted by the audit pipeline).
const ScanSteps = 5

func emit(onProgress func(model.Progress), step int, label string) {
	if onProgress != nil {
		onProgress(model.Progress{Step: step, Total: ScanSteps, Label: label})
	}
}

// Scan runs the four-step discovery and returns a plain-language result.
func (s *Scanner) Scan(ctx context.Context, onProgress func(model.Progress)) (model.Result, error) {
	start := s.now()

	emit(onProgress, 1, "Looking at your Wi-Fi…")
	netInfo, err := s.Net.Current()
	if err != nil {
		return model.Result{}, fmt.Errorf("read local network: %w", err)
	}
	if netInfo.LocalIP == "" {
		return model.Result{}, fmt.Errorf("no local network address found")
	}

	if s.Warm != nil {
		s.Warm(ctx, netInfo)
		if err := ctx.Err(); err != nil {
			return model.Result{}, err
		}
	}

	// Step 2: build the device list from self, gateway and the neighbour table.
	type deviceSeed struct {
		ip, mac string
		self    bool
		gateway bool
	}
	seeds := map[string]*deviceSeed{}
	add := func(ip, mac string, self, gateway bool) {
		ip = strings.TrimSpace(ip)
		if !IsLocalIPString(ip) || !inLocalSubnet(netInfo, ip) {
			return
		}
		if existing, ok := seeds[ip]; ok {
			if existing.mac == "" && mac != "" {
				existing.mac = mac
			}
			existing.self = existing.self || self
			existing.gateway = existing.gateway || gateway
			return
		}
		seeds[ip] = &deviceSeed{ip: ip, mac: mac, self: self, gateway: gateway}
	}
	add(netInfo.LocalIP, "", true, false)
	if netInfo.Gateway != "" {
		add(netInfo.Gateway, "", false, true)
	}
	if s.Neighbors != nil {
		if neighbors, nerr := s.Neighbors.Entries(); nerr == nil {
			for _, n := range neighbors {
				add(n.IP, n.MAC, n.IP == netInfo.LocalIP, n.IP == netInfo.Gateway)
			}
		}
	}

	ips := make([]string, 0, len(seeds))
	for ip := range seeds {
		ips = append(ips, ip)
	}
	sort.Slice(ips, func(i, j int) bool { return ipLess(ips[i], ips[j]) })

	devices := make([]model.Device, 0, len(ips))
	for _, ip := range ips {
		seed := seeds[ip]
		d := model.Device{
			ID:       "dev-" + strings.ReplaceAll(ip, ".", "-"),
			IP:       ip,
			MAC:      seed.mac,
			Vendor:   LookupVendor(seed.mac),
			IsSelf:   seed.self,
			Services: []model.Service{},
		}
		devices = append(devices, d)
	}
	emit(onProgress, 2, fmt.Sprintf("Found %d devices…", len(devices)))

	// Step 3: probe non-AI services. Step 4: probe AI services.
	specs := BuildSpecs(s.OpenClawPorts)
	var nonAI, ai []ServiceSpec
	for _, spec := range specs {
		if spec.Category == model.CategoryAI {
			ai = append(ai, spec)
		} else {
			nonAI = append(nonAI, spec)
		}
	}

	emit(onProgress, 3, "Checking what's running on them…")
	nonAIMatches := s.runProbes(ctx, devices, nonAI)
	if err := ctx.Err(); err != nil {
		return model.Result{}, err
	}
	emit(onProgress, 4, "Checking for AI servers…")
	aiMatches := s.runProbes(ctx, devices, ai)
	if err := ctx.Err(); err != nil {
		return model.Result{}, err
	}

	for i := range devices {
		byPort := map[int]model.Service{}
		for _, svc := range nonAIMatches[devices[i].IP] {
			byPort[svc.Port] = svc
		}
		for _, svc := range aiMatches[devices[i].IP] {
			// A specific AI fingerprint wins over a generic page check on the same port.
			byPort[svc.Port] = svc
		}
		ports := make([]int, 0, len(byPort))
		for p := range byPort {
			ports = append(ports, p)
		}
		sort.Ints(ports)
		services := make([]model.Service, 0, len(ports))
		for _, p := range ports {
			services = append(services, byPort[p])
		}
		sort.SliceStable(services, func(a, b int) bool {
			return categoryRank(services[a].Category) < categoryRank(services[b].Category)
		})
		devices[i].Services = services
	}

	// Friendly names and kinds, applied after services are known.
	for i := range devices {
		d := &devices[i]
		seed := seeds[d.IP]
		hasCamera := false
		for _, svc := range d.Services {
			if svc.Name == "RTSP camera" {
				hasCamera = true
				break
			}
		}
		switch {
		case d.IsSelf:
			d.Name, d.Kind = "This computer", "computer"
		case seed != nil && seed.gateway:
			d.Name, d.Kind = "Router", "router"
		case hasCamera:
			d.Name, d.Kind = "Camera", "camera"
		default:
			d.Name, d.Kind = "Unknown device", "unknown"
		}
	}

	result := model.Result{
		ScannedAt:  start.UTC(),
		DurationMS: s.now().Sub(start).Milliseconds(),
		Network: model.Network{
			Interface: netInfo.Interface,
			LocalIP:   netInfo.LocalIP,
			Gateway:   netInfo.Gateway,
		},
		Devices: devices,
	}
	model.Normalize(&result)
	return result, nil
}

// runProbes checks each device against the given specs with bounded concurrency.
func (s *Scanner) runProbes(ctx context.Context, devices []model.Device, specs []ServiceSpec) map[string][]model.Service {
	byPort := map[int][]ServiceSpec{}
	portSet := map[int]bool{}
	for _, spec := range specs {
		byPort[spec.Port] = append(byPort[spec.Port], spec)
		portSet[spec.Port] = true
	}
	ports := make([]int, 0, len(portSet))
	for p := range portSet {
		ports = append(ports, p)
	}
	sort.Ints(ports)

	var mu sync.Mutex
	matches := map[string][]model.Service{}
	sem := make(chan struct{}, s.concurrency())
	var wg sync.WaitGroup

	for _, dev := range devices {
		if !IsLocalIPString(dev.IP) {
			continue
		}
		for _, port := range ports {
			select {
			case <-ctx.Done():
				wg.Wait()
				return matches
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(ip string, port int) {
				defer wg.Done()
				defer func() { <-sem }()
				for _, spec := range byPort[port] {
					evidence, tech, ok := spec.Detect(ctx, s.Prober, ip, port)
					if !ok {
						continue
					}
					svc := model.Service{
						Port:       port,
						Protocol:   "tcp",
						Name:       spec.Name,
						PlainTitle: spec.PlainTitle,
						Category:   spec.Category,
						Why:        spec.Why,
						Risk:       spec.Risk,
						Evidence:   evidence,
						Tech:       tech,
					}
					mu.Lock()
					matches[ip] = append(matches[ip], svc)
					mu.Unlock()
					return
				}
			}(dev.IP, port)
		}
	}
	wg.Wait()
	return matches
}

func categoryRank(category string) int {
	switch category {
	case model.CategoryAI:
		return 0
	case model.CategoryRisky:
		return 1
	default:
		return 2
	}
}

// ipLess orders IPv4 addresses numerically.
func ipLess(a, b string) bool {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	if len(pa) != 4 || len(pb) != 4 {
		return a < b
	}
	for i := 0; i < 4; i++ {
		if len(pa[i]) != len(pb[i]) {
			return len(pa[i]) < len(pb[i])
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return a < b
}
