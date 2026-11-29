package report

import (
	"net/netip"
	"strings"
	"unicode"
)

// Text citations reserve compact [namespace:identifier] tokens.
// Ordinary bracketed text, HTTP(S) URLs and IP literals are not citations.
func textReferences(text string) []string {
	var refs []string

	for {
		_, rest, found := strings.Cut(text, "[")
		if !found {
			return refs
		}
		candidate, remaining, closed := strings.Cut(rest, "]")
		if !closed {
			return refs
		}
		text = remaining

		// An outer bracket must not hide a citation nested inside it.
		if nested := strings.LastIndexByte(candidate, '['); nested >= 0 {
			candidate = candidate[nested+1:]
		}
		if _, err := netip.ParseAddr(candidate); err == nil {
			continue
		}
		namespace, identifier, ok := strings.Cut(candidate, ":")
		if !ok || !citationNamespace(namespace) || identifier == "" {
			continue
		}
		if strings.IndexFunc(identifier, unicode.IsSpace) >= 0 {
			continue
		}
		if (strings.EqualFold(namespace, "http") || strings.EqualFold(namespace, "https")) &&
			strings.HasPrefix(identifier, "//") {
			continue
		}
		refs = append(refs, candidate)
	}
}

func citationNamespace(namespace string) bool {
	if namespace == "" {
		return false
	}
	for i, r := range namespace {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		suffix := i > 0 && (r >= '0' && r <= '9' || r == '_' || r == '-')
		if !letter && !suffix {
			return false
		}
	}
	return true
}
