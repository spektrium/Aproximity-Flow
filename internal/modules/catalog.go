package modules

func n(v float64) *float64 { return &v }

func f(name, typ string, required bool) Field {
	return Field{Name: name, Type: typ, Required: required}
}

func secretField(name string, required bool) Field {
	return Field{Name: name, Type: "secret", Required: required, Sensitive: true}
}

func sshAuth() Field {
	return Field{Name: "auth", Type: "object", Required: true, Properties: []Field{
		{Name: "private_key", Type: "secret", Sensitive: true, Conflicts: []string{"password"}},
		{Name: "password", Type: "secret", Sensitive: true, Conflicts: []string{"private_key"}},
		{Name: "passphrase", Type: "secret", Sensitive: true},
	}}
}

func sshTarget() []Field {
	return []Field{
		f("host", "string", true),
		{Name: "port", Type: "integer", Default: 22, Min: n(1), Max: n(65535)},
		f("user", "string", true),
		sshAuth(),
		secretField("known_hosts", false),
		f("pinned_host_key", "string", false),
		{Name: "timeout", Type: "duration", Default: "30s"},
	}
}

func mod(ns, name, description, effect string, safe, network bool, contexts, bins, caps []string, privilege, filesystem string, inputs, outputs []Field) Descriptor {
	secrets := secretNames(inputs)
	if outputs == nil {
		outputs = []Field{}
	}
	if inputs == nil {
		inputs = []Field{}
	}
	return Descriptor{
		Namespace: ns, Name: name, Version: Version, Description: description,
		Inputs: inputs, Outputs: outputs, Secrets: secrets, Capabilities: caps,
		Contexts: contexts, Executables: bins, SideEffect: effect, RetrySafe: safe,
		Timeout: "step", Network: network, Filesystem: filesystem, Privilege: privilege,
	}
}

func secretNames(fields []Field) []string {
	var names []string
	for _, field := range fields {
		if field.Type == "secret" {
			names = append(names, field.Name)
		}
		names = append(names, secretNames(field.Properties)...)
	}
	return names
}

func both() []string { return []string{"local", "ssh"} }

func local() []string { return []string{"local"} }

// Builtin is the official registry shipped with this server and runner.
// Version 1.0.0 is the only release. Selectors resolve inside this list.
func Builtin() []Descriptor {
	sshOut := []Field{{Name: "config", Type: "string"}}
	digest := []Field{{Name: "digest", Type: "string"}}
	pathOut := []Field{{Name: "path", Type: "string"}}
	items := []Descriptor{
		mod("ssh", "setup", "Prepare a private key and SSH configuration for later steps in this job.", "write", false, true, local(), nil, []string{"ssh"}, "none", "secret", append(sshTarget(), f("workdir", "string", false)), sshOut),
		mod("ssh", "session", "Open a remote execution context for the nested steps.", "write", false, true, local(), nil, []string{"ssh"}, "none", "remote", append(sshTarget(), f("workdir", "string", false)), nil),
		mod("ssh", "exec", "Run one remote command. A lost connection does not retry it.", "unknown", false, true, local(), nil, []string{"ssh"}, "none", "remote", append(sshTarget(), f("command", "string", true), f("workdir", "string", false)), []Field{{Name: "exit_code", Type: "string"}}),
		mod("ssh", "upload", "Copy one workspace file to the remote host over SFTP.", "write", false, true, local(), nil, []string{"ssh"}, "none", "remote", append(sshTarget(), f("local", "path", true), f("remote", "string", true)), nil),
		mod("ssh", "download", "Copy one remote file into the workspace over SFTP.", "read", true, true, local(), nil, []string{"ssh"}, "none", "remote", append(sshTarget(), f("remote", "string", true), f("local", "path", true)), pathOut),
		mod("docker", "login", "Authenticate to a registry with a password read from stdin.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "secret", []Field{f("registry", "string", true), f("username", "string", true), secretField("password", true)}, nil),
		mod("docker", "logout", "Remove the attempt's registry credentials.", "write", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "secret", []Field{f("registry", "string", true)}, nil),
		mod("docker", "build", "Build an image with Docker. Secrets are BuildKit mounts, not build arguments.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", []Field{
			f("context", "path", true), {Name: "dockerfile", Type: "string", Default: "Dockerfile"}, f("target", "string", false),
			{Name: "tags", Type: "array", ItemType: "string", Required: true}, {Name: "labels", Type: "string_map"}, {Name: "build_args", Type: "string_map"},
			{Name: "secrets", Type: "array", ItemType: "secret"}, {Name: "platforms", Type: "array", ItemType: "string"},
			{Name: "cache_from", Type: "array", ItemType: "string"}, {Name: "push", Type: "boolean", Default: false}, {Name: "load", Type: "boolean", Default: true},
		}, digest),
		mod("docker", "push", "Push an image that this attempt already built or pulled.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("image", "string", true)}, digest),
		mod("docker", "pull", "Pull one image.", "write", true, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("image", "string", true)}, digest),
		mod("docker", "tag", "Add a tag to a local image.", "write", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("source", "string", true), f("target", "string", true)}, nil),
		mod("docker", "run", "Run one container and wait for it. The command is an argument list.", "unknown", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("image", "string", true), {Name: "command", Type: "array", ItemType: "string"}, {Name: "detach", Type: "boolean", Default: false}}, []Field{{Name: "container", Type: "string"}}),
		mod("docker", "stop", "Stop one container started by this attempt.", "write", false, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("container", "string", true), {Name: "timeout", Type: "duration", Default: "10s"}}, nil),
		mod("docker", "remove", "Remove one container. Volumes are not removed.", "write", false, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("container", "string", true)}, nil),
		mod("docker", "inspect", "Read image or container metadata.", "read", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "none", []Field{f("target", "string", true)}, []Field{{Name: "id", Type: "string"}}),
		mod("compose", "validate", "Validate a Compose file.", "read", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", composeInputs(false), nil),
		mod("compose", "pull", "Pull images for a Compose project.", "write", true, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", composeInputs(true), nil),
		mod("compose", "build", "Build images for a Compose project.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", composeInputs(true), nil),
		mod("compose", "up", "Start a Compose project. Volumes are not deleted.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", append(composeInputs(true), Field{Name: "detach", Type: "boolean", Default: true}, Field{Name: "wait", Type: "boolean", Default: false}, Field{Name: "remove_orphans", Type: "boolean", Default: false}), nil),
		mod("compose", "down", "Stop a Compose project. Volumes stay unless volumes is true.", "write", false, true, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", append(composeInputs(true), Field{Name: "volumes", Type: "boolean", Default: false}), nil),
		mod("compose", "restart", "Restart selected Compose services.", "write", false, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", composeInputs(true), nil),
		mod("compose", "ps", "List Compose services.", "read", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", composeInputs(true), nil),
		mod("compose", "logs", "Read Compose logs.", "read", true, false, both(), []string{"docker"}, []string{"docker"}, "docker-socket-local", "workspace", append(composeInputs(true), Field{Name: "tail", Type: "integer", Default: 100, Min: n(1), Max: n(1000)}), nil),
		mod("ansible", "install", "Install Ansible roles from a requirements file.", "write", false, true, both(), []string{"ansible-galaxy"}, []string{"ansible"}, "none", "workspace", []Field{
			f("requirements", "path", true), f("path", "path", false), secretField("token", false), f("server", "url", false), f("ca", "path", false),
		}, nil),
		mod("ansible", "collection_install", "Install Ansible collections from a requirements file.", "write", false, true, both(), []string{"ansible-galaxy"}, []string{"ansible"}, "none", "workspace", []Field{
			f("requirements", "path", true), f("path", "path", false), f("config", "path", false),
			f("server_id", "string", false), f("server", "url", false), f("ca", "path", false), secretField("token", false),
		}, nil),
		mod("ansible", "inventory", "Check an inventory file.", "read", true, false, both(), []string{"ansible-inventory"}, []string{"ansible"}, "none", "workspace", []Field{f("inventory", "path", true)}, nil),
		mod("ansible", "playbook", "Run a playbook. Extra vars are a JSON file, not shell text.", "unknown", false, true, both(), []string{"ansible-playbook"}, []string{"ansible"}, "none", "workspace", []Field{
			f("playbook", "path", true), f("inventory", "path", false), f("limit", "string", false),
			{Name: "tags", Type: "array", ItemType: "string"}, {Name: "skip_tags", Type: "array", ItemType: "string"},
			{Name: "extra_vars", Type: "string_map"}, {Name: "check", Type: "boolean", Default: false}, {Name: "diff", Type: "boolean", Default: false},
			{Name: "forks", Type: "integer", Default: 5, Min: n(1), Max: n(50)}, {Name: "verbosity", Type: "integer", Default: 0, Min: n(0), Max: n(2)},
			secretField("vault_password", false), secretField("private_key", false), {Name: "become", Type: "boolean", Default: false},
			{Name: "require_hosts", Type: "enum", Enum: []string{"any", "all"}, Default: "any"},
			{Name: "timeout", Type: "duration", Default: "30m"},
		}, nil),
		mod("ansible", "lint", "Lint a playbook.", "read", true, false, both(), []string{"ansible-lint"}, []string{"ansible"}, "none", "workspace", []Field{f("playbook", "path", true)}, nil),
		mod("fs", "mkdir", "Create a directory inside the workspace.", "write", true, false, both(), nil, nil, "none", "workspace", []Field{f("path", "path", true)}, nil),
		mod("fs", "copy", "Copy a file inside the workspace.", "write", true, false, both(), nil, nil, "none", "workspace", []Field{f("source", "path", true), f("destination", "path", true)}, nil),
		mod("fs", "remove", "Remove a workspace file. Directories require recursive.", "write", false, false, both(), nil, nil, "none", "workspace", []Field{f("path", "path", true), {Name: "recursive", Type: "boolean", Default: false}}, nil),
		mod("fs", "archive", "Create a tar.gz of workspace paths.", "write", true, false, both(), nil, nil, "none", "workspace", []Field{{Name: "paths", Type: "array", ItemType: "path", Required: true}, f("destination", "path", true)}, pathOut),
		mod("fs", "extract", "Extract a tar.gz inside the workspace.", "write", false, false, both(), nil, nil, "none", "workspace", []Field{f("archive", "path", true), f("destination", "path", true)}, nil),
		mod("fs", "exists", "Report whether a workspace path exists.", "read", true, false, both(), nil, nil, "none", "workspace", []Field{f("path", "path", true)}, []Field{{Name: "exists", Type: "string"}}),
		mod("http", "request", "Send one HTTP request from the job context.", "unknown", false, true, both(), nil, nil, "none", "none", httpInputs(true), []Field{{Name: "status", Type: "string"}, {Name: "body", Type: "string"}}),
		mod("http", "download", "Download one URL into the workspace.", "write", true, true, both(), nil, nil, "none", "workspace", append(httpInputs(false), f("destination", "path", true)), pathOut),
		mod("http", "healthcheck", "Require one URL to return an expected status.", "read", true, true, both(), nil, nil, "none", "none", httpInputs(false), []Field{{Name: "status", Type: "string"}}),
		mod("git", "clone", "Clone one repository with git.", "write", true, true, both(), []string{"git"}, nil, "none", "workspace", []Field{f("url", "string", true), f("destination", "path", true), f("revision", "string", false)}, nil),
		mod("git", "fetch", "Fetch one repository that is already cloned.", "write", true, true, both(), []string{"git"}, nil, "none", "workspace", []Field{f("repository", "path", true), f("remote", "string", false)}, nil),
		mod("git", "tag", "Create a tag in a local clone.", "write", false, false, both(), []string{"git"}, nil, "none", "workspace", []Field{f("repository", "path", true), f("name", "string", true), f("message", "string", false)}, nil),
		mod("git", "push", "Push a ref. This can start another pipeline.", "write", false, true, both(), []string{"git"}, nil, "none", "workspace", []Field{f("repository", "path", true), f("remote", "string", false), f("ref", "string", true)}, nil),
		mod("secret", "file", "Write one secret to a file outside the artifact workspace.", "write", true, false, local(), nil, nil, "none", "secret", []Field{secretField("value", true), f("name", "string", true)}, pathOut),
		mod("secret", "env", "Publish one secret as an environment value for later steps.", "write", true, false, local(), nil, nil, "none", "none", []Field{secretField("value", true), f("name", "string", true)}, nil),
		mod("artifact", "upload", "Upload one workspace file through the existing artifact transport.", "write", false, true, local(), nil, nil, "none", "workspace", []Field{f("path", "path", true)}, nil),
		mod("artifact", "download", "Download one artifact produced by a needed job.", "read", true, true, local(), nil, nil, "none", "workspace", []Field{f("name", "string", true), f("destination", "path", true)}, pathOut),
		mod("artifact", "verify", "Compare a workspace file with a sha256 checksum.", "read", true, false, local(), nil, nil, "none", "workspace", []Field{f("path", "path", true), f("checksum", "string", true)}, nil),
		mod("notify", "webhook", "POST a JSON body to one URL.", "write", false, true, both(), nil, nil, "none", "none", append(httpInputs(true), Field{Name: "body", Type: "string_map"}), []Field{{Name: "status", Type: "string"}}),
		mod("notify", "telegram", "Send one Telegram message.", "write", false, true, both(), nil, nil, "none", "none", []Field{secretField("token", true), f("chat", "string", true), f("text", "string", true), f("api_url", "url", false)}, []Field{{Name: "status", Type: "string"}}),
		mod("notify", "email", "Send one message through SMTP.", "write", false, true, both(), nil, nil, "none", "none", []Field{f("host", "string", true), {Name: "port", Type: "integer", Default: 587, Min: n(1), Max: n(65535)}, f("from", "string", true), f("to", "string", true), f("subject", "string", true), f("text", "string", true), f("username", "string", false), secretField("password", false)}, nil),
	}
	return append(append(items, iacModules("tofu")...), iacModules("terraform")...)
}

func composeInputs(services bool) []Field {
	fields := []Field{
		{Name: "files", Type: "array", ItemType: "path"},
		f("project", "string", false),
		f("directory", "path", false),
		{Name: "env_files", Type: "array", ItemType: "path"},
		{Name: "profiles", Type: "array", ItemType: "string"},
	}
	if services {
		fields = append(fields, Field{Name: "services", Type: "array", ItemType: "string"})
	}
	return fields
}

func httpInputs(body bool) []Field {
	fields := []Field{
		f("url", "url", true),
		{Name: "method", Type: "enum", Enum: []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"}, Default: "GET"},
		secretField("authorization", false),
		{Name: "timeout", Type: "duration", Default: "30s"},
		{Name: "expect", Type: "integer", Min: n(100), Max: n(599)},
		{Name: "max_bytes", Type: "integer", Default: 1048576, Min: n(1), Max: n(8388608)},
	}
	if body {
		fields = append(fields, f("body", "string", false))
	}
	return fields
}

func iacModules(tool string) []Descriptor {
	bin := tool
	common := []Field{f("directory", "path", false), {Name: "var_files", Type: "array", ItemType: "path"}, {Name: "backend_config", Type: "array", ItemType: "path"}, f("workspace", "string", false), {Name: "lock_timeout", Type: "duration", Default: "0s"}}
	plan := append(append([]Field{}, common...), f("out", "path", true), Field{Name: "detailed", Type: "boolean", Default: true})
	apply := append(append([]Field{}, common...), f("plan", "path", true), f("plan_checksum", "string", true), f("source_revision", "string", false))
	return []Descriptor{
		mod(tool, "init", "Initialize a "+tool+" working directory.", "write", true, true, both(), []string{bin}, []string{"iac"}, "none", "workspace", common, nil),
		mod(tool, "fmt", "Format "+tool+" files.", "write", true, false, both(), []string{bin}, []string{"iac"}, "none", "workspace", []Field{f("directory", "path", false)}, nil),
		mod(tool, "validate", "Validate "+tool+" configuration.", "read", true, false, both(), []string{bin}, []string{"iac"}, "none", "workspace", []Field{f("directory", "path", false)}, nil),
		mod(tool, "plan", "Create a plan file and return its change status.", "read", true, true, both(), []string{bin}, []string{"iac"}, "none", "workspace", plan, []Field{{Name: "changes", Type: "string"}, {Name: "path", Type: "string"}, {Name: "checksum", Type: "string"}}),
		mod(tool, "destroy_plan", "Save a plan for destroying resources without applying it.", "read", true, true, both(), []string{bin}, []string{"iac"}, "none", "workspace", plan, []Field{{Name: "changes", Type: "string"}, {Name: "path", Type: "string"}, {Name: "checksum", Type: "string"}}),
		mod(tool, "output", "Read one public scalar output from state.", "read", true, true, both(), []string{bin}, []string{"iac"}, "none", "workspace",
			[]Field{f("name", "string", true), f("directory", "path", false), f("workspace", "string", false)}, []Field{{Name: "value", Type: "string"}}),
		mod(tool, "show", "Show a plan as JSON without printing sensitive values.", "read", true, false, both(), []string{bin}, []string{"iac"}, "none", "workspace", []Field{f("plan", "path", true), f("directory", "path", false)}, []Field{{Name: "changes", Type: "string"}}),
		mod(tool, "apply", "Apply a previously saved plan. A new plan is not created.", "write", false, true, both(), []string{bin}, []string{"iac"}, "none", "workspace", apply, nil),
	}
}
