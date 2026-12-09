package compiler

import "strings"

// Diff is the file list a trigger resolved before the run was admitted.
// Known is false when the provider did not return a complete comparison.
// Truncated means the list is incomplete, which is the same fail-safe as unknown.
type Diff struct {
	Known     bool
	Truncated bool
	Files     []string
	Base      string
	Head      string
	Source    string
	Manual    bool   `json:"manual,omitempty"`
	Warning   string `json:"warning,omitempty"`
}

// Admission is the trigger decision. Reason empty means the pipeline may start.
// Warning is recorded when ordinary CI starts without a complete diff.
type Admission struct {
	Reason  string
	Warning string
}

// AdmitDelivery applies branch, tag, and path rules.
// A missing or truncated diff starts ordinary CI and records a warning.
// The same gap does not start a pipeline that names a deployment environment.
func AdmitDelivery(snapshot Snapshot, ref string, diff Diff) Admission {
	base := admitRef(snapshot, ref)
	if base != "" {
		return Admission{Reason: base}
	}
	filter := pathFilterOf(snapshot.Triggers)
	if filter == nil || !strings.HasPrefix(ref, "refs/heads/") {
		return Admission{}
	}
	if !diff.Known || diff.Truncated {
		if deploymentNamed(snapshot) {
			return Admission{Reason: "path_filter_unavailable"}
		}
		return Admission{Warning: "path_filter_unresolved"}
	}
	if !PathSelected(filter, diff.Files) {
		return Admission{Reason: "path_filtered"}
	}
	return Admission{}
}

// AdmitJobChanges evaluates the saved push evidence for a job.
func AdmitJobChanges(job Job, diff Diff) Admission {
	if job.Changes == nil || diff.Manual {
		return Admission{}
	}
	if !diff.Known || diff.Truncated {
		if job.Environment != "" {
			return Admission{Reason: "path_filter_unavailable"}
		}
		return Admission{Warning: "path_filter_unresolved"}
	}
	if !PathSelected(job.Changes, diff.Files) {
		return Admission{Reason: "changes"}
	}
	return Admission{}
}

func pathFilterOf(triggers *Triggers) *PathFilter {
	if triggers == nil || triggers.Push == nil {
		return nil
	}
	return triggers.Push.Paths
}

func deploymentNamed(snapshot Snapshot) bool {
	for _, job := range snapshot.Jobs {
		if job.Environment != "" {
			return true
		}
	}
	return false
}

// PathSelected reports whether any changed path matches the filter.
// An empty include list matches every path. Exclude wins over include.
// Deleted and renamed paths are ordinary entries in files; the caller supplies both sides of a rename.
func PathSelected(filter *PathFilter, files []string) bool {
	if filter == nil {
		return true
	}
	for _, file := range files {
		file = strings.TrimPrefix(file, "/")
		if file == "" {
			continue
		}
		if included(filter.Exclude, file) {
			continue
		}
		if len(filter.Include) == 0 || included(filter.Include, file) {
			return true
		}
	}
	return false
}

func included(patterns []string, file string) bool {
	for _, pattern := range patterns {
		if MatchPath(pattern, file) {
			return true
		}
	}
	return false
}

// MatchPath compiles one path glob.
// * matches inside a single path segment. ** matches across segments.
// ? matches one character other than '/'.
// A pattern without a slash matches a file of that name in any directory.
// A pattern with a slash is relative to the repository root.
func MatchPath(pattern, file string) bool {
	pattern = strings.ReplaceAll(pattern, "\\", "/")
	rootRelative := strings.Contains(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	file = strings.TrimPrefix(file, "/")
	if pattern == "" || file == "" {
		return false
	}
	if !rootRelative {
		base := file
		if slash := strings.LastIndex(file, "/"); slash >= 0 {
			base = file[slash+1:]
		}
		return matchSegments(splitPath(pattern), splitPath(base))
	}
	return matchSegments(splitPath(pattern), splitPath(file))
}

func splitPath(value string) []string {
	parts := strings.Split(value, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func matchSegments(pattern, file []string) bool {
	p, f, star, retry := 0, 0, -1, 0
	for f < len(file) {
		switch {
		case p < len(pattern) && pattern[p] == "**":
			star, retry = p, f
			p++
		case p < len(pattern) && matchSegment(pattern[p], file[f]):
			p++
			f++
		case star >= 0:
			retry++
			p, f = star+1, retry
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == "**" {
		p++
	}
	return p == len(pattern)
}

func matchSegment(pattern, value string) bool {
	patternRunes, valueRunes := []rune(pattern), []rune(value)
	p, v, star, retry := 0, 0, -1, 0
	for v < len(valueRunes) {
		switch {
		case p < len(patternRunes) && patternRunes[p] == '*':
			star, retry = p, v
			p++
		case p < len(patternRunes) && (patternRunes[p] == '?' || patternRunes[p] == valueRunes[v]):
			p++
			v++
		case star >= 0:
			retry++
			p, v = star+1, retry
		default:
			return false
		}
	}
	for p < len(patternRunes) && patternRunes[p] == '*' {
		p++
	}
	return p == len(patternRunes)
}
