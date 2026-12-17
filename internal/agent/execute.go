// Package agent turns a lease into one container execution.
package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
)

// Executor runs and cleans one attempt.
type Executor interface {
	Run(context.Context, executor.Spec, io.Writer) (int, error)
	Cleanup(context.Context, string)
}

// Client is the runner protocol the agent needs while a job is running.
type Client interface {
	Start(ctx context.Context, attemptID string, epoch int64) error
	Renew(ctx context.Context, leaseID string, epoch int64) (engine.Renewal, error)
	Finish(ctx context.Context, attemptID string, epoch int64, result string) error
	Upload(ctx context.Context, attemptID string, epoch, sequence int64, payload []byte) error
}

// Execute confirms the lease, runs the container, and finishes with the outcome.
func Execute(ctx context.Context, client Client, runner Executor, grant engine.Grant) error {
	if err := client.Start(ctx, grant.AttemptID.String(), grant.FencingEpoch); err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A Docker subprocess may return an exit status instead of context.Canceled.
	// Only a confirmed server cancellation overrides such a failure.
	serverCanceled := false
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				renewal, err := client.Renew(runCtx, grant.LeaseID.String(), grant.FencingEpoch)
				if err != nil || renewal.CancelRequested {
					serverCanceled = err == nil && renewal.CancelRequested
					cancel()
					return
				}
			}
		}
	}()
	steps := make([]executor.Step, len(grant.Steps))
	for i, step := range grant.Steps {
		steps[i] = executor.Step{Name: step.Name, Run: step.Run}
	}
	timeout := time.Duration(grant.TimeoutSeconds) * time.Second
	sink := &chunkWriter{ctx: runCtx, client: client, attemptID: grant.AttemptID.String(), epoch: grant.FencingEpoch}
	code, err := runner.Run(runCtx, executor.Spec{
		AttemptID: grant.AttemptID.String(), Image: grant.Image, Steps: steps, Timeout: timeout,
		Repository: grant.Repository, SHA: grant.SHA, Env: grant.Env, CheckoutUser: grant.CheckoutUser, CheckoutSecret: grant.CheckoutSecret,
	}, sink)
	flushErr := sink.Flush()
	if err == nil {
		err = flushErr
	}
	cancel()
	<-done
	runner.Cleanup(context.Background(), grant.AttemptID.String())
	result := "succeeded"
	if (serverCanceled || errors.Is(err, context.Canceled)) && ctx.Err() == nil {
		result = "canceled"
	} else if err != nil || code != 0 {
		result = "failed"
	}
	return client.Finish(ctx, grant.AttemptID.String(), grant.FencingEpoch, result)
}

type chunkWriter struct {
	ctx       context.Context
	client    Client
	attemptID string
	epoch     int64
	sequence  int64
	buf       bytes.Buffer
	err       error
}

func (w *chunkWriter) Write(payload []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	_, _ = w.buf.Write(payload)
	const maxChunk = 32 * 1024
	for w.buf.Len() >= maxChunk {
		length := maxChunk
		if newline := bytes.LastIndexByte(w.buf.Bytes()[:maxChunk], '\n'); newline >= 0 {
			length = newline + 1
		}
		if err := w.send(w.buf.Next(length)); err != nil {
			w.err = err
			return 0, err
		}
	}
	// A complete line can be shown live. Keep a trailing fragment for the next write.
	if newline := bytes.LastIndexByte(w.buf.Bytes(), '\n'); newline >= 0 {
		if err := w.send(w.buf.Next(newline + 1)); err != nil {
			w.err = err
			return 0, err
		}
	}
	return len(payload), nil
}

func (w *chunkWriter) Flush() error {
	if w.err != nil {
		return w.err
	}
	if w.buf.Len() == 0 {
		return nil
	}
	return w.send(w.buf.Next(w.buf.Len()))
}

func (w *chunkWriter) send(payload []byte) error {
	w.sequence++
	return w.client.Upload(w.ctx, w.attemptID, w.epoch, w.sequence, append([]byte(nil), payload...))
}
