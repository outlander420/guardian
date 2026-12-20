package main

import "testing"

func TestParsePorts(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"18789", []int{18789}},
		{"18789, 18790", []int{18789, 18790}},
		{"", nil},
		{"0,70000,abc,443", []int{443}},
	}
	for _, tc := range cases {
		got := parsePorts(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("parsePorts(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parsePorts(%q) = %v, want %v", tc.in, got, tc.want)
				break
			}
		}
	}
}
