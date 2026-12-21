package secretprovider

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

type stubSession struct{}

func (stubSession) ResolveSecret(context.Context, Reference) (Resolved, error) {
	return Resolved{}, nil
}
func (stubSession) ListSecretMetadata(context.Context, string, string, string) ([]Metadata, error) {
	return nil, nil
}
func (stubSession) ListProjects(context.Context) ([]ExternalProject, error) { return nil, nil }
func (stubSession) ListFolders(context.Context, string, string, string) ([]Folder, error) {
	return nil, nil
}
func (stubSession) Ping(context.Context) error { return nil }

func TestTokenCacheSingleflight(t *testing.T) {
	cache := NewTokenCache()
	id := uuid.New()
	var calls atomic.Int32
	auth := func(context.Context) (Session, Token, error) {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)
		return stubSession{}, Token{AccessToken: "t", ExpiresAt: time.Now().Add(time.Hour)}, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := cache.Session(context.Background(), id, 1, 1, auth); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("refresh storm: %d", calls.Load())
	}
	cache.Invalidate(id)
	if _, err := cache.Session(context.Background(), id, 1, 1, auth); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("invalidate: %d", calls.Load())
	}
}

func TestTokenCacheDropsRefreshInterruptedByInvalidate(t *testing.T) {
	cache := NewTokenCache()
	id := uuid.New()
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	auth := func(context.Context) (Session, Token, error) {
		n := calls.Add(1)
		if n == 1 {
			close(started)
			<-release
		}
		return stubSession{}, Token{AccessToken: "token", ExpiresAt: time.Now().Add(time.Hour)}, nil
	}
	done := make(chan error, 1)
	go func() {
		_, err := cache.Session(context.Background(), id, 3, 4, auth)
		done <- err
	}()
	<-started
	cache.Invalidate(id)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("interrupted refresh was kept: %d", calls.Load())
	}
	if _, err := cache.Session(context.Background(), id, 3, 4, auth); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("replacement was not cached: %d", calls.Load())
	}
}

func TestDeliveryDigestIsKeyed(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	left := deliveryDigest(key, id, "TOKEN", "value")
	right := deliveryDigest(key, id, "TOKEN", "value")
	other := deliveryDigest(key, id, "TOKEN", "other")
	plain := deliveryDigest([]byte("abcdefghijklmnopqrstuvwxyz012345"), id, "TOKEN", "value")
	if left != right || left == other || left == plain || len(left) != 64 {
		t.Fatalf("digest mismatch")
	}
}
