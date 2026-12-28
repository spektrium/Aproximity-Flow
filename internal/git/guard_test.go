package git

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardRejectsMetadataAndPrivateHosts(t *testing.T) {
	ctx := context.Background()
	if _, err := authorizeURL(ctx, "http://169.254.169.254/latest", []string{"169.254.169.254"}); err == nil {
		t.Fatal("metadata address was accepted")
	}
	if _, err := authorizeURL(ctx, "https://metadata.google.internal/", nil); err == nil {
		t.Fatal("metadata name was accepted")
	}
	if _, err := authorizeURL(ctx, "http://127.0.0.1:3000", nil); err == nil {
		t.Fatal("loopback without an allowlist was accepted")
	}
	allowed, err := authorizeURL(ctx, "http://127.0.0.1:3000/base", []string{"127.0.0.1"})
	if err != nil || allowed.Host != "127.0.0.1:3000" {
		t.Fatalf("allowlist: %v %+v", err, allowed)
	}
}

func TestRevokedTokenIsUnauthenticated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token live" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/version":
			_, _ = w.Write([]byte(`{"version":"test"}`))
		case "/api/v1/user":
			_, _ = w.Write([]byte(`{"login":"ada"}`))
		case "/api/v1/user/repos":
			_, _ = w.Write([]byte(`[{"id":7,"name":"flow","owner":{"login":"ada"},"clone_url":"http://127.0.0.1/ada/flow.git","default_branch":"main"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	base, err := authorizeURL(context.Background(), server.URL, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	client, err := newClient([]string{"127.0.0.1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := probe(context.Background(), client, base, "revoked"); err != ErrUnauthenticated {
		t.Fatalf("revoked: %v", err)
	}
	caps, err := probe(context.Background(), client, base, "live")
	if err != nil || strings.Join(caps, ",") != "version,user,repos" {
		t.Fatalf("probe %v %+v", err, caps)
	}
}

func TestSignatureUsesTheRawBody(t *testing.T) {
	body := []byte(`{"after":"0123456789abcdef0123456789abcdef01234567"}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	_, _ = mac.Write(body)
	if !validSignature(body, "secret", hex.EncodeToString(mac.Sum(nil))) {
		t.Fatal("matching signature was rejected")
	}
	if validSignature(body, "secret", hex.EncodeToString(mac.Sum(nil))+"00") {
		t.Fatal("a different signature was accepted")
	}
}
