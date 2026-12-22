package variables

import "errors"

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrSecretInUse = errors.New("secret in use")
	ErrConflict    = errors.New("conflict")
	ErrInvalid     = errors.New("invalid")
	ErrUnavailable = errors.New("unavailable")
	// ErrMasksGone means an external secret was delivered and the in-memory
	// masks are no longer present. Stored chunks may still be shown because
	// they were redacted at ingest. New chunks must fail closed.
	ErrMasksGone = errors.New("external masks unavailable")
)
