package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"aproximity.dev/flow/internal/modules"
)

func decodeManual(node *yaml.Node, path string) (bool, bool, string, error) {
	node = resolve(node)
	if node.Kind == yaml.ScalarNode {
		value, err := boolValue(node, path)
		return value, true, "", err
	}
	pairs, err := mapping(node, path)
	if err != nil {
		return false, false, "", err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"blocking": {}, "confirmation": {}}, nil); err != nil {
		return false, false, "", err
	}
	fields := index(pairs)
	blocking := true
	if item, ok := fields["blocking"]; ok {
		blocking, err = boolValue(item.node, path+".blocking")
		if err != nil {
			return false, false, "", err
		}
	}
	confirmation := ""
	if item, ok := fields["confirmation"]; ok {
		confirmation, err = boundedString(item.node, path+".confirmation", 200)
		if err != nil {
			return false, false, "", err
		}
	}
	return true, blocking, confirmation, nil
}

func containsStage(stages []string, name string) bool {
	for _, stage := range stages {
		if stage == name {
			return true
		}
	}
	return false
}

func appendTag(tags []string, tag string) []string {
	for _, item := range tags {
		if item == tag {
			return tags
		}
	}
	return append(tags, tag)
}

func shellValue(node *yaml.Node, path string) (string, error) {
	text, err := boundedString(node, path, 8)
	if err != nil {
		return "", err
	}
	if text != "sh" && text != "bash" {
		return "", fail(path, node.Line, "invalid", "Shell must be sh or bash.")
	}
	return text, nil
}

func workspaceRel(node *yaml.Node, path string) (string, error) {
	text, err := boundedString(node, path, 200)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(text, "/") || strings.Contains(text, "..") || strings.Contains(text, "\\") {
		return "", fail(path, node.Line, "path", "The working directory must stay inside the workspace.")
	}
	return text, nil
}

func decodeComponents(item pair, opts CompileOptions) (map[string]*v3component, error) {
	if item.node == nil {
		return map[string]*v3component{}, nil
	}
	pairs, err := mapping(item.node, "components")
	if err != nil {
		return nil, err
	}
	out := map[string]*v3component{}
	for _, entry := range pairs {
		if !inputName.MatchString(entry.key) {
			return nil, fail("components."+entry.key, entry.line, "invalid", "Component names use lowercase letters, digits, and hyphens.")
		}
		component, err := decodeComponent(entry.key, entry.node, opts)
		if err != nil {
			return nil, err
		}
		out[entry.key] = component
	}
	return out, nil
}

func decodeComponent(name string, node *yaml.Node, opts CompileOptions) (*v3component, error) {
	path := "components." + name
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"version": {}, "description": {}, "inputs": {}, "secrets": {}, "outputs": {}, "steps": {}, "finally": {},
		"contexts": {}, "capabilities": {}, "source": {}, "digest": {},
	}, nil); err != nil {
		return nil, err
	}
	fields := index(pairs)
	component := &v3component{name: name, version: "1", line: node.Line, contexts: []string{"local", "ssh"}}
	if item, ok := fields["version"]; ok {
		component.version, err = boundedString(item.node, path+".version", 16)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["description"]; ok {
		component.description, err = boundedString(item.node, path+".description", 200)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["source"]; ok {
		source, err := boundedString(item.node, path+".source", 200)
		if err != nil {
			return nil, err
		}
		digest, ok := fields["digest"]
		if !ok {
			return nil, fail(path+".digest", item.line, "required", "Pin the component file with a sha256 digest.")
		}
		want, err := boundedString(digest.node, path+".digest", 71)
		if err != nil {
			return nil, err
		}
		body, ok := opts.Files[source]
		if !ok {
			return nil, failSuggest(path+".source", item.line, 0, "component_unavailable", "The component file was not supplied.", "Inline the component or pass the file to flow lint from the same directory.")
		}
		sum := sha256Hex(body)
		if "sha256:"+sum != want && sum != strings.TrimPrefix(want, "sha256:") {
			return nil, fail(path+".digest", digest.line, "component_digest", "The component file does not match the pinned digest.")
		}
		var root yaml.Node
		if yaml.Unmarshal(body, &root) != nil {
			return nil, fail(path+".source", item.line, "yaml", "The component file is not valid YAML.")
		}
		doc, err := document(&root)
		if err != nil {
			return nil, err
		}
		return decodeComponent(name, doc, CompileOptions{})
	}
	component.inputs, err = decodeSchemaFields(fields["inputs"], path+".inputs")
	if err != nil {
		return nil, err
	}
	component.secrets, err = decodeSchemaFields(fields["secrets"], path+".secrets")
	if err != nil {
		return nil, err
	}
	for i := range component.secrets {
		component.secrets[i].Type = "secret"
		component.secrets[i].Sensitive = true
	}
	component.outputs, err = decodeSchemaFields(fields["outputs"], path+".outputs")
	if err != nil {
		return nil, err
	}
	if item, ok := fields["contexts"]; ok {
		component.contexts, err = decodeNames(item.node, path+".contexts", 4)
		if err != nil {
			return nil, err
		}
	}
	if item, ok := fields["capabilities"]; ok {
		component.capabilities, err = decodeNames(item.node, path+".capabilities", 8)
		if err != nil {
			return nil, err
		}
	}
	stepNode, ok := fields["steps"]
	if !ok {
		return nil, fail(path+".steps", node.Line, "required", "A component needs steps.")
	}
	component.steps = stepNode.node
	if item, ok := fields["finally"]; ok {
		component.finally = item.node
	}
	return component, nil
}

func decodeSchemaFields(item pair, path string) ([]modules.Field, error) {
	if item.node == nil {
		return nil, nil
	}
	pairs, err := mapping(item.node, path)
	if err != nil {
		return nil, err
	}
	var fields []modules.Field
	for _, entry := range pairs {
		if !inputName.MatchString(entry.key) {
			return nil, fail(path+"."+entry.key, entry.line, "invalid", "Field names use lowercase letters, digits, and hyphens.")
		}
		body, err := mapping(entry.node, path+"."+entry.key)
		if err != nil {
			return nil, err
		}
		if err := rejectKeys(body, path+"."+entry.key, map[string]struct{}{"type": {}, "required": {}, "description": {}}, nil); err != nil {
			return nil, err
		}
		values := index(body)
		field := modules.Field{Name: entry.key, Type: "string"}
		if item, ok := values["type"]; ok {
			field.Type, err = boundedString(item.node, path+"."+entry.key+".type", 16)
			if err != nil {
				return nil, err
			}
		}
		if item, ok := values["required"]; ok {
			field.Required, err = boolValue(item.node, path+"."+entry.key+".required")
			if err != nil {
				return nil, err
			}
		}
		if item, ok := values["description"]; ok {
			field.Description, err = boundedString(item.node, path+"."+entry.key+".description", 200)
			if err != nil {
				return nil, err
			}
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func decodeStepList(node *yaml.Node, path string, components map[string]*v3component, opts CompileOptions, kind string, depth int, stack []string) ([]Step, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) > maxV3Steps {
		return nil, fail(path, node.Line, "limit", "A step list can contain at most 64 steps.")
	}
	steps := make([]Step, 0, len(items))
	seen := map[string]struct{}{}
	for i, item := range items {
		step, err := decodeStep(item, path+"["+strconv.Itoa(i)+"]", components, opts, kind, depth, stack)
		if err != nil {
			return nil, err
		}
		if step.ID != "" {
			if _, ok := seen[step.ID]; ok {
				return nil, fail(path, item.Line, "duplicate", "The step id is already used.")
			}
			seen[step.ID] = struct{}{}
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func decodeStep(node *yaml.Node, path string, components map[string]*v3component, opts CompileOptions, kind string, depth int, stack []string) (Step, error) {
	if depth > maxV3Depth {
		return Step{}, fail(path, node.Line, "limit", "Steps are nested more than 4 levels deep.")
	}
	pairs, err := mapping(node, path)
	if err != nil {
		return Step{}, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"id": {}, "name": {}, "run": {}, "uses": {}, "with": {}, "secrets": {}, "env": {}, "workdir": {},
		"timeout": {}, "if": {}, "outputs": {}, "retry": {}, "continue_on_error": {}, "steps": {}, "finally": {},
	}, map[string]string{
		"script": "Use run for a shell command or uses for a module.",
	}); err != nil {
		return Step{}, err
	}
	fields := index(pairs)
	_, hasRun := fields["run"]
	_, hasUses := fields["uses"]
	if hasRun == hasUses {
		return Step{}, failSuggest(path, node.Line, node.Column, "action", "A step must contain either run or uses.", "Use one command form so the step has one action.")
	}
	step := Step{Line: node.Line, File: "", Context: kind, Shell: "sh"}
	if item, ok := fields["id"]; ok {
		step.ID, err = ident(item.node, path+".id")
		if err != nil {
			return Step{}, err
		}
	}
	if item, ok := fields["name"]; ok {
		step.Name, err = boundedString(item.node, path+".name", 80)
		if err != nil {
			return Step{}, err
		}
	}
	if item, ok := fields["env"]; ok {
		step.Env, err = decodeEnv(item.node, path+".env", nil)
		if err != nil {
			return Step{}, err
		}
	}
	if item, ok := fields["workdir"]; ok {
		step.Workdir, err = workspaceRel(item.node, path+".workdir")
		if err != nil {
			return Step{}, err
		}
	}
	if item, ok := fields["timeout"]; ok {
		timeout, err := timeoutValue(item.node, path+".timeout")
		if err != nil {
			return Step{}, err
		}
		step.StepTimeout = int(timeout / time.Second)
	}
	if item, ok := fields["if"]; ok {
		step.IfExpr, err = boundedString(item.node, path+".if", 1024)
		if err != nil {
			return Step{}, err
		}
		if strings.Contains(step.IfExpr, "${{") {
			return Step{}, fail(path+".if", item.line, "invalid", "if is an expression, not an interpolation.")
		}
		if strings.Contains(step.IfExpr, "steps.") {
			step.IfRuntime = true
		}
	}
	if item, ok := fields["continue_on_error"]; ok {
		step.ContinueOnError, err = boolValue(item.node, path+".continue_on_error")
		if err != nil {
			return Step{}, err
		}
	}
	if hasRun {
		if _, ok := fields["uses"]; ok {
			return Step{}, fail(path, node.Line, "action", "A step cannot combine run and uses.")
		}
		if _, ok := fields["with"]; ok || fields["steps"].node != nil || fields["finally"].node != nil {
			return Step{}, fail(path, node.Line, "action", "A run step does not take module inputs or nested steps.")
		}
		text, err := scriptValue(fields["run"].node, path+".run")
		if err != nil {
			return Step{}, err
		}
		if item, ok := fields["secrets"]; ok {
			if kind != "local" {
				return Step{}, fail(path+".secrets", item.line, "context", "Shell secrets are only supported in the local job container.")
			}
			step.ShellSecrets, err = decodeSecretNames(item.node, path+".secrets")
			if err != nil {
				return Step{}, err
			}
		}
		step.Action = "run"
		step.Run = text
		step.SideEffect = "unknown"
		if step.Name == "" {
			step.Name = "run"
		}
		if item, ok := fields["outputs"]; ok {
			step.OutputDecls, err = decodeOutputDecls(item.node, path+".outputs")
			if err != nil {
				return Step{}, err
			}
		}
		return step, nil
	}
	uses, err := boundedString(fields["uses"].node, path+".uses", 80)
	if err != nil {
		return Step{}, err
	}
	if strings.HasPrefix(uses, "component.") {
		return expandComponent(step, uses, fields, path, components, opts, kind, depth, stack)
	}
	module, err := modules.Resolve(uses, opts.Plugins)
	if err != nil {
		return Step{}, moduleErr(path, err)
	}
	for _, disabled := range opts.Disabled {
		if disabled == module.ID() {
			return Step{}, fail(path+".uses", fields["uses"].line, "disabled", "The organization has disabled "+module.ID()+".")
		}
	}
	if !modules.Supports(module, kind) {
		return Step{}, failSuggest(path+".uses", fields["uses"].line, 0, "context", module.ID()+" does not run in the "+kind+" context.", "Nest it in a context that supports it, or run it in the job container.")
	}
	if module.Namespace == "ssh" && module.Name == "session" && kind == "ssh" {
		return Step{}, fail(path+".uses", fields["uses"].line, "context", "Nested SSH sessions are not enabled. A bastion would be a separate context.")
	}
	var withNode *yaml.Node
	if item, ok := fields["with"]; ok {
		withNode = item.node
	}
	inputs, refs, err := modules.Apply(withNode, module.Inputs, path+".with")
	if err != nil {
		return Step{}, moduleErr(path, err)
	}
	if err := modules.Check(module, inputs); err != nil {
		return Step{}, moduleErr(path, err)
	}
	step.Action = "module"
	if module.Namespace == "ext" {
		step.Action = "plugin"
	}
	step.Uses = module.ID()
	step.ModuleVersion = module.Version
	step.ModuleDigest = module.Pin()
	step.With = inputs
	step.SecretRefs = secretRefs(refs)
	step.SideEffect = module.SideEffect
	step.RetrySafe = module.RetrySafe
	step.Capabilities = append([]string{}, module.Capabilities...)
	if step.Name == "" {
		step.Name = module.ID()
	}
	for _, output := range module.Outputs {
		step.OutputDecls = append(step.OutputDecls, OutputDecl{Name: output.Name, Type: output.Type, Sensitive: output.Sensitive})
	}
	if item, ok := fields["retry"]; ok {
		if !module.RetrySafe {
			return Step{}, failSuggest(path+".retry", item.line, 0, "retry", module.ID()+" changes external state or its result can be unknown, so it is not retried automatically.", "Retry the job after checking the external system.")
		}
		step.Retry, err = decodeRetry(item.node, path+".retry")
		if err != nil {
			return Step{}, err
		}
	}
	if module.ID() == "ssh.session" {
		if item, ok := fields["steps"]; !ok {
			return Step{}, fail(path+".steps", node.Line, "required", "ssh.session needs nested steps.")
		} else {
			step.Children, err = decodeStepList(item.node, path+".steps", components, opts, "ssh", depth+1, stack)
			if err != nil {
				return Step{}, err
			}
		}
		if item, ok := fields["finally"]; ok {
			hook, err := decodeHook(item.node, path+".finally", components, opts, "ssh", depth+1)
			if err != nil {
				return Step{}, err
			}
			for i := range hook.steps {
				hook.steps[i].Phase = "finally"
			}
			step.Children = append(step.Children, hook.steps...)
		}
	} else if fields["steps"].node != nil || fields["finally"].node != nil {
		return Step{}, fail(path, node.Line, "action", "Only ssh.session takes nested steps.")
	}
	return step, nil
}

func expandComponent(step Step, uses string, fields map[string]pair, path string, components map[string]*v3component, opts CompileOptions, kind string, depth int, stack []string) (Step, error) {
	name := strings.TrimPrefix(uses, "component.")
	selector := "1"
	if cut, sel, ok := strings.Cut(name, "@"); ok {
		name, selector = cut, sel
	}
	component, ok := components[name]
	if !ok {
		return Step{}, fail(path+".uses", fields["uses"].line, "unknown_module", "Component "+name+" is not defined in this file.")
	}
	if !modulesVersion(component.version, selector) {
		return Step{}, fail(path+".uses", fields["uses"].line, "unknown_version", "Component "+name+" does not match version "+selector+".")
	}
	for _, item := range stack {
		if item == name {
			return Step{}, fail(path+".uses", fields["uses"].line, "cycle", "Component "+name+" calls itself.")
		}
	}
	for _, allowed := range component.contexts {
		if allowed == kind {
			ok = true
			break
		}
		ok = false
	}
	if !ok {
		return Step{}, fail(path+".uses", fields["uses"].line, "context", "Component "+name+" does not run in the "+kind+" context.")
	}
	var withNode *yaml.Node
	if item, ok := fields["with"]; ok {
		withNode = item.node
	}
	inputs, _, err := modules.Apply(withNode, component.inputs, path+".with")
	if err != nil {
		return Step{}, moduleErr(path, err)
	}
	secrets, refs, err := modules.Apply(fields["secrets"].node, component.secrets, path+".secrets")
	if err != nil {
		return Step{}, moduleErr(path, err)
	}
	_ = secrets
	children, err := decodeStepList(component.steps, "components."+name+".steps", components, opts, kind, depth+1, append(stack, name))
	if err != nil {
		return Step{}, err
	}
	if component.finally != nil {
		hook, err := decodeHook(component.finally, "components."+name+".finally", components, opts, kind, depth+1)
		if err != nil {
			return Step{}, err
		}
		for i := range hook.steps {
			hook.steps[i].Phase = "finally"
		}
		children = append(children, hook.steps...)
	}
	prefix := step.ID
	if prefix == "" {
		prefix = name
	}
	rewriteComponent(children, prefix, inputs, refs)
	if step.Name == "" {
		step.Name = name
	}
	step.Action = "component"
	step.Uses = "component." + name
	step.ModuleVersion = component.version
	step.Children = children
	step.SideEffect = "unknown"
	return step, nil
}

func rewriteComponent(steps []Step, prefix string, inputs map[string]any, refs []modules.Ref) {
	for i := range steps {
		if steps[i].ID != "" {
			steps[i].ID = prefix + "_" + steps[i].ID
		}
		for key, value := range steps[i].Env {
			steps[i].Env[key] = strings.ReplaceAll(value, "inputs.", "component."+prefix+".")
		}
		_ = inputs
		_ = refs
		if len(steps[i].Children) > 0 {
			rewriteComponent(steps[i].Children, prefix, inputs, refs)
		}
	}
}

func decodeOutputDecls(node *yaml.Node, path string) ([]OutputDecl, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	var out []OutputDecl
	for _, item := range pairs {
		body, err := mapping(item.node, path+"."+item.key)
		if err != nil {
			return nil, err
		}
		fields := index(body)
		decl := OutputDecl{Name: item.key, Type: "string"}
		if typed, ok := fields["type"]; ok {
			decl.Type, err = boundedString(typed.node, path+"."+item.key+".type", 16)
			if err != nil {
				return nil, err
			}
		}
		if sensitive, ok := fields["sensitive"]; ok {
			decl.Sensitive, err = boolValue(sensitive.node, path+"."+item.key+".sensitive")
			if err != nil {
				return nil, err
			}
		}
		out = append(out, decl)
	}
	return out, nil
}

func decodeRetry(node *yaml.Node, path string) (*Retry, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"attempts": {}, "delay": {}}, nil); err != nil {
		return nil, err
	}
	fields := index(pairs)
	retry := &Retry{Attempts: 1}
	if item, ok := fields["attempts"]; ok {
		value, err := intScalar(item.node, path+".attempts")
		if err != nil {
			return nil, err
		}
		if value < 1 || value > 3 {
			return nil, fail(path+".attempts", item.line, "range", "Retry attempts must be from 1 to 3.")
		}
		retry.Attempts = int(value)
	}
	if item, ok := fields["delay"]; ok {
		delay, err := timeoutValue(item.node, path+".delay")
		if err != nil {
			return nil, err
		}
		retry.DelaySeconds = int(delay / time.Second)
	}
	return retry, nil
}

func decodeSecretNames(node *yaml.Node, path string) ([]string, error) {
	items, err := sequence(node, path)
	if err != nil {
		return nil, err
	}
	if len(items) > 50 {
		return nil, fail(path, node.Line, "limit", "Use at most 50 secret names.")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		name, err := boundedString(item, path, 64)
		if err != nil {
			return nil, err
		}
		if !secretNamePattern.MatchString(name) || strings.HasPrefix(name, "AFLOW_") || seen[name] {
			return nil, fail(path, item.Line, "invalid", "Use distinct secret names. AFLOW_ is reserved.")
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

func hasShellSecrets(steps []Step) bool {
	for _, step := range steps {
		if step.ShellSecrets != nil || hasShellSecrets(step.Children) {
			return true
		}
	}
	return false
}

func decodeJobOutputs(node *yaml.Node, path string, steps []Step) ([]JobOutput, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if len(pairs) > 16 {
		return nil, fail(path, node.Line, "limit", "Declare at most 16 job outputs.")
	}
	available := map[string]OutputDecl{}
	collectOutputs(steps, available)
	var out []JobOutput
	for _, item := range pairs {
		text, err := boundedString(item.node, path+"."+item.key, 200)
		if err != nil {
			return nil, err
		}
		match := strings.TrimSpace(text)
		if !strings.HasPrefix(match, "${{") || !strings.HasSuffix(match, "}}") {
			return nil, fail(path+"."+item.key, item.line, "expression", "A job output must be a step output reference.")
		}
		body := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "${{"), "}}"))
		parts := strings.Split(body, ".")
		if len(parts) != 4 || parts[0] != "steps" || parts[2] != "outputs" {
			return nil, fail(path+"."+item.key, item.line, "expression", "Write ${{ steps.id.outputs.name }}.")
		}
		decl, ok := available[parts[1]+"."+parts[3]]
		if !ok {
			return nil, fail(path+"."+item.key, item.line, "unknown_output", "Step "+parts[1]+" does not publish "+parts[3]+".")
		}
		if decl.Sensitive || !validJobOutputType(decl.Type) || !envNamePattern.MatchString(item.key) {
			return nil, fail(path+"."+item.key, item.line, "invalid_output", "Declare a public string, integer, number or boolean using an identifier.")
		}
		out = append(out, JobOutput{Name: item.key, FromStep: parts[1], FromOutput: parts[3], Type: decl.Type, Sensitive: decl.Sensitive})
	}
	return out, nil
}

func assignIDs(steps []Step, parent, kind string, seq *int, depth int) error {
	if depth > maxV3Depth {
		return fail("steps", 0, "limit", "Steps are nested more than 4 levels deep.")
	}
	for i := range steps {
		*seq++
		steps[i].ExecutionID = "s" + strconv.Itoa(*seq)
		steps[i].ParentID = parent
		if steps[i].Context == "" {
			steps[i].Context = kind
		}
		if len(steps[i].Children) > 0 {
			childKind := kind
			if steps[i].Uses == "ssh.session" {
				childKind = "ssh"
			}
			if err := assignIDs(steps[i].Children, steps[i].ExecutionID, childKind, seq, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkStepTree(steps []Step, available map[string]OutputDecl, path string) error {
	seen := map[string]OutputDecl{}
	for key, value := range available {
		seen[key] = value
	}
	for _, step := range steps {
		if err := checkRefs(step, seen, path); err != nil {
			return err
		}
		if step.ID != "" {
			for _, output := range step.OutputDecls {
				seen[step.ID+"."+output.Name] = output
			}
		}
		if len(step.Children) > 0 {
			if err := checkStepTree(step.Children, seen, path); err != nil {
				return err
			}
			collectOutputs(step.Children, seen)
		}
	}
	return nil
}

func checkRefs(step Step, available map[string]OutputDecl, path string) error {
	for _, binding := range bindingsOf(step) {
		if binding.Job != "" {
			continue
		}
		if _, ok := available[binding.Step+"."+binding.Output]; !ok {
			return fail(path, step.Line, "unknown_output", "Step "+binding.Step+" does not publish "+binding.Output+" before this step.")
		}
	}
	return nil
}

func bindingsOf(step Step) []Binding {
	var out []Binding
	out = append(out, step.Bindings...)
	walkBindings(step.With, &out)
	for key, value := range step.Env {
		if strings.Contains(value, "steps.") && strings.Contains(value, ".outputs.") {
			parts := strings.Split(strings.Trim(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "${{"), "}}")), " "), ".")
			if len(parts) == 4 && parts[0] == "steps" && parts[2] == "outputs" {
				out = append(out, Binding{Name: key, Step: parts[1], Output: parts[3]})
			}
		}
	}
	return out
}

func walkBindings(value any, out *[]Binding) {
	switch typed := value.(type) {
	case map[string]any:
		step, _ := typed["$step"].(string)
		output, _ := typed["$output"].(string)
		if step != "" && output != "" {
			*out = append(*out, Binding{Step: step, Output: output})
		}
		for _, child := range typed {
			walkBindings(child, out)
		}
	case []any:
		for _, child := range typed {
			walkBindings(child, out)
		}
	}
}

func collectOutputs(steps []Step, available map[string]OutputDecl) {
	for _, step := range steps {
		if step.ID != "" {
			for _, output := range step.OutputDecls {
				available[step.ID+"."+output.Name] = output
			}
		}
		collectOutputs(step.Children, available)
	}
}

func collectCapabilities(steps []Step, kind string, caps map[string]struct{}) {
	for _, step := range steps {
		child := kind
		if step.Uses == "ssh.session" {
			child = "ssh"
		}
		if kind == "local" {
			for _, cap := range step.Capabilities {
				if cap == "docker" {
					caps["docker-socket"] = struct{}{}
				}
			}
			if strings.HasPrefix(step.Uses, "docker.") || strings.HasPrefix(step.Uses, "compose.") {
				caps["docker-socket"] = struct{}{}
			}
		}
		collectCapabilities(step.Children, child, caps)
	}
}

func countPlan(job *draft) error {
	steps := 0
	remote := 0
	var walk func([]Step, int) error
	walk = func(list []Step, depth int) error {
		if depth > maxV3Depth {
			return fail("jobs."+job.name, job.line, "limit", "Steps are nested more than 4 levels deep.")
		}
		for _, step := range list {
			steps++
			if step.Uses == "ssh.session" || step.Uses == "ssh.exec" || step.Uses == "ssh.upload" || step.Uses == "ssh.download" {
				remote++
			}
			if err := walk(step.Children, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(job.steps, 1); err != nil {
		return err
	}
	if steps > maxV3Steps {
		return fail("jobs."+job.name, job.line, "limit", "The expanded job has more than 64 steps.")
	}
	if remote > maxRemoteConnections {
		return fail("jobs."+job.name, job.line, "limit", "The job opens more than 4 remote connections.")
	}
	return nil
}

func specializeV3(job *draft, env exprEnv) error {
	var err error
	job.steps, err = specializeSteps(job.steps, env, "jobs."+job.name)
	return err
}

func specializeSteps(steps []Step, env exprEnv, path string) ([]Step, error) {
	for i := range steps {
		resolved, err := specializeValue(steps[i].With, env, path)
		if err != nil {
			return nil, err
		}
		if mapped, ok := resolved.(map[string]any); ok {
			steps[i].With = mapped
		}
		if strings.Contains(steps[i].Workdir, "${{") {
			if strings.Contains(steps[i].Workdir, "steps.") {
				return nil, fail(path+".workdir", steps[i].Line, "expression", "A working directory is fixed when the plan is built.")
			}
			text, err := bindTemplate(steps[i].Workdir, env, false)
			if err != nil || strings.Contains(text, "${{") {
				if err == nil {
					err = fmt.Errorf("this value is fixed when the plan is built")
				}
				return nil, fail(path+".workdir", steps[i].Line, "expression", err.Error())
			}
			if !validWorkdir(text) {
				return nil, fail(path+".workdir", steps[i].Line, "path", "The working directory must stay inside the workspace.")
			}
			steps[i].Workdir = text
		}
		for key, value := range steps[i].Env {
			if binding, ok := parseJobBinding(key, value); ok {
				delete(steps[i].Env, key)
				steps[i].Bindings = append(steps[i].Bindings, binding)
				continue
			}
			if strings.Contains(value, "${{") && !strings.Contains(value, "steps.") {
				text, err := bindTemplate(value, env, false)
				if err != nil {
					return nil, fail(path+".env."+key, steps[i].Line, "expression", err.Error())
				}
				steps[i].Env[key] = text
			}
		}
		if !steps[i].IfRuntime && steps[i].IfExpr != "" {
			runtime, _, err := conditionUsesRuntime(steps[i].IfExpr, env)
			if err != nil {
				return nil, failSuggest(path+".if", steps[i].Line, 0, "expression", err.Error(), "A step condition can read inputs, matrix, git, run, or a previous step output.")
			}
			if runtime {
				steps[i].IfRuntime = true
			} else {
				ok, column, err := evalBool(steps[i].IfExpr, env)
				if err != nil {
					return nil, failSuggest(path+".if", steps[i].Line, column, "expression", err.Error(), "A step condition can read inputs and matrix, or a previous step output.")
				}
				if !ok {
					steps[i].Skip = true
				}
			}
		}
		if len(steps[i].Children) > 0 {
			steps[i].Children, err = specializeSteps(steps[i].Children, env, path)
			if err != nil {
				return nil, err
			}
		}
	}
	return steps, nil
}

func specializeValue(value any, env exprEnv, path string) (any, error) {
	switch typed := value.(type) {
	case string:
		if strings.Contains(typed, "${{") {
			text, err := bindTemplate(typed, env, false)
			if err != nil {
				return nil, fail(path, 0, "expression", err.Error())
			}
			return text, nil
		}
		return typed, nil
	case map[string]any:
		out := map[string]any{}
		for key, child := range typed {
			next, err := specializeValue(child, env, path)
			if err != nil {
				return nil, err
			}
			out[key] = next
		}
		return out, nil
	case []any:
		out := make([]any, len(typed))
		for i, child := range typed {
			next, err := specializeValue(child, env, path)
			if err != nil {
				return nil, err
			}
			out[i] = next
		}
		return out, nil
	default:
		return value, nil
	}
}

func secretRefs(refs []modules.Ref) []SecretRef {
	out := make([]SecretRef, 0, len(refs))
	for _, ref := range refs {
		out = append(out, SecretRef{Name: ref.Name, Input: ref.Input})
	}
	return out
}

func moduleErr(path string, err error) error {
	var module *modules.Error
	if errorsAs(err, &module) {
		field := module.Field
		if field == "" || field == "uses" {
			field = path + ".uses"
		}
		return failSuggest(field, module.Line, module.Column, module.Code, module.Message, module.Suggestion)
	}
	return err
}

func errorsAs(err error, target **modules.Error) bool {
	module, ok := err.(*modules.Error)
	if !ok || module == nil {
		return false
	}
	*target = module
	return true
}

func modulesVersion(version, selector string) bool {
	if selector == "" {
		selector = "1"
	}
	return strings.HasPrefix(version+".", selector+".") || version == selector
}

func pushWarnings(jobs map[string]*draft, triggers *Triggers) []Warning {
	if triggers == nil || triggers.Push == nil {
		return nil
	}
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sortStrings(names)
	var warnings []Warning
	for _, name := range names {
		if usesModule(jobs[name].steps, "git.push") {
			warnings = append(warnings, Warning{Code: "push_trigger_cycle", Job: name, Message: "git.push can start this pipeline again. The webhook deduplication key does not cover a push made by the job."})
		}
	}
	return warnings
}

func usesModule(steps []Step, id string) bool {
	for _, step := range steps {
		if step.Uses == id || usesModule(step.Children, id) {
			return true
		}
	}
	return false
}

func cloneSteps(steps []Step) []Step {
	if len(steps) == 0 {
		return nil
	}
	out := make([]Step, len(steps))
	for i, step := range steps {
		out[i] = step
		out[i].Env = cloneEnv(step.Env)
		if step.With != nil {
			// Specialization builds new nested maps and slices. Never evaluate
			// expressions here, before the instance context exists.
			out[i].With = maps.Clone(step.With)
		}
		out[i].Children = cloneSteps(step.Children)
		out[i].SecretRefs = append([]SecretRef{}, step.SecretRefs...)
		out[i].Bindings = append([]Binding{}, step.Bindings...)
		out[i].OutputDecls = append([]OutputDecl{}, step.OutputDecls...)
		out[i].Capabilities = append([]string{}, step.Capabilities...)
	}
	return out
}

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
