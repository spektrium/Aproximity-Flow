package secretprovider

import (
	"context"
	"net"
	"net/http"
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

func TestAddressClassDeniesMetadataAndLinkLocal(t *testing.T) {
	for _, raw := range []string{"169.254.169.254", "169.254.170.2", "100.100.100.200", "fd00:ec2::254", "::ffff:169.254.169.254", "169.254.1.1", "0.0.0.0", "224.0.0.1", "192.0.2.1", "2001:db8::1", "100::1"} {
		if addressClass(net.ParseIP(raw)) != "metadata" && addressClass(net.ParseIP(raw)) != "special" {
			t.Fatalf("%s class %s", raw, addressClass(net.ParseIP(raw)))
		}
	}
	if addressClass(net.ParseIP("10.1.1.1")) != "private" {
		t.Fatal("private")
	}
	if _, err := authorizeHost(context.Background(), "fe80::1%eth0", NetworkPolicy{AllowPrivate: true}); err == nil {
		t.Fatal("zone")
	}
	if _, err := authorizeHost(context.Background(), "169.254.169.254", NetworkPolicy{AllowPrivate: true}); err == nil {
		t.Fatal("metadata allowed")
	}
}

func TestTransportDoesNotUseEnvironmentProxy(t *testing.T) {
	client, err := newHTTPClient(NetworkPolicy{}, "")
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Fatal("proxy")
	}
}
