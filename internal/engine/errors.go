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
	ErrRefUnresolved   = errors.New("git ref could not be resolved")
	ErrLaunchChanged   = errors.New("git ref changed after launch preview")
	errOccurrenceHeld  = errors.New("schedule occurrence already reserved")
	// ErrArtifactCollision means two producer jobs in one run published the same relative path.
	ErrArtifactCollision = errors.New("artifact paths collide")
)

// errCollisionConsumed commits the failed consumer and tells Acquire to poll again.
var errCollisionConsumed = errors.New("artifact collision recorded")
