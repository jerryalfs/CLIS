package canonical

import (
	"strings"
	"testing"
)

// TestNormalizeDomain covers scheme, www, case, path, port and free-mail (EC-25, EC-26).
func TestNormalizeDomain(t *testing.T) {
	testCases := []struct {
		name     string
		raw      string
		expected string
	}{
		{"plain host", "acmelogistics.com", "acmelogistics.com"},
		{"scheme www path and case", "https://www.AcmeLogistics.com/about", "acmelogistics.com"},
		{"port is dropped", "acmelogistics.com:8443", "acmelogistics.com"},
		{"free-mail never identifies an organization", "gmail.com", ""},
		{"empty stays empty (EC-26)", "  ", ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if actual := NormalizeDomain(testCase.raw); actual != testCase.expected {
				t.Fatalf("expected %q, got %q", testCase.expected, actual)
			}
		})
	}
}

// TestNormalizeEmail keeps plus-tags: conservative matching.
func TestNormalizeEmail(t *testing.T) {
	if actual := NormalizeEmail("  Rina+Events@AcmeLogistics.com "); actual != "rina+events@acmelogistics.com" {
		t.Fatalf("got %q", actual)
	}
}

// TestNewID checks the prefix and uniqueness.
func TestNewID(t *testing.T) {
	first, second := NewID("deal"), NewID("deal")
	if !strings.HasPrefix(first, "deal_") || first == second {
		t.Fatalf("bad ids %q %q", first, second)
	}
}
