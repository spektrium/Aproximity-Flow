//go:build linux

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
