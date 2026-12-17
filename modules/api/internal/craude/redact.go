package craude

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	yamlLine   = regexp.MustCompile(`(?m)^([ \t]*(?:-[ \t]+)?["']?)([A-Za-z0-9_.\-]+)(["']?[ \t]*[:=][ \t]*)(.*)$`)
	jsonSecret = regexp.MustCompile(`(?i)("[^"]*(?:api[-_]?key|token|secret|password|passwd|webhook|private[-_]?key|credential|auth)[^"]*"\s*:\s*)"[^"]*"`)
	bearer     = regexp.MustCompile(`(?i)\b(Bearer\s+)[A-Za-z0-9._\-+/=]{8,}`)
)

func sensitiveKey(key string) bool {
	lower := strings.ToLower(strings.Trim(key, `"' `))
	compact := strings.NewReplacer("-", "", "_", "", ".", "").Replace(lower)
	for _, word := range []string{"apikey", "privatekey", "secret", "password", "passwd", "credential", "webhook"} {
		if strings.Contains(compact, word) {
			return true
		}
	}
	parts := strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, part := range parts {
		if part == "token" || part == "auth" || part == "apikey" {
			return true
		}
	}
	// accessToken / refreshToken: a single camelCase suffix, but not a count
	// like max-tokens (compact "maxtokens" ends with "tokens", not "token").
	return strings.HasSuffix(compact, "token") && !strings.HasSuffix(compact, "tokens")
}

// Redact removes values that look like secrets from config text before it can
// reach the log, cache or model. It is intentionally conservative: a config
// line whose key mentions api-key, token, password, secret, auth or webhook
// loses its value; everything else stays intact so game rules remain readable.
func Redact(text string) string {
	out := yamlLine.ReplaceAllStringFunc(text, func(line string) string {
		match := yamlLine.FindStringSubmatch(line)
		if len(match) != 5 || !sensitiveKey(match[2]) {
			return line
		}
		return match[1] + match[2] + match[3] + "[redigido]"
	})
	out = jsonSecret.ReplaceAllString(out, `${1}"[redigido]"`)
	out = bearer.ReplaceAllString(out, "${1}[redigido]")
	return out
}
