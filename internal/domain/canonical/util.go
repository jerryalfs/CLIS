package canonical

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"strings"
)

// NewID mints a canonical id: a type prefix plus 16 random hex characters (for example
// "deal_3f9a..."). Production would use ULIDs for time ordering; random is enough for the slice.
func NewID(prefix string) string {
	randomBytes := make([]byte, 8)
	_, _ = rand.Read(randomBytes)
	return prefix + "_" + hex.EncodeToString(randomBytes)
}

// freeMailDomains never identify an organization (EC-25). Production loads this from config.
var freeMailDomains = map[string]bool{
	"gmail.com": true, "yahoo.com": true, "outlook.com": true, "hotmail.com": true, "icloud.com": true,
}

// NormalizeDomain turns a website or host into a matching key: lower case, no scheme, no "www.",
// no port or path. It returns "" for empty input and for free-mail domains, which must never be
// used to match organizations. Registrable-domain (public suffix) reduction is a production
// follow-up; the slice keeps the full host.
func NormalizeDomain(raw string) string {
	candidate := strings.ToLower(strings.TrimSpace(raw))
	if candidate == "" {
		return ""
	}
	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	host := strings.TrimSuffix(strings.TrimPrefix(parsed.Hostname(), "www."), ".")
	if freeMailDomains[host] {
		return ""
	}
	return host
}

// NormalizeEmail lower-cases and trims an address. It deliberately does not strip "+tags" or
// dots: matching must be conservative and deterministic (DESIGN 3 identity rules).
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}
