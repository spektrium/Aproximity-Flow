package secretprovider

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

type cacheKey struct {
	id       uuid.UUID
	revision int64
}

type cachedSession struct {
	session    Session
	token      Token
	refreshing chan struct{}
}

// TokenCache keeps access tokens in memory, isolated by provider ID and revision.
type TokenCache struct {
	mu      sync.Mutex
	entries map[cacheKey]*cachedSession
	now     func() time.Time
}

func NewTokenCache() *TokenCache {
	return &TokenCache{entries: map[cacheKey]*cachedSession{}, now: func() time.Time { return time.Now().UTC() }}
}

func (c *TokenCache) Invalidate(id uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.entries {
		if key.id == id {
			delete(c.entries, key)
		}
	}
}

func (c *TokenCache) Session(ctx context.Context, id uuid.UUID, revision int64, authenticate func(context.Context) (Session, Token, error)) (Session, error) {
	key := cacheKey{id: id, revision: revision}
	for {
		c.mu.Lock()
		entry := c.entries[key]
		now := c.now()
		if entry != nil && entry.token.ExpiresAt.After(now.Add(refreshSkew)) && entry.session != nil {
			session := entry.session
			c.mu.Unlock()
			return session, nil
		}
		if entry != nil && entry.refreshing != nil {
			wait := entry.refreshing
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, failCause(CategoryTimeout, true, ctx.Err())
			case <-wait:
				continue
			}
		}
		if entry == nil {
			entry = &cachedSession{}
			c.entries[key] = entry
			if len(c.entries) > tokenCacheLimit {
				c.evictLocked()
			}
		}
		entry.refreshing = make(chan struct{})
		wait := entry.refreshing
		c.mu.Unlock()

		session, token, err := authenticate(ctx)

		c.mu.Lock()
		entry = c.entries[key]
		if entry != nil {
			close(wait)
			entry.refreshing = nil
			if err == nil {
				entry.session = session
				entry.token = token
			} else if entry.session == nil {
				delete(c.entries, key)
			}
		}
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return session, nil
	}
}

func (c *TokenCache) evictLocked() {
	now := c.now()
	for key, entry := range c.entries {
		if entry.refreshing == nil && (entry.session == nil || !entry.token.ExpiresAt.After(now)) {
			delete(c.entries, key)
		}
	}
}
