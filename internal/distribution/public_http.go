package distribution

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	officialGitHubHost     = "github.com"
	officialGitHubAPIHost  = "api.github.com"
	officialGitHubRepo     = "spektrium/Aproximity-Flow"
	publicCatalogTimeout   = 12 * time.Second
	publicCatalogMaxBody   = 1 << 20
	publicCatalogCacheTTL  = 5 * time.Minute
	publicCatalogUserAgent = "aproximity-flow-catalog"
)

func officialDownloadURL(version, name string) string {
	return "https://github.com/" + officialGitHubRepo + "/releases/download/v" + version + "/" + name
}

func officialReleaseURL(version string) string {
	return "https://github.com/" + officialGitHubRepo + "/releases/tag/v" + version
}

func officialManifestURL(version string) string {
	return officialDownloadURL(version, "release-manifest.json")
}

func officialReleasesAPI() string {
	return "https://api.github.com/repos/" + officialGitHubRepo + "/releases?per_page=30"
}

func allowedPublicHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	switch host {
	case officialGitHubHost, officialGitHubAPIHost, "objects.githubusercontent.com", "release-assets.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	default:
		return strings.HasSuffix(host, ".githubusercontent.com") && host != "githubusercontent.com"
	}
}

func publicIPForbidden(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if metadataIP(ip) || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return true
		}
	}
	return false
}

// PublicClient fetches only the official GitHub catalog. It never sends
// cookies, Authorization, or distribution credentials.
func PublicClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = publicCatalogTimeout
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, ErrInvalid
			}
			if !allowedPublicHost(host) || forbiddenHost(host) {
				return nil, ErrInvalid
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, ErrUnavailable
			}
			var chosen net.IP
			for _, item := range ips {
				if publicIPForbidden(item.IP) {
					return nil, ErrInvalid
				}
				if chosen == nil {
					chosen = item.IP
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(chosen.String(), port))
		},
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return ErrInvalid
			}
			if req.URL == nil || req.URL.Scheme != "https" || req.URL.User != nil || !allowedPublicHost(req.URL.Hostname()) {
				return ErrInvalid
			}
			if forbiddenHost(req.URL.Hostname()) {
				return ErrInvalid
			}
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			return nil
		},
	}
}

func publicGET(ctx context.Context, client *http.Client, raw string, limit int64) ([]byte, string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Host == "" || !allowedPublicHost(parsed.Hostname()) {
		return nil, "", ErrInvalid
	}
	if client == nil {
		client = PublicClient(publicCatalogTimeout)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", ErrInvalid
	}
	req.Header.Set("Accept", "application/json, application/octet-stream;q=0.8")
	req.Header.Set("User-Agent", publicCatalogUserAgent)
	res, err := client.Do(req)
	if err != nil {
		return nil, "", ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests {
		return nil, "", ErrUnavailable
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", ErrUnavailable
	}
	if limit <= 0 {
		limit = publicCatalogMaxBody
	}
	payload, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, "", ErrUnavailable
	}
	if int64(len(payload)) > limit {
		return nil, "", ErrInvalid
	}
	ctype := strings.ToLower(res.Header.Get("Content-Type"))
	if strings.Contains(ctype, "text/html") {
		return nil, "", ErrInvalid
	}
	trimmed := strings.TrimSpace(string(payload))
	if strings.HasPrefix(strings.ToLower(trimmed), "<!doctype html") || strings.HasPrefix(strings.ToLower(trimmed), "<html") {
		return nil, "", ErrInvalid
	}
	return payload, ctype, nil
}
