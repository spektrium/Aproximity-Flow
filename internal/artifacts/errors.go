package artifacts

import "errors"

const (
	MaxFile    = 8 << 20
	MaxProject = 64 << 20
	MaxZipSize = 32 << 20
)

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrConflict    = errors.New("conflict")
	ErrInvalid     = errors.New("invalid")
	ErrUnavailable = errors.New("unavailable")
)
