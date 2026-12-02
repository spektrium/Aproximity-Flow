package db

import (
	"fmt"
	"io/fs"
	"os"
)

func osDirFS(dir string) (fs.FS, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("AFLOW_MIGRATIONS_DIR is not a directory")
	}
	return os.DirFS(dir), nil
}
