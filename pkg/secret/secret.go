package secret

import "strings"

// ValidSigningKey rejects example values even when they satisfy the minimum length.
func ValidSigningKey(value string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
	return len(strings.TrimSpace(value)) >= 32 && !strings.HasPrefix(normalized, "change-me") && !strings.HasPrefix(normalized, "replace-me")
}
