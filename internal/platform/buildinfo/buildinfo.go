// Package buildinfo holds the version injected at link time.
package buildinfo

import "strings"

// Version, Revision, Channel, Created, and Source are set with -X at link time.
// A release build must pass an explicit version. The default is only for
// local development. Source is the repository that contains the corresponding
// source of this binary. Offer appends the full commit when Revision is one.
var (
	Version  = "dev"
	Revision = "unknown"
	Channel  = "dev"
	Created  = ""
	Source   = "https://github.com/spektrium/Aproximity-Flow"
)

// Offer is the corresponding-source URL for this exact binary.
func Offer() string {
	base := strings.TrimRight(Source, "/")
	if base == "" {
		base = "https://github.com/spektrium/Aproximity-Flow"
	}
	if fullCommit(Revision) {
		return base + "/commit/" + Revision
	}
	return base
}

func fullCommit(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, char := range value {
		switch {
		case char >= '0' && char <= '9':
		case char >= 'a' && char <= 'f':
		default:
			return false
		}
	}
	return true
}

// Info is the build identity shown by the server and the runner.
type Info struct {
	Version  string `json:"version"`
	Revision string `json:"revision"`
	Channel  string `json:"channel"`
	Created  string `json:"created,omitempty"`
}

// Current returns the link-time build identity.
func Current() Info {
	return Info{Version: Version, Revision: Revision, Channel: Channel, Created: Created}
}
