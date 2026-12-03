package main

import (
	"errors"
	"net/url"
	"strings"
)

var errInvalidRegistrationURL = errors.New("server URL must be http or https without a user, query, or fragment")

func validRegistrationURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	return parsed.Scheme == "https" || parsed.Scheme == "http"
}
