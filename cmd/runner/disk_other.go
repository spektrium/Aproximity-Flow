//go:build !linux

package main

import "errors"

func diskFree(string) (uint64, error) {
	return 0, errors.New("disk space is not measured on this operating system")
}
