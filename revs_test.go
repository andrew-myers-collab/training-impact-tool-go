package main

import "testing"

func TestRevKind(t *testing.T) {
	tests := []struct{ rev, want string }{
		{"A", revLetter}, {"AA", revLetter}, {"ZZ", revLetter},
		{"1", revDigit}, {"010", revDigit},
		{"", revNone}, {"a", revNone}, {"A1", revNone}, {"1.0", revNone}, {"É", revNone}, {"٣", revNone},
	}
	for _, tc := range tests {
		if got := revKind(tc.rev); got != tc.want {
			t.Errorf("revKind(%q) = %q, want %q", tc.rev, got, tc.want)
		}
	}
}

func TestCompareRevs(t *testing.T) {
	tests := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"A", "B", -1, true},
		{"B", "A", 1, true},
		{"Z", "AA", -1, true}, // length first
		{"AB", "AA", 1, true},
		{"9", "10", -1, true}, // integers, not text
		{"010", "10", 0, true},
		{"0", "000", 0, true},
		{"123456789012345678901234567890", "99", 1, true}, // no integer overflow
		{"A", "1", 0, false},
		{"a", "A", 0, false},
		{"x", "x", 0, true}, // equal text is always equal
	}
	for _, tc := range tests {
		got, ok := compareRevs(tc.a, tc.b)
		if got != tc.want || ok != tc.ok {
			t.Errorf("compareRevs(%q, %q) = %d, %v; want %d, %v", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}
