package compiler

import (
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type ApprovedPlan struct {
	From      string `json:"from"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	ApplyStep string `json:"apply_step"`
}

func decodeApprovedPlan(node *yaml.Node, field string) (*ApprovedPlan, error) {
	outer, err := mapping(node, field)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(outer, field, map[string]struct{}{"plan": {}, "required": {}}, nil); err != nil {
		return nil, err
	}
	m := index(outer)
	if r := m["required"]; r.node != nil {
		required, err := boolValue(r.node, field+".required")
		if err != nil {
			return nil, err
		}
		if !required {
			return nil, fail(field+".required", r.line, "invalid", "An infrastructure plan always requires approval.")
		}
	}
	if m["plan"].node == nil {
		return nil, fail(field, node.Line, "required", "Specify a private plan publication.")
	}
	fields, err := mapping(m["plan"].node, field+".plan")
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(fields, field+".plan", map[string]struct{}{"from": {}, "name": {}}, nil); err != nil {
		return nil, err
	}
	values := index(fields)
	if values["from"].node == nil || values["name"].node == nil {
		return nil, fail(field, node.Line, "required", "Plan approval requires from and name.")
	}
	from, err := ident(values["from"].node, field+".plan.from")
	if err != nil {
		return nil, err
	}
	name, err := ident(values["name"].node, field+".plan.name")
	if err != nil {
		return nil, err
	}
	return &ApprovedPlan{From: from, Name: name}, nil
}

func validateApprovedPlan(job *draft, jobs map[string]*draft) error {
	approval := job.approvedPlan
	if approval == nil {
		return nil
	}
	field := "jobs." + job.name + ".approval"
	invalid := func(message string) error { return fail(field, job.line, "infrastructure_plan", message) }
	producer := jobs[approval.From]
	if producer == nil || producer == job || job.environment == "" || job.managedState == "" ||
		producer.managedState != job.managedState || producer.image != job.image || producer.workdir != job.workdir {
		return invalid("Plan and apply must use the same image, managed state and workspace directory. Apply also needs an environment.")
	}
	if producer.environment != "" && producer.environment != job.environment {
		return invalid("Plan and apply cannot target different environments.")
	}
	for _, other := range jobs {
		if a := other.approvedPlan; a != nil && a.From == approval.From && a.Name == approval.Name && other.environment != job.environment {
			return invalid("A private plan can only target one environment. Create a separate plan for each environment.")
		}
	}
	if !job.needsSet || !slices.ContainsFunc(job.needs, func(need needRef) bool { return need.job == producer.name && !need.optional }) {
		return invalid("Add the plan producer to the apply job's required needs.")
	}
	var planStep, applyStep *Step
	for i := range producer.steps {
		step := &producer.steps[i]
		switch step.Uses {
		case "tofu.plan", "terraform.plan", "tofu.destroy_plan", "terraform.destroy_plan":
			if planStep != nil {
				return invalid("The producer must generate exactly one plan.")
			}
			planStep = step
		case "tofu.init", "terraform.init", "tofu.validate", "terraform.validate":
			if step.With["backend_config"] != nil {
				return invalid("Plan and apply use the managed HTTP backend environment.")
			}
		default:
			return invalid("Use only native init, validate, and plan modules in the producer.")
		}
	}
	for i := range job.steps {
		step := &job.steps[i]
		switch step.Uses {
		case "tofu.apply", "terraform.apply":
			if applyStep != nil {
				return invalid("An approval permits exactly one apply step.")
			}
			applyStep = step
		case "tofu.init", "terraform.init", "tofu.validate", "terraform.validate", "tofu.output", "terraform.output":
			if step.With["backend_config"] != nil {
				return invalid("Plan and apply use the managed HTTP backend environment.")
			}
		default:
			return invalid("Use only native init, validate, apply and output modules in an approved apply job.")
		}
	}
	if planStep == nil || applyStep == nil || planStep.Skip || applyStep.Skip || applyStep.ContinueOnError ||
		strings.SplitN(planStep.Uses, ".", 2)[0] != strings.SplitN(applyStep.Uses, ".", 2)[0] {
		return invalid("Plan and apply must use the same native CLI.")
	}
	if applyStep.With["plan_checksum"] != "approved" {
		return invalid("Set plan_checksum to approved to use the server-approved digest.")
	}
	planOut, _ := planStep.With["out"].(string)
	applyFile, _ := applyStep.With["plan"].(string)
	if planOut == "" || applyFile == "" || strings.Contains(planOut, "${{") || strings.Contains(applyFile, "${{") {
		return invalid("Saved plan paths must be literal workspace-relative files.")
	}
	planDir, _ := planStep.With["directory"].(string)
	applyDir, _ := applyStep.With["directory"].(string)
	effective := func(jobDir, stepDir, cliDir string) string {
		if stepDir != "" {
			return path.Join(stepDir, cliDir)
		}
		return path.Join(jobDir, cliDir)
	}
	fromDir, toDir := effective(producer.workdir, planStep.Workdir, planDir), effective(job.workdir, applyStep.Workdir, applyDir)
	if fromDir != toDir || planStep.With["workspace"] != applyStep.With["workspace"] {
		return invalid("Plan and apply must use the same CLI working directory and workspace.")
	}
	fromPath, toPath := path.Join(fromDir, planOut), path.Join(toDir, applyFile)
	if len(producer.dataPublish) != 1 || !slices.ContainsFunc(producer.dataPublish, func(out PrivatePublication) bool { return out.Name == approval.Name && out.Path == fromPath }) {
		return invalid("Publish the native plan file as the producer’s sole private object.")
	}
	found := false
	for _, input := range job.dataConsume {
		if input.From == approval.From && input.Name == approval.Name {
			if input.Path != toPath || !input.Required {
				return invalid("The approved input must be required and match the native apply plan path.")
			}
			found = true
		}
	}
	if !found {
		if len(job.dataConsume) >= MaxPrivateFiles {
			return invalid("No private input slot remains for the approved plan.")
		}
		job.dataConsume = append(job.dataConsume, PrivateConsumption{From: approval.From, Name: approval.Name, Path: toPath, Required: true})
	}
	approval.Path, approval.ApplyStep = toPath, applyStep.ExecutionID
	producer.planProducer = true
	return nil
}
