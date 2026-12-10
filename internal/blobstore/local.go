package blobstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"time"

	"github.com/google/uuid"
)

var objectKey = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,95}$`)

type Local struct {
	root *os.Root
}

func OpenLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Local{root: root}, nil
}

func (s *Local) Close() error { return s.root.Close() }

func (s *Local) Put(ctx context.Context, key string, body io.Reader) (int64, string, error) {
	if !objectKey.MatchString(key) {
		return 0, "", ErrKey
	}
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	temp := ".upload-" + uuid.NewString()
	file, err := s.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer s.root.Remove(temp)
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), Limit(ctx, body, 1<<62))
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return 0, "", err
	}
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	if err := s.root.Link(temp, key); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return 0, "", ErrExists
		}
		return 0, "", err
	}
	dir, err := s.root.Open(".")
	if err == nil {
		err = errors.Join(dir.Sync(), dir.Close())
	}
	if err != nil {
		_ = s.root.Remove(key)
		return 0, "", err
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if !objectKey.MatchString(key) {
		return nil, ErrKey
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := s.root.Lstat(key)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrKey
	}
	file, err := s.root.Open(key)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, ErrKey
	}
	return file, nil
}

func (s *Local) Delete(ctx context.Context, key string) error {
	if !objectKey.MatchString(key) {
		return ErrKey
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.root.Remove(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// SweepTemps removes temporary files after the maximum possible upload duration.
// Uploads can only link a temporary file while the original path still exists.
func (s *Local) SweepTemps(before time.Time) error {
	dir, err := s.root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(256)
		for _, entry := range entries {
			if len(entry.Name()) != len(".upload-")+36 || entry.Name()[:8] != ".upload-" {
				continue
			}
			info, statErr := entry.Info()
			if statErr == nil && info.Mode().IsRegular() && info.ModTime().Before(before) {
				if err := s.root.Remove(entry.Name()); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
