package compiler

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func parseJobBinding(name, value string) (Binding, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "${{") || !strings.HasSuffix(value, "}}") {
		return Binding{}, false
	}
	parts := strings.Split(strings.TrimSpace(value[3:len(value)-2]), ".")
	if len(parts) != 4 || parts[0] != "needs" || parts[2] != "outputs" || parts[1] == "" || parts[3] == "" {
		return Binding{}, false
	}
	return Binding{Name: name, Job: parts[1], Output: parts[3]}, true
}

func validateJobBindings(job *draft, steps []Step, jobs map[string]*draft) error {
	for _, step := range steps {
		for _, binding := range step.Bindings {
			if binding.Job == "" {
				continue
			}
			var public bool
			if job.needsSet {
				for _, need := range job.needs {
					if need.job == binding.Job {
						for _, output := range jobs[need.job].outputs {
							public = public || output.Name == binding.Output && !output.Sensitive
						}
					}
				}
			}
			if !public {
				return fail("jobs."+job.name+".steps.env."+binding.Name, step.Line, "unknown_output",
					"Declare the producer in needs and reference a public job output: "+binding.Job+"."+binding.Output+".")
			}
			job.usesJobOutputs = true
		}
		if err := validateJobBindings(job, step.Children, jobs); err != nil {
			return err
		}
	}
	return nil
}

func validJobOutputType(kind string) bool {
	return kind == "string" || kind == "integer" || kind == "number" || kind == "boolean"
}

// ValidJobOutput validates the scalar wire representation against its declaration.
func ValidJobOutput(kind, value string) bool {
	if len(value) > 1024 || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return false
	}
	switch kind {
	case "string":
		return true
	case "integer":
		_, err := strconv.ParseInt(value, 10, 64)
		return err == nil
	case "number":
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	case "boolean":
		return value == "true" || value == "false"
	default:
		return false
	}
}
