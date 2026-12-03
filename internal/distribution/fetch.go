package distribution

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Allow reports whether an artifact URL belongs to the configured distribution host.
// A checksum or URL from any other host is refused, including redirects.
func Allow(distributionURL, artifactURL string, insecure bool) error {
	base, err := parseDistribution(distributionURL, insecure)
	if err != nil {
		return err
	}
	artifact, err := url.Parse(strings.TrimSpace(artifactURL))
	if err != nil || artifact.Host == "" || artifact.User != nil || artifact.RawQuery != "" || artifact.Fragment != "" {
		return ErrInvalid
	}
	if !strings.EqualFold(artifact.Host, base.Host) || artifact.Scheme != base.Scheme {
		return ErrInvalid
	}
	if forbiddenHost(artifact.Hostname()) {
		return ErrInvalid
	}
	return nil
}

func parseDistribution(raw string, insecure bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, ErrInvalid
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !insecure {
			return nil, ErrInvalid
		}
	default:
		return nil, ErrInvalid
	}
	if forbiddenHost(parsed.Hostname()) {
		return nil, ErrInvalid
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed, nil
}

func forbiddenHost(host string) bool {
	if metadataName(host) {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && metadataIP(ip) {
		return true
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

// Client fetches only the configured distribution host. TLS verification stays on.
func Client(distributionURL, caPEM string, insecure bool, timeout time.Duration) (*http.Client, *url.URL, error) {
	base, err := parseDistribution(distributionURL, insecure)
	if err != nil {
		return nil, nil, err
	}
	var roots *x509.CertPool
	if strings.TrimSpace(caPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, nil, ErrInvalid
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
			if !strings.EqualFold(host, base.Hostname()) || forbiddenHost(host) {
				return nil, ErrInvalid
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, ErrUnavailable
			}
			for _, item := range ips {
				if metadataIP(item.IP) {
					return nil, ErrInvalid
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 1 {
				return ErrInvalid
			}
			return nil
		},
	}
	return client, base, nil
}

// OpenGET downloads one allowed URL. The caller checks the checksum.
func OpenGET(ctx context.Context, client *http.Client, raw, token string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, ErrInvalid
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, ErrUnavailable
	}
	return res.Body, nil
}
