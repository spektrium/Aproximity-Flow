//go:build !linux

package main

import (
	"errors"
	"io"
)

func stdinTerminal() bool { return false }

func promptRegistration(io.Reader, io.Writer) (string, string, error) {
	return "", "", errors.New("interactive registration is available on linux; use --token-stdin")
}
