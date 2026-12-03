package deploy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthURLBlocksMetadataAndLoopback(t *testing.T) {
	for _, raw := range []string{
		"http://169.254.169.254/latest/meta-data",
		"http://[fd00:ec2::254]/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://metadata.google.com/",
		"http://127.0.0.1/health",
		"http://[::1]/health",
		"http://user:secret@app.example/health",
		"file:///etc/passwd",
		"https://",
	} {
		if _, err := parseHealthURL(raw); err == nil {
			t.Fatalf("%s accepted", raw)
		}
	}
	parsed, err := parseHealthURL("https://app.example/health")
	if err != nil || parsed.Hostname() != "app.example" {
		t.Fatal(err)
	}
	if parsed, err := parseHealthURL("http://10.1.2.3/health"); err != nil || parsed.Hostname() != "10.1.2.3" {
		t.Fatal(err)
	}
}

func TestAcceptedHealthIP(t *testing.T) {
	if acceptedHealthIP(net.ParseIP("10.1.2.3")) != true || acceptedHealthIP(net.ParseIP("8.8.8.8")) != true {
		t.Fatal("deployment addresses rejected")
	}
	for _, raw := range []string{"127.0.0.1", "::1", "169.254.169.254", "169.254.1.1", "fd00:ec2::254", "0.0.0.0", "224.0.0.1"} {
		if acceptedHealthIP(net.ParseIP(raw)) {
			t.Fatal(raw)
		}
	}
}

func TestHealthClientDoesNotDialLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("health check reached loopback")
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := healthGET(ctx, server.URL)
	if !errors.Is(err, errHealthBlocked) {
		t.Fatal(err)
	}
}
