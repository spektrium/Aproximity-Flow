package git

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func authorizeURL(ctx context.Context, raw string, allow []string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, ErrInvalid
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !hostAllowed(parsed.Hostname(), allow) {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	if _, err := authorizeHost(ctx, parsed.Hostname(), allow); err != nil {
		return nil, err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed, nil
}

func authorizeHost(ctx context.Context, host string, allow []string) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" || metadataName(host) {
		return nil, ErrInvalid
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, ErrInvalid
	}
	permitted := hostAllowed(host, allow)
	out := make([]net.IP, 0, len(ips))
	for _, item := range ips {
		ip := item.IP
		if metadataIP(ip) {
			return nil, ErrInvalid
		}
		if blockedIP(ip) && !permitted {
			return nil, ErrInvalid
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
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

func newClient(allow []string, caPEM string) (*http.Client, error) {
	var roots *x509.CertPool
	if strings.TrimSpace(caPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, ErrInvalid
		}
		roots = pool
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, ErrInvalid
			}
			ips, err := authorizeHost(ctx, host, allow)
			if err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
	}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 2 {
				return ErrInvalid
			}
			if req.URL.User != nil {
				return ErrInvalid
			}
			if req.URL.Scheme == "http" && !hostAllowed(req.URL.Hostname(), allow) {
				return ErrInvalid
			}
			if _, err := authorizeHost(req.Context(), req.URL.Hostname(), allow); err != nil {
				return err
			}
			return nil
		},
	}, nil
}
