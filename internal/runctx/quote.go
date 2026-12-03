package runctx

import "strings"

// Quote quotes one argument for a remote shell that word-splits the exec
// request. The result is a single shell word.
func Quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// QuoteAll joins argv as one remote command. Each element is one shell word.
func QuoteAll(argv []string) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		parts[i] = Quote(arg)
	}
	return strings.Join(parts, " ")
}
