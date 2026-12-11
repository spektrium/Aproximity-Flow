// Package runctx is the limited interface a module may use.
// A module does not see the server database, runner credentials, or the host
// filesystem outside the context.
package runctx

import (
	"bytes"
	"context"
	"io"
	"sync"
	"time"
)

const processOutputLimit = 8 << 20

// OutputBuffer retains bounded process output while continuing to drain its pipe.
type OutputBuffer struct{ body bytes.Buffer }

func (b *OutputBuffer) Write(data []byte) (int, error) {
	room := max(0, processOutputLimit-b.body.Len())
	_, _ = b.body.Write(data[:min(room, len(data))])
	if len(data) > room && b.body.Len() == processOutputLimit {
		b.body.WriteString("\n[Flow runner: step output limit reached.]\n")
	}
	return len(data), nil
}

func (b *OutputBuffer) Bytes() []byte { return b.body.Bytes() }

// Exec is one process. Argv is used as-is. Shell runs one process with the
// script as a single argument, never concatenated with another step.
type Exec struct {
	Argv    []string
	Shell   string
	Script  string
	Dir     string
	Env     map[string]string
	Stdin   io.Reader
	Timeout time.Duration
	Stdout  io.Writer
	Stderr  io.Writer
}

// ProcessOutput serializes diagnostics from the two process pipes and
// retains bounded copies for callers that parse command results.
type ProcessOutput struct {
	mu             sync.Mutex
	stdout, stderr OutputBuffer
	closed         bool
}

func (p *ProcessOutput) Writers(req Exec) (io.Writer, io.Writer) {
	return p.writer(&p.stdout, req.Stdout), p.writer(&p.stderr, req.Stderr)
}

func (p *ProcessOutput) writer(buffer *OutputBuffer, live io.Writer) io.Writer {
	return outputWriter(func(data []byte) (int, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			return len(data), nil
		}
		_, _ = buffer.Write(data)
		if live != nil {
			return live.Write(data)
		}
		return len(data), nil
	})
}

func (p *ProcessOutput) Finish() Result {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return Result{Stdout: p.stdout.Bytes(), Stderr: p.stderr.Bytes()}
}

type outputWriter func([]byte) (int, error)

func (w outputWriter) Write(data []byte) (int, error) { return w(data) }

// Result is the process outcome. Unknown means the process may have started
// and this context did not observe an exit code.
type Result struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
	Unknown  bool
}

// Context is one execution environment for the current step.
// Local is the job container, not the runner host. SSH is one remote target.
type Context interface {
	Kind() string
	Execute(ctx context.Context, req Exec) (Result, error)
	WriteFile(ctx context.Context, path string, body []byte, mode uint32) error
	ReadFile(ctx context.Context, path string, limit int64) ([]byte, error)
	Remove(ctx context.Context, path string) error
	Has(ctx context.Context, executable string) bool
	SecretPath(name string) (string, error)
	Cleanup(ctx context.Context) error
}
