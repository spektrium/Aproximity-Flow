package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRunnerTransportValidatesOriginsAndNeverRedirects(t *testing.T) {
	for _, raw := range []string{"ftp://ci.local", "https://someone:password@ci.local", "https://ci.local?token=leak", "https://ci.local#fragment", "https://ci.local/base", "http://ci.local:0", "http://ci.local:90000"} {
		if _, err := newProtocol(configFile{Server: raw, AllowHTTP: true}); err == nil {
			t.Errorf("unexpectedly accepted %q", raw)
		}
	}
	for _, raw := range []string{"https://ci.lab.local", "https://[fd00::10]:8443", "http://192.168.10.20:8080/"} {
		if _, err := newProtocol(configFile{Server: raw, AllowHTTP: true}); err != nil {
			t.Errorf("rejected usable origin %q: %v", raw, err)
		}
	}
	var forwarded atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		forwarded.Store(true)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	if _, err := newProtocol(configFile{Server: origin.URL}); err == nil {
		t.Fatal("HTTP without opt-in")
	}
	p, err := newProtocol(configFile{Server: origin.URL, AllowHTTP: true, Token: "private"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.http.CloseIdleConnections()
	if err := p.call(t.Context(), "enroll", nil, map[string]string{"token": "enrollment"}, true, uuid.Nil, nil); err == nil || forwarded.Load() {
		t.Fatalf("the redirect should have been rejected: %v", err)
	}
}

func TestRunnerTransportUsesCustomCAAndRejectsAnUntrustedEndpoint(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	cfg := configFile{Server: server.URL}
	p, err := newProtocol(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.call(t.Context(), "heartbeat", nil, nil, false, uuid.Nil, nil); err == nil || temporary(err) {
		t.Fatalf("untrusted CA should be rejected as a permanent error: %v", err)
	}
	p.http.CloseIdleConnections()
	cfg.CAFile = filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(cfg.CAFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err = newProtocol(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.http.CloseIdleConnections()
	if err := p.call(t.Context(), "heartbeat", nil, nil, false, uuid.Nil, nil); err != nil {
		t.Fatalf("custom CA: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.call(ctx, "heartbeat", nil, nil, false, uuid.Nil, nil); err == nil {
		t.Fatal("canceled request succeeded")
	}
}

func TestRunnerTransportAcceptsRotatedLeafUnderSameCA(t *testing.T) {
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test runner CA"}, IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	root, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf := func(number int64) *tls.Certificate {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(number), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
		if err != nil {
			t.Fatal(err)
		}
		return &tls.Certificate{Certificate: [][]byte{der, root}, PrivateKey: key}
	}
	var current atomic.Pointer[tls.Certificate]
	current.Store(leaf(2))
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer existing-identity" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{*current.Load()}}, nil
	}}
	server.StartTLS()
	defer server.Close()
	bundle := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(bundle, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root}), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := newProtocol(configFile{Server: server.URL, CAFile: bundle, Token: "existing-identity"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.http.CloseIdleConnections()
	if err := p.call(t.Context(), "diagnose", nil, nil, true, uuid.Nil, nil); err != nil {
		t.Fatal(err)
	}
	p.http.CloseIdleConnections()
	current.Store(leaf(3))
	if err := p.call(t.Context(), "diagnose", nil, nil, true, uuid.Nil, nil); err != nil {
		t.Fatalf("same credential and CA after rotation: %v", err)
	}
}
