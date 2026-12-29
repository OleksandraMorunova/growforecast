package queue

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"time"
)

var credentialText = regexp.MustCompile(`(?i)((?:api[_ -]?key|password|passwd|secret|token|authorization|credential|totp)[a-z_ -]*["']?\s*[:=]\s*)["']?[^\s,;"'}]+["']?`)
var bearerText = regexp.MustCompile(`(?i)\bBearer\s+[^\s,;]+`)
var connectionText = regexp.MustCompile(`\b(?:postgres(?:ql)?|https?|smtp)://[^\s<>"']+`)
var jwtText = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`)
var opaqueTokenText = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9_]{16,}|AKIA[A-Z0-9]{16}|[A-Za-z0-9_-]{48,})\b`)
var privateKeyText = regexp.MustCompile(`(?s)-----BEGIN[^-]*PRIVATE KEY-----.*?-----END[^-]*PRIVATE KEY-----`)

// SanitizeError strips common credentials and configured secret values. Raw stack
// traces are never exposed by the monitoring DTO. Unknown argument strings use
// a stricter allowlist below instead of relying on text pattern detection.
func SanitizeError(value string) string {
	for _, entry := range os.Environ() {
		key, secret, ok := strings.Cut(entry, "=")
		if !ok || len(secret) < 4 {
			continue
		}
		key = strings.ToLower(key)
		if strings.Contains(key, "password") || strings.Contains(key, "secret") || strings.Contains(key, "token") || strings.Contains(key, "encryption_key") || key == "database_url" {
			value = strings.ReplaceAll(value, secret, "[redacted]")
		}
	}
	value = privateKeyText.ReplaceAllString(value, "[redacted private key]")
	value = credentialText.ReplaceAllString(value, "${1}[redacted]")
	value = bearerText.ReplaceAllString(value, "Bearer [redacted]")
	value = connectionText.ReplaceAllString(value, "[redacted URL]")
	value = jwtText.ReplaceAllString(value, "[redacted token]")
	value = opaqueTokenText.ReplaceAllString(value, "[redacted token]")
	if len(value) > 2000 {
		value = value[:2000] + "…"
	}
	return value
}
func MonitoringArgs(raw []byte) any {
	if len(raw) > 1<<20 {
		return map[string]string{"arguments": "[redacted: payload too large]"}
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return map[string]any{}
	}
	return safeArgs(v, 0)
}
func safeArgs(v any, depth int) any {
	if depth > 8 {
		return "[redacted]"
	}
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		count := 0
		for k, value := range x {
			count++
			if count > 100 {
				out["truncated"] = true
				break
			}
			switch k {
			case "ticket_id", "message_id", "user_id", "entity_id":
				if n, ok := value.(float64); ok && n >= 0 {
					out[k] = n
				} else {
					out[k] = "[redacted]"
				}
			case "event":
				s, _ := value.(string)
				switch s {
				case "ticket_created", "customer_reply", "admin_reply", "ticket_resolved", "ticket_closed", "ticket_in_progress":
					out[k] = s
				default:
					out[k] = "[redacted]"
				}
			case "audience":
				s, _ := value.(string)
				if s == "customer" || s == "ops" {
					out[k] = s
				} else {
					out[k] = "[redacted]"
				}
			case "day":
				s, _ := value.(string)
				if _, err := time.Parse(time.DateOnly, s); err == nil {
					out[k] = s
				} else {
					out[k] = "[redacted]"
				}
			default:
				if nested, ok := value.(map[string]any); ok {
					out[k] = safeArgs(nested, depth+1)
				} else {
					out[k] = "[redacted]"
				}
			}
		}
		return out
	default:
		return "[redacted]"
	}
}
