// Package buildinfo holds the version injected at link time.
package buildinfo

// Version is the build version. The release build overrides it with
// -X aproximity.dev/flow/internal/platform/buildinfo.Version=<version>.
var Version = "dev"
