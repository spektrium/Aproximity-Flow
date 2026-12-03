//go:build !linux

package main

import (
	"errors"
	"io"
)

type registrationPrompt struct {
	Server, Token, CAFile, ConfigPath, DataDir string
	AllowHTTP                                  bool
}

func stdinTerminal() bool { return false }

func promptRegistration(io.Reader, io.Writer) (registrationPrompt, error) {
	return registrationPrompt{}, errors.New("interactive registration is available on linux; use --token-stdin")
}
