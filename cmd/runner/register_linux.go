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

func stdinTerminal() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS)
	return err == nil
}

func promptRegistration(stdin io.Reader, stderr io.Writer) (string, string, error) {
	fmt.Fprint(stderr, "Server URL: ")
	reader := bufio.NewReader(stdin)
	server, err := reader.ReadString('\n')
	if err != nil {
		return "", "", err
	}
	fmt.Fprint(stderr, "Enrollment token: ")
	token, err := readSecretLine()
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(server), token, nil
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
