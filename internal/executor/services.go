package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"aproximity.dev/flow/internal/sysenv"
)

var serviceName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}$`)

func (o Ownership) network() string { return "aflow-net-" + o.Attempt.String() }

func (o Ownership) service(name string) string {
	return "aflow-svc-" + o.Attempt.String() + "-" + name
}

// PrepareServices creates this attempt's network and service containers.
// A container that already carries this assignment's labels is started, not duplicated.
func (d Docker) PrepareServices(ctx context.Context, owner Ownership, spec *Spec) error {
	if spec == nil || (len(spec.Services) == 0 && spec.NetworkMode != "internal") {
		return nil
	}
	if err := d.ensureNetwork(ctx, owner, spec.NetworkMode == "internal" || d.Policy.Network != "bridge"); err != nil {
		return err
	}
	spec.NetworkName = owner.network()
	for _, service := range spec.Services {
		if err := validateService(service); err != nil {
			return err
		}
		if err := d.ensureService(ctx, owner, spec, service); err != nil {
			return err
		}
	}
	return nil
}

func validateService(service Service) error {
	if !serviceName.MatchString(service.Name) || !imagePattern.MatchString(service.Image) {
		return fmt.Errorf("service %q is not a valid name and image", service.Name)
	}
	for _, alias := range service.Aliases {
		if !serviceName.MatchString(alias) {
			return fmt.Errorf("service %s has an invalid network alias", service.Name)
		}
	}
	if service.StartupTimeout < 0 || service.StartupTimeout > 5*time.Minute {
		return fmt.Errorf("service %s startup timeout is outside 0–5m", service.Name)
	}
	return nil
}

func (d Docker) ensureNetwork(ctx context.Context, owner Ownership, internal bool) error {
	raw, err := d.output(ctx, "network", "inspect", "--format", "{{json .Labels}}", owner.network())
	if err == nil {
		var labels map[string]string
		if json.Unmarshal(raw, &labels) != nil || !owner.owns(labels, "network") {
			return ErrResourceOwnership
		}
		return nil
	}
	args := []string{"network", "create"}
	if internal {
		args = append(args, "--internal")
	}
	args = append(args, owner.flags("network")...)
	args = append(args, owner.network())
	return d.exec(ctx, args...)
}

func (d Docker) ensureService(ctx context.Context, owner Ownership, spec *Spec, service Service) error {
	name := owner.service(service.Name)
	existing, err := d.output(ctx, "container", "ls", "--all", "--filter", "name=^/"+name+"$", "--format", "{{.ID}}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(existing)) == "" {
		args := []string{"create", "--name", name, "--network", owner.network(), "--network-alias", service.Name}
		for _, alias := range service.Aliases {
			args = append(args, "--network-alias", alias)
		}
		cpus, memory, pids := service.CPUs, service.Memory, service.Pids
		if cpus == "" {
			cpus = "1"
		}
		if memory == "" {
			memory = "256m"
		}
		if pids == "" {
			pids = "128"
		}
		args = append(args, "--cpus", cpus, "--memory", memory, "--pids-limit", pids)
		args = append(args, owner.flags("service")...)
		args = append(args, "--label", "aflow.service="+service.Name)
		for _, address := range spec.DNS {
			if net.ParseIP(address) == nil {
				return fmt.Errorf("service %s DNS value is not an IP address", service.Name)
			}
			args = append(args, "--dns", address)
		}
		var secretEnv strings.Builder
		env := serviceEnvironment(spec, service)
		for _, key := range sortedKeys(env) {
			value := env[key]
			if !namePattern.MatchString(key) {
				return fmt.Errorf("service %s has an invalid environment name", service.Name)
			}
			if slices.Contains(service.SecretNames, key) {
				if strings.ContainsAny(value, "\x00\r\n") {
					return fmt.Errorf("service %s requires single-line credentials", service.Name)
				}
				fmt.Fprintf(&secretEnv, "%s=%s\n", key, value)
			} else {
				args = append(args, "-e", key+"="+value)
			}
		}
		if secretEnv.Len() > 0 {
			args = append(args, "--env-file", "/dev/stdin")
		}
		if len(service.Entrypoint) > 0 {
			args = append(args, "--entrypoint", service.Entrypoint[0])
		}
		args = append(args, service.Image)
		if len(service.Entrypoint) > 1 {
			args = append(args, service.Entrypoint[1:]...)
		}
		args = append(args, service.Command...)
		if err := d.execStdin(ctx, strings.NewReader(secretEnv.String()), args...); err != nil {
			return fmt.Errorf("service %s could not be created", service.Name)
		}
	} else if err := d.ownedService(ctx, owner, name); err != nil {
		return err
	}
	if err := d.exec(ctx, "container", "start", name); err != nil {
		return fmt.Errorf("service %s did not start", service.Name)
	}
	return d.waitHealthy(ctx, name, service)
}

func serviceEnvironment(spec *Spec, service Service) map[string]string {
	env := map[string]string{}
	for key, value := range service.Env {
		env[key] = value
	}
	if spec == nil {
		return env
	}
	for _, key := range sysenv.Names() {
		if _, exists := env[key]; exists {
			continue
		}
		if value, ok := spec.Env[key]; ok {
			env[key] = value
		}
	}
	return env
}

func (d Docker) ownedService(ctx context.Context, owner Ownership, name string) error {
	raw, err := d.output(ctx, "container", "inspect", "--format", "{{json .Config.Labels}}", name)
	if err != nil {
		return err
	}
	var labels map[string]string
	if json.Unmarshal(raw, &labels) != nil || !owner.owns(labels, "service") {
		return ErrResourceOwnership
	}
	return nil
}

func (d Docker) waitHealthy(ctx context.Context, name string, service Service) error {
	timeout := service.StartupTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("service %s did not become ready within %s", service.Name, timeout)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		running, err := d.output(ctx, "container", "inspect", "--format", "{{.State.Running}}", name)
		if err != nil || strings.TrimSpace(string(running)) != "true" {
			return fmt.Errorf("service %s stopped during startup", service.Name)
		}
		if len(service.HealthCommand) == 0 {
			return nil
		}
		check, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = d.exec(check, append([]string{"exec", name}, service.HealthCommand...)...)
		cancel()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// CleanupServices removes this attempt's service containers and network.
// It refuses a container whose labels belong to another assignment.
func (d Docker) CleanupServices(ctx context.Context, owner Ownership) error {
	raw, err := d.output(ctx, "container", "ls", "--all", "--filter", "label=aflow.attempt="+owner.Attempt.String(), "--filter", "label=aflow.resource=service", "--format", "{{.Names}}")
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(string(raw)) {
		if err := d.ownedService(ctx, owner, name); err != nil {
			return err
		}
		_ = d.exec(ctx, "stop", "--time", "10", name)
		if err := d.exec(ctx, "container", "rm", "--force", name); err != nil {
			return err
		}
	}
	inspect, err := d.output(ctx, "network", "inspect", "--format", "{{json .Labels}}", owner.network())
	if err != nil {
		return nil
	}
	var labels map[string]string
	if json.Unmarshal(inspect, &labels) != nil || !owner.owns(labels, "network") {
		return ErrResourceOwnership
	}
	return d.exec(ctx, "network", "rm", owner.network())
}

func sortedKeys(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for key := range values {
		names = append(names, key)
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names
}
