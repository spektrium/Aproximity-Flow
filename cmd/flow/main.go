// Command flow checks a pipeline file without starting jobs.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/platform/buildinfo"
)

type result struct {
	File     string             `json:"file"`
	Jobs     int                `json:"jobs"`
	Logical  int                `json:"logical_jobs,omitempty"`
	Plan     []planLine         `json:"plan,omitempty"`
	Digest   string             `json:"digest,omitempty"`
	Failures []diagnostic       `json:"failures"`
	Warnings []compiler.Warning `json:"warnings,omitempty"`
}

type planLine struct {
	Name string `json:"name"`
	Jobs int    `json:"jobs"`
}

type diagnostic struct {
	File       string `json:"file"`
	Field      string `json:"field,omitempty"`
	Line       int    `json:"line,omitempty"`
	Column     int    `json:"column,omitempty"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, stderr io.Writer) int {
	const usage = "usage: flow lint [--json] [--inputs inputs.json] <file>...\n       flow compile [--inputs inputs.json] <file>\n       flow version [--json]\n       flow --version"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version") {
		return versionCommand(args[1:], out, stderr)
	}
	if len(args) == 0 || (args[0] != "lint" && args[0] != "compile") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	lint := args[0] == "lint"
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), usage)
		flags.PrintDefaults()
	}
	inputsFile := flags.String("inputs", "", "JSON file containing pipeline inputs")
	machine := false
	if lint {
		flags.BoolVar(&machine, "json", false, "write diagnostics as JSON")
	}
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || flags.NArg() == 0 || (!lint && flags.NArg() != 1) {
		fmt.Fprintln(stderr, "supply a pipeline file")
		return 2
	}
	var inputs map[string]json.RawMessage
	if *inputsFile != "" {
		raw, err := os.ReadFile(*inputsFile)
		if err != nil || json.Unmarshal(raw, &inputs) != nil || inputs == nil {
			fmt.Fprintln(stderr, "--inputs requires a readable JSON object")
			return 2
		}
	}
	var results []result
	exit := 0
	for _, file := range flags.Args() {
		item := result{File: file, Failures: []diagnostic{}}
		source, err := os.ReadFile(file)
		if err != nil {
			item.Failures = append(item.Failures, diagnostic{File: file, Code: "read", Message: err.Error()})
			exit = 2
		} else {
			snapshot, err := compiler.CompileResolved(source, inputs)
			if err == nil {
				if !lint {
					encoder := json.NewEncoder(out)
					encoder.SetIndent("", "  ")
					if err := encoder.Encode(snapshot); err != nil {
						fmt.Fprintln(stderr, err)
						return 2
					}
					return 0
				}
				item.Jobs, item.Digest, item.Warnings = len(snapshot.Jobs), snapshot.Digest, snapshot.Warnings
				item.Plan = planLines(snapshot)
				item.Logical = len(item.Plan)
			} else {
				exit = max(exit, 1)
				item.Failures = diagnostics(file, err)
			}
		}
		if machine {
			results = append(results, item)
		} else {
			printResult(out, stderr, item)
		}
	}
	if machine {
		if err := json.NewEncoder(out).Encode(results); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	return exit
}

func versionCommand(args []string, out, stderr io.Writer) int {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "--help", "-h":
			fmt.Fprintln(out, "usage: flow version [--json]")
			return 0
		default:
			fmt.Fprintln(stderr, "invalid version arguments")
			return 2
		}
	}
	info := buildinfo.Current()
	if asJSON {
		payload := map[string]string{
			"version": info.Version, "revision": info.Revision, "channel": info.Channel,
			"created": info.Created, "source": buildinfo.Offer(),
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(payload); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}
	fmt.Fprintln(out, info.Version)
	return 0
}

func diagnostics(file string, err error) []diagnostic {
	var invalid *compiler.Invalid
	if !errors.As(err, &invalid) {
		return []diagnostic{{File: file, Code: "compile", Message: err.Error()}}
	}
	out := make([]diagnostic, 0, len(invalid.Failures))
	for _, failure := range invalid.Failures {
		location := failure.File
		if location == "" {
			location = file
		}
		out = append(out, diagnostic{
			File: location, Field: failure.Field, Line: failure.Line, Column: failure.Column,
			Code: failure.Code, Message: failure.Message, Suggestion: failure.Suggestion,
		})
	}
	return out
}

func planLines(snapshot compiler.Snapshot) []planLine {
	expanded := false
	counts := map[string]int{}
	var order []string
	for _, job := range snapshot.Jobs {
		name := job.Name
		if job.LogicalName != "" {
			name = job.LogicalName
			expanded = true
		}
		if job.Group != "" {
			expanded = true
		}
		if _, ok := counts[name]; !ok {
			order = append(order, name)
		}
		counts[name]++
	}
	if !expanded {
		return nil
	}
	out := make([]planLine, len(order))
	for i, name := range order {
		out[i] = planLine{Name: name, Jobs: counts[name]}
	}
	return out
}

func printPlan(out io.Writer, plan []planLine, expanded int) {
	if len(plan) == 0 {
		return
	}
	fmt.Fprintf(out, "logical jobs: %d\nexpanded jobs: %d\n", len(plan), expanded)
	for _, line := range plan {
		fmt.Fprintf(out, "%s: %d\n", line.Name, line.Jobs)
	}
}

func printResult(out, stderr io.Writer, item result) {
	if len(item.Failures) == 0 {
		fmt.Fprintf(out, "%s: valid, %d jobs, digest %s\n", item.File, item.Jobs, item.Digest)
		printPlan(out, item.Plan, item.Jobs)
		for _, warning := range item.Warnings {
			fmt.Fprintf(out, "warning: %s: %s\n", warning.Code, warning.Message)
		}
	}
	for _, failure := range item.Failures {
		location := failure.File
		if failure.Line > 0 {
			location += fmt.Sprintf(":%d", failure.Line)
			if failure.Column > 0 {
				location += fmt.Sprintf(":%d", failure.Column)
			}
		}
		if failure.Field != "" {
			location += " " + failure.Field
		}
		fmt.Fprintf(stderr, "%s: %s: %s\n", location, failure.Code, failure.Message)
		if failure.Suggestion != "" {
			fmt.Fprintf(stderr, "  %s\n", failure.Suggestion)
		}
	}
}
