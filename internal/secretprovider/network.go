package secretprovider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func authorizeURL(ctx context.Context, raw string, policy NetworkPolicy) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fail(CategoryInvalidConfig, false)
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !policy.AllowHTTP {
			return nil, fail(CategoryNetwork, false)
		}
	default:
		return nil, fail(CategoryInvalidConfig, false)
	}
	if strings.Contains(parsed.Hostname(), "%") {
		return nil, fail(CategoryNetwork, false)
	}
	if _, err := authorizeHost(ctx, parsed.Hostname(), policy); err != nil {
		return nil, err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed, nil
}

func authorizeHost(ctx context.Context, host string, policy NetworkPolicy) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" || strings.Contains(host, "%") || metadataName(host) {
		return nil, fail(CategoryNetwork, false)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fail(CategoryUnavailable, true)
	}
	permitted := hostAllowed(host, policy.AllowedHosts)
	out := make([]net.IP, 0, len(ips))
	for _, item := range ips {
		ip := normalizeIP(item.IP)
		switch addressClass(ip) {
		case "metadata", "special":
			return nil, fail(CategoryNetwork, false)
		case "loopback":
			if !policy.AllowLoopback && !permitted {
				return nil, fail(CategoryNetwork, false)
			}
		case "private":
			if !policy.AllowPrivate && !permitted {
				return nil, fail(CategoryNetwork, false)
			}
		case "public":
		default:
			return nil, fail(CategoryNetwork, false)
		}
		out = append(out, ip)
	}
	return out, nil
}

func sameEndpoint(left, right string) bool {
	a, errA := url.Parse(strings.TrimRight(strings.TrimSpace(left), "/"))
	b, errB := url.Parse(strings.TrimRight(strings.TrimSpace(right), "/"))
	if errA != nil || errB != nil || a.Host == "" || b.Host == "" {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func hostAllowed(host string, allow []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, item := range allow {
		if strings.ToLower(strings.TrimSpace(item)) == host {
			return true
		}
	}
	return false
}

func metadataName(host string) bool {
	switch strings.ToLower(strings.TrimSuffix(host, ".")) {
	case "metadata.google.internal", "metadata.google.com", "metadata.azure.com", "instance-data", "metadata.aliyun.com":
		return true
	default:
		return false
	}
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}

func metadataIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return false
	}
	for _, raw := range []string{"169.254.169.254", "169.254.170.2", "100.100.100.200", "fd00:ec2::254"} {
		if ip.Equal(net.ParseIP(raw)) {
			return true
		}
	}
	return false
}

func addressClass(ip net.IP) string {
	ip = normalizeIP(ip)
	if ip == nil || metadataIP(ip) {
		return "metadata"
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || specialUse(ip) {
		return "special"
	}
	if ip.IsLoopback() {
		return "loopback"
	}
	if ip.IsPrivate() || carrierGradeNAT(ip) {
		return "private"
	}
	if !ip.IsGlobalUnicast() {
		return "special"
	}
	return "public"
}

func carrierGradeNAT(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	return v4[0] == 100 && v4[1]&0xc0 == 64
}

func specialUse(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		for _, prefix := range []string{"2001:db8::/32", "100::/64"} {
			_, network, err := net.ParseCIDR(prefix)
			if err == nil && network.Contains(ip) {
				return true
			}
		}
		return false
	}
	for _, prefix := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "198.18.0.0/15", "192.0.0.0/24", "240.0.0.0/4"} {
		_, network, err := net.ParseCIDR(prefix)
		if err == nil && network.Contains(v4) {
			return true
		}
	}
	return false
}

func newHTTPClient(policy NetworkPolicy, caPEM string) (*http.Client, error) {
	var roots *x509.CertPool
	if strings.TrimSpace(caPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, fail(CategoryInvalidConfig, false)
		}
		roots = pool
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fail(CategoryInvalidConfig, false)
			}
			ips, err := authorizeHost(ctx, host, policy)
			if err != nil {
				return nil, err
			}
			var last error
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err != nil {
					last = err
					continue
				}
				remote, _, splitErr := net.SplitHostPort(conn.RemoteAddr().String())
				actual := normalizeIP(net.ParseIP(remote))
				if splitErr != nil || actual == nil || addressClass(actual) == "metadata" || addressClass(actual) == "special" || !actual.Equal(ip) {
					conn.Close()
					return nil, fail(CategoryNetwork, false)
				}
				return conn, nil
			}
			if last != nil {
				return nil, last
			}
			return nil, fail(CategoryUnavailable, true)
		},
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   false,
		MaxIdleConns:        8,
		IdleConnTimeout:     30 * time.Second,
	}
	return &http.Client{
		Timeout:   defaultTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 2 {
				return fail(CategoryNetwork, false)
			}
			if req.URL.User != nil {
				return fail(CategoryNetwork, false)
			}
			origin := via[0].URL
			if !strings.EqualFold(req.URL.Scheme, origin.Scheme) || !strings.EqualFold(req.URL.Host, origin.Host) {
				req.Header.Del("Authorization")
				return fail(CategoryNetwork, false)
			}
			if _, err := authorizeHost(req.Context(), req.URL.Hostname(), policy); err != nil {
				return err
			}
			return nil
		},
	}, nil
}

func classifyTransport(err error) error {
	if err == nil {
		return nil
	}
	var typed *Error
	if errors.As(err, &typed) {
		return typed
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return failCause(CategoryTimeout, true, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return failCause(CategoryTimeout, true, err)
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "tls") || strings.Contains(msg, "x509") || strings.Contains(msg, "certificate") {
		return failCause(CategoryTLS, false, err)
	}
	return failCause(CategoryUnavailable, true, err)
}
