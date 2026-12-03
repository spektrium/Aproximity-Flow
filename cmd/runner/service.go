package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const serviceUnit = `[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
StateDirectory=aflow
StateDirectoryMode=0700
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
User=aflow

[Install]
WantedBy=multi-user.target
`

func serviceCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "service needs install, start, stop, restart, status, or uninstall")
		return 2
	}
	action := args[0]
	var root string
	var printOnly bool
	flags := flag.NewFlagSet("service", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", "/", "")
	flags.BoolVar(&printOnly, "print", false, "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "invalid service arguments")
		return 2
	}
	switch action {
	case "install":
		if printOnly {
			fmt.Fprint(stdout, serviceUnit)
			return 0
		}
		if err := installService(root); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 1
		}
		fmt.Fprintln(stdout, "installed")
		return 0
	case "uninstall":
		if printOnly {
			fmt.Fprintln(stdout, "systemctl disable --now aproximity-runner")
			fmt.Fprintln(stdout, "rm /etc/systemd/system/aproximity-runner.service")
			fmt.Fprintln(stdout, "configuration /etc/aflow/runner.json and /var/lib/aflow are kept")
			return 0
		}
		if err := systemctl(root, "disable", "--now", "aproximity-runner"); err != nil {
			fmt.Fprintln(stderr, "could not stop the service")
			return 1
		}
		if err := os.Remove(filepath.Join(root, "etc/systemd/system/aproximity-runner.service")); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, "could not remove the unit file")
			return 1
		}
		fmt.Fprintln(stdout, "uninstalled")
		return 0
	case "start", "stop", "restart", "status":
		if printOnly {
			fmt.Fprintf(stdout, "systemctl %s aproximity-runner\n", action)
			return 0
		}
		if err := systemctl(root, action, "aproximity-runner"); err != nil {
			fmt.Fprintln(stderr, "systemctl "+action+" failed")
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unknown service action")
		return 2
	}
}

func installService(root string) error {
	if root == "" {
		root = "/"
	}
	binary := filepath.Join(root, "usr/local/bin/aproximity-runner")
	unit := filepath.Join(root, "etc/systemd/system/aproximity-runner.service")
	configDir := filepath.Join(root, "etc/aflow")
	stateDir := filepath.Join(root, "var/lib/aflow")
	for _, dir := range []string{filepath.Dir(binary), filepath.Dir(unit), configDir, stateDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errors.New("could not create installation directories")
		}
	}
	current, err := os.Executable()
	if err != nil {
		return errors.New("could not locate the runner binary")
	}
	if filepath.Clean(current) != filepath.Clean(binary) {
		payload, err := os.ReadFile(current)
		if err != nil {
			return errors.New("could not read the runner binary")
		}
		if err := os.WriteFile(binary, payload, 0o755); err != nil {
			return errors.New("could not install the runner binary")
		}
	}
	if err := os.WriteFile(unit, []byte(serviceUnit), 0o644); err != nil {
		return errors.New("could not write the systemd unit")
	}
	config := filepath.Join(configDir, "runner.json")
	if _, err := os.Stat(config); err == nil {
		// A repeated install keeps the existing runner identity.
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not read the existing runner configuration")
	}
	if root == "/" && runtime.GOOS == "linux" {
		if _, err := exec.LookPath("useradd"); err == nil {
			_ = exec.Command("useradd", "--system", "--home-dir", "/var/lib/aflow", "--shell", "/usr/sbin/nologin", "aflow").Run()
		}
		_ = exec.Command("systemctl", "daemon-reload").Run()
	}
	return nil
}

func systemctl(root string, args ...string) error {
	if root != "/" || runtime.GOOS != "linux" {
		return errors.New("systemd is not available for this root")
	}
	return exec.Command("systemctl", args...).Run()
}
