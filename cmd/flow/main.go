// Command flow checks a pipeline file on the local machine.
// It does not start jobs and it does not replace the server.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"aproximity.dev/flow/internal/compiler"
)

func main() {
	if len(os.Args) != 3 || (os.Args[1] != "lint" && os.Args[1] != "compile") {
		fmt.Fprintln(os.Stderr, "usage: flow lint <file>")
		fmt.Fprintln(os.Stderr, "       flow compile <file>")
		os.Exit(2)
	}
	source, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintf(os.Stderr, "flow: %s\n", err.Error())
		os.Exit(2)
	}
	snapshot, err := compiler.Compile(source)
	if invalid, ok := err.(*compiler.Invalid); ok {
		for _, failure := range invalid.Failures {
			location := os.Args[2]
			if failure.Line > 0 {
				location = fmt.Sprintf("%s:%d", os.Args[2], failure.Line)
				if failure.Column > 0 {
					location = fmt.Sprintf("%s:%d", location, failure.Column)
				}
			}
			fmt.Fprintf(os.Stderr, "%s: %s: %s\n", location, failure.Code, failure.Message)
			if failure.Suggestion != "" {
				fmt.Fprintf(os.Stderr, "  %s\n", failure.Suggestion)
			}
		}
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "flow: %s\n", err.Error())
		os.Exit(1)
	}
	if os.Args[1] == "lint" {
		fmt.Printf("%s: valid, %d jobs, digest %s\n", os.Args[2], len(snapshot.Jobs), snapshot.Digest)
		for _, warning := range snapshot.Warnings {
			fmt.Printf("warning: %s: %s\n", warning.Code, warning.Message)
		}
		return
	}
	encoded, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "flow: %s\n", err.Error())
		os.Exit(1)
	}
	fmt.Println(string(encoded))
}
