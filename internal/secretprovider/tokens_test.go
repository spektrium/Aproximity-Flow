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
			if _, err := cache.Session(context.Background(), id, 1, auth); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("refresh storm: %d", calls.Load())
	}
	cache.Invalidate(id)
	if _, err := cache.Session(context.Background(), id, 1, auth); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("invalidate: %d", calls.Load())
	}
}
