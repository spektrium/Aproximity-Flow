package secretprovider

import (
	"errors"
	"fmt"
)

// Category is a stable, user-safe failure class. It never includes upstream bodies.
type Category string

const (
	CategoryAuthFailed       Category = "authentication_failed"
	CategoryPermissionDenied Category = "permission_denied"
	CategoryNotFound         Category = "secret_not_found"
	CategoryUnavailable      Category = "provider_unavailable"
	CategoryInvalidConfig    Category = "invalid_configuration"
	CategoryTLS              Category = "tls_verification_failed"
	CategoryRateLimited      Category = "rate_limited"
	CategoryTimeout          Category = "request_timeout"
	CategoryUnsupported      Category = "unsupported_capability"
	CategoryDisabled         Category = "provider_disabled"
	CategoryMapping          Category = "invalid_mapping"
	CategoryNetwork          Category = "network_policy_denied"
	CategoryConflict         Category = "conflict"
	CategoryInUse            Category = "provider_in_use"
)

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrInvalid     = errors.New("invalid")
	ErrConflict    = errors.New("conflict")
	ErrUnavailable = errors.New("unavailable")
	ErrInUse       = errors.New("provider in use")
)

// Error is a typed provider failure. Error() is safe to log.
type Error struct {
	Category   Category
	Retryable  bool
	RetryAfter int
	cause      error
}

func (e *Error) Error() string {
	if e == nil {
		return "provider error"
	}
	return string(e.Category)
}

func (e *Error) Unwrap() error { return e.cause }

func fail(category Category, retryable bool) *Error {
	return &Error{Category: category, Retryable: retryable}
}

func failCause(category Category, retryable bool, cause error) *Error {
	return &Error{Category: category, Retryable: retryable, cause: cause}
}

// PublicMessage returns a short explanation without secrets or upstream bodies.
func PublicMessage(err error) string {
	var typed *Error
	if errors.As(err, &typed) {
		switch typed.Category {
		case CategoryAuthFailed:
			return "The secret provider rejected the stored credentials."
		case CategoryPermissionDenied:
			return "The secret provider denied access to the requested reference."
		case CategoryNotFound:
			return "The referenced secret was not found."
		case CategoryUnavailable:
			return "The secret provider is unavailable."
		case CategoryInvalidConfig:
			return "The secret provider configuration is not valid."
		case CategoryTLS:
			return "TLS verification with the secret provider failed."
		case CategoryRateLimited:
			return "The secret provider rate-limited the request."
		case CategoryTimeout:
			return "The secret provider request timed out."
		case CategoryUnsupported:
			return "The secret provider does not support this operation."
		case CategoryDisabled:
			return "The secret provider is disabled."
		case CategoryMapping:
			return "The secret reference is outside the allowed mapping."
		case CategoryNetwork:
			return "The secret provider address is not allowed by platform policy."
		case CategoryInUse:
			return "The secret provider is still referenced by project secrets."
		default:
			return "The secret provider request failed."
		}
	}
	if errors.Is(err, ErrInUse) {
		return "The secret provider is still referenced by project secrets."
	}
	return "The secret provider request failed."
}

func categoryOf(err error) Category {
	var typed *Error
	if errors.As(err, &typed) {
		return typed.Category
	}
	return CategoryUnavailable
}

func wrapInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}
