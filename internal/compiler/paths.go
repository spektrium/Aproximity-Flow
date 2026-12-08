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
	if filter == nil {
		return Admission{}
	}
	if !diff.Known || diff.Truncated {
		if deploymentNamed(snapshot) {
			return Admission{Reason: "path_filter_unavailable"}
		}
		return Admission{Warning: "path_filter_unresolved"}
	}
	if filter == nil || !PathSelected(filter, diff.Files) {
		return Admission{Reason: "path_filtered"}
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
		file = strings.TrimPrefix(strings.ReplaceAll(file, "\\", "/"), "/")
		if file == "" || strings.Contains(file, "..") {
			continue
		}
		if excluded(filter.Exclude, file) {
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

func excluded(patterns []string, file string) bool {
	return included(patterns, file)
}

// MatchPath compiles one path glob.
// * matches inside a single path segment. ** matches across segments.
// ? matches one character other than '/'.
// A pattern without a slash matches a file of that name in any directory.
// A pattern with a slash is relative to the repository root.
func MatchPath(pattern, file string) bool {
	pattern = strings.TrimPrefix(strings.ReplaceAll(pattern, "\\", "/"), "/")
	file = strings.TrimPrefix(strings.ReplaceAll(file, "\\", "/"), "/")
	if pattern == "" || file == "" {
		return false
	}
	if !strings.Contains(pattern, "/") {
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
	for {
		if len(pattern) == 0 {
			return len(file) == 0
		}
		if pattern[0] == "**" {
			if len(pattern) == 1 {
				return true
			}
			for n := 0; n <= len(file); n++ {
				if matchSegments(pattern[1:], file[n:]) {
					return true
				}
			}
			return false
		}
		if len(file) == 0 {
			return false
		}
		if !matchSegment(pattern[0], file[0]) {
			return false
		}
		pattern = pattern[1:]
		file = file[1:]
	}
}

func matchSegment(pattern, value string) bool {
	for {
		if pattern == "" {
			return value == ""
		}
		switch pattern[0] {
		case '*':
			pattern = pattern[1:]
			for n := 0; n <= len(value); n++ {
				if matchSegment(pattern, value[n:]) {
					return true
				}
			}
			return false
		case '?':
			if value == "" || value[0] == '/' {
				return false
			}
			pattern = pattern[1:]
			value = value[1:]
		default:
			if value == "" || value[0] != pattern[0] {
				return false
			}
			pattern = pattern[1:]
			value = value[1:]
		}
	}
}
