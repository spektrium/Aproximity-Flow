package runnerauth

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ParseOrigin accepts an HTTP(S) origin. Runner base paths are not part of this protocol.
func ParseOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || u.Opaque != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("server URL must be an HTTP(S) origin with no credentials, query, fragment, or base path")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("server URL must use HTTP or HTTPS")
	}
	if strings.HasSuffix(u.Host, ":") || (strings.Contains(u.Hostname(), ":") && !strings.HasPrefix(u.Host, "[")) {
		return nil, errors.New("server host or port is not valid")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("invalid server port")
		}
	}
	u.Path = ""
	return u, nil
}
