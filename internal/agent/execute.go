// Package agent turns a lease into one container execution.
package agent

import (
	"context"
	"errors"
	"time"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
)

// Executor runs and cleans one attempt.
type Executor interface {
	Run(context.Context, executor.Spec) (int, error)
	Cleanup(context.Context, string)
}

// Client is the runner protocol the agent needs while a job is running.
type Client interface {
	Start(ctx context.Context, attemptID string, epoch int64) error
	Renew(ctx context.Context, leaseID string, epoch int64) (engine.Renewal, error)
	Finish(ctx context.Context, attemptID string, epoch int64, result string) error
}

// Execute confirms the lease, runs the container, and finishes with the outcome.
func Execute(ctx context.Context, client Client, runner Executor, grant engine.Grant) error {
	if err := client.Start(ctx, grant.AttemptID.String(), grant.FencingEpoch); err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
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
	code, err := runner.Run(runCtx, executor.Spec{
		AttemptID: grant.AttemptID.String(), Image: grant.Image, Steps: steps, Timeout: timeout,
		Repository: grant.Repository, SHA: grant.SHA,
	})
	cancel()
	<-done
	runner.Cleanup(context.Background(), grant.AttemptID.String())
	result := "succeeded"
	if errors.Is(err, context.Canceled) && ctx.Err() == nil {
		result = "canceled"
	} else if err != nil || code != 0 {
		result = "failed"
	}
	return client.Finish(ctx, grant.AttemptID.String(), grant.FencingEpoch, result)
}
