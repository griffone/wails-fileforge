package mcp

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// GrantsConfig is the per-tool allow/deny list stored inside mcp.json next to
// the folder allowlist. An entry is an exact tool ID or a domain prefix ending
// in a dot. A deny entry always wins over an allow entry.
type GrantsConfig struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

// DefaultGrants is the shipped grant set. It mirrors the five domains the
// server has always exposed, denies the whole tool.files domain and denies
// tool.pdf.protect so an agent cannot encrypt a document.
func DefaultGrants() GrantsConfig {
	return GrantsConfig{
		Allow: []string{
			"tool.audio.",
			"tool.doc.",
			"tool.image.",
			"tool.pdf.",
			"tool.video.",
		},
		Deny: []string{
			"tool.files.",
			"tool.pdf.protect",
		},
	}
}

// EffectiveGrants expands a stored grant block. A nil block means "the file
// predates grants", so the defaults apply. An explicitly empty block grants no
// domain: silence is not permission.
func EffectiveGrants(stored *GrantsConfig) GrantsConfig {
	if stored == nil {
		return DefaultGrants()
	}

	return GrantsConfig{
		Allow: normalizeGrantList(stored.Allow),
		Deny:  normalizeGrantList(stored.Deny),
	}
}

// NormalizeGrantEntry validates and trims one allow/deny entry. A trailing dot
// marks a domain prefix; anything else is an exact tool ID.
func NormalizeGrantEntry(entry string) (string, error) {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return "", errors.New("the tool grant is required")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return "", fmt.Errorf("tool grant %q must not contain whitespace", trimmed)
	}
	body := strings.TrimSuffix(trimmed, ".")
	if !strings.HasPrefix(body, "tool.") {
		return "", fmt.Errorf("tool grant %q must start with \"tool.\"", trimmed)
	}
	segments := strings.Split(body, ".")
	if len(segments) < 2 || segments[0] != "tool" {
		return "", fmt.Errorf("tool grant %q must name a tool or a domain", trimmed)
	}
	for _, segment := range segments {
		if segment == "" {
			return "", fmt.Errorf("tool grant %q has an empty segment", trimmed)
		}
	}

	return trimmed, nil
}

func normalizeGrantList(entries []string) []string {
	normalized := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		trimmed, err := NormalizeGrantEntry(entry)
		if err != nil {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	sort.Strings(normalized)

	return normalized
}

// GrantPolicy is the effective per-tool gate. A tool is granted only when an
// allow entry matches it and no deny entry does. A nil policy denies every
// tool, matching the folder allowlist's safe default.
type GrantPolicy struct {
	allow []string
	deny  []string
}

// NewGrantPolicy compiles a stored or default grant block.
func NewGrantPolicy(grants GrantsConfig) *GrantPolicy {
	return &GrantPolicy{
		allow: normalizeGrantList(grants.Allow),
		deny:  normalizeGrantList(grants.Deny),
	}
}

// Allowed reports whether toolID is exposed and runnable.
func (p *GrantPolicy) Allowed(toolID string) bool {
	if p == nil {
		return false
	}
	trimmed := strings.TrimSpace(toolID)
	if trimmed == "" {
		return false
	}
	if matchesAnyGrant(p.deny, trimmed) {
		return false
	}

	return matchesAnyGrant(p.allow, trimmed)
}

// Allow returns a copy of the allow entries.
func (p *GrantPolicy) Allow() []string {
	if p == nil {
		return nil
	}

	return append([]string{}, p.allow...)
}

// Deny returns a copy of the deny entries.
func (p *GrantPolicy) Deny() []string {
	if p == nil {
		return nil
	}

	return append([]string{}, p.deny...)
}

func matchesAnyGrant(entries []string, toolID string) bool {
	for _, entry := range entries {
		if grantMatches(entry, toolID) {
			return true
		}
	}

	return false
}

func grantMatches(entry, toolID string) bool {
	if strings.HasSuffix(entry, ".") {
		return strings.HasPrefix(toolID, entry)
	}

	return toolID == entry
}

// grantCovers reports whether an existing grant entry already covers candidate.
// It is used to avoid storing a redundant exact entry when a domain prefix is
// granted, or an exact deny when a whole domain is denied.
func grantCovers(entry, candidate string) bool {
	if entry == candidate {
		return true
	}
	if strings.HasSuffix(entry, ".") {
		return strings.HasPrefix(candidate, entry)
	}

	return false
}

// removeGrant returns entries without any exact match of target.
func removeGrant(entries []string, target string) []string {
	kept := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry == target {
			continue
		}
		kept = append(kept, entry)
	}

	return kept
}

func coveredByAnyGrant(entries []string, candidate string) bool {
	for _, entry := range entries {
		if grantCovers(entry, candidate) {
			return true
		}
	}

	return false
}
