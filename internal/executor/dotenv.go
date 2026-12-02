package executor

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// ParseDotenv reads KEY=VALUE lines. It does not expand shell, commands, or references.
func ParseDotenv(body []byte) (map[string]string, error) {
	if len(body) > maxWorkspaceFile || !utf8.Valid(body) {
		return nil, errors.New("invalid dotenv")
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !namePattern.MatchString(strings.TrimSpace(key)) || strings.HasPrefix(key, "AFLOW_") {
			return nil, errors.New("invalid dotenv")
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
			value = value[1 : len(value)-1]
		}
		if strings.ContainsAny(value, "\x00\r\n") || len(out) == 64 {
			return nil, errors.New("invalid dotenv")
		}
		out[key] = value
	}
	return out, nil
}
