package audit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"guardian/internal/model"
	"guardian/internal/probe"
)

// Prober checks which ports on the caller's public address answer from the
// internet.
type Prober interface {
	Check(ctx context.Context, ports []int) (probe.Result, error)
}

// Options configures one audit pass.
type Options struct {
	Gateways []Gateway
	Probe    Prober
	Now      func() time.Time
}

type mappingRef struct {
	gw Gateway
	m  PortMapping
}

// Audit adds exposure verdicts to a completed discovery result.
//
// A problem card is only marked "confirmed" when the outside probe actually
// reached the port; when the probe is not configured or failed, router
// port-forwards are reported as "suspected" with cautious wording.
func Audit(ctx context.Context, res *model.Result, opts Options) {
	if res == nil {
		return
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	devByIP := map[string]*model.Device{}
	for i := range res.Devices {
		devByIP[res.Devices[i].IP] = &res.Devices[i]
	}

	var mappings []mappingRef
	for _, gw := range opts.Gateways {
		if gw == nil {
			continue
		}
		ms, err := gw.Mappings(ctx)
		if err != nil {
			continue
		}
		for _, m := range ms {
			if m.Enabled {
				mappings = append(mappings, mappingRef{gw: gw, m: m})
			}
		}
	}

	// Candidate ports: external ports from router mappings first (they are
	// known exposures), then the ports of risky/AI services found on the LAN
	// (catches DMZ hosts and manual forwards). Capped at the probe limit.
	mappedSet := map[int]bool{}
	for _, ref := range mappings {
		if validPort(ref.m.ExternalPort) {
			mappedSet[ref.m.ExternalPort] = true
		}
	}
	serviceSet := map[int]bool{}
	for _, d := range res.Devices {
		for _, svc := range d.Services {
			if (svc.Category == model.CategoryRisky || svc.Category == model.CategoryAI) && validPort(svc.Port) && !mappedSet[svc.Port] {
				serviceSet[svc.Port] = true
			}
		}
	}
	var mappedPorts, servicePorts []int
	for p := range mappedSet {
		mappedPorts = append(mappedPorts, p)
	}
	for p := range serviceSet {
		servicePorts = append(servicePorts, p)
	}
	sort.Ints(mappedPorts)
	sort.Ints(servicePorts)
	ports := append(mappedPorts, servicePorts...)
	truncatedPorts := 0
	if len(ports) > probe.MaxPorts {
		truncatedPorts = len(ports) - probe.MaxPorts
		ports = ports[:probe.MaxPorts]
	}

	check := model.ExternalCheck{Status: model.CheckNotConfigured}
	open := map[int]bool{}
	probed := map[int]bool{}
	probeChecked := false
	probeEnabled := opts.Probe != nil
	if e, ok := opts.Probe.(interface{ Enabled() bool }); ok {
		probeEnabled = e.Enabled()
	}
	if probeEnabled && len(ports) == 0 {
		check = model.ExternalCheck{
			Status:    model.CheckChecked,
			CheckedAt: now().UTC().Format(time.RFC3339),
		}
	}
	if probeEnabled && len(ports) > 0 {
		pr, err := opts.Probe.Check(ctx, ports)
		if errors.Is(err, probe.ErrNotConfigured) {
			check = model.ExternalCheck{Status: model.CheckNotConfigured}
		} else if err != nil {
			check = model.ExternalCheck{
				Status:       model.CheckError,
				CheckedPorts: ports,
				CheckedAt:    now().UTC().Format(time.RFC3339),
			}
		} else {
			probeChecked = true
			open = pr.Open
			for _, p := range ports {
				if _, ok := pr.Open[p]; ok {
					probed[p] = true
				}
			}
			check = model.ExternalCheck{
				Status:       model.CheckChecked,
				PublicIP:     pr.ClientIP,
				CheckedPorts: ports,
				CheckedAt:    now().UTC().Format(time.RFC3339),
			}
			if pr.ClientIP != "" {
				res.Network.PublicIP = pr.ClientIP
			}
			for _, gw := range opts.Gateways {
				if gw == nil {
					continue
				}
				if ext, err := gw.ExternalIP(ctx); err == nil && ext != "" && pr.ClientIP != "" && ext != pr.ClientIP {
					check.Note = "Your internet provider shares your address (or a VPN is on), so the outside check may not match your router."
					break
				}
			}
			if truncatedPorts > 0 {
				truncNote := fmt.Sprintf("Only the first %d ports were checked from outside (%d more skipped).", probe.MaxPorts, truncatedPorts)
				if check.Note != "" {
					check.Note += " " + truncNote
				} else {
					check.Note = truncNote
				}
			}
		}
	}

	exposures := buildExposures(res, devByIP, mappings, probeChecked, probed, open)
	res.Exposures = exposures
	res.ExternalCheck = check
	res.Summary.ExposureCount = len(exposures)
	if res.Exposures == nil {
		res.Exposures = []model.Exposure{}
	}
}

func buildExposures(res *model.Result, devByIP map[string]*model.Device, mappings []mappingRef, probeChecked bool, probed map[int]bool, open map[int]bool) []model.Exposure {
	var out []model.Exposure
	coveredInternal := map[string]bool{}

	for _, ref := range mappings {
		m := ref.m
		if !validPort(m.ExternalPort) || !validPort(m.InternalPort) {
			continue
		}
		// The outside probe is TCP-only, so its answer can only confirm or
		// clear a TCP mapping. UDP mappings are never dropped because a TCP
		// check failed, and are never marked confirmed by a TCP-only probe.
		tcp := strings.EqualFold(m.Protocol, "tcp")
		// The router is configured to forward the port and the outside probe
		// actually checked it and could not reach it: not an exposure now.
		// A port that was never checked (over the probe cap, or missing from
		// the probe response) stays a cautious "suspected" card.
		if tcp && probeChecked && probed[m.ExternalPort] && !open[m.ExternalPort] {
			continue
		}
		status := model.ExposureSuspected
		if tcp && probeChecked && open[m.ExternalPort] {
			status = model.ExposureConfirmed
		}

		dev := devByIP[m.InternalClient]
		var svc *model.Service
		if dev != nil {
			for i := range dev.Services {
				s := &dev.Services[i]
				sProto := s.Protocol
				if sProto == "" {
					sProto = "tcp"
				}
				if s.Port == m.InternalPort && strings.EqualFold(sProto, m.Protocol) {
					svc = s
					break
				}
			}
		}
		devName := "Unknown device"
		if dev != nil {
			devName = dev.Name
		}

		subject := "Something on your network"
		if svc != nil {
			subject = exposureSubject(svc)
		} else if dev != nil && dev.Name != "" && dev.Name != "Unknown device" {
			subject = "Something on " + dev.Name
		}
		title := subject + " can be seen from the internet"
		if status == model.ExposureSuspected {
			title = subject + " may be seen from the internet"
		}
		why := exposureWhy(svc, status)
		evidence := "Your router shares this port and it answered from the internet"
		if status == model.ExposureSuspected {
			evidence = "Your router is set to share this port with the internet"
		}
		severity := model.RiskMedium
		if svc != nil {
			severity = svc.Risk
		}
		tech := model.TechInfo{Extra: map[string]string{
			"External port":  fmt.Sprintf("%d/%s", m.ExternalPort, strings.ToLower(m.Protocol)),
			"Inside address": fmt.Sprintf("%s:%d", m.InternalClient, m.InternalPort),
			"Router":         ref.gw.Name(),
		}}
		serviceName := ""
		plainService := ""
		if svc != nil {
			serviceName = svc.Name
			plainService = svc.PlainTitle
			tech.Banner = svc.Tech.Banner
			tech.Path = svc.Tech.Path
		}
		expID := fmt.Sprintf("exp-%s-%d", strings.ToLower(m.Protocol), m.ExternalPort)
		if m.RemoteHost != "" {
			expID += "-" + strings.ReplaceAll(m.RemoteHost, ".", "-")
		}
		out = append(out, model.Exposure{
			ID:           expID,
			Title:        title,
			Why:          why,
			Severity:     severity,
			Status:       status,
			DeviceName:   devName,
			DeviceIP:     m.InternalClient,
			ServiceName:  serviceName,
			PlainService: plainService,
			InternalPort: m.InternalPort,
			ExternalPort: m.ExternalPort,
			Protocol:     strings.ToLower(m.Protocol),
			RemoteHost:   m.RemoteHost,
			Evidence:     evidence,
			Tech:         tech,
			Fixable:      true,
			Steps:        manualSteps(subject, m.ExternalPort, false),
		})
		coveredInternal[m.InternalClient+":"+fmt.Sprint(m.InternalPort)+":"+strings.ToLower(m.Protocol)] = true
	}

	// Direct exposure (DMZ host, manual forward, or a port opened outside
	// UPnP): only reported when the outside probe actually reached the port.
	// Emit at most one direct finding per external port so multiple LAN devices
	// listening on the same port are not all falsely attributed as WAN-exposed.
	if probeChecked {
		type candidate struct {
			dev model.Device
			svc model.Service
		}
		byPort := map[int][]candidate{}
		var portOrder []int
		for _, d := range res.Devices {
			for _, svc := range d.Services {
				if svc.Category != model.CategoryAI && svc.Category != model.CategoryRisky {
					continue
				}
				sProto := strings.ToLower(svc.Protocol)
				if sProto == "" {
					sProto = "tcp"
				}
				if sProto != "tcp" || !open[svc.Port] || coveredInternal[d.IP+":"+fmt.Sprint(svc.Port)+":tcp"] {
					continue
				}
				if _, seen := byPort[svc.Port]; !seen {
					portOrder = append(portOrder, svc.Port)
				}
				byPort[svc.Port] = append(byPort[svc.Port], candidate{dev: d, svc: svc})
			}
		}
		for _, port := range portOrder {
			cands := byPort[port]
			// Prefer the router itself if it runs the service on that port.
			primary := cands[0]
			for _, c := range cands {
				if c.dev.Kind == "router" {
					primary = c
					break
				}
			}
			d, svc := primary.dev, primary.svc
			directSubject := exposureSubject(&svc)
			tech := model.TechInfo{
				Banner: svc.Tech.Banner,
				Path:   svc.Tech.Path,
			}
			if len(cands) > 1 {
				var others []string
				for _, c := range cands {
					if c.dev.IP != d.IP {
						others = append(others, c.dev.IP)
					}
				}
				tech.Extra = map[string]string{
					"Other devices with this port": strings.Join(others, ", "),
				}
			}
			out = append(out, model.Exposure{
				ID:           fmt.Sprintf("exp-direct-%s-%d", strings.ReplaceAll(d.IP, ".", "-"), svc.Port),
				Title:        directSubject + " can be seen from the internet",
				Why:          svc.Why,
				Severity:     svc.Risk,
				Status:       model.ExposureConfirmed,
				DeviceName:   d.Name,
				DeviceIP:     d.IP,
				ServiceName:  svc.Name,
				PlainService: svc.PlainTitle,
				InternalPort: svc.Port,
				ExternalPort: svc.Port,
				Protocol:     "tcp",
				Evidence:     "It answered from the internet",
				Tech:         tech,
				Fixable:      false,
				Steps:        directSteps(&svc, directSubject, svc.Port),
			})
		}
	}

	SortExposures(out)
	if out == nil {
		out = []model.Exposure{}
	}
	return out
}

// SortExposures orders findings by severity (high first), then title.
func SortExposures(list []model.Exposure) {
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := severityRank(list[i].Severity), severityRank(list[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return list[i].Title < list[j].Title
	})
}

// manualSteps gives plain-language instructions for closing an exposure by
// hand (used as the primary path for non-fixable findings and as a fallback).
func manualSteps(subject string, port int, direct bool) []string {
	if direct {
		return directSteps(nil, subject, port)
	}
	return []string{
		routerOpenStep(),
		routerCloseStep(port, ""),
		"Come back to Guardian and press Check again.",
	}
}

// directSteps gives service-aware instructions for a direct exposure (DMZ
// host, manual forward or router service). Guardian never changes these
// settings automatically.
func directSteps(svc *model.Service, subject string, port int) []string {
	return []string{
		directDeviceStep(svc, subject),
		routerOpenStep(),
		routerCloseStep(port, directLabel(svc)),
		"Come back to Guardian and choose I closed it, check again.",
	}
}

func directLabel(svc *model.Service) string {
	if svc == nil {
		return ""
	}
	switch {
	case strings.Contains(strings.ToLower(svc.Name), "ftp"):
		return "FTP"
	case strings.Contains(strings.ToLower(svc.Name), "telnet"):
		return "Telnet"
	case strings.Contains(strings.ToLower(svc.Name), "rtsp") || strings.Contains(strings.ToLower(svc.Name), "camera"):
		return "RTSP"
	case strings.Contains(strings.ToLower(svc.Name), "smb"):
		return "SMB"
	default:
		return ""
	}
}

func directDeviceStep(svc *model.Service, subject string) string {
	name := ""
	if svc != nil {
		name = strings.ToLower(svc.Name)
	}
	switch {
	case strings.Contains(name, "ftp"):
		return "Turn off FTP file sharing on the device that runs it. Look for FTP Server, File Sharing or FTP in the device's settings."
	case strings.Contains(name, "telnet"):
		return "Turn off Telnet remote login on the device. Look for Remote Management, Telnet or Remote Login in the device's settings."
	case strings.Contains(name, "rtsp") || strings.Contains(name, "camera"):
		return "Turn off the camera's stream sharing on the device. Look for RTSP, Live Stream or Camera Sharing in the camera's app or settings."
	case strings.Contains(name, "smb"):
		return "Turn off SMB file sharing on the device. On Windows, look under Advanced sharing settings; on a NAS, look under File Services or SMB."
	case strings.Contains(name, "admin"):
		return "Turn off remote admin access on the device. Look for Remote Management, Web Access or Admin from the internet in its settings."
	default:
		return "Stop " + subject + ", or set it so it only answers on this computer."
	}
}

func routerOpenStep() string {
	return "Open your router's settings page in a browser. The address is usually printed on the router."
}

func routerCloseStep(port int, label string) string {
	portText := fmt.Sprintf("port %d", port)
	if label != "" {
		portText += " (" + label + ")"
	}
	return "Turn off DMZ Host, then in Port Forwarding or Virtual Servers remove any rule for " + portText + "."
}

func exposureWhy(svc *model.Service, status string) string {
	if svc != nil {
		if status == model.ExposureSuspected {
			return svc.Why + " Your router is set to share it with the internet, but we couldn't check from outside yet."
		}
		return svc.Why
	}
	if status == model.ExposureSuspected {
		return "Your router is set to share this with the internet. We couldn't double-check from outside yet."
	}
	return "An app on this device is open to the internet through your router."
}

func exposureSubject(svc *model.Service) string {
	switch svc.Name {
	case "RTSP camera":
		return "Camera stream"
	case "Ollama":
		return "AI server (Ollama)"
	case "Open WebUI":
		return "AI chat server (Open WebUI)"
	case "LiteLLM":
		return "AI gateway (LiteLLM)"
	case "Jupyter":
		return "Notebook server (Jupyter)"
	case "ComfyUI":
		return "AI image server (ComfyUI)"
	case "OpenClaw":
		return "AI agent gateway (OpenClaw)"
	case "Device admin page":
		return "Device control page"
	default:
		if svc.PlainTitle != "" {
			return svc.PlainTitle
		}
		return "Something on your network"
	}
}

func severityRank(sev string) int {
	switch sev {
	case model.RiskHigh:
		return 0
	case model.RiskMedium:
		return 1
	default:
		return 2
	}
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }
