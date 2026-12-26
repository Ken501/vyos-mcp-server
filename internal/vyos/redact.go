package vyos

import (
	"regexp"
	"strings"
)

const redacted = "[redacted]"

// secretName reports whether a node with this name holds a secret.
func secretName(name string) bool {
	name = strings.ToLower(name)
	if strings.Contains(name, "public-key") {
		return false
	}
	for _, s := range []string{"password", "passphrase", "secret", "token", "credential", "private-key", "preshared-key", "pre-shared-key", "auth-key", "md5-key", "otp-key"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return name == "key" || name == "psk"
}

var (
	keyBlock  = regexp.MustCompile(`(?s)(-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----).*?(-----END [A-Z0-9 ]*PRIVATE KEY-----|$)`)
	named     = regexp.MustCompile(`(?im)^(.*\b(?:private key|pre-?shared key|psk|password|passphrase|secret|token)\s*[:=]\s*)\S.*$`)
	community = regexp.MustCompile(`(\bsnmp\s+(?:.*\s)?community\s+)('[^']*'|\S+)`)
	block     = regexp.MustCompile(`^(\s*community\s+)(\S+)(\s*\{)`)
)

// Redact hides secrets in text from the router: configuration as commands or in braces,
// and what operational commands print.
func Redact(text string) string {
	text = keyBlock.ReplaceAllString(text, "$1 "+redacted+" $2")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = community.ReplaceAllString(l, "${1}"+redacted)
		l = block.ReplaceAllString(l, "${1}"+redacted+"$3")
		lines[i] = redactLine(l)
	}
	return named.ReplaceAllString(strings.Join(lines, "\n"), "${1}"+redacted)
}

// redactLine hides the value of a configuration line whose last node is a secret: `set …
// key 'value'` or `key "value"`.
func redactLine(l string) string {
	trimmed := strings.TrimSpace(l)
	at := -1 // where the value starts
	if strings.HasSuffix(trimmed, "'") || strings.HasSuffix(trimmed, `"`) {
		q := trimmed[len(trimmed)-1:]
		if j := strings.Index(l, " "+q); j >= 0 && strings.Count(trimmed, q) >= 2 {
			at = j + 1
		}
	} else if f := strings.Fields(trimmed); len(f) == 2 || (len(f) > 2 && (f[0] == "set" || f[0] == "delete")) {
		at = strings.LastIndex(l, f[len(f)-1])
	}
	if at <= 0 {
		return l
	}
	before := strings.Fields(l[:at])
	if len(before) == 0 || !secretName(before[len(before)-1]) {
		return l
	}
	return l[:at] + redacted
}

// RedactTree hides secrets in configuration that came as JSON. path is where in the
// configuration v is.
func RedactTree(path []string, v any) any {
	last := ""
	if len(path) > 0 {
		last = path[len(path)-1]
	}
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		hide := last == "community" && len(path) > 1 && path[len(path)-2] == "snmp"
		for k, x := range v {
			name := k
			if hide {
				name = redacted
			}
			out[name] = RedactTree(append(path[:len(path):len(path)], k), x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = RedactTree(path, v[i])
		}
		return out
	case string:
		if secretName(last) {
			return redacted
		}
		return Redact(v)
	}
	return v
}
