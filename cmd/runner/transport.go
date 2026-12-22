package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/runnerauth"
)

type protocol struct {
	server       *url.URL
	token        string
	session      uuid.UUID
	http         *http.Client
	tls          *tls.Config
	advertiseABI atomic.Int32
}

func newProtocol(cfg configFile) (*protocol, error) {
	server, err := runnerauth.ParseOrigin(cfg.Server)
	if err != nil {
		return nil, err
	}
	if server.Scheme == "http" && !cfg.AllowHTTP {
		return nil, errors.New("cleartext runner transport requires --allow-insecure-http")
	}
	if cfg.CAFile != "" && server.Scheme != "https" {
		return nil, errors.New("custom CA requires HTTPS")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		roots, err := x509.SystemCertPool()
		if err != nil {
			return nil, errors.New("could not load the system trust store")
		}
		pem, err := readPrivateLimit(cfg.CAFile, 2<<20, false)
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("could not load CA certificates")
		}
		tlsConfig.RootCAs = roots
	}
	transport := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		DialContext:     (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig: tlsConfig, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 5 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: 60 * time.Second,
		MaxIdleConns: 12, MaxIdleConnsPerHost: 12, MaxConnsPerHost: 32, MaxResponseHeaderBytes: 64 << 10,
	}
	return &protocol{server: server, token: cfg.Token, tls: tlsConfig, http: &http.Client{
		Transport: transport, Timeout: 35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

var errEmpty = errors.New("empty response")

type responseError struct {
	status int
	code   string
	wait   time.Duration
}

func (e *responseError) Error() string {
	switch e.code {
	case "unsupported", "runner_session_busy", "maintenance", "stale", "tls_required":
		return fmt.Sprintf("%s (HTTP %d)", e.code, e.status)
	default:
		return fmt.Sprintf("runner API rejected the request (HTTP %d)", e.status)
	}
}

func (p *protocol) call(ctx context.Context, path string, query url.Values, body any, auth bool, key uuid.UUID, dest any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	endpoint := *p.server
	endpoint.Path = "/runner/v1/" + path
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), reader)
	if err != nil {
		return errors.New("could not build runner request")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+p.token)
		if p.session != uuid.Nil {
			req.Header.Set(runnerauth.SessionHeader, p.session.String())
		}
	}
	if path == "acquire" {
		req.Header.Set(engine.SecretCapabilityHeader, "1")
	}
	if key != uuid.Nil {
		req.Header.Set("Idempotency-Key", key.String())
	}
	result, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer result.Body.Close()
	maxResponse := 1 << 20
	if path == "acquire" {
		maxResponse = 32 << 20
	}
	payload, err := io.ReadAll(io.LimitReader(result.Body, int64(maxResponse)+1))
	if err != nil {
		return err
	}
	if len(payload) > maxResponse {
		return errors.New("runner response exceeds the size limit")
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return protocolError(result, payload)
	}
	if dest == nil {
		return nil
	}
	if result.StatusCode == http.StatusNoContent {
		return errEmpty
	}
	if err := json.Unmarshal(payload, dest); err != nil {
		return errors.New("invalid runner API response")
	}
	return nil
}

func protocolError(response *http.Response, payload []byte) error {
	var envelope struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(payload, &envelope)
	return &responseError{response.StatusCode, envelope.Code, retryAfter(response.Header.Get("Retry-After"))}
}

func retryAfter(raw string) time.Duration {
	if seconds, err := strconv.Atoi(raw); err == nil && seconds >= 0 {
		return time.Duration(min(600, seconds)) * time.Second
	}
	if date, err := http.ParseTime(raw); err == nil {
		return min(10*time.Minute, max(0, time.Until(date)))
	}
	return 0
}

func temporary(err error) bool {
	var response *responseError
	if errors.As(err, &response) {
		return response.status == http.StatusTooManyRequests || response.status >= 500 || response.code == "runner_session_busy"
	}
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) {
		return false
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
}

func diagnostic(err error) string {
	var response *responseError
	var dns *net.DNSError
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var op *net.OpError
	switch {
	case errors.As(err, &response):
		switch {
		case response.status == http.StatusUnauthorized || response.code == "unauthenticated":
			return "invalid registration token or runner credential"
		case response.code == "unsupported":
			return "unsupported server version"
		case response.status == http.StatusConflict && response.code == "conflict":
			return "expired token or runner already registered"
		case response.status == http.StatusForbidden && response.code == "tls_required":
			return "server requires HTTPS for runners"
		case response.status == http.StatusForbidden:
			return "permission denied"
		default:
			return response.Error()
		}
	case errors.As(err, &dns):
		return "server DNS lookup failed"
	case errors.As(err, &unknown), errors.As(err, &host), errors.As(err, &invalid):
		return "server TLS certificate verification failed"
	case errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		return "connection timeout"
	case errors.As(err, &op) && op.Timeout():
		return "connection timeout"
	case errors.As(err, &op) && strings.Contains(strings.ToLower(op.Err.Error()), "refused"):
		return "connection refused"
	default:
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "connection refused") {
			return "connection refused"
		}
		return "runner connection failed"
	}
}
