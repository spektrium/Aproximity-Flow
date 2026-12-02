package artifacts

import (
	"archive/zip"
	"bytes"
	"strings"
)

func safeZip(body []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return ErrInvalid
	}
	if len(reader.File) > 64 {
		return ErrInvalid
	}
	var total uint64
	for _, file := range reader.File {
		name := file.Name
		if name == "" || strings.Contains(name, "\\") || strings.Contains(name, "\x00") || strings.HasPrefix(name, "/") {
			return ErrInvalid
		}
		for _, part := range strings.Split(name, "/") {
			if part == "" || part == "." || part == ".." {
				return ErrInvalid
			}
		}
		total += file.UncompressedSize64
		if total > MaxZipSize || (len(body) > 0 && total > uint64(len(body))*100 && total > 1<<20) {
			return ErrInvalid
		}
	}
	return nil
}
