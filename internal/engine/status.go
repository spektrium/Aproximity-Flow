package engine

// Job facts used to derive a pipeline status. The engine applies this only
// after it has moved jobs that cancellation or a finished dependency already settled.
type JobFact struct {
	Status       string
	Manual       bool
	Optional     bool
	AllowFailure bool
}

// PipelineStatus applies the v1 priority:
// executing work, then runnable queued work, then unknown ownership, then an
// explicit cancel, a required failure, a blocking manual job, or success.
// An optional manual job does not keep the pipeline blocked.
// A required failure stays hidden while other work is still active.
func PipelineStatus(jobs []JobFact, cancelRequested bool) string {
	executing := false
	queued := false
	pending := false
	unknown := false
	requiredFailed := false
	blockingManual := false
	waiting := false
	for _, job := range jobs {
		switch job.Status {
		case "leased", "running":
			executing = true
		case "queued", "ready":
			queued = true
		case "pending":
			pending = true
		case "unknown":
			unknown = true
		case "failed", "approval_rejected", "approval_expired":
			if !job.AllowFailure {
				requiredFailed = true
			}
		case "manual", "awaiting_approval":
			if !job.Optional {
				blockingManual = true
			}
		case "waiting_lock":
			waiting = true
		}
	}
	switch {
	case executing:
		return "running"
	case queued:
		return "queued"
	case unknown:
		return "unknown"
	case cancelRequested:
		return "canceled"
	case requiredFailed:
		return "failed"
	case waiting, blockingManual:
		return "blocked"
	case pending:
		return "queued"
	default:
		return "succeeded"
	}
}
