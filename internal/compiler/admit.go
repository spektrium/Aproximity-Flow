package compiler

import "strings"

// Triggers is the automatic-start contract stored in a version 2 plan.
// A manual run from the API is not gated by this struct.
type Triggers struct {
	Manual      bool         `json:"manual"`
	Push        *PushTrigger `json:"push,omitempty"`
	PullRequest *RefFilter   `json:"pull_request,omitempty"`
	Tag         *TagFilter   `json:"tag,omitempty"`
	Schedule    []Schedule   `json:"schedule,omitempty"`
	Paths       bool         `json:"paths,omitempty"`
}

// PushTrigger lists branches that may start a pipeline from a push.
type PushTrigger struct {
	Branches []string    `json:"branches,omitempty"`
	Paths    *PathFilter `json:"paths,omitempty"`
}

// RefFilter is a branch list for a pull request trigger.
type RefFilter struct {
	Branches []string    `json:"branches,omitempty"`
	Paths    *PathFilter `json:"paths,omitempty"`
}

// PathFilter is recorded for the plan. This build cannot see a diff, so a
// push that declares paths does not start.
type PathFilter struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// TagFilter matches tag names with * globs.
type TagFilter struct {
	Patterns []string `json:"patterns,omitempty"`
}

// Schedule is one cron entry. The server arms it when the snapshot is saved.
// Missed minutes are not replayed. Ref is the branch or tag the server resolves
// before a trusted run. It is not a claim that the run is protected.
type Schedule struct {
	Cron     string `json:"cron"`
	Timezone string `json:"timezone,omitempty"`
	Ref      string `json:"ref,omitempty"`
}

func (t *Triggers) automatic() bool {
	if t == nil {
		return false
	}
	return t.Push != nil || t.PullRequest != nil || t.Tag != nil || len(t.Schedule) > 0
}

// AdmitWebhook reports why a push delivery must not start this plan when no
// diff has been resolved. An empty string means the delivery may start it.
// Version 1 keeps the historical behavior and starts on every push.
func AdmitWebhook(snapshot Snapshot, ref string) string {
	return AdmitDelivery(snapshot, ref, Diff{}).Reason
}

func admitRef(snapshot Snapshot, ref string) string {
	if snapshot.CompilerVersion != "2" && snapshot.CompilerVersion != "3" {
		return ""
	}
	if snapshot.Triggers == nil || !snapshot.Triggers.automatic() {
		return "manual_only"
	}
	triggers := snapshot.Triggers
	if triggers.Push == nil && triggers.Tag == nil {
		if triggers.PullRequest != nil {
			return "pull_request_not_delivered"
		}
		return "manual_only"
	}
	if strings.HasPrefix(ref, "refs/tags/") {
		if triggers.Tag == nil {
			return "tag_filtered"
		}
		if !matchTag(triggers.Tag.Patterns, strings.TrimPrefix(ref, "refs/tags/")) {
			return "tag_filtered"
		}
		return ""
	}
	if strings.HasPrefix(ref, "refs/heads/") {
		if triggers.Push == nil {
			return "branch_filtered"
		}
		branch := strings.TrimPrefix(ref, "refs/heads/")
		if len(triggers.Push.Branches) > 0 && !containsString(triggers.Push.Branches, branch) {
			return "branch_filtered"
		}
		return ""
	}
	return "ref_filtered"
}

func matchTag(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if matchGlob(pattern, name) {
			return true
		}
	}
	return false
}

func matchGlob(pattern, value string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == value
	}
	if !strings.HasPrefix(value, parts[0]) {
		return false
	}
	value = value[len(parts[0]):]
	last := parts[len(parts)-1]
	if !strings.HasSuffix(value, last) {
		return false
	}
	value = value[:len(value)-len(last)]
	for _, part := range parts[1 : len(parts)-1] {
		index := strings.Index(value, part)
		if part == "" || index < 0 {
			return false
		}
		value = value[index+len(part):]
	}
	return true
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
