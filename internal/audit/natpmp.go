package audit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// NATPMP is a minimal NAT Port Mapping Protocol client (RFC 6886).
// NAT-PMP cannot enumerate existing mappings, so it is used for the external
// address and for removing a known mapping.
type NATPMP struct {
	Addr    string // gateway address with port 5351, e.g. 192.168.1.1:5351
	Timeout time.Duration
}

func (c *NATPMP) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return time.Second
}

func (c *NATPMP) exchange(ctx context.Context, req []byte) ([]byte, error) {
	if c.Addr == "" {
		return nil, errors.New("nat-pmp gateway address not set")
	}
	dialer := &net.Dialer{Timeout: c.timeout()}
	conn, err := dialer.DialContext(ctx, "udp", c.Addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(c.timeout())
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return buf[:n], nil
}

// ExternalAddress asks the gateway for its public IPv4 address.
func (c *NATPMP) ExternalAddress(ctx context.Context) (net.IP, error) {
	resp, err := c.exchange(ctx, []byte{0, 0})
	if err != nil {
		return nil, err
	}
	if len(resp) < 12 {
		return nil, errors.New("short NAT-PMP response")
	}
	if resp[0] != 0 || resp[1] != 128 {
		return nil, errors.New("unexpected NAT-PMP response")
	}
	if code := binary.BigEndian.Uint16(resp[2:4]); code != 0 {
		return nil, fmt.Errorf("NAT-PMP error %d", code)
	}
	ip := net.IPv4(resp[8], resp[9], resp[10], resp[11])
	if ip.Equal(net.IPv4zero) {
		return nil, errors.New("gateway returned no external address")
	}
	return ip, nil
}

// DeleteMapping removes a mapping by sending a MAP request with lifetime 0.
func (c *NATPMP) DeleteMapping(ctx context.Context, protocol string, internalPort, externalPort int) error {
	if internalPort < 1 || internalPort > 65535 || externalPort < 1 || externalPort > 65535 {
		return errors.New("invalid port")
	}
	var opcode byte = 2 // TCP
	if strings.EqualFold(protocol, "udp") {
		opcode = 1
	}
	req := make([]byte, 12)
	req[0] = 0
	req[1] = opcode
	binary.BigEndian.PutUint16(req[4:6], uint16(internalPort))
	binary.BigEndian.PutUint16(req[6:8], uint16(externalPort))
	// lifetime stays 0: delete the mapping
	resp, err := c.exchange(ctx, req)
	if err != nil {
		return err
	}
	if len(resp) < 16 {
		return errors.New("short NAT-PMP response")
	}
	if resp[0] != 0 || resp[1] != opcode+128 {
		return errors.New("unexpected NAT-PMP response")
	}
	if code := binary.BigEndian.Uint16(resp[2:4]); code != 0 {
		return fmt.Errorf("NAT-PMP error %d", code)
	}
	return nil
}
