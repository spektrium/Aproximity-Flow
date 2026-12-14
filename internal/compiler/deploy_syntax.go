package compiler

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	serviceNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	cpuPattern         = regexp.MustCompile(`^[0-9](\.[0-9]{1,3})?$`)
	memoryPattern      = regexp.MustCompile(`^[1-9][0-9]{0,5}[kmgKMG]?$`)
	secretNamePattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	stateNamePattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)
	aliasPattern       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

func applyDeployment(job *draft, fields map[string]pair, path string) error {
	if item, ok := fields["environment"]; ok {
		name, err := environmentName(item.node, path+".environment")
		if err != nil {
			return err
		}
		job.environment = name
	}
	if item, ok := fields["concurrency"]; ok {
		name, err := concurrencyName(item.node, path+".concurrency")
		if err != nil {
			return err
		}
		job.concurrency = name
	}
	if item, ok := fields["network"]; ok {
		name, err := ident(item.node, path+".network")
		if err != nil {
			return err
		}
		switch name {
		case "isolated", "services-only", "restricted", "standard", "internal", "deployment":
			job.network = name
		default:
			return fail(path+".network", item.line, "unknown", "Network profile must be one of isolated, services-only, restricted, standard, internal, or deployment.")
		}
	}
	if item, ok := fields["changes"]; ok {
		filter, err := decodePathFilter(item.node, path+".changes")
		if err != nil {
			return err
		}
		job.changes = filter
	}
	if item, ok := fields["services"]; ok {
		services, err := decodeServices(item.node, path+".services")
		if err != nil {
			return err
		}
		job.services = services
	}
	return nil
}

func environmentName(node *yaml.Node, path string) (string, error) {
	node = resolve(node)
	if node.Kind != yaml.ScalarNode {
		return "", fail(path, node.Line, "invalid", "Name the environment. Protection and approval are configured on the server, not in the pipeline file.")
	}
	return flexibleName(node, path, "Environment names start with a letter and use letters, digits, or hyphens.")
}

func concurrencyName(node *yaml.Node, path string) (string, error) {
	node = resolve(node)
	if node.Kind == yaml.ScalarNode {
		return flexibleName(node, path, "A concurrency group starts with a letter and uses letters, digits, or hyphens.")
	}
	pairs, err := mapping(node, path)
	if err != nil {
		return "", err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"group": {}}, map[string]string{
		"cancel-in-progress": "The server does not cancel the deployment that holds the lock.",
	}); err != nil {
		return "", err
	}
	item, ok := index(pairs)["group"]
	if !ok {
		return "", fail(path+".group", node.Line, "required", "Name the concurrency group.")
	}
	return flexibleName(item.node, path+".group", "A concurrency group starts with a letter and uses letters, digits, or hyphens.")
}

func flexibleName(node *yaml.Node, path, invalid string) (string, error) {
	text, err := boundedString(node, path, 200)
	if err != nil {
		return "", err
	}
	if strings.Contains(text, "${{") {
		if strings.ContainsAny(text, "\x00\r\n") {
			return "", fail(path, node.Line, "invalid", "An expression cannot contain a line break.")
		}
		return text, nil
	}
	if !namePattern.MatchString(text) {
		return "", fail(path, node.Line, "invalid", invalid)
	}
	return text, nil
}

func decodeServices(node *yaml.Node, path string) ([]Service, error) {
	node = resolve(node)
	if node.Kind != yaml.SequenceNode || len(node.Content) == 0 || len(node.Content) > 8 {
		return nil, fail(path, node.Line, "invalid", "List from 1 to 8 service containers.")
	}
	services := make([]Service, 0, len(node.Content))
	seen := map[string]struct{}{}
	for i, item := range node.Content {
		service, err := decodeService(item, path+"["+strconv.Itoa(i)+"]")
		if err != nil {
			return nil, err
		}
		if _, ok := seen[service.Name]; ok {
			return nil, fail(path, item.Line, "duplicate", "Service "+service.Name+" is listed twice.")
		}
		seen[service.Name] = struct{}{}
		services = append(services, service)
	}
	return services, nil
}

func decodeService(node *yaml.Node, path string) (Service, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return Service{}, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{
		"name": {}, "image": {}, "env": {}, "secrets": {}, "command": {}, "entrypoint": {},
		"healthcheck": {}, "startup_timeout": {}, "cpu": {}, "memory": {}, "pids": {}, "aliases": {},
	}, map[string]string{
		"ports": "Service ports are not published on the runner host.",
	}); err != nil {
		return Service{}, err
	}
	fields := index(pairs)
	nameNode, ok := fields["name"]
	if !ok {
		return Service{}, fail(path+".name", node.Line, "required", "Name the service.")
	}
	imageNode, ok := fields["image"]
	if !ok {
		return Service{}, fail(path+".image", node.Line, "required", "Set the service image.")
	}
	name, err := plainString(nameNode.node, path+".name", 32)
	if err != nil {
		return Service{}, err
	}
	if !serviceNamePattern.MatchString(name) {
		return Service{}, fail(path+".name", nameNode.line, "invalid", "Service names start with a letter and use letters, digits, or hyphens.")
	}
	image, err := plainString(imageNode.node, path+".image", 200)
	if err != nil {
		return Service{}, err
	}
	if !imagePatternV2.MatchString(image) {
		return Service{}, fail(path+".image", imageNode.line, "invalid", "Enter one image reference.")
	}
	service := Service{Name: name, Image: image}
	if item, ok := fields["env"]; ok {
		service.Env, err = decodeEnv(item.node, path+".env", nil)
		if err != nil {
			return Service{}, err
		}
	}
	if item, ok := fields["secrets"]; ok {
		service.Secrets, err = stringList(item.node, path+".secrets", 16)
		if err != nil {
			return Service{}, err
		}
		for _, secret := range service.Secrets {
			if !secretNamePattern.MatchString(secret) {
				return Service{}, fail(path+".secrets", item.line, "invalid", "Secret references use the project secret name.")
			}
		}
	}
	if item, ok := fields["command"]; ok {
		service.Command, err = commandList(item.node, path+".command")
		if err != nil {
			return Service{}, err
		}
	}
	if item, ok := fields["entrypoint"]; ok {
		service.Entrypoint, err = commandList(item.node, path+".entrypoint")
		if err != nil {
			return Service{}, err
		}
	}
	if item, ok := fields["healthcheck"]; ok {
		service.HealthCommand, err = healthCommand(item.node, path+".healthcheck")
		if err != nil {
			return Service{}, err
		}
	}
	if item, ok := fields["startup_timeout"]; ok {
		duration, err := timeoutValue(item.node, path+".startup_timeout")
		if err != nil {
			return Service{}, err
		}
		if duration > 5*time.Minute {
			return Service{}, fail(path+".startup_timeout", item.line, "invalid", "Service startup waits at most 5 minutes.")
		}
		service.StartupTimeout = int(duration / time.Second)
	}
	if item, ok := fields["cpu"]; ok {
		text, err := plainString(item.node, path+".cpu", 8)
		if err != nil {
			return Service{}, err
		}
		if !cpuPattern.MatchString(text) {
			return Service{}, fail(path+".cpu", item.line, "invalid", "CPU limit is a number such as 0.5 or 1.")
		}
		service.CPUs = text
	}
	if item, ok := fields["memory"]; ok {
		text, err := plainString(item.node, path+".memory", 8)
		if err != nil {
			return Service{}, err
		}
		if !memoryPattern.MatchString(text) {
			return Service{}, fail(path+".memory", item.line, "invalid", "Memory limit looks like 256m.")
		}
		service.Memory = text
	}
	if item, ok := fields["pids"]; ok {
		value, err := intScalar(item.node, path+".pids")
		if err != nil {
			return Service{}, err
		}
		if value < 1 || value > 4096 {
			return Service{}, fail(path+".pids", item.line, "invalid", "Process limit is from 1 to 4096.")
		}
		service.Pids = int(value)
	}
	if item, ok := fields["aliases"]; ok {
		service.Aliases, err = stringList(item.node, path+".aliases", 8)
		if err != nil {
			return Service{}, err
		}
		for _, alias := range service.Aliases {
			if !aliasPattern.MatchString(alias) {
				return Service{}, fail(path+".aliases", item.line, "invalid", "Network aliases are DNS labels.")
			}
		}
	}
	return service, nil
}

func commandList(node *yaml.Node, path string) ([]string, error) {
	values, err := stringList(node, path, 16)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fail(path, node.Line, "required", "List the command arguments.")
	}
	for _, value := range values {
		if value == "" || len(value) > 256 {
			return nil, fail(path, node.Line, "invalid", "Command arguments are required and stay under 256 characters.")
		}
	}
	return values, nil
}

func healthCommand(node *yaml.Node, path string) ([]string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return nil, err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"command": {}}, nil); err != nil {
		return nil, err
	}
	item, ok := index(pairs)["command"]
	if !ok {
		return nil, fail(path+".command", node.Line, "required", "Set the health command.")
	}
	return commandList(item.node, path+".command")
}

// ValidManagedStateName defines both the job and HTTP resource name.
func ValidManagedStateName(name string) bool { return stateNamePattern.MatchString(name) }

func decodeManagedState(node *yaml.Node, path string) (string, error) {
	pairs, err := mapping(node, path)
	if err != nil {
		return "", err
	}
	if err := rejectKeys(pairs, path, map[string]struct{}{"name": {}}, nil); err != nil {
		return "", err
	}
	item, ok := index(pairs)["name"]
	if !ok {
		return "", fail(path+".name", node.Line, "required", "Name a project state.")
	}
	name, err := boundedString(item.node, path+".name", 63)
	if err != nil {
		return "", err
	}
	if !ValidManagedStateName(name) {
		return "", fail(path+".name", item.line, "invalid", "Use a state name containing letters, digits, dot, underscore or hyphen.")
	}
	return name, nil
}
