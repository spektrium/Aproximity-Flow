package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const serviceUnit = `[Unit]
Description=Aproximity Flow runner
Documentation=https://github.com/spektrium/Aproximity-Flow
After=network-online.target docker.service
Wants=network-online.target
ConditionPathExists=/etc/aflow/runner.json
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
Type=simple
User=aflow
Group=aflow
WorkingDirectory=/var/lib/aflow
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
KillSignal=SIGTERM
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/aflow /etc/aflow
RestrictSUIDSGID=true
LockPersonality=true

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
			fmt.Fprintln(stdout, "systemctl daemon-reload")
			fmt.Fprintln(stdout, "configuration /etc/aflow/runner.json and /var/lib/aflow are kept")
			return 0
		}
		if err := systemctl(root, stdout, stderr, "disable", "--now", "aproximity-runner"); err != nil {
			fmt.Fprintln(stderr, "could not stop the service")
			return 1
		}
		if err := os.Remove(filepath.Join(root, "etc/systemd/system/aproximity-runner.service")); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, "could not remove the unit file")
			return 1
		}
		if err := systemctl(root, stdout, stderr, "daemon-reload"); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "uninstalled")
		return 0
	case "start", "stop", "restart", "status":
		if printOnly {
			fmt.Fprintf(stdout, "systemctl %s aproximity-runner\n", action)
			return 0
		}
		args := []string{action, "aproximity-runner"}
		if action == "status" {
			args = []string{"--no-pager", "--full", "status", "aproximity-runner"}
		}
		if err := systemctl(root, stdout, stderr, args...); err != nil {
			fmt.Fprintln(stderr, "systemctl "+action+" failed")
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unknown service action")
		return 2
	}
}

func packagedInstall(root string) bool {
	if root == "" {
		root = "/"
	}
	if _, err := os.Stat(filepath.Join(root, "usr/bin/aproximity-runner")); err != nil {
		return false
	}
	for _, unit := range []string{"lib/systemd/system/aproximity-runner.service", "usr/lib/systemd/system/aproximity-runner.service"} {
		if _, err := os.Stat(filepath.Join(root, unit)); err == nil {
			return true
		}
	}
	return false
}

func installService(root string) error {
	if root == "" {
		root = "/"
	}
	if root == "/" && runtime.GOOS != "linux" {
		return errors.New("systemd installation requires Linux")
	}
	configDir := filepath.Join(root, "etc/aflow")
	stateDir := filepath.Join(root, "var/lib/aflow")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return errors.New("could not create the runner configuration directory")
	}
	if err := os.Chmod(configDir, 0o700); err != nil {
		return errors.New("could not keep the runner configuration directory private")
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return errors.New("could not create the runner state directory")
	}
	if err := os.Chmod(stateDir, 0o700); err != nil {
		return errors.New("could not keep the runner state directory private")
	}
	config := filepath.Join(configDir, "runner.json")
	if _, err := os.Stat(config); err == nil {
		// A repeated install keeps the existing runner identity.
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not read the existing runner configuration")
	}
	if packagedInstall(root) {
		override := filepath.Join(root, "etc/systemd/system/aproximity-runner.service")
		if body, err := os.ReadFile(override); err == nil && strings.Contains(string(body), "/usr/local/bin/aproximity-runner") {
			if err := os.Remove(override); err != nil {
				return errors.New("could not remove the conflicting standalone unit")
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("could not read the existing systemd unit")
		}
	} else {
		binary := filepath.Join(root, "usr/local/bin/aproximity-runner")
		unit := filepath.Join(root, "etc/systemd/system/aproximity-runner.service")
		for _, dir := range []string{filepath.Dir(binary), filepath.Dir(unit)} {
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
			if err := writeAtomic(binary, payload, 0o755); err != nil {
				return errors.New("could not install the runner binary")
			}
		}
		if err := os.WriteFile(unit, []byte(serviceUnit), 0o644); err != nil {
			return errors.New("could not write the systemd unit")
		}
	}
	if root == "/" {
		if err := ensureServiceAccount(); err != nil {
			return err
		}
		if err := ownServicePaths(configDir, stateDir, config); err != nil {
			return err
		}
		return systemctl(root, io.Discard, io.Discard, "daemon-reload")
	}
	return nil
}

func enableAndStartService() error {
	return systemctl("/", io.Discard, io.Discard, "enable", "--now", "aproximity-runner")
}

func ensureServiceAccount() error {
	if _, err := user.LookupGroup("aflow"); err != nil {
		var missing user.UnknownGroupError
		if !errors.As(err, &missing) {
			return fmt.Errorf("could not look up the aflow service group: %w", err)
		}
		if err := runAccountCommand("groupadd", "--system", "aflow"); err != nil {
			return fmt.Errorf("could not create the aflow service group: %w", err)
		}
	}
	if _, err := user.Lookup("aflow"); err != nil {
		var missing user.UnknownUserError
		if !errors.As(err, &missing) {
			return fmt.Errorf("could not look up the aflow service account: %w", err)
		}
		if err := runAccountCommand("useradd", "--system", "--gid", "aflow", "--home-dir", "/var/lib/aflow", "--shell", "/usr/sbin/nologin", "aflow"); err != nil {
			return fmt.Errorf("could not create the aflow service account: %w", err)
		}
	}
	return nil
}

func serviceAccountIDs() (int, int, error) {
	account, err := user.Lookup("aflow")
	if err != nil {
		return 0, 0, fmt.Errorf("could not look up the aflow service account: %w", err)
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return 0, 0, errors.New("invalid aflow account id")
	}
	gid, err := strconv.Atoi(account.Gid)
	if err != nil {
		return 0, 0, errors.New("invalid aflow group id")
	}
	return uid, gid, nil
}

func chownServiceTree(path string, uid, gid int) error {
	return filepath.Walk(path, func(current string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		return os.Lchown(current, uid, gid)
	})
}

func ownServicePaths(configDir, stateDir, config string) error {
	uid, gid, err := serviceAccountIDs()
	if err != nil {
		return err
	}
	for _, path := range []string{configDir, stateDir} {
		if err := chownServiceTree(path, uid, gid); err != nil {
			return errors.New("could not assign the runner files to aflow")
		}
	}
	if _, err := os.Lstat(config); err == nil {
		if err := os.Lchown(config, uid, gid); err != nil {
			return errors.New("could not assign the runner configuration to aflow")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not read the existing runner configuration")
	}
	return nil
}

func runAccountCommand(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Run()
}

func systemctl(root string, stdout, stderr io.Writer, args ...string) error {
	if root != "/" || runtime.GOOS != "linux" {
		return errors.New("systemd is not available for this root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %s: %w", args[0], err)
	}
	return nil
}
