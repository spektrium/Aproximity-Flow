package agent

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/executor"
)

type capturedLogs struct {
	Client
	chunks []string
}

func (c *capturedLogs) Upload(_ context.Context, _ string, _ int64, _ int64, payload []byte) error {
	c.chunks = append(c.chunks, string(payload))
	return nil
}

func TestChunkWriterStreamsCompleteLines(t *testing.T) {
	client := &capturedLogs{}
	writer := chunkWriter{ctx: context.Background(), client: client}
	if _, err := writer.Write([]byte("ready\npart")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(client.chunks, []string{"ready\n"}) {
		t.Fatalf("output did not stream: %q", client.chunks)
	}
	if _, err := writer.Write([]byte("ial\nlast")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(client.chunks, []string{"ready\n", "partial\n", "last"}) {
		t.Fatalf("chunks: %q", client.chunks)
	}
}

type canceledProcess struct {
	Client
	result string
}

func (*canceledProcess) Start(context.Context, string, int64) error { return nil }
func (*canceledProcess) Renew(context.Context, string, int64) (engine.Renewal, error) {
	return engine.Renewal{CancelRequested: true}, nil
}
func (c *canceledProcess) Finish(_ context.Context, _ string, _ int64, result string) error {
	c.result = result
	return nil
}
func (*canceledProcess) Run(ctx context.Context, _ executor.Spec, _ io.Writer) (int, error) {
	<-ctx.Done()
	return 137, errors.New("process killed")
}
func (*canceledProcess) Cleanup(context.Context, string) {}
func TestServerCancellationSurvivesProcessExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := &canceledProcess{}
	if err := Execute(ctx, c, c, engine.Grant{}); err != nil || c.result != "canceled" {
		t.Fatal(c.result, err)
	}
}
