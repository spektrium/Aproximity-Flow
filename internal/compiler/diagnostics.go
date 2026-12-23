package compiler

import (
	"errors"

	"aproximity.dev/flow/internal/platform/httpx"
)

// WithFile records the document path on compiler failures that do not already name a file.
func WithFile(err error, file string) error {
	var invalid *Invalid
	if file == "" || !errors.As(err, &invalid) {
		return err
	}
	failures := make([]Failure, len(invalid.Failures))
	copy(failures, invalid.Failures)
	for i := range failures {
		if failures[i].File == "" {
			failures[i].File = file
		}
	}
	return &Invalid{Failures: failures}
}

// FieldErrors maps compiler failures onto the public API envelope.
// Location and suggestion stay structured so clients do not have to parse the message.
func FieldErrors(failures []Failure) []httpx.FieldError {
	fields := make([]httpx.FieldError, len(failures))
	for i, failure := range failures {
		fields[i] = httpx.FieldError{
			Field: failure.Field, Code: failure.Code, Message: failure.Message,
			File: failure.File, Line: failure.Line, Column: failure.Column, Suggestion: failure.Suggestion,
		}
	}
	return fields
}
