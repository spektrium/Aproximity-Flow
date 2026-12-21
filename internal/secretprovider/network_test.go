package secretprovider

import (
	"context"
	"testing"
)

func TestAuthorizeURLRejectsUserinfoAndMetadata(t *testing.T) {
	policy := NetworkPolicy{AllowHTTP: true, AllowLoopback: true, AllowPrivate: true}
	if _, err := authorizeURL(context.Background(), "https://user:pass@example.com", policy); err == nil {
		t.Fatal("userinfo")
	}
	if _, err := authorizeURL(context.Background(), "ftp://example.com", policy); err == nil {
		t.Fatal("scheme")
	}
	if _, err := authorizeURL(context.Background(), "https://169.254.169.254/", policy); err == nil {
		t.Fatal("metadata ip")
	}
	if _, err := authorizeURL(context.Background(), "http://example.com", NetworkPolicy{}); err == nil {
		t.Fatal("http denied by default")
	}
}

func TestAuthorizeHostHonorsLoopbackPolicy(t *testing.T) {
	if _, err := authorizeHost(context.Background(), "127.0.0.1", NetworkPolicy{}); err == nil {
		t.Fatal("loopback denied")
	}
	if _, err := authorizeHost(context.Background(), "127.0.0.1", NetworkPolicy{AllowLoopback: true}); err != nil {
		t.Fatal(err)
	}
}
