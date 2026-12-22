package main

import (
	"bufio"
	"context"
)

func readLineContext(ctx context.Context, reader *bufio.Reader) (string, error) {
	type outcome struct {
		line string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		line, err := reader.ReadString('\n')
		done <- outcome{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-done:
		return result.line, result.err
	}
}
