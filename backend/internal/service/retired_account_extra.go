package service

import (
	"maps"
	"strings"
)

// IsRetiredAccountExtraKey identifies private fields retained in older account records.
func IsRetiredAccountExtraKey(key string) bool {
	return strings.HasPrefix(key, "codex_turn_ticket:") || key == "codex_harvest_proxy_url"
}

// RedactRetiredAccountExtra returns a copy suitable for account writes and exports.
func RedactRetiredAccountExtra(extra map[string]any) map[string]any {
	redacted := maps.Clone(extra)
	for key := range redacted {
		if IsRetiredAccountExtraKey(key) {
			delete(redacted, key)
		}
	}
	return redacted
}
