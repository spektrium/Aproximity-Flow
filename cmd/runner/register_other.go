//go:build !linux

package main

import (
	"context"
	"errors"
	"io"
)

type registrationPrompt struct {
	Server, Token, CAFile, ConfigPath, DataDir string
	AllowHTTP, InstallService                  bool
}

func stdinTerminal() bool { return false }

func promptRegistration(context.Context, io.Reader, io.Writer) (registrationPrompt, error) {
	return registrationPrompt{}, errors.New("interactive registration is available on linux; use --token-stdin")
}
