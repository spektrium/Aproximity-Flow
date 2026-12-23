package modules

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/smtp"
	pathpkg "path"
	"strconv"
	"strings"
	"time"

	"aproximity.dev/flow/internal/runctx"
)

func notePlan(call Call, line string) {
	if call.Note != nil {
		call.Note(line + "\n")
	}
}

func dockerLogin(ctx context.Context, call Call) (Result, error) {
	password, err := secretValue(call, call.Inputs["password"])
	if err != nil {
		return Result{}, err
	}
	config, err := call.Context.SecretPath("docker-" + safeToken(call.Attempt))
	if err != nil {
		return Result{}, err
	}
	if err := call.Context.WriteFile(ctx, config+"/.keep", []byte("x"), 0o600); err != nil {
		return Result{}, err
	}
	argv := []string{"docker", "--config", config, "login", "--username", text(call.Inputs, "username"), "--password-stdin", text(call.Inputs, "registry")}
	result, err := cli(ctx, call, argv, []byte(password), map[string]string{"DOCKER_CONFIG": config})
	result.Env = map[string]string{"DOCKER_CONFIG": config}
	return result, err
}

func dockerLogout(ctx context.Context, call Call) (Result, error) {
	config := ""
	if call.Env != nil {
		config = call.Env["DOCKER_CONFIG"]
	}
	if config == "" {
		return Result{}, nil
	}
	return cli(ctx, call, []string{"docker", "--config", config, "logout", text(call.Inputs, "registry")}, nil, map[string]string{"DOCKER_CONFIG": config})
}

func dockerBuild(ctx context.Context, call Call) (Result, error) {
	argv := []string{"docker", "build", "--file", textOr(call.Inputs, "dockerfile", "Dockerfile")}
	tags := stringList(call.Inputs["tags"])
	for _, tag := range tags {
		argv = append(argv, "--tag", tag)
	}
	if target := text(call.Inputs, "target"); target != "" {
		argv = append(argv, "--target", target)
	}
	for key, value := range stringMap(call.Inputs["labels"]) {
		argv = append(argv, "--label", key+"="+value)
	}
	for key, value := range stringMap(call.Inputs["build_args"]) {
		argv = append(argv, "--build-arg", key+"="+value)
	}
	for _, item := range stringAny(call.Inputs["secrets"]) {
		ref, _ := item.(map[string]any)
		name, _ := ref["$secret"].(string)
		file, err := credentialFile(ctx, call, item, "build-secret-"+name)
		if err != nil {
			return Result{}, err
		}
		argv = append(argv, "--secret", "id="+name+",src="+file)
	}
	for _, platform := range stringList(call.Inputs["platforms"]) {
		argv = append(argv, "--platform", platform)
	}
	for _, cache := range stringList(call.Inputs["cache_from"]) {
		argv = append(argv, "--cache-from", cache)
	}
	if truth(call.Inputs, "push") {
		argv = append(argv, "--push")
	}
	if truth(call.Inputs, "load") {
		argv = append(argv, "--load")
	}
	argv = append(argv, text(call.Inputs, "context"))
	result, err := cli(ctx, call, argv, nil, nil)
	if err != nil {
		return result, err
	}
	metadata := call
	metadata.ExecuteLogged = nil
	inspect, inspectErr := cli(ctx, metadata, []string{"docker", "image", "inspect", "--format", "{{index .RepoDigests 0}}", tags[0]}, nil, nil)
	if inspectErr == nil {
		result.Outputs = map[string]string{"digest": strings.TrimSpace(inspect.Logs)}
	}
	return result, nil
}

func dockerSimple(ctx context.Context, call Call) (Result, error) {
	var argv []string
	switch call.Module.Name {
	case "push":
		argv = []string{"docker", "push", text(call.Inputs, "image")}
	case "pull":
		argv = []string{"docker", "pull", text(call.Inputs, "image")}
	case "tag":
		argv = []string{"docker", "tag", text(call.Inputs, "source"), text(call.Inputs, "target")}
	case "run":
		argv = []string{"docker", "run"}
		if !truth(call.Inputs, "detach") {
			argv = append(argv, "--rm")
		} else {
			argv = append(argv, "--detach")
		}
		argv = append(argv, text(call.Inputs, "image"))
		argv = append(argv, stringList(call.Inputs["command"])...)
	case "stop":
		argv = []string{"docker", "stop", "--time", "10", text(call.Inputs, "container")}
	case "remove":
		argv = []string{"docker", "rm", text(call.Inputs, "container")}
	case "inspect":
		argv = []string{"docker", "inspect", "--format", "{{.Id}}", text(call.Inputs, "target")}
	}
	execution := call
	if call.Module.Name == "inspect" {
		execution.ExecuteLogged = nil
	}
	result, err := cliCaptured(ctx, execution, argv, nil, nil)
	if call.Module.Name == "inspect" && err == nil {
		result.Outputs = map[string]string{"id": strings.TrimSpace(result.Logs)}
		result.Logs = ""
	}
	if call.Module.Name == "pull" && err == nil {
		result.Outputs = map[string]string{"digest": strings.TrimSpace(result.Logs)}
	}
	if execution.ExecuteLogged != nil {
		result.Logs = ""
	}
	return result, err
}

func composeRun(ctx context.Context, call Call) (Result, error) {
	argv := []string{"docker", "compose"}
	for _, file := range stringList(call.Inputs["files"]) {
		argv = append(argv, "--file", file)
	}
	if project := text(call.Inputs, "project"); project != "" {
		argv = append(argv, "--project-name", project)
	}
	if dir := text(call.Inputs, "directory"); dir != "" {
		argv = append(argv, "--project-directory", dir)
	}
	for _, file := range stringList(call.Inputs["env_files"]) {
		argv = append(argv, "--env-file", file)
	}
	for _, profile := range stringList(call.Inputs["profiles"]) {
		argv = append(argv, "--profile", profile)
	}
	switch call.Module.Name {
	case "validate":
		argv = append(argv, "config", "--quiet")
	case "pull":
		argv = append(argv, "pull")
	case "build":
		argv = append(argv, "build")
	case "up":
		argv = append(argv, "up")
		if truth(call.Inputs, "detach") {
			argv = append(argv, "--detach")
		}
		if truth(call.Inputs, "wait") {
			argv = append(argv, "--wait")
		}
		if truth(call.Inputs, "remove_orphans") {
			argv = append(argv, "--remove-orphans")
		}
	case "down":
		argv = append(argv, "down")
		if truth(call.Inputs, "volumes") {
			argv = append(argv, "--volumes")
		}
	case "restart":
		argv = append(argv, "restart")
	case "ps":
		argv = append(argv, "ps")
	case "logs":
		argv = append(argv, "logs", "--no-color", "--tail", strconv.Itoa(integer(call.Inputs, "tail")))
	}
	argv = append(argv, stringList(call.Inputs["services"])...)
	return cli(ctx, call, argv, nil, nil)
}

func ansibleRun(ctx context.Context, call Call) (Result, error) {
	switch call.Module.Name {
	case "install":
		argv := []string{"ansible-galaxy", "install", "--role-file", text(call.Inputs, "requirements")}
		if path := text(call.Inputs, "path"); path != "" {
			argv = append(argv, "--roles-path", path)
		}
		if server := text(call.Inputs, "server"); server != "" {
			argv = append(argv, "--server", server)
		}
		env := map[string]string{}
		if call.Inputs["token"] != nil {
			token, err := secretValue(call, call.Inputs["token"])
			if err != nil {
				return Result{}, err
			}
			env["ANSIBLE_GALAXY_SERVER_TOKEN"] = token
		}
		return cli(ctx, call, argv, nil, env)
	case "collection_install":
		argv := []string{"ansible-galaxy", "collection", "install", "--requirements-file", text(call.Inputs, "requirements")}
		if dir := text(call.Inputs, "path"); dir != "" {
			argv = append(argv, "--collections-path", dir)
		}
		env := map[string]string{}
		if cfg := text(call.Inputs, "config"); cfg != "" {
			env["ANSIBLE_CONFIG"] = cfg
		}
		if ca := text(call.Inputs, "ca"); ca != "" {
			env["REQUESTS_CA_BUNDLE"] = ca
		}
		if id := text(call.Inputs, "server_id"); id != "" {
			argv = append(argv, "--server", id)
			prefix := "ANSIBLE_GALAXY_SERVER_" + strings.ToUpper(id) + "_"
			env["ANSIBLE_GALAXY_SERVER_LIST"] = id
			if server := text(call.Inputs, "server"); server != "" {
				env[prefix+"URL"] = server
			}
			if raw := call.Inputs["token"]; raw != nil {
				token, err := secretValue(call, raw)
				if err != nil {
					return Result{}, err
				}
				env[prefix+"TOKEN"] = token
			}
		}
		return cli(ctx, call, argv, nil, env)
	case "inventory":
		return ansibleInventory(ctx, call)
	case "lint":
		return cli(ctx, call, []string{"ansible-lint", text(call.Inputs, "playbook")}, nil, nil)
	default:
		argv := []string{"ansible-playbook", text(call.Inputs, "playbook")}
		if inventory := text(call.Inputs, "inventory"); inventory != "" {
			argv = append(argv, "--inventory", inventory)
		}
		if limit := text(call.Inputs, "limit"); limit != "" {
			argv = append(argv, "--limit", limit)
		}
		if tags := stringList(call.Inputs["tags"]); len(tags) > 0 {
			argv = append(argv, "--tags", strings.Join(tags, ","))
		}
		if tags := stringList(call.Inputs["skip_tags"]); len(tags) > 0 {
			argv = append(argv, "--skip-tags", strings.Join(tags, ","))
		}
		if vars := stringMap(call.Inputs["extra_vars"]); len(vars) > 0 {
			payload, _ := json.Marshal(vars)
			file, err := writeSecret(ctx, call, "ansible-vars.json", payload)
			if err != nil {
				return Result{}, err
			}
			argv = append(argv, "--extra-vars", "@"+file)
		}
		if truth(call.Inputs, "check") {
			argv = append(argv, "--check")
		}
		if truth(call.Inputs, "diff") {
			argv = append(argv, "--diff")
		}
		argv = append(argv, "--forks", strconv.Itoa(integer(call.Inputs, "forks")))
		if level := integer(call.Inputs, "verbosity"); level > 0 {
			argv = append(argv, "-"+strings.Repeat("v", level))
		}
		if truth(call.Inputs, "become") {
			argv = append(argv, "--become")
		}
		env := map[string]string{}
		if call.Inputs["vault_password"] != nil {
			file, err := credentialFile(ctx, call, call.Inputs["vault_password"], "vault")
			if err != nil {
				return Result{}, err
			}
			argv = append(argv, "--vault-password-file", file)
		}
		if call.Inputs["private_key"] != nil {
			file, err := credentialFile(ctx, call, call.Inputs["private_key"], "ansible-key")
			if err != nil {
				return Result{}, err
			}
			if err := validatePrivateKeyFile(ctx, call, file); err != nil {
				return Result{}, err
			}
			argv = append(argv, "--private-key", file)
		}
		return ansiblePlaybook(ctx, call, argv, env)
	}
}

func iacRun(ctx context.Context, call Call) (Result, error) {
	bin := call.Module.Namespace
	argv := []string{bin}
	dir := text(call.Inputs, "directory")
	if dir != "" {
		argv = append(argv, "-chdir="+dir)
	}
	switch call.Module.Name {
	case "init":
		argv = append(argv, "init", "-input=false")
		for _, file := range stringList(call.Inputs["backend_config"]) {
			argv = append(argv, "-backend-config="+file)
		}
	case "fmt":
		argv = append(argv, "fmt")
	case "validate":
		argv = append(argv, "validate")
	case "plan", "destroy_plan":
		argv = append(argv, "plan", "-input=false", "-lock=true", "-out="+text(call.Inputs, "out"))
		if call.Module.Name == "destroy_plan" {
			argv = append(argv, "-destroy")
		}
		if truth(call.Inputs, "detailed") {
			argv = append(argv, "-detailed-exitcode")
		}
		return iacPlan(ctx, call, argv)
	case "output":
		return iacOutput(ctx, call, append(argv, "output", "-json"))
	case "show":
		argv = append(argv, "show", "-json", text(call.Inputs, "plan"))
		call.ExecuteLogged = nil
		result, err := cli(ctx, call, argv, nil, nil)
		result.Logs = ""
		if err == nil {
			result.Outputs = map[string]string{"changes": "recorded"}
		}
		return result, err
	case "apply":
		body, err := call.Context.ReadFile(ctx, pathpkg.Join(call.Workdir, dir, text(call.Inputs, "plan")), 32<<20)
		if err != nil {
			return Result{}, fail("plan", "path", "The plan file could not be read.")
		}
		sum := sha256.Sum256(body)
		if hex.EncodeToString(sum[:]) != text(call.Inputs, "plan_checksum") {
			return Result{}, fail("plan_checksum", "provenance", "The plan checksum does not match the file.")
		}
		if err := verifyPlanEvidence(ctx, call, hex.EncodeToString(sum[:])); err != nil {
			return Result{}, err
		}
		if revision := text(call.Inputs, "source_revision"); revision != "" && revision != call.Env["AFLOW_SHA"] {
			return Result{}, fail("source_revision", "provenance", "The plan source revision does not match this run.")
		}
		argv = append(argv, "apply", "-input=false", "-lock=true")
		if timeout := text(call.Inputs, "lock_timeout"); timeout != "" {
			argv = append(argv, "-lock-timeout="+timeout)
		}
		return cli(ctx, call, append(argv, text(call.Inputs, "plan")), nil, iacEnv(call))
	}
	for _, file := range stringList(call.Inputs["var_files"]) {
		argv = append(argv, "-var-file="+file)
	}
	return cli(ctx, call, argv, nil, iacEnv(call))
}

func iacEnv(call Call) map[string]string {
	env := map[string]string{"TF_IN_AUTOMATION": "1"}
	if workspace := text(call.Inputs, "workspace"); workspace != "" {
		env["TF_WORKSPACE"] = workspace
	}
	return env
}

func iacOutput(ctx context.Context, call Call, argv []string) (Result, error) {
	ran, err := call.Context.Execute(ctx, runctx.Exec{Argv: argv, Dir: call.Workdir, Env: commandEnv(call, iacEnv(call))})
	result := Result{ExitCode: ran.ExitCode, Unknown: ran.Unknown}
	if ran.Unknown || err != nil {
		return result, err
	}
	if ran.ExitCode != 0 {
		return result, fail("name", "exit", "The state outputs could not be read.")
	}
	var outputs map[string]struct {
		Sensitive *bool           `json:"sensitive"`
		Value     json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(ran.Stdout, &outputs); err != nil {
		return result, fail("name", "output", "The state did not return valid outputs.")
	}
	output, exists := outputs[text(call.Inputs, "name")]
	if !exists {
		return result, fail("name", "missing_output", "The requested state output does not exist.")
	}
	if output.Sensitive == nil || *output.Sensitive {
		return result, fail("name", "sensitive_output", "Sensitive state outputs cannot be exported.")
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(output.Value))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return result, fail("name", "output", "The state output could not be decoded.")
	}
	switch scalar := value.(type) {
	case string:
		result.Outputs = map[string]string{"value": scalar}
	case bool, json.Number:
		result.Outputs = map[string]string{"value": fmt.Sprint(scalar)}
	default:
		return result, fail("name", "type", "A state output must be a string, number or boolean.")
	}
	if len(result.Outputs["value"]) > 4096 {
		return Result{}, fail("name", "limit", "A state output exceeds 4096 bytes.")
	}
	return result, nil
}

func iacPlan(ctx context.Context, call Call, argv []string) (Result, error) {
	if timeout := text(call.Inputs, "lock_timeout"); timeout != "" {
		argv = append(argv, "-lock-timeout="+timeout)
	}
	for _, file := range stringList(call.Inputs["var_files"]) {
		argv = append(argv, "-var-file="+file)
	}
	started := time.Now()
	notePlan(call, "Flow: starting "+call.Module.ID()+". Planning is running; a percentage is not available.")
	done := make(chan struct{})
	if call.Note != nil {
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					notePlan(call, "Flow: "+call.Module.ID()+" is still running after "+time.Since(started).Truncate(time.Second).String()+".")
				}
			}
		}()
	}
	ran, err := call.execute(ctx, call.Context, runctx.Exec{Argv: argv, Dir: call.Workdir, Env: commandEnv(call, iacEnv(call))}, false)
	close(done)
	if err != nil || ran.Unknown || (ran.ExitCode != 0 && ran.ExitCode != 2) {
		notePlan(call, "Flow: "+call.Module.ID()+" finished with an error.")
	} else {
		notePlan(call, "Flow: "+call.Module.ID()+" finished.")
	}
	logs := ""
	if call.ExecuteLogged == nil {
		logs = mask(string(ran.Stderr), call.Secrets)
	}
	result := Result{ExitCode: ran.ExitCode, Unknown: ran.Unknown, Logs: logs}
	if ran.Unknown || err != nil && ran.ExitCode == 0 {
		return result, err
	}
	if ran.ExitCode != 0 && ran.ExitCode != 2 {
		return result, fail("uses", "exit", call.Module.ID()+" failed.")
	}
	name := text(call.Inputs, "out")
	body, readErr := call.Context.ReadFile(ctx, pathpkg.Join(call.Workdir, text(call.Inputs, "directory"), name), 32<<20)
	if readErr != nil {
		return result, fail("out", "path", "The plan file was not written.")
	}
	changes := "none"
	if ran.ExitCode == 2 {
		changes = "yes"
	} else if !truth(call.Inputs, "detailed") {
		changes = "unknown"
	}
	sum := sha256.Sum256(body)
	result.Outputs = map[string]string{"changes": changes, "path": name, "checksum": hex.EncodeToString(sum[:])}
	if call.SummarizePlan {
		evidence, err := collectPlanEvidence(ctx, call, result.Outputs["checksum"])
		if err != nil {
			return result, err
		}
		result.Outputs[PlanEvidenceOutput] = evidence
	}
	result.ExitCode = 0
	return result, nil
}

func fsRun(ctx context.Context, call Call) (Result, error) {
	switch call.Module.Name {
	case "mkdir":
		return cli(ctx, call, []string{"mkdir", "-p", text(call.Inputs, "path")}, nil, nil)
	case "copy":
		return cli(ctx, call, []string{"cp", text(call.Inputs, "source"), text(call.Inputs, "destination")}, nil, nil)
	case "remove":
		argv := []string{"rm"}
		if truth(call.Inputs, "recursive") {
			argv = append(argv, "-r")
		}
		argv = append(argv, text(call.Inputs, "path"))
		return cli(ctx, call, argv, nil, nil)
	case "exists":
		ran, err := call.Context.Execute(ctx, runctx.Exec{Shell: "sh", Script: "test -e " + runctx.Quote(text(call.Inputs, "path"))})
		exists := err == nil && ran.ExitCode == 0 && !ran.Unknown
		value := "false"
		if exists {
			value = "true"
		}
		return Result{Outputs: map[string]string{"exists": value}}, nil
	case "archive":
		return archivePaths(ctx, call)
	default:
		return extractArchive(ctx, call)
	}
}

func archivePaths(ctx context.Context, call Call) (Result, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, rel := range stringList(call.Inputs["paths"]) {
		body, err := call.Context.ReadFile(ctx, rel, 32<<20)
		if err != nil {
			return Result{}, fail("paths", "path", "Could not read "+rel+".")
		}
		header := &tar.Header{Name: rel, Mode: 0o644, Size: int64(len(body))}
		if err := tw.WriteHeader(header); err != nil {
			return Result{}, fail("destination", "archive", "Could not write the archive.")
		}
		if _, err := tw.Write(body); err != nil {
			return Result{}, fail("destination", "archive", "Could not write the archive.")
		}
	}
	tw.Close()
	gz.Close()
	dest := text(call.Inputs, "destination")
	if err := call.Context.WriteFile(ctx, dest, buf.Bytes(), 0o644); err != nil {
		return Result{}, err
	}
	return Result{Outputs: map[string]string{"path": dest}}, nil
}

func extractArchive(ctx context.Context, call Call) (Result, error) {
	body, err := call.Context.ReadFile(ctx, text(call.Inputs, "archive"), 32<<20)
	if err != nil {
		return Result{}, fail("archive", "path", "The archive could not be read.")
	}
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return Result{}, fail("archive", "invalid", "The archive is not gzip.")
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	root := text(call.Inputs, "destination")
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Result{}, fail("archive", "invalid", "The archive could not be read.")
		}
		if header.Typeflag != tar.TypeReg {
			return Result{}, fail("archive", "path", "The archive contains a link or directory entry that is not extracted.")
		}
		name := header.Name
		if strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
			return Result{}, fail("archive", "path", "The archive path escapes the destination.")
		}
		payload, err := io.ReadAll(io.LimitReader(tr, 32<<20))
		if err != nil {
			return Result{}, err
		}
		if err := call.Context.WriteFile(ctx, root+"/"+name, payload, 0o644); err != nil {
			return Result{}, err
		}
	}
	return Result{}, nil
}

func httpRun(ctx context.Context, call Call) (Result, error) {
	method := textOr(call.Inputs, "method", "GET")
	if call.Module.ID() == "notify.webhook" {
		method = "POST"
	}
	if call.Module.ID() == "notify.telegram" {
		token, err := secretValue(call, call.Inputs["token"])
		if err != nil {
			return Result{}, err
		}
		base := textOr(call.Inputs, "api_url", "https://api.telegram.org")
		raw := strings.TrimRight(base, "/") + "/bot" + token + "/sendMessage"
		payload, _ := json.Marshal(map[string]string{"chat_id": text(call.Inputs, "chat"), "text": text(call.Inputs, "text")})
		status, _, err := httpCall(ctx, call, "POST", raw, map[string]string{"Content-Type": "application/json"}, payload, 1<<20)
		if err != nil {
			return Result{}, err
		}
		return Result{Outputs: map[string]string{"status": strconv.Itoa(status)}}, nil
	}
	headers := map[string]string{}
	if call.Inputs["authorization"] != nil {
		value, err := secretValue(call, call.Inputs["authorization"])
		if err != nil {
			return Result{}, err
		}
		headers["Authorization"] = value
	}
	body := []byte(text(call.Inputs, "body"))
	if call.Module.ID() == "notify.webhook" {
		if mapped := stringMap(call.Inputs["body"]); len(mapped) > 0 {
			body, _ = json.Marshal(mapped)
			headers["Content-Type"] = "application/json"
		}
	}
	limit := int64(integer(call.Inputs, "max_bytes"))
	if limit == 0 {
		limit = 1 << 20
	}
	status, payload, err := httpCall(ctx, call, method, text(call.Inputs, "url"), headers, body, limit)
	if err != nil {
		return Result{}, err
	}
	if expect := integer(call.Inputs, "expect"); expect != 0 && status != expect {
		return Result{Outputs: map[string]string{"status": strconv.Itoa(status)}}, fail("expect", "http", "The response status was "+strconv.Itoa(status)+".")
	}
	if call.Module.Name == "download" {
		dest := text(call.Inputs, "destination")
		if err := call.Context.WriteFile(ctx, dest, payload, 0o644); err != nil {
			return Result{}, err
		}
		return Result{Outputs: map[string]string{"path": dest, "status": strconv.Itoa(status)}}, nil
	}
	shown := payload
	if len(shown) > 4096 {
		shown = shown[:4096]
	}
	return Result{Outputs: map[string]string{"status": strconv.Itoa(status), "body": mask(string(shown), call.Secrets)}}, nil
}

func emailRun(ctx context.Context, call Call) (Result, error) {
	if call.Context.Kind() != "local" {
		return Result{}, fail("uses", "context", "SMTP is sent from the local context.")
	}
	addr := text(call.Inputs, "host") + ":" + strconv.Itoa(integer(call.Inputs, "port"))
	var auth smtp.Auth
	if call.Inputs["password"] != nil {
		password, err := secretValue(call, call.Inputs["password"])
		if err != nil {
			return Result{}, err
		}
		auth = smtp.PlainAuth("", text(call.Inputs, "username"), password, text(call.Inputs, "host"))
	}
	message := []byte("From: " + text(call.Inputs, "from") + "\r\nTo: " + text(call.Inputs, "to") + "\r\nSubject: " + text(call.Inputs, "subject") + "\r\n\r\n" + text(call.Inputs, "text") + "\r\n")
	if err := smtp.SendMail(addr, auth, text(call.Inputs, "from"), []string{text(call.Inputs, "to")}, message); err != nil {
		return Result{}, fail("host", "smtp", "The message was not accepted.")
	}
	return Result{}, nil
}

func gitRun(ctx context.Context, call Call) (Result, error) {
	if url := text(call.Inputs, "url"); url != "" {
		if strings.ContainsAny(url, " \t\r\n'\"`$") || (!strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "ssh://") && !strings.HasPrefix(url, "git@")) {
			return Result{}, fail("url", "invalid", "The Git URL is not an https, ssh, or git@ reference.")
		}
	}
	var argv []string
	switch call.Module.Name {
	case "clone":
		argv = []string{"git", "clone", text(call.Inputs, "url"), text(call.Inputs, "destination")}
		result, err := cli(ctx, call, argv, nil, nil)
		if err != nil {
			return result, err
		}
		if revision := text(call.Inputs, "revision"); revision != "" {
			return cli(ctx, call, []string{"git", "-C", text(call.Inputs, "destination"), "checkout", "--detach", revision}, nil, nil)
		}
		return result, nil
	case "fetch":
		remote := textOr(call.Inputs, "remote", "origin")
		argv = []string{"git", "-C", text(call.Inputs, "repository"), "fetch", remote}
	case "tag":
		argv = []string{"git", "-C", text(call.Inputs, "repository"), "tag"}
		if message := text(call.Inputs, "message"); message != "" {
			argv = append(argv, "-m", message)
		}
		argv = append(argv, text(call.Inputs, "name"))
	case "push":
		remote := textOr(call.Inputs, "remote", "origin")
		argv = []string{"git", "-C", text(call.Inputs, "repository"), "push", remote, text(call.Inputs, "ref")}
	}
	return cli(ctx, call, argv, nil, nil)
}

func secretRun(ctx context.Context, call Call) (Result, error) {
	value, err := secretValue(call, call.Inputs["value"])
	if err != nil {
		return Result{}, err
	}
	name := text(call.Inputs, "name")
	if !regexpSafe(name) {
		return Result{}, fail("name", "invalid", "The secret name contains unsupported characters.")
	}
	if call.Module.Name == "env" {
		return Result{Env: map[string]string{name: value}}, nil
	}
	file, err := writeSecret(ctx, call, name, []byte(value))
	if err != nil {
		return Result{}, err
	}
	return Result{Outputs: map[string]string{"path": file}}, nil
}

func artifactRun(ctx context.Context, call Call) (Result, error) {
	if call.Module.Name == "verify" {
		body, err := call.Context.ReadFile(ctx, text(call.Inputs, "path"), 128<<20)
		if err != nil {
			return Result{}, fail("path", "path", "The file could not be read.")
		}
		sum := sha256.Sum256(body)
		if hex.EncodeToString(sum[:]) != strings.ToLower(text(call.Inputs, "checksum")) {
			return Result{}, fail("checksum", "provenance", "The checksum does not match.")
		}
		return Result{}, nil
	}
	if call.Files == nil {
		return Result{}, fail("uses", "artifact_transport_unavailable", "Artifact modules use the runner transport, which is not connected.")
	}
	if call.Module.Name == "upload" {
		if err := call.Files.Upload(ctx, text(call.Inputs, "path")); err != nil {
			return Result{}, err
		}
		return Result{}, nil
	}
	if err := call.Files.Download(ctx, text(call.Inputs, "name"), text(call.Inputs, "destination")); err != nil {
		return Result{}, err
	}
	return Result{Outputs: map[string]string{"path": text(call.Inputs, "destination")}}, nil
}

func textOr(inputs map[string]any, key, fallback string) string {
	if value := text(inputs, key); value != "" {
		return value
	}
	return fallback
}

func safeToken(value string) string {
	if value == "" {
		return "attempt"
	}
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "attempt"
	}
	return b.String()
}

func regexpSafe(name string) bool {
	if name == "" || strings.HasPrefix(name, "AFLOW_") {
		return false
	}
	for _, r := range name {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}
