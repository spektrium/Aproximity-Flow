// Package buildinfo holds the version injected at link time.
package buildinfo

// Version, Revision, Channel, and Created are set with -X at link time.
// A release build must pass an explicit version. The default is only for
// local development.
var (
	Version  = "dev"
	Revision = "unknown"
	Channel  = "dev"
	Created  = ""
)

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
