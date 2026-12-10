package blobstore

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPublishesImmutableBoundedObjects(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	if _, _, err := store.Put(ctx, "oversize", Limit(ctx, strings.NewReader("discard"), 3)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized upload: %v", err)
	}
	if _, err := store.Open(ctx, "oversize"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed publication remained visible: %v", err)
	}
	if n, sum, err := store.Put(ctx, "object", strings.NewReader("abc")); err != nil || n != 3 ||
		sum != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("publication: %d %q %v", n, sum, err)
	}
	if _, _, err := store.Put(ctx, "object", strings.NewReader("def")); !errors.Is(err, ErrExists) {
		t.Fatalf("replacement err: %v", err)
	}
	file, err := store.Open(ctx, "object")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || string(raw) != "abc" {
		t.Fatalf("object: %q %v", raw, err)
	}
	if err := os.Symlink(filepath.Join(dir, "object"), filepath.Join(dir, "symlink")); err == nil {
		if _, err := store.Open(ctx, "symlink"); !errors.Is(err, ErrKey) {
			t.Fatalf("opened symlink: %v", err)
		}
		if _, _, err := store.Put(ctx, "symlink", strings.NewReader("def")); !errors.Is(err, ErrExists) {
			t.Fatalf("replaced symlink: %v", err)
		}
	}
	if _, _, err := store.Put(ctx, "../escape", strings.NewReader("escape")); !errors.Is(err, ErrKey) {
		t.Fatalf("traversal: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := store.Put(canceled, "abort", strings.NewReader("data")); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled upload: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".upload-") {
			t.Fatal("temporary upload was not removed")
		}
	}
}
