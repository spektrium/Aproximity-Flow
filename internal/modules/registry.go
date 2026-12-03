package modules

import (
	"strconv"
	"strings"
)

// Resolve finds one built-in module or one allowlisted external plugin.
// The selector is pinned to an exact version. latest is rejected.
func Resolve(uses string, allow []Allow) (Descriptor, error) {
	name, selector, err := Split(uses)
	if err != nil {
		return Descriptor{}, err
	}
	if strings.HasPrefix(name, "ext.") {
		return resolvePlugin(name, selector, allow)
	}
	var matches []Descriptor
	for _, item := range Builtin() {
		if item.ID() != name {
			continue
		}
		if versionMatches(item.Version, selector) {
			matches = append(matches, item)
		}
	}
	if len(matches) == 0 {
		return Descriptor{}, &Error{Field: "uses", Code: "unknown_module", Message: "No module " + name + " matches version " + selector + ".", Suggestion: "Use a built-in name such as docker.build@1."}
	}
	best := matches[0]
	for _, item := range matches[1:] {
		if versionLess(best.Version, item.Version) {
			best = item
		}
	}
	return best, nil
}

// Split separates name and version selector. The selector is required.
func Split(uses string) (string, string, error) {
	if strings.Contains(uses, " ") || strings.Contains(uses, "${{") {
		return "", "", &Error{Field: "uses", Code: "invalid", Message: "A module reference is name@version."}
	}
	name, selector, ok := strings.Cut(uses, "@")
	if !ok || name == "" || selector == "" || strings.Contains(name, "@") {
		return "", "", &Error{Field: "uses", Code: "invalid", Message: "Write the module as name@version, for example docker.build@1."}
	}
	if selector == "latest" || strings.Contains(selector, "*") {
		return "", "", &Error{Field: "uses", Code: "version", Message: "A floating version is not allowed.", Suggestion: "Use @1, @1.0, or @1.0.0."}
	}
	if !validName(name) || !validSelector(selector) {
		return "", "", &Error{Field: "uses", Code: "invalid", Message: "The module name or version is not valid."}
	}
	return name, selector, nil
}

func resolvePlugin(name, selector string, allow []Allow) (Descriptor, error) {
	var match *Allow
	for i := range allow {
		item := &allow[i]
		if item.Name != name || !versionMatches(item.Version, selector) {
			continue
		}
		if match == nil || versionLess(match.Version, item.Version) {
			match = item
		}
	}
	if match == nil {
		return Descriptor{}, &Error{Field: "uses", Code: "plugin_not_allowed", Message: "External plugin " + name + "@" + selector + " is not on the organization allowlist.", Suggestion: "An organization admin must pin the plugin digest before the pipeline can use it."}
	}
	if len(match.Digest) != 64 || strings.Trim(match.Digest, "0123456789abcdef") != "" {
		return Descriptor{}, &Error{Field: "uses", Code: "plugin_digest", Message: "The allowlist digest for " + name + " is not a sha256 hex string."}
	}
	short := strings.TrimPrefix(name, "ext.")
	return Descriptor{
		Namespace: "ext", Name: short, Version: match.Version, Description: "Allowlisted external plugin.",
		SideEffect: "unknown", Contexts: []string{"local"}, Privilege: "none", Filesystem: "workspace",
		Timeout: "step", Capabilities: []string{"plugin"}, Pinned: match.Digest,
	}, nil
}

func validName(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	for _, part := range parts {
		for _, r := range part {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
				return false
			}
		}
	}
	return true
}

func validSelector(selector string) bool {
	parts := strings.Split(selector, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 4 {
			return false
		}
		if _, err := strconv.Atoi(part); err != nil {
			return false
		}
	}
	return true
}

func versionMatches(version, selector string) bool {
	got := strings.Split(version, ".")
	want := strings.Split(selector, ".")
	if len(got) != 3 || len(want) > 3 {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func versionLess(left, right string) bool {
	a := strings.Split(left, ".")
	b := strings.Split(right, ".")
	for i := 0; i < 3; i++ {
		ai, _ := strconv.Atoi(a[i])
		bi, _ := strconv.Atoi(b[i])
		if ai == bi {
			continue
		}
		return ai < bi
	}
	return false
}

// Find returns one exact built-in id at its shipped version.
func Find(id string) (Descriptor, bool) {
	for _, item := range Builtin() {
		if item.ID() == id {
			return item, true
		}
	}
	return Descriptor{}, false
}

// Supports reports whether the module can run in the context.
func Supports(module Descriptor, kind string) bool {
	for _, item := range module.Contexts {
		if item == kind {
			return true
		}
	}
	return false
}
