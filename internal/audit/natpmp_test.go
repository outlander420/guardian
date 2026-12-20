package audit

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeNATPMP struct {
	addr     string
	mu       sync.Mutex
	received []byte
}

func (f *fakeNATPMP) request() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]byte(nil), f.received...)
}

// startFakeNATPMP starts a UDP responder that answers one request with the
// bytes returned by reply and records the received request.
func startFakeNATPMP(t *testing.T, reply func(req []byte) []byte) *fakeNATPMP {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	fake := &fakeNATPMP{addr: conn.LocalAddr().String()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 64)
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		req := append([]byte(nil), buf[:n]...)
		fake.mu.Lock()
		fake.received = req
		fake.mu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_, _ = conn.WriteToUDP(reply(req), addr)
	}()
	t.Cleanup(func() {
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	})
	return fake
}

func TestNATPMPExternalAddress(t *testing.T) {
	fake := startFakeNATPMP(t, func(req []byte) []byte {
		resp := make([]byte, 12)
		resp[1] = 128
		resp[8], resp[9], resp[10], resp[11] = 203, 0, 113, 7
		return resp
	})
	ip, err := (&NATPMP{Addr: fake.addr, Timeout: time.Second}).ExternalAddress(context.Background())
	if err != nil {
		t.Fatalf("external address: %v", err)
	}
	if ip.String() != "203.0.113.7" {
		t.Errorf("ip = %s, want 203.0.113.7", ip)
	}
	if req := fake.request(); len(req) != 2 || req[0] != 0 || req[1] != 0 {
		t.Errorf("unexpected request bytes: %v", req)
	}
}

func TestNATPMPExternalAddressErrors(t *testing.T) {
	short := startFakeNATPMP(t, func([]byte) []byte { return []byte{0, 128} })
	if _, err := (&NATPMP{Addr: short.addr}).ExternalAddress(context.Background()); err == nil {
		t.Error("short response must fail")
	}
	codeErr := startFakeNATPMP(t, func([]byte) []byte {
		resp := make([]byte, 12)
		resp[1] = 128
		binary.BigEndian.PutUint16(resp[2:4], 1)
		return resp
	})
	if _, err := (&NATPMP{Addr: codeErr.addr}).ExternalAddress(context.Background()); err == nil || !strings.Contains(err.Error(), "error 1") {
		t.Errorf("want NAT-PMP error 1, got %v", err)
	}
	zero := startFakeNATPMP(t, func([]byte) []byte {
		resp := make([]byte, 12)
		resp[1] = 128
		return resp
	})
	if _, err := (&NATPMP{Addr: zero.addr}).ExternalAddress(context.Background()); err == nil {
		t.Error("zero address must fail")
	}
}

func TestNATPMPDeleteMapping(t *testing.T) {
	fake := startFakeNATPMP(t, func(req []byte) []byte {
		resp := make([]byte, 16)
		resp[1] = req[1] + 128
		return resp
	})
	err := (&NATPMP{Addr: fake.addr, Timeout: time.Second}).DeleteMapping(context.Background(), "tcp", 554, 554)
	if err != nil {
		t.Fatalf("delete mapping: %v", err)
	}
	req := fake.request()
	if len(req) != 12 || req[0] != 0 || req[1] != 2 {
		t.Fatalf("unexpected request: %v", req)
	}
	if binary.BigEndian.Uint16(req[4:6]) != 554 || binary.BigEndian.Uint16(req[6:8]) != 554 {
		t.Errorf("unexpected ports in request: %v", req)
	}
	if binary.BigEndian.Uint32(req[8:12]) != 0 {
		t.Error("delete request must use lifetime 0")
	}
}

func TestNATPMPDeleteMappingUDPAndErrors(t *testing.T) {
	fake := startFakeNATPMP(t, func(req []byte) []byte {
		resp := make([]byte, 16)
		resp[1] = req[1] + 128
		return resp
	})
	if err := (&NATPMP{Addr: fake.addr}).DeleteMapping(context.Background(), "udp", 53, 53); err != nil {
		t.Fatalf("udp delete: %v", err)
	}
	if req := fake.request(); req[1] != 1 {
		t.Errorf("udp delete opcode = %d, want 1", req[1])
	}
	if err := (&NATPMP{Addr: fake.addr}).DeleteMapping(context.Background(), "tcp", 0, 53); err == nil {
		t.Error("invalid port must fail")
	}
	if err := (&NATPMP{}).DeleteMapping(context.Background(), "tcp", 80, 80); err == nil {
		t.Error("missing address must fail")
	}
	codeErr := startFakeNATPMP(t, func(req []byte) []byte {
		resp := make([]byte, 16)
		resp[1] = req[1] + 128
		binary.BigEndian.PutUint16(resp[2:4], 2)
		return resp
	})
	if err := (&NATPMP{Addr: codeErr.addr}).DeleteMapping(context.Background(), "tcp", 80, 80); err == nil || !strings.Contains(err.Error(), "error 2") {
		t.Errorf("want NAT-PMP error 2, got %v", err)
	}
}
