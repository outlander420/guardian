package discover

import (
	"context"
	"encoding/binary"
	"net"
	"time"
)

// SubnetHosts returns the IPv4 host addresses to probe in the local subnet,
// capped to the /24 containing selfIP so large subnets (/16, /8) stay fast
// and polite. Network, broadcast and selfIP are excluded.
func SubnetHosts(subnetCIDR, selfIP string) []string {
	self := net.ParseIP(selfIP).To4()
	if self == nil || !IsLocalIP(self) {
		return nil
	}
	_, ipNet, err := net.ParseCIDR(subnetCIDR)
	if err != nil {
		return nil
	}
	ones, bits := ipNet.Mask.Size()
	if bits != 32 || ones < 8 || ones >= 31 {
		return nil
	}
	// Cap sweep window at /24 around selfIP.
	mask := ipNet.Mask
	baseIP := ipNet.IP.To4()
	if baseIP == nil {
		return nil
	}
	if ones < 24 {
		mask = net.CIDRMask(24, 32)
		baseIP = self.Mask(mask)
	}
	start := binary.BigEndian.Uint32(baseIP)
	maskU32 := binary.BigEndian.Uint32(mask)
	broadcast := start | ^maskU32
	selfU32 := binary.BigEndian.Uint32(self)

	var hosts []string
	for addr := start + 1; addr < broadcast && len(hosts) < 254; addr++ {
		if addr == selfU32 {
			continue
		}
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], addr)
		ip := net.IPv4(b[0], b[1], b[2], b[3])
		if IsLocalIP(ip) {
			hosts = append(hosts, ip.String())
		}
	}
	return hosts
}

// WarmARP triggers OS ARP resolution across the local /24 without requiring
// elevated privileges by sending a single 1-byte UDP datagram to the discard
// port (9) on each host, then pausing briefly for ARP replies to populate the
// system neighbour table.
func WarmARP(ctx context.Context, info NetInfo) {
	hosts := SubnetHosts(info.Subnet, info.LocalIP)
	if len(hosts) == 0 {
		return
	}
	local := &net.UDPAddr{IP: net.ParseIP(info.LocalIP), Port: 0}
	conn, err := net.ListenUDP("udp4", local)
	if err != nil {
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			return
		}
	}
	defer conn.Close()

	sendWarmDatagrams(ctx, conn, hosts, 200*time.Millisecond)

	timer := time.NewTimer(350 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

type warmDatagramWriter interface {
	SetWriteDeadline(t time.Time) error
	WriteToUDP(b []byte, addr *net.UDPAddr) (int, error)
}

// sendWarmDatagrams bounds ARP-warm sends so kernel ARP queue backpressure
// cannot stall the whole scan. Once a write times out it stops queuing more
// packets and leaves the settle wait to the caller.
func sendWarmDatagrams(ctx context.Context, conn warmDatagramWriter, hosts []string, budget time.Duration) {
	payload := []byte{0}
	_ = conn.SetWriteDeadline(time.Now().Add(budget))
	for _, host := range hosts {
		if ctx.Err() != nil {
			return
		}
		ip := net.ParseIP(host).To4()
		if ip == nil {
			continue
		}
		if _, werr := conn.WriteToUDP(payload, &net.UDPAddr{IP: ip, Port: 9}); werr != nil {
			if ne, ok := werr.(net.Error); ok && ne.Timeout() {
				break
			}
		}
	}
}
