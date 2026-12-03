//go:build linux

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

type registrationPrompt struct {
	Server, Token, CAFile, ConfigPath, DataDir string
	AllowHTTP                                  bool
}

func stdinTerminal() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS)
	return err == nil
}

func promptRegistration(stdin io.Reader, stderr io.Writer) (registrationPrompt, error) {
	fmt.Fprintln(stderr, "The server keeps the runner name, tags, executor, and protection status from the enrollment token.")
	reader := bufio.NewReader(stdin)
	fmt.Fprint(stderr, "Server URL: ")
	server, err := reader.ReadString('\n')
	if err != nil {
		return registrationPrompt{}, err
	}
	server = strings.TrimSpace(server)
	if !validRegistrationURL(server) {
		return registrationPrompt{}, errInvalidRegistrationURL
	}
	var allowHTTP bool
	if strings.HasPrefix(server, "http://") {
		fmt.Fprint(stderr, "Allow cleartext HTTP? [y/N] ")
		answer, err := reader.ReadString('\n')
		if err != nil {
			return registrationPrompt{}, err
		}
		allowHTTP = strings.EqualFold(strings.TrimSpace(answer), "y")
		if !allowHTTP {
			return registrationPrompt{}, errInvalidRegistrationURL
		}
	}
	fmt.Fprint(stderr, "Enrollment token: ")
	token, err := readSecretLine()
	if err != nil || token == "" {
		return registrationPrompt{}, err
	}
	fmt.Fprint(stderr, "CA file [skip]: ")
	caFile, err := reader.ReadString('\n')
	if err != nil {
		return registrationPrompt{}, err
	}
	fmt.Fprint(stderr, "Config path [runner.json]: ")
	configPath, err := reader.ReadString('\n')
	if err != nil {
		return registrationPrompt{}, err
	}
	fmt.Fprint(stderr, "Data directory [skip]: ")
	dataDir, err := reader.ReadString('\n')
	if err != nil {
		return registrationPrompt{}, err
	}
	return registrationPrompt{
		Server: server, Token: token, AllowHTTP: allowHTTP,
		CAFile: strings.TrimSpace(caFile), ConfigPath: strings.TrimSpace(configPath), DataDir: strings.TrimSpace(dataDir),
	}, nil
}

func readSecretLine() (string, error) {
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
	line, err := reader.ReadString('\n')
	fmt.Fprintln(os.Stderr)
	return strings.TrimSpace(line), err
}
