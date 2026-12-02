package engine

import "testing"

func TestPipelineStatusPriority(t *testing.T) {
	tests := []struct {
		name   string
		cancel bool
		jobs   []JobFact
		want   string
	}{
		{name: "running hides a required failure", jobs: []JobFact{{Status: "failed"}, {Status: "running"}}, want: "running"},
		{name: "queued while work remains", jobs: []JobFact{{Status: "queued"}, {Status: "pending"}}, want: "queued"},
		{name: "cancel waits for execution", cancel: true, jobs: []JobFact{{Status: "running"}}, want: "running"},
		{name: "cancel is terminal once idle", cancel: true, jobs: []JobFact{{Status: "canceled"}, {Status: "succeeded"}}, want: "canceled"},
		{name: "unknown outranks a required failure", jobs: []JobFact{{Status: "failed"}, {Status: "unknown"}}, want: "unknown"},
		{name: "pending descendant exposes unknown", jobs: []JobFact{{Status: "pending"}, {Status: "unknown"}}, want: "unknown"},
		{name: "cancel cannot confirm an unknown execution stopped", cancel: true, jobs: []JobFact{{Status: "canceled"}, {Status: "unknown"}}, want: "unknown"},
		{name: "pending descendant exposes blocking manual", jobs: []JobFact{{Status: "pending"}, {Status: "manual", Manual: true}}, want: "blocked"},
		{name: "required failure after the queue drains", jobs: []JobFact{{Status: "failed"}, {Status: "succeeded"}}, want: "failed"},
		{name: "allow_failure does not fail the pipeline", jobs: []JobFact{{Status: "failed", AllowFailure: true}, {Status: "succeeded"}}, want: "succeeded"},
		{name: "blocking manual", jobs: []JobFact{{Status: "succeeded"}, {Status: "manual", Manual: true}}, want: "blocked"},
		{name: "optional manual does not block", jobs: []JobFact{{Status: "succeeded"}, {Status: "manual", Manual: true, Optional: true}}, want: "succeeded"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := PipelineStatus(test.jobs, test.cancel); got != test.want {
				t.Fatalf("%s, want %s", got, test.want)
			}
		})
	}
}
