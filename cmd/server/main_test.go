package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr, nil); code != 0 {
		t.Fatalf("help %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "migrate down --yes") {
		t.Fatalf("help text: %s", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"--version"}, &stdout, &stderr, nil); code != 0 {
		t.Fatalf("version %d", code)
	}
	if strings.TrimSpace(stdout.String()) == "" {
		t.Fatal("empty version")
	}
}

func TestMigrateRefusesWithoutConfirmation(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"migrate", "down"}, &stdout, &stderr, []string{
		"AFLOW_DATABASE_URL=postgres://flow:secret@127.0.0.1:1/flow?sslmode=disable",
	})
	if code != 2 {
		t.Fatalf("code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--yes") {
		t.Fatalf("stderr %s", stderr.String())
	}
	if strings.Contains(stderr.String(), "secret") {
		t.Fatal("secret leaked")
	}
}

func TestMigrateUnknownAndMissingDatabase(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate", "sideways"}, &stdout, &stderr, nil); code != 2 {
		t.Fatalf("code %d", code)
	}
	stderr.Reset()
	if code := run([]string{"migrate", "up"}, &stdout, &stderr, nil); code != 1 {
		t.Fatalf("code %d stderr %s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "postgres://") {
		t.Fatal("url leaked")
	}
	if code := run([]string{"nope"}, &stdout, &stderr, nil); code != 2 {
		t.Fatalf("unknown code %d", code)
	}
}

func TestParseMigrateArgs(t *testing.T) {
	direction, yes, err := parseMigrateArgs([]string{"down", "--yes"})
	if err != nil || direction != "down" || !yes {
		t.Fatalf("%s %v %v", direction, yes, err)
	}
	if _, _, err := parseMigrateArgs([]string{"up", "--yes"}); err == nil {
		t.Fatal("expected error")
	}
	if _, _, err := parseMigrateArgs([]string{"status", "extra"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestShutdownWaitsAndMarksDraining(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var draining atomic.Bool
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/block" {
				close(entered)
				<-release
			}
			w.WriteHeader(http.StatusNoContent)
		}),
		ReadHeaderTimeout: time.Second,
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()

	go func() {
		res, err := http.Get("http://" + ln.Addr().String() + "/block")
		if err == nil {
			_ = res.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not start")
	}

	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		done <- shutdown(ctx, srv, &draining)
	}()

	select {
	case err := <-done:
		t.Fatalf("shutdown returned before the request finished: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	if !draining.Load() {
		t.Fatal("draining was not set")
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not finish")
	}
}
