package secretprovider

import (
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// NormalizePath canonicalizes an Infisical secret path.
// Encoded separators, traversal, empty segments, and ambiguous identifiers are rejected.
func NormalizePath(raw string) (string, error) {
	if raw == "" {
		raw = "/"
	}
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", fail(CategoryMapping, false)
	}
	if strings.Contains(raw, "\\") {
		return "", fail(CategoryMapping, false)
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return "", fail(CategoryMapping, false)
	}
	if decoded != raw && (strings.Contains(decoded, "..") || strings.Contains(decoded, "//") || strings.Contains(decoded, "\\")) {
		return "", fail(CategoryMapping, false)
	}
	if !strings.HasPrefix(decoded, "/") {
		decoded = "/" + decoded
	}
	if strings.Contains(decoded, "//") {
		return "", fail(CategoryMapping, false)
	}
	cleaned := path.Clean(decoded)
	if cleaned == "." {
		cleaned = "/"
	}
	if !strings.HasPrefix(cleaned, "/") || strings.Contains(cleaned, "..") {
		return "", fail(CategoryMapping, false)
	}
	if cleaned != decoded && cleaned+"/" != decoded && decoded != "/" {
		// path.Clean removes trailing slash except for root; reject other rewrites.
		if strings.TrimSuffix(decoded, "/") != cleaned {
			return "", fail(CategoryMapping, false)
		}
	}
	if len(cleaned) > 512 {
		return "", fail(CategoryMapping, false)
	}
	return cleaned, nil
}

// PathAllowed reports whether candidate is inside one of the allowed prefixes.
// Comparison is by cleaned path segments, not raw string prefix.
func PathAllowed(candidate string, prefixes []string) bool {
	pathValue, err := NormalizePath(candidate)
	if err != nil {
		return false
	}
	if len(prefixes) == 0 {
		return false
	}
	for _, prefix := range prefixes {
		allowed, err := NormalizePath(prefix)
		if err != nil {
			continue
		}
		if allowed == "/" || pathValue == allowed || strings.HasPrefix(pathValue, allowed+"/") {
			return true
		}
	}
	return false
}

// EnvironmentAllowed reports whether slug is in the mapping. An empty allow-list denies all.
func EnvironmentAllowed(slug string, allowed []string) bool {
	slug = strings.TrimSpace(slug)
	if slug == "" || strings.ContainsAny(slug, "/\\?#") {
		return false
	}
	for _, item := range allowed {
		if item == slug {
			return true
		}
	}
	return false
}

func validExternalID(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 128 || strings.ContainsAny(value, "/\\?# \t\r\n") {
		return false
	}
	return utf8.ValidString(value)
}

func validSecretKey(value string) bool {
	if value == "" || len(value) > 256 || strings.ContainsAny(value, "/\\\x00") || !utf8.ValidString(value) {
		return false
	}
	return true
}
