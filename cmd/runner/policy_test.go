package main

import "testing"

func TestTrustedDockerIsAnExplicitOperatorChoice(t *testing.T) {
	t.Setenv("AFLOW_DOCKER_SOCKET", "/var/run/docker.sock")
	t.Setenv("AFLOW_TRUSTED_DOCKER", "")
	if runnerPolicy().Socket != "" {
		t.Fatal("socket path without AFLOW_TRUSTED_DOCKER was accepted")
	}
	t.Setenv("AFLOW_TRUSTED_DOCKER", "true")
	if runnerPolicy().Socket != "/var/run/docker.sock" {
		t.Fatal("trusted socket was not recorded")
	}
	t.Setenv("AFLOW_DOCKER_SOCKET", "/tmp/../var/run/docker.sock")
	if runnerPolicy().Socket != "" {
		t.Fatal("socket path with .. was accepted")
	}
}
