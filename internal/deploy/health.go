package deploy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	errHealthURL     = errors.New("invalid health check")
	errHealthBlocked = errors.New("blocked health check")
)

// healthGET reads a deployment health URL from this server.
// Metadata, link-local, and loopback addresses are refused at connect time.
// A private address remains reachable: the check is aimed at the deployment.
// Redirects are not followed, and the process proxy is not used.
func healthGET(ctx context.Context, raw string) (*http.Response, error) {
	parsed, err := parseHealthURL(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, errHealthURL
	}
	return healthClient().Do(req)
}

func parseHealthURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errHealthURL
	}
	if healthMetadataName(parsed.Hostname()) {
		return nil, errHealthBlocked
	}
	if ip := net.ParseIP(parsed.Hostname()); ip != nil && !acceptedHealthIP(ip) {
		return nil, errHealthBlocked
	}
	return parsed, nil
}

func healthClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, errHealthURL
				}
				ips, err := resolveHealth(ctx, host)
				if err != nil {
					return nil, err
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func resolveHealth(ctx context.Context, host string) ([]net.IP, error) {
	host = strings.TrimSuffix(host, ".")
	if host == "" || healthMetadataName(host) {
		return nil, errHealthBlocked
	}
	if ip := net.ParseIP(host); ip != nil {
		if !acceptedHealthIP(ip) {
			return nil, errHealthBlocked
		}
		return []net.IP{ip}, nil
	}
	found, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(found) == 0 {
		return nil, errHealthURL
	}
	ips := make([]net.IP, 0, len(found))
	for _, item := range found {
		if !acceptedHealthIP(item.IP) {
			return nil, errHealthBlocked
		}
		ips = append(ips, item.IP)
	}
	return ips, nil
}

func healthMetadataName(host string) bool {
	switch strings.ToLower(strings.TrimSuffix(host, ".")) {
	case "metadata.google.internal", "metadata.google.com":
		return true
	default:
		return false
	}
}

func acceptedHealthIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return !ip.Equal(net.ParseIP("169.254.169.254")) && !ip.Equal(net.ParseIP("fd00:ec2::254"))
}
