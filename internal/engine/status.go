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
// executing work, then queued work, then an explicit cancel, then unknown,
// then a required failure, then a blocking manual job, then success.
// An optional manual job does not keep the pipeline blocked.
// A required failure stays hidden while other work is still active.
func PipelineStatus(jobs []JobFact, cancelRequested bool) string {
	executing := false
	queued := false
	unknown := false
	requiredFailed := false
	blockingManual := false
	for _, job := range jobs {
		switch job.Status {
		case "leased", "running":
			executing = true
		case "queued", "ready", "pending":
			queued = true
		case "unknown":
			unknown = true
		case "failed":
			if !job.AllowFailure {
				requiredFailed = true
			}
		case "manual":
			if job.Manual && !job.Optional {
				blockingManual = true
			}
		}
	}
	switch {
	case executing:
		return "running"
	case queued:
		return "queued"
	case cancelRequested:
		return "canceled"
	case unknown:
		return "unknown"
	case requiredFailed:
		return "failed"
	case blockingManual:
		return "blocked"
	default:
		return "succeeded"
	}
}
