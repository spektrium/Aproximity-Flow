package deploy

import "errors"

var (
	errInvalid   = errors.New("invalid")
	ErrInvalid   = errInvalid
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("conflict")
	ErrRevoked   = errors.New("revoked")
)

// TerminalStatus is a job status that finishes the job row.
func TerminalStatus(status string) bool {
	switch status {
	case "failed", "approval_rejected", "approval_expired", "skipped", "canceled", "succeeded":
		return true
	default:
		return false
	}
}
