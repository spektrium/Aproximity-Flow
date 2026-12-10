// Package blobstore provides physical storage for application-owned objects.
package blobstore

import (
	"context"
	"errors"
	"io"
	"math"
)

var (
	ErrTooLarge = errors.New("blob exceeds its byte limit")
	ErrKey      = errors.New("invalid blob key")
	ErrExists   = errors.New("blob already exists")
)

type Backend interface {
	Put(context.Context, string, io.Reader) (int64, string, error)
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

// Limit checks cancellation and fails on excess input instead of truncating it.
func Limit(ctx context.Context, r io.Reader, limit int64) io.Reader {
	if limit < 0 {
		limit = 0
	}
	return &limitedReader{ctx: ctx, reader: r, remaining: limit}
}

type limitedReader struct {
	ctx       context.Context
	reader    io.Reader
	remaining int64
}

func (r *limitedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if r.remaining < math.MaxInt64 && int64(len(p)) > r.remaining {
		p = p[:r.remaining+1]
	}
	n, err := r.reader.Read(p)
	if int64(n) > r.remaining {
		return 0, ErrTooLarge
	}
	r.remaining -= int64(n)
	return n, err
}
