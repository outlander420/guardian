package discover

import "testing"

func TestParseIPNeighLinux(t *testing.T) {
	out := `192.168.1.1 dev wlan0 lladdr a4:2b:8c:11:02:10 REACHABLE
192.168.1.24 dev wlan0 lladdr 3c:22:fb:9a:44:01 STALE
192.168.1.99 dev wlan0  FAILED
192.168.1.100 dev wlan0 lladdr 00:00:00:00:00:00 DELAY
fe80::1 dev wlan0 lladdr aa:bb:cc:dd:ee:ff router STALE`
	got := ParseIPNeigh(out)
	if len(got) != 2 {
		t.Fatalf("want 2 neighbours, got %d: %+v", len(got), got)
	}
	if got[0].IP != "192.168.1.1" || got[0].MAC != "a4:2b:8c:11:02:10" {
		t.Errorf("unexpected first neighbour: %+v", got[0])
	}
	if got[1].IP != "192.168.1.24" || got[1].MAC != "3c:22:fb:9a:44:01" {
		t.Errorf("unexpected second neighbour: %+v", got[1])
	}
}

func TestParseARPAnMacOS(t *testing.T) {
	out := `? (192.168.1.1) at a4:2b:8c:11:2:10 on en0 ifscope [ethernet]
? (192.168.1.31) at b0:4e:26:71:aa:9 on en0 ifscope [ethernet]
? (192.168.1.40) at (incomplete) on en0 ifscope [ethernet]
? (192.168.1.52) at d8:3a:dd:f:1c:77 on en0 ifscope [ethernet]`
	got := ParseARPAn(out)
	if len(got) != 3 {
		t.Fatalf("want 3 neighbours, got %d: %+v", len(got), got)
	}
	if got[0].IP != "192.168.1.1" || got[0].MAC != "a4:2b:8c:11:02:10" {
		t.Errorf("unexpected first neighbour: %+v", got[0])
	}
	if got[2].IP != "192.168.1.52" || got[2].MAC != "d8:3a:dd:0f:1c:77" {
		t.Errorf("unexpected third neighbour: %+v", got[2])
	}
}

func TestParseARPAWindows(t *testing.T) {
	out := `
Interface: 192.168.1.10 --- 0x5
  Internet Address      Physical Address      Type
  192.168.1.1           a4-2b-8c-11-02-10     dynamic
  192.168.1.255         ff-ff-ff-ff-ff-ff     static
  224.0.0.22            01-00-5e-00-00-16     static
  192.168.1.40          00-1a-79-5c-2d-11     dynamic`
	got := ParseARPAWindows(out)
	if len(got) != 2 {
		t.Fatalf("want 2 neighbours, got %d: %+v", len(got), got)
	}
	if got[0].MAC != "a4:2b:8c:11:02:10" {
		t.Errorf("expected normalised MAC, got %q", got[0].MAC)
	}
	if got[1].IP != "192.168.1.40" {
		t.Errorf("unexpected second neighbour: %+v", got[1])
	}
}

func TestIsLocalIP(t *testing.T) {
	local := []string{"192.168.1.10", "10.0.0.5", "172.16.4.2", "169.254.1.1", "fe80::1", "fd00::1"}
	for _, ip := range local {
		if !IsLocalIPString(ip) {
			t.Errorf("expected %s to be local", ip)
		}
	}
	notLocal := []string{"8.8.8.8", "1.1.1.1", "203.0.113.5", "127.0.0.1", "::1", "224.0.0.1", "", "not-an-ip"}
	for _, ip := range notLocal {
		if IsLocalIPString(ip) {
			t.Errorf("expected %s NOT to be local", ip)
		}
	}
}
