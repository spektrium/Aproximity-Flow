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
	policy   int64
}

type cachedSession struct {
	session    Session
	token      Token
	refreshing chan struct{}
	generation uint64
}

type idleCloser interface {
	CloseIdleConnections()
}

// TokenCache keeps access tokens in memory, isolated by provider, configuration, and network policy.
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
	for key, entry := range c.entries {
		if key.id == id {
			c.dropLocked(key, entry)
		}
	}
}

func (c *TokenCache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, entry := range c.entries {
		c.dropLocked(key, entry)
	}
}

func (c *TokenCache) dropLocked(key cacheKey, entry *cachedSession) {
	if entry != nil && entry.refreshing != nil {
		close(entry.refreshing)
		entry.refreshing = nil
	}
	if entry != nil && entry.session != nil {
		closeIdle(entry.session)
	}
	delete(c.entries, key)
}

func closeIdle(session Session) {
	if session == nil {
		return
	}
	if closer, ok := session.(idleCloser); ok {
		closer.CloseIdleConnections()
	}
}

func (c *TokenCache) Session(ctx context.Context, id uuid.UUID, revision, policy int64, authenticate func(context.Context) (Session, Token, error)) (Session, error) {
	key := cacheKey{id: id, revision: revision, policy: policy}
	for {
		c.mu.Lock()
		entry := c.entries[key]
		now := c.now()
		if entry != nil && entry.token.ExpiresAt.After(now.Add(refreshSkew)) && entry.session != nil && entry.refreshing == nil {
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
		if entry == nil && len(c.entries) >= tokenCacheLimit {
			c.evictLocked()
			if len(c.entries) >= tokenCacheLimit {
				c.mu.Unlock()
				return nil, fail(CategoryUnavailable, true)
			}
		}
		if entry == nil {
			entry = &cachedSession{}
			c.entries[key] = entry
		}
		generation := entry.generation + 1
		entry.generation = generation
		entry.refreshing = make(chan struct{})
		wait := entry.refreshing
		c.mu.Unlock()

		session, token, err := authenticate(ctx)

		c.mu.Lock()
		current := c.entries[key]
		if current == entry && current.generation == generation && current.refreshing == wait {
			close(wait)
			current.refreshing = nil
			if err == nil {
				current.session = session
				current.token = token
			} else if current.session == nil {
				delete(c.entries, key)
			}
			c.mu.Unlock()
			if err != nil {
				return nil, err
			}
			return session, nil
		}
		c.mu.Unlock()
		closeIdle(session)
		if err != nil {
			return nil, err
		}
	}
}

func (c *TokenCache) evictLocked() {
	now := c.now()
	for key, entry := range c.entries {
		if entry.refreshing == nil && (entry.session == nil || !entry.token.ExpiresAt.After(now)) {
			delete(c.entries, key)
		}
	}
	for len(c.entries) >= tokenCacheLimit {
		var oldest cacheKey
		var found bool
		var soonest time.Time
		for key, entry := range c.entries {
			if entry.refreshing != nil {
				continue
			}
			if !found || entry.token.ExpiresAt.Before(soonest) {
				oldest = key
				soonest = entry.token.ExpiresAt
				found = true
			}
		}
		if !found {
			return
		}
		c.dropLocked(oldest, c.entries[oldest])
	}
}
