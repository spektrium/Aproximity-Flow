//go:build linux

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"strings"

	"golang.org/x/sys/unix"
)

type registrationPrompt struct {
	Server, Token, CAFile, ConfigPath, DataDir string
	AllowHTTP, InstallService                  bool
}

func stdinTerminal() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS)
	return err == nil
}

func promptRegistration(ctx context.Context, stdin io.Reader, stderr io.Writer) (registrationPrompt, error) {
	fmt.Fprintln(stderr, "The server keeps the runner name, tags, executor, concurrency, and protection from the enrollment token.")
	reader := bufio.NewReader(stdin)
	fmt.Fprint(stderr, "Server URL: ")
	server, err := readLineContext(ctx, reader)
	if err != nil {
		return registrationPrompt{}, interruptedRegistration(err)
	}
	server = strings.TrimSpace(server)
	if !validRegistrationURL(server) {
		return registrationPrompt{}, errInvalidRegistrationURL
	}
	var allowHTTP bool
	if strings.HasPrefix(server, "http://") {
		fmt.Fprint(stderr, "Allow cleartext HTTP? [y/N] ")
		answer, err := readLineContext(ctx, reader)
		if err != nil {
			return registrationPrompt{}, interruptedRegistration(err)
		}
		allowHTTP = strings.EqualFold(strings.TrimSpace(answer), "y")
		if !allowHTTP {
			return registrationPrompt{}, errInvalidRegistrationURL
		}
	}
	fmt.Fprint(stderr, "Enrollment token: ")
	token, err := readSecretLine(ctx)
	if err != nil || token == "" {
		return registrationPrompt{}, interruptedRegistration(err)
	}
	fmt.Fprint(stderr, "CA file [skip]: ")
	caFile, err := readLineContext(ctx, reader)
	if err != nil {
		return registrationPrompt{}, interruptedRegistration(err)
	}
	defaultConfig := defaultEnrollConfigPath()
	fmt.Fprintf(stderr, "Config path [%s]: ", defaultConfig)
	configPath, err := readLineContext(ctx, reader)
	if err != nil {
		return registrationPrompt{}, interruptedRegistration(err)
	}
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		configPath = defaultConfig
	}
	defaultData := defaultDataDir(configPath)
	if defaultData == "" {
		defaultData = configPath + ".data"
	}
	fmt.Fprintf(stderr, "Data directory [%s]: ", defaultData)
	dataDir, err := readLineContext(ctx, reader)
	if err != nil {
		return registrationPrompt{}, interruptedRegistration(err)
	}
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		dataDir = defaultData
	}
	install := false
	if os.Geteuid() == 0 {
		fmt.Fprint(stderr, "Install and enable the systemd service after registration? [y/N] ")
		answer, err := readLineContext(ctx, reader)
		if err != nil {
			return registrationPrompt{}, interruptedRegistration(err)
		}
		install = strings.EqualFold(strings.TrimSpace(answer), "y")
		if install && (configPath != packagedConfigPath || dataDir != packagedDataDir) {
			return registrationPrompt{}, errors.New("the systemd service uses /etc/aflow/runner.json and /var/lib/aflow")
		}
		if install {
			if err := confirmServiceDockerAccess(reader, stderr); err != nil {
				return registrationPrompt{}, err
			}
		}
	}
	prompt := registrationPrompt{
		Server: server, Token: token, AllowHTTP: allowHTTP, InstallService: install,
		CAFile: strings.TrimSpace(caFile), ConfigPath: configPath, DataDir: dataDir,
	}
	if err := preflightRegistration(prompt, stderr); err != nil {
		return registrationPrompt{}, err
	}
	return prompt, nil
}

func confirmServiceDockerAccess(reader *bufio.Reader, stderr io.Writer) error {
	if err := ensureServiceAccount(); err != nil {
		return err
	}
	if dockerAccessAs("aflow") {
		return nil
	}
	fmt.Fprintln(stderr, "The service account aflow cannot reach the Docker daemon.")
	fmt.Fprintln(stderr, "Docker socket access lets that account create containers on this host.")
	fmt.Fprint(stderr, "Add aflow to the docker group? [y/N] ")
	answer, err := reader.ReadString('\n')
	if err != nil {
		return interruptedRegistration(err)
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "y") {
		fmt.Fprintln(stderr, "Docker access was not granted. Jobs will wait until aflow can reach Docker.")
		return nil
	}
	if _, err := user.LookupGroup("docker"); err != nil {
		return errors.New("the docker group does not exist")
	}
	if err := exec.Command("usermod", "-aG", "docker", "aflow").Run(); err != nil {
		return errors.New("could not add aflow to the docker group")
	}
	if !dockerAccessAs("aflow") {
		return errors.New("aflow still cannot reach the Docker daemon")
	}
	return nil
}

func interruptedRegistration(err error) error {
	if err == nil {
		return errors.New("registration was interrupted")
	}
	return err
}

func readSecretLine(ctx context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", err
	}
	hidden := *state
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, state)
	reader := bufio.NewReader(os.Stdin)
	line, err := readLineContext(ctx, reader)
	fmt.Fprintln(os.Stderr)
	return strings.TrimSpace(line), err
}
