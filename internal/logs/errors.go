package logs

import "errors"

const (
	MaxChunk = 64 * 1024
	MaxSpool = 8 * 1024 * 1024
	PageSize = 200
)

var (
	ErrNotFound        = errors.New("not found")
	ErrForbidden       = errors.New("forbidden")
	ErrConflict        = errors.New("conflict")
	ErrInvalid         = errors.New("invalid")
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrUnavailable     = errors.New("unavailable")
	ErrStale           = errors.New("stale")
)
