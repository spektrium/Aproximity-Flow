package main

import (
	"os"
	"regexp"

	"aproximity.dev/flow/internal/executor"
)

var (
	resourcePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[bBkKmMgG]?$`)
	cpuPattern      = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	socketPattern   = regexp.MustCompile(`^/[\w./-]{1,200}$`)
)

// runnerPolicy reads the operator limits. An unset network is bridge so a job can reach a registry.
// AFLOW_JOB_NETWORK=none restores a network-free container. The Docker socket is mounted into a job
// only when an administrator set AFLOW_TRUSTED_DOCKER=true and AFLOW_DOCKER_SOCKET. The server still
// has to grant the job. Dropping capabilities does not contain a process that can use the socket.
func runnerPolicy() executor.Policy {
	policy := executor.Policy{Network: "bridge", CPUs: "2", Memory: "1g", Pids: "512", BuildMemory: "2g", BuildPids: "1024"}
	switch os.Getenv("AFLOW_JOB_NETWORK") {
	case "none":
		policy.Network = "none"
	case "", "bridge":
	default:
		policy.Network = "none"
	}
	if value := os.Getenv("AFLOW_JOB_CPUS"); cpuPattern.MatchString(value) {
		policy.CPUs = value
	}
	if value := os.Getenv("AFLOW_JOB_MEMORY"); resourcePattern.MatchString(value) {
		policy.Memory = value
	}
	if value := os.Getenv("AFLOW_JOB_PIDS"); cpuPattern.MatchString(value) {
		policy.Pids = value
	}
	if value := os.Getenv("AFLOW_JOB_BUILD_MEMORY"); resourcePattern.MatchString(value) {
		policy.BuildMemory = value
	}
	if os.Getenv("AFLOW_TRUSTED_DOCKER") == "true" {
		if socket := os.Getenv("AFLOW_DOCKER_SOCKET"); socketPattern.MatchString(socket) && !containsDotDot(socket) {
			policy.Socket = socket
		}
	}
	return policy
}

func containsDotDot(path string) bool {
	for _, part := range splitSlash(path) {
		if part == ".." {
			return true
		}
	}
	return false
}

func splitSlash(path string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			if i > start {
				parts = append(parts, path[start:i])
			}
			start = i + 1
		}
	}
	return parts
}
