package main

import (
	"context"

	"aproximity.dev/flow/internal/agent"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
)

type runnerClient struct{ protocol *protocol }

func (c runnerClient) Start(ctx context.Context, attemptID string, epoch int64) error {
	return c.protocol.Start(attemptID, epoch)
}

func (c runnerClient) Renew(ctx context.Context, leaseID string, epoch int64) (engine.Renewal, error) {
	return c.protocol.Renew(leaseID, epoch)
}

func (c runnerClient) Finish(ctx context.Context, attemptID string, epoch int64, result string) error {
	return c.protocol.Finish(attemptID, epoch, result)
}

func (c runnerClient) Upload(ctx context.Context, attemptID string, epoch, sequence int64, payload []byte) error {
	return c.protocol.Upload(attemptID, epoch, sequence, payload)
}

func executeGrant(p *protocol, grant engine.Grant) error {
	return agent.Execute(context.Background(), runnerClient{p}, executor.Docker{}, grant)
}
