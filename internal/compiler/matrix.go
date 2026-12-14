package compiler

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// matrixSpec is the canonical static matrix. Axes are listed directly under
// matrix. include and exclude name every axis. Dynamic discovery is rejected.
type matrixSpec struct {
	line    int
	axes    []axis
	exclude []matrixRow
	include []matrixRow
}

type matrixRow struct {
	values map[string]string
	line   int
}

var matrixValue = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,15}$`)

func decodeMatrixSpec(node *yaml.Node, path string, sortAxes bool) (matrixSpec, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return matrixSpec{}, err
	}
	spec := matrixSpec{line: node.Line}
	axes := make([]axis, 0, len(pairs))
	for _, item := range pairs {
		switch item.key {
		case "from":
			return matrixSpec{}, failSuggest(path+".from", item.line, 0, "unsupported", "Dynamic matrices are not expanded in this build.", "List the axis values. Registered environments are not discovered while the file is compiled.")
		case "axes":
			return matrixSpec{}, failSuggest(path+".axes", item.line, 0, "unsupported", "List each axis directly under matrix.", "Put include and exclude beside the axes.")
		case "max_parallel", "fail_fast":
			return matrixSpec{}, failSuggest(path+"."+item.key, item.line, 0, "unsupported", "That matrix control is not applied in this build.", "List the axis values and let the plan expand them.")
		case "include", "exclude":
			rows, err := decodeMatrixRows(item.node, path+"."+item.key)
			if err != nil {
				return matrixSpec{}, err
			}
			if item.key == "include" {
				spec.include = rows
			} else {
				spec.exclude = rows
			}
		default:
			axis, err := decodeAxis(item, path)
			if err != nil {
				return matrixSpec{}, err
			}
			axes = append(axes, axis)
		}
	}
	if len(axes) == 0 || len(axes) > 4 {
		return matrixSpec{}, fail(path, node.Line, "limit", "A matrix needs one to four axes.")
	}
	if sortAxes {
		sort.Slice(axes, func(i, j int) bool { return axes[i].key < axes[j].key })
	}
	spec.axes = axes
	if err := validateMatrixRows(path, spec); err != nil {
		return matrixSpec{}, err
	}
	return spec, nil
}

func decodeAxis(item pair, path string) (axis, error) {
	if !matrixValue.MatchString(item.key) {
		return axis{}, fail(path+"."+item.key, item.line, "invalid", "Matrix axes use lowercase letters, digits, or hyphens.")
	}
	values, err := stringList(item.node, path+"."+item.key, MaxMatrix)
	if err != nil {
		return axis{}, err
	}
	if len(values) == 0 {
		return axis{}, fail(path+"."+item.key, item.line, "required", "List at least one matrix value.")
	}
	seen := map[string]struct{}{}
	for _, value := range values {
		if !matrixValue.MatchString(value) {
			return axis{}, fail(path+"."+item.key, item.line, "invalid", "Matrix values use lowercase letters, digits, or hyphens.")
		}
		if _, ok := seen[value]; ok {
			return axis{}, fail(path+"."+item.key, item.line, "duplicate", "Matrix values are duplicated.")
		}
		seen[value] = struct{}{}
	}
	return axis{key: item.key, values: values, line: item.line}, nil
}

func decodeMatrixRows(node *yaml.Node, path string) ([]matrixRow, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fail(path, node.Line, "required", "List at least one combination.")
	}
	if len(items) > MaxMatrix {
		return nil, fail(path, node.Line, "limit", "The list is too long.")
	}
	rows := make([]matrixRow, 0, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		pairs, err := mapping(item, itemPath)
		if err != nil {
			return nil, err
		}
		if len(pairs) == 0 {
			return nil, fail(itemPath, item.Line, "required", "Name every matrix axis.")
		}
		values := make(map[string]string, len(pairs))
		for _, pair := range pairs {
			text, err := boundedString(pair.node, fmt.Sprintf("%s.%s", itemPath, pair.key), 16)
			if err != nil {
				return nil, err
			}
			if !matrixValue.MatchString(pair.key) || !matrixValue.MatchString(text) {
				return nil, fail(fmt.Sprintf("%s.%s", itemPath, pair.key), pair.line, "invalid", "Matrix values use lowercase letters, digits, or hyphens.")
			}
			values[pair.key] = text
		}
		rows = append(rows, matrixRow{values: values, line: item.Line})
	}
	return rows, nil
}

func validateMatrixRows(path string, spec matrixSpec) error {
	known := map[string]map[string]struct{}{}
	for _, axis := range spec.axes {
		known[axis.key] = map[string]struct{}{}
		for _, value := range axis.values {
			known[axis.key][value] = struct{}{}
		}
	}
	check := func(rows []matrixRow, exclude bool) error {
		for _, row := range rows {
			if len(row.values) != len(spec.axes) {
				return fail(path, row.line, "invalid", "Name every matrix axis in include and exclude.")
			}
			for key, value := range row.values {
				allowed, ok := known[key]
				if !ok {
					return fail(path+"."+key, row.line, "unknown", "Include and exclude can only name declared axes.")
				}
				if exclude {
					if _, listed := allowed[value]; !listed {
						return fail(path+".exclude", row.line, "unknown", "This exclude does not match a generated combination.")
					}
				}
			}
		}
		return nil
	}
	if err := check(spec.exclude, true); err != nil {
		return err
	}
	return check(spec.include, false)
}

func (spec matrixSpec) combinations(path string) ([]map[string]string, error) {
	// Only validated, distinct excludes can shrink the product. Bound it
	// before multiplication or allocation, even on a 32-bit compiler.
	excluded := make(map[string]struct{}, len(spec.exclude))
	for _, rule := range spec.exclude {
		key := comboKey(spec.axes, rule.values)
		if _, ok := excluded[key]; ok {
			return nil, fail(path+".exclude", rule.line, "duplicate", "That combination is already excluded.")
		}
		excluded[key] = struct{}{}
	}
	limit := MaxMatrix + len(excluded)
	size := 1
	for _, axis := range spec.axes {
		if len(axis.values) > limit/size {
			return nil, fail(path, spec.line, "limit", fmt.Sprintf("A matrix expands to at most %d jobs.", MaxMatrix))
		}
		size *= len(axis.values)
	}
	rows := []map[string]string{{}}
	for _, axis := range spec.axes {
		next := make([]map[string]string, 0, len(rows)*len(axis.values))
		for _, prefix := range rows {
			for _, value := range axis.values {
				row := make(map[string]string, len(prefix)+1)
				for key, item := range prefix {
					row[key] = item
				}
				row[axis.key] = value
				next = append(next, row)
			}
		}
		rows = next
	}
	out := make([]map[string]string, 0, len(rows)+len(spec.include))
	seen := map[string]struct{}{}
	for _, row := range rows {
		key := comboKey(spec.axes, row)
		if _, skip := excluded[key]; skip {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, row)
	}
	for _, extra := range spec.include {
		key := comboKey(spec.axes, extra.values)
		if _, exists := seen[key]; exists {
			return nil, fail(path+".include", extra.line, "duplicate", "That combination is already in the matrix.")
		}
		seen[key] = struct{}{}
		copy := make(map[string]string, len(extra.values))
		for key, value := range extra.values {
			copy[key] = value
		}
		out = append(out, copy)
	}
	if len(out) == 0 {
		return nil, fail(path, spec.line, "invalid", "The matrix expands to zero jobs.")
	}
	if len(out) > MaxMatrix {
		return nil, fail(path, spec.line, "limit", fmt.Sprintf("A matrix expands to at most %d jobs.", MaxMatrix))
	}
	return out, nil
}

func comboKey(axes []axis, values map[string]string) string {
	parts := make([]string, len(axes))
	for i, axis := range axes {
		parts[i] = values[axis.key]
	}
	return strings.Join(parts, "\x1f")
}

func instanceKey(axes []axis, values map[string]string) string {
	parts := make([]string, len(axes))
	for i, axis := range axes {
		parts[i] = values[axis.key]
	}
	return strings.Join(parts, "-")
}

func matrixEnvName(axis string) (string, bool) {
	name := strings.ToUpper(strings.ReplaceAll(axis, "-", "_"))
	if !envNamePattern.MatchString(name) || strings.HasPrefix(name, "AFLOW_") {
		return "", false
	}
	return name, true
}

func cloneMatrixSteps(steps []Step, values map[string]string) []Step {
	out := append([]Step{}, steps...)
	if len(out) == 0 {
		return out
	}
	env := map[string]string{}
	for key, value := range out[0].Env {
		env[key] = value
	}
	for axis, value := range values {
		key, ok := matrixEnvName(axis)
		if !ok {
			continue
		}
		if _, exists := env[key]; !exists {
			env[key] = value
		}
	}
	out[0].Env = env
	return out
}

func specializeTemplates(job *draft, env exprEnv) error {
	path := "jobs." + job.name
	var err error
	if job.display, err = resolveTemplate(job.display, path+".name", env, func(text string) bool {
		return len(text) <= 80 && !strings.ContainsAny(text, "\x00\r\n")
	}, "The resolved name is too long.", false); err != nil {
		return err
	}
	if job.environment, err = resolveTemplate(job.environment, path+".environment", env, namePattern.MatchString, "Environment names start with a letter and use letters, digits, or hyphens.", false); err != nil {
		return err
	}
	if job.concurrency, err = resolveTemplate(job.concurrency, path+".concurrency", env, namePattern.MatchString, "A concurrency group starts with a letter and uses letters, digits, or hyphens.", false); err != nil {
		return err
	}
	if job.workdir, err = resolveTemplate(job.workdir, path+".workdir", env, validWorkdir, "The working directory must stay inside the workspace.", false); err != nil {
		return err
	}
	if job.tags, err = resolveTags(job.tags, path+".runner.tags", env); err != nil {
		return err
	}
	if job.artifacts, err = resolvePaths(job.artifacts, path+".artifacts.paths", env, true); err != nil {
		return err
	}
	if job.dotenv, err = resolvePaths(job.dotenv, path+".dotenv", env, true); err != nil {
		return err
	}
	return nil
}

func resolveTemplate(value, path string, env exprEnv, accept func(string) bool, invalid string, allowRuntime bool) (string, error) {
	if value == "" || !strings.Contains(value, "${{") {
		return value, nil
	}
	if strings.Contains(value, "steps.") {
		return "", failSuggest(path, 0, 0, "expression", "This value is fixed when the plan is built.", "Use an input or a matrix value.")
	}
	text, err := bindTemplate(value, env, false)
	if err != nil {
		return "", failSuggest(path, 0, 0, "expression", err.Error(), "Use an input, a matrix value, or git, run, project, or environment.")
	}
	if strings.Contains(text, "${{") {
		if !allowRuntime {
			return "", failSuggest(path, 0, 0, "expression", "This value is fixed when the plan is built.", "Read the system variable from the environment.")
		}
		if err := rejectAssignmentTemplate(text, env); err != nil {
			return "", failSuggest(path, 0, 0, "expression", err.Error(), "Artifact paths can read git, run, project, and environment. The runner is known only at assignment.")
		}
		return text, nil
	}
	if !accept(text) {
		return "", fail(path, 0, "invalid", invalid)
	}
	return text, nil
}

func rejectAssignmentTemplate(src string, env exprEnv) error {
	for _, piece := range templateBodies(src) {
		refs, err := expressionRefs(piece, env)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			delayed, _ := runtimeRef(ref)
			if delayed {
				return fmt.Errorf("runner, job id, and attempt are known when the job is assigned")
			}
		}
	}
	return nil
}

func validWorkdir(text string) bool {
	if text == "" {
		return true
	}
	return !strings.HasPrefix(text, "/") && !strings.Contains(text, "..") && !strings.Contains(text, "\\") && !strings.Contains(text, "${{") && len(text) <= 200
}

func resolveTags(tags []string, path string, env exprEnv) ([]string, error) {
	if len(tags) == 0 {
		return tags, nil
	}
	out := make([]string, len(tags))
	seen := map[string]struct{}{}
	for i, value := range tags {
		text, err := resolveTemplate(value, path, env, tagPattern.MatchString, "Runner tags use letters, digits, dots, or hyphens.", false)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[text]; ok {
			return nil, fail(path, 0, "duplicate", "Runner tags are duplicated.")
		}
		seen[text] = struct{}{}
		out[i] = text
	}
	return out, nil
}

func resolvePaths(paths []string, path string, env exprEnv, allowRuntime bool) ([]string, error) {
	if len(paths) == 0 {
		return paths, nil
	}
	out := make([]string, len(paths))
	seen := map[string]struct{}{}
	for i, value := range paths {
		text, err := resolveTemplate(value, path, env, validArtifact, "Artifact paths stay inside the workspace.", allowRuntime)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[text]; ok {
			return nil, fail(path, 0, "duplicate", "Paths are duplicated.")
		}
		seen[text] = struct{}{}
		out[i] = text
	}
	return out, nil
}

func matrixStrings(values map[string]exprValue) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		if value.kind == "string" {
			out[key] = value.s
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
