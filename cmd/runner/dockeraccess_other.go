//go:build !linux

package main

func dockerAccessAs(string) bool { return false }
