package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const spoolLimit = (8 << 20) - 1024
const spoolNotice = "\n[Flow runner: log limit reached. Subsequent output was not retained.]\n"

var errSpoolUnavailable = errors.New("local log spool failed")

// A reader replays Docker's retained log from the beginning and verifies the local prefix.
// A separate uploader sends at most one persisted, immutable chunk at a time.
type spool struct {
	mu   sync.Mutex
	file *os.File
	size int64
}

func openSpool(dir string, attempt uuid.UUID) (*spool, error) {
	file, err := os.OpenFile(filepath.Join(dir, attempt.String()+".log"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > spoolLimit+int64(len(spoolNotice)) {
		file.Close()
		return nil, errors.New("invalid local log spool")
	}
	return &spool{file: file, size: info.Size()}, nil
}

type capture struct {
	spool  *spool
	cursor int64
	err    error
}

func (c *capture) Write(data []byte) (_ int, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w: %w", errSpoolUnavailable, err)
			c.err = err
		}
	}()
	length := len(data)
	s := c.spool
	s.mu.Lock()
	defer s.mu.Unlock()
	prefix := min(s.size, spoolLimit) - c.cursor
	if prefix > 0 {
		count := min(int(prefix), len(data))
		previous := make([]byte, count)
		if _, err := s.file.ReadAt(previous, c.cursor); err != nil {
			return 0, err
		}
		if !bytes.Equal(previous, data[:count]) {
			return 0, errors.New("Docker log history does not match the durable spool")
		}
		data = data[count:]
		c.cursor += int64(count)
	}
	if len(data) == 0 || s.size > spoolLimit {
		return length, nil
	}
	room := min(len(data), int(spoolLimit-s.size))
	keep := data[:room]
	if room < len(data) {
		keep = append(append([]byte(nil), keep...), spoolNotice...)
	}
	if _, err := s.file.WriteAt(keep, s.size); err != nil {
		return 0, err
	}
	if err := s.file.Sync(); err != nil {
		return 0, err
	}
	s.size += int64(len(keep))
	c.cursor += int64(room)
	return length, nil
}

func (s *spool) next(rec *execution, final bool) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	available := s.size - rec.LogOffset
	if available < 0 || rec.LogPending < 0 || int64(rec.LogPending) > available {
		return nil, errors.New("local log spool is missing acknowledged or pending bytes")
	}
	if available == 0 {
		return nil, nil
	}
	limit := int(min(32<<10, available))
	if rec.LogPending != 0 {
		limit = rec.LogPending
	}
	data := make([]byte, limit)
	if _, err := s.file.ReadAt(data, rec.LogOffset); err != nil {
		return nil, err
	}
	if rec.LogPending != 0 || final && int64(limit) == available {
		return data, nil
	}
	if !final {
		if newline := bytes.LastIndexByte(data, '\n'); newline != -1 {
			return data[:newline+1], nil
		}
		if rec.Language != "3" && limit < 32<<10 {
			return nil, nil
		}
	}
	// Live fragments may end in the middle of a character. Leave just that
	// suffix in the spool for the next poll; persisted chunks stay immutable.
	end := len(data)
	start := end - 1
	for start > 0 && end-start < utf8.UTFMax && !utf8.RuneStart(data[start]) {
		start--
	}
	if !utf8.FullRune(data[start:]) {
		end = start
	}
	return data[:end], nil
}

func startLogUploader(parent context.Context, p *protocol, file *spool, rec *execution, path string) func() error {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan error, 1)
	go func() {
		for rec.LogFormat != 0 && ctx.Err() == nil {
			err := retryProtocol(ctx, func(ctx context.Context) error { return uploadLogs(ctx, p, file, rec, path, false) })
			if err != nil && ctx.Err() == nil {
				done <- err
				return
			}
			_ = waitContext(ctx, 150*time.Millisecond)
		}
		done <- nil
	}()
	return func() error {
		cancel()
		return <-done
	}
}

func uploadLogs(ctx context.Context, p *protocol, file *spool, rec *execution, statePath string, final bool) error {
	for {
		data, err := file.next(rec, final)
		if err != nil || len(data) == 0 {
			return err
		}
		if rec.LogPending == 0 {
			rec.LogPending = len(data)
			if err := rec.save(statePath); err != nil {
				return err
			}
		}
		var reply struct {
			Ack int64 `json:"acked_through"`
		}
		seq := rec.LogSeq + 1
		requestCtx, stop := context.WithTimeout(ctx, 5*time.Second)
		err = p.call(requestCtx, "logs", nil, map[string]any{
			"attempt_id": rec.Attempt, "fencing_epoch": rec.Epoch, "sequence": seq, "data": base64.StdEncoding.EncodeToString(data),
		}, true, uuid.Nil, &reply)
		stop()
		if err != nil {
			return err
		}
		if reply.Ack != seq {
			return errors.New("server did not acknowledge the expected log sequence")
		}
		rec.LogSeq, rec.LogOffset, rec.LogPending = seq, rec.LogOffset+int64(len(data)), 0
		if err := rec.save(statePath); err != nil {
			return err
		}
	}
}

var _ io.Writer = (*capture)(nil)
