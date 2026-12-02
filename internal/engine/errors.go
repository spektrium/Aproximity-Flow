package engine

import "errors"

var (
	ErrNotFound        = errors.New("not found")
	ErrForbidden       = errors.New("forbidden")
	ErrConflict        = errors.New("conflict")
	ErrStale           = errors.New("stale")
	ErrInvalid         = errors.New("invalid")
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrUnsupported     = errors.New("unsupported")
	ErrSessionBusy     = errors.New("runner session does not own this identity")
	ErrDeliverySeen    = errors.New("webhook delivery already recorded")
	ErrConfirmUnknown  = errors.New("previous execution has an unknown outcome")
	ErrTriggerIgnored  = errors.New("trigger does not start this pipeline")
)
