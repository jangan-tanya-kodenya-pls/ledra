package http

import (
	"encoding/json"
	"strings"
)

// MaskAccountNumber masks all characters except the last 4 digits (e.g., 1234567000 -> ******7000).
func MaskAccountNumber(acct string) string {
	n := len(acct)
	if n == 0 {
		return ""
	}
	if n <= 4 {
		return strings.Repeat("*", n)
	}
	return strings.Repeat("*", n-4) + acct[n-4:]
}

// MaskJSONAccountNumbers recursively masks every "account_number" field in raw JSON for unauthenticated callers.
func MaskJSONAccountNumbers(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return raw
	}
	masked := maskValue(parsed)
	out, err := json.Marshal(masked)
	if err != nil {
		return raw
	}
	return out
}

func maskValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, inner := range val {
			if k == "account_number" {
				if s, ok := inner.(string); ok {
					out[k] = MaskAccountNumber(s)
					continue
				}
			}
			out[k] = maskValue(inner)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, inner := range val {
			out[i] = maskValue(inner)
		}
		return out
	default:
		return v
	}
}
