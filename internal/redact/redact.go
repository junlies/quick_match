package redact

import "strings"

const Mask = "***REDACTED***"

func Fields(fields map[string]string) map[string]string {
	out := make(map[string]string, len(fields))
	for key, value := range fields {
		if SensitiveKey(key) {
			out[key] = Mask
			continue
		}
		out[key] = value
	}
	return out
}

func SensitiveKey(key string) bool {
	normalized := strings.ToLower(key)
	for _, token := range []string{"authorization", "token", "secret", "password", "credential", "api_key"} {
		if strings.Contains(normalized, token) {
			return true
		}
	}
	return false
}

func PublicError(err error) string {
	if err == nil {
		return ""
	}
	return "internal error"
}
