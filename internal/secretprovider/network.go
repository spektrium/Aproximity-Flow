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
	if _, err := authorizeHost(ctx, parsed.Hostname(), policy); err != nil {
		return nil, err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed, nil
}

func authorizeHost(ctx context.Context, host string, policy NetworkPolicy) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" || metadataName(host) {
		return nil, fail(CategoryNetwork, false)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fail(CategoryUnavailable, true)
	}
	permitted := hostAllowed(host, policy.AllowedHosts)
	out := make([]net.IP, 0, len(ips))
	for _, item := range ips {
		ip := item.IP
		if metadataIP(ip) {
			return nil, fail(CategoryNetwork, false)
		}
		if ip.IsLoopback() && !policy.AllowLoopback && !permitted {
			return nil, fail(CategoryNetwork, false)
		}
		if blockedIP(ip) && !policy.AllowPrivate && !permitted {
			return nil, fail(CategoryNetwork, false)
		}
		out = append(out, ip)
	}
	return out, nil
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
	case "metadata.google.internal", "metadata.google.com":
		return true
	default:
		return false
	}
}

func metadataIP(ip net.IP) bool {
	return ip.Equal(net.ParseIP("169.254.169.254")) || ip.Equal(net.ParseIP("fd00:ec2::254"))
}

func blockedIP(ip net.IP) bool {
	return ip == nil || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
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
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fail(CategoryInvalidConfig, false)
			}
			ips, err := authorizeHost(ctx, host, policy)
			if err != nil {
				return nil, err
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
			if err != nil {
				return nil, err
			}
			remote, _, splitErr := net.SplitHostPort(conn.RemoteAddr().String())
			if splitErr != nil {
				conn.Close()
				return nil, fail(CategoryNetwork, false)
			}
			actual := net.ParseIP(remote)
			if actual == nil || metadataIP(actual) {
				conn.Close()
				return nil, fail(CategoryNetwork, false)
			}
			matched := false
			for _, ip := range ips {
				if ip.Equal(actual) {
					matched = true
					break
				}
			}
			if !matched {
				conn.Close()
				return nil, fail(CategoryNetwork, false)
			}
			return conn, nil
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
