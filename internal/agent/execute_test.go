package agent

import (
	"context"
	"reflect"
	"testing"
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
