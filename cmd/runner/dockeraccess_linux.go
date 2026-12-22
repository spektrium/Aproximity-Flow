//go:build linux

package main

import (
	"context"
	"os/exec"
	"time"
)

func dockerAccessAs(account string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := exec.LookPath("runuser"); err == nil {
		return exec.CommandContext(ctx, "runuser", "-u", account, "--", "docker", "info", "--format", "{{.ServerVersion}}").Run() == nil
	}
	return exec.CommandContext(ctx, "su", "-s", "/bin/sh", account, "-c", "docker info --format '{{.ServerVersion}}'").Run() == nil
}
