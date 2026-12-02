package main

import (
	"fmt"
	"io"
	"os"

	"aproximity.dev/flow/internal/platform/buildinfo"
)

const helpText = `Aproximity Flow runner

The runner opens outbound connections to the server. This build does not
enroll, poll, or execute jobs. Those commands arrive in a later phase.

Usage:
  aproximity-runner --help
  aproximity-runner --version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		switch arg {
		case "--help", "-h", "help":
			fmt.Fprint(stdout, helpText)
			return 0
		case "--version", "version":
			fmt.Fprintln(stdout, buildinfo.Version)
			return 0
		}
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, helpText)
		fmt.Fprintln(stderr, "runner agent is not available in this build")
		return 2
	}
	fmt.Fprintf(stderr, "unknown argument %q\n", args[0])
	fmt.Fprint(stderr, helpText)
	return 2
}
