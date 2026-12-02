package artifacts

import "errors"

const (
	// MaxFile is the JSON upload used for small workspace files. Build artifacts use MaxStream.
	MaxFile    = 8 << 20
	MaxStream  = 128 << 20
	MaxProject = 1 << 30
	MaxZipSize = 32 << 20
)

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrConflict    = errors.New("conflict")
	ErrInvalid     = errors.New("invalid")
	ErrTooLarge    = errors.New("too large")
	ErrUnavailable = errors.New("unavailable")
)
