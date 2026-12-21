package secretprovider

import (
	"context"
	"math/rand"
	"time"
)

func withRetry(ctx context.Context, attempts int, fn func(context.Context) error) error {
	if attempts < 1 {
		attempts = 1
	}
	var last error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return failCause(CategoryTimeout, true, err)
		}
		last = fn(ctx)
		if last == nil {
			return nil
		}
		var typed *Error
		if !asError(last, &typed) || !typed.Retryable || i == attempts-1 {
			return last
		}
		delay := time.Duration(50*(1<<i))*time.Millisecond + time.Duration(rand.Intn(40))*time.Millisecond
		if typed.RetryAfter > 0 {
			delay = time.Duration(typed.RetryAfter) * time.Second
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return failCause(CategoryTimeout, true, ctx.Err())
		case <-timer.C:
		}
	}
	return last
}

func asError(err error, dest **Error) bool {
	if err == nil {
		return false
	}
	typed, ok := err.(*Error)
	if ok {
		*dest = typed
		return true
	}
	return false
}
