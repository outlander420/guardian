package discover

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Neighbor is one entry from the operating system's neighbour table.
type Neighbor struct {
	IP  string
	MAC string
}

// NeighborSource returns devices the OS already knows about on the LAN.
type NeighborSource interface {
	Entries() ([]Neighbor, error)
}

// SystemNeighborSource shells out to the OS neighbour table command.
type SystemNeighborSource struct {
	GOOS string
}

// Entries runs the platform command with a short timeout.
func (s SystemNeighborSource) Entries() ([]Neighbor, error) {
	goos := s.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var out []byte
	var err error
	switch goos {
	case "linux":
		out, err = exec.CommandContext(ctx, "ip", "neigh", "show").Output()
		if err != nil {
			// Older systems may not have iproute2's `ip`; fall back to arp.
			out, err = exec.CommandContext(ctx, "arp", "-an").Output()
			if err != nil {
				return nil, err
			}
			return ParseARPAn(string(out)), nil
		}
		return ParseIPNeigh(string(out)), nil
	case "darwin":
		out, err = exec.CommandContext(ctx, "arp", "-an").Output()
		if err != nil {
			return nil, err
		}
		return ParseARPAn(string(out)), nil
	case "windows":
		cmd := exec.CommandContext(ctx, "arp", "-a")
		hideCmdWindow(cmd)
		out, err = cmd.Output()
		if err != nil {
			return nil, err
		}
		return ParseARPAWindows(string(out)), nil
	default:
		return nil, errors.New("unsupported operating system")
	}
}

// normalizeMAC lowercases, zero-pads and converts dashes to colons.
// Returns "" for invalid, multicast, broadcast and all-zero addresses.
func normalizeMAC(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ':' || r == '-' })
	if len(parts) != 6 {
		return ""
	}
	for i, part := range parts {
		if len(part) == 0 || len(part) > 2 {
			return ""
		}
		for _, c := range part {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return ""
			}
		}
		if len(part) == 1 {
			parts[i] = "0" + part
		}
	}
	mac := strings.Join(parts, ":")
	if mac == "ff:ff:ff:ff:ff:ff" || mac == "00:00:00:00:00:00" {
		return ""
	}
	// Multicast bit (least significant bit of the first octet) covers
	// 01:00:5e:xx (IPv4 multicast) and 33:33:xx (IPv6 multicast).
	if first, err := strconv.ParseUint(parts[0], 16, 8); err != nil || first&1 == 1 {
		return ""
	}
	return mac
}

// plausibleHostIPv4 rejects multicast, reserved and broadcast ranges.
func plausibleHostIPv4(s string) bool {
	if !validIPv4(s) {
		return false
	}
	first := 0
	for _, c := range strings.Split(s, ".")[0] {
		first = first*10 + int(c-'0')
	}
	return first >= 1 && first <= 223 && first != 127
}

func validIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 {
			return false
		}
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
			n = n*10 + int(c-'0')
		}
		if n > 255 {
			return false
		}
	}
	return true
}

// ParseIPNeigh parses `ip neigh show` output (Linux).
func ParseIPNeigh(output string) []Neighbor {
	var out []Neighbor
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !plausibleHostIPv4(fields[0]) {
			continue
		}
		state := strings.ToUpper(fields[len(fields)-1])
		if state == "FAILED" || state == "INCOMPLETE" {
			continue
		}
		mac := ""
		for i := 0; i < len(fields)-1; i++ {
			if fields[i] == "lladdr" {
				mac = normalizeMAC(fields[i+1])
				break
			}
		}
		if mac == "" || seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		out = append(out, Neighbor{IP: fields[0], MAC: mac})
	}
	return out
}

// ParseARPAn parses macOS `arp -an` output.
func ParseARPAn(output string) []Neighbor {
	var out []Neighbor
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		// ? (192.168.1.1) at aa:bb:cc:dd:ee:ff on en0 ifscope [ethernet]
		open := strings.Index(line, "(")
		closeIdx := strings.Index(line, ")")
		if open < 0 || closeIdx < open {
			continue
		}
		ip := strings.TrimSpace(line[open+1 : closeIdx])
		if !plausibleHostIPv4(ip) || seen[ip] {
			continue
		}
		rest := line[closeIdx+1:]
		at := strings.Index(rest, " at ")
		if at < 0 {
			continue
		}
		fields := strings.Fields(rest[at+4:])
		if len(fields) == 0 {
			continue
		}
		mac := normalizeMAC(fields[0])
		if mac == "" {
			continue
		}
		seen[ip] = true
		out = append(out, Neighbor{IP: ip, MAC: mac})
	}
	return out
}

// ParseARPAWindows parses Windows `arp -a` output.
func ParseARPAWindows(output string) []Neighbor {
	var out []Neighbor
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !plausibleHostIPv4(fields[0]) {
			continue
		}
		mac := normalizeMAC(fields[1])
		if mac == "" || seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		out = append(out, Neighbor{IP: fields[0], MAC: mac})
	}
	return out
}
