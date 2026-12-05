package main

import "strings"

// Revision kinds. A revision of one kind never compares with the other kind.
const (
	revNone   = ""
	revDigit  = "digit"
	revLetter = "letter"
)

// revKind tells if rev is all ASCII digits, all upper-case ASCII letters, or neither.
func revKind(rev string) string {
	if rev == "" {
		return revNone
	}
	digits, letters := true, true
	for i := 0; i < len(rev); i++ {
		c := rev[i]
		digits = digits && c >= '0' && c <= '9'
		letters = letters && c >= 'A' && c <= 'Z'
	}
	switch {
	case digits:
		return revDigit
	case letters:
		return revLetter
	}
	return revNone
}

// compareRevs gives -1, 0 or 1. ok is false when the two revisions cannot be compared.
// Digits compare as integers. Letters compare by length, then alphabetically (Z < AA).
func compareRevs(a, b string) (cmp int, ok bool) {
	if a == b {
		return 0, true
	}
	ka := revKind(a)
	if ka == revNone || ka != revKind(b) {
		return 0, false
	}
	if ka == revDigit {
		// Remove leading zeros so that length then text order equals integer order.
		a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	}
	switch {
	case len(a) < len(b):
		return -1, true
	case len(a) > len(b):
		return 1, true
	}
	return strings.Compare(a, b), true
}

// isLater tells if a is a later revision than b.
func isLater(a, b string) bool {
	c, ok := compareRevs(a, b)
	return ok && c == 1
}
