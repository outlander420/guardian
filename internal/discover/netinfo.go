package discover

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// NetInfo describes the network this machine is attached to.
type NetInfo struct {
	Interface string
	LocalIP   string
	Subnet    string // local interface address in CIDR form, e.g. 192.168.1.24/24
	Gateway   string
}

// SelfInfo reports the current machine's network attachment.
type SelfInfo interface {
	Current() (NetInfo, error)
}

// SystemSelfInfo reads real interfaces and the default gateway.
type SystemSelfInfo struct {
	GOOS string
}

// Current finds the active local IPv4 interface (preferring the interface that
// owns the default route, then non-virtual RFC 1918 interfaces) and the default
// gateway.
func (s SystemSelfInfo) Current() (NetInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return NetInfo{}, err
	}
	preferredIP := defaultRouteIP()
	goos := s.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	type candidate struct {
		info  NetInfo
		score int
	}
	var best *candidate
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !IsLocalIP(ip4) {
				continue
			}
			score := 0
			if !isVirtualInterface(iface.Name) {
				score += 100
			}
			if ip4.IsPrivate() {
				score += 40
			}
			if preferredIP != nil && ip4.Equal(preferredIP) {
				score += 20
			}
			if best == nil || score > best.score {
				best = &candidate{
					info: NetInfo{
						Interface: iface.Name,
						LocalIP:   ip4.String(),
						Subnet:    ipNet.String(),
					},
					score: score,
				}
			}
		}
	}
	if best == nil {
		return NetInfo{}, errors.New("no local network interface found")
	}
	best.info.Gateway = detectGateway(goos, best.info.Interface)
	return best.info, nil
}

// defaultRouteIP asks the OS routing table which local IPv4 address would be
// used to reach the internet. UDP dial does not transmit any packet.
func defaultRouteIP() net.IP {
	conn, err := net.DialTimeout("udp4", "1.1.1.1:80", 200*time.Millisecond)
	if err != nil {
		return nil
	}
	defer conn.Close()
	if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return addr.IP.To4()
	}
	return nil
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range []string{
		"docker", "br-", "veth", "virbr", "utun", "tailscale",
		"wg", "tun", "tap", "wsl", "vboxnet", "vmnet", "vethernet", "cni", "flannel",
	} {
		if strings.HasPrefix(lower, prefix) || strings.Contains(lower, "vethernet") || strings.Contains(lower, "virtual") {
			return true
		}
	}
	return false
}

// inLocalSubnet reports whether raw is inside the active interface's subnet.
// When the subnet is unknown only the machine's own address is allowed.
func inLocalSubnet(info NetInfo, raw string) bool {
	if raw == info.LocalIP {
		return true
	}
	if info.Subnet == "" {
		return false
	}
	_, network, err := net.ParseCIDR(info.Subnet)
	if err != nil {
		return false
	}
	ip := net.ParseIP(raw)
	return ip != nil && network.Contains(ip)
}

// IsLocalIP reports whether ip is a private or link-local address that is
// safe to probe on the user's own network. Public IPs are never probed.
func IsLocalIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// IsLocalIPString is the string form used by the scanner safety checks.
func IsLocalIPString(raw string) bool {
	return IsLocalIP(net.ParseIP(strings.TrimSpace(raw)))
}

func detectGateway(goos, iface string) string {
	switch goos {
	case "linux":
		return linuxGateway(iface)
	case "darwin":
		return darwinGateway()
	case "windows":
		return windowsGateway()
	default:
		return ""
	}
}

func windowsGateway() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "route", "print", "-4", "0.0.0.0")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return ParseWindowsDefaultGateway(string(out))
}

// ParseWindowsDefaultGateway extracts the lowest-metric IPv4 default gateway
// from `route print -4 0.0.0.0` output.
func ParseWindowsDefaultGateway(output string) string {
	bestGW := ""
	bestMetric := int(^uint(0) >> 1)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		// 0.0.0.0   0.0.0.0   192.168.1.1   192.168.1.24   25
		if len(fields) < 5 || fields[0] != "0.0.0.0" || fields[1] != "0.0.0.0" {
			continue
		}
		gw := fields[2]
		if !validIPv4(gw) || !IsLocalIPString(gw) {
			continue
		}
		metric, err := strconv.Atoi(fields[4])
		if err != nil {
			metric = bestMetric - 1
		}
		if bestGW == "" || metric < bestMetric {
			bestGW = gw
			bestMetric = metric
		}
	}
	return bestGW
}

func linuxGateway(iface string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ip", "route", "show", "default").Output()
	if err != nil {
		return ""
	}
	return ParseLinuxDefaultGateway(string(out), iface)
}

// ParseLinuxDefaultGateway extracts the gateway IP from `ip route show default`,
// preferring routes on iface and lowest metric.
func ParseLinuxDefaultGateway(output, iface string) string {
	bestGW := ""
	bestMetric := int(^uint(0) >> 1)
	matchedIface := false
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		var gw, dev string
		metric := 0
		for i := 0; i < len(fields)-1; i++ {
			switch fields[i] {
			case "via":
				if validIPv4(fields[i+1]) {
					gw = fields[i+1]
				}
			case "dev":
				dev = fields[i+1]
			case "metric":
				if m, err := strconv.Atoi(fields[i+1]); err == nil {
					metric = m
				}
			}
		}
		if gw == "" {
			continue
		}
		isIface := iface != "" && dev == iface
		if matchedIface && !isIface {
			continue
		}
		if bestGW == "" || (isIface && !matchedIface) || metric < bestMetric {
			bestGW = gw
			bestMetric = metric
			matchedIface = isIface
		}
	}
	return bestGW
}

func darwinGateway() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "route", "-n", "get", "default").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "gateway:") {
			gw := strings.TrimSpace(strings.TrimPrefix(line, "gateway:"))
			if validIPv4(gw) {
				return gw
			}
		}
	}
	return ""
}
