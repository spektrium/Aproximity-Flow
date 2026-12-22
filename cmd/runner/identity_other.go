//go:build !linux

package main

func adoptPackagedIdentity(string, string) error { return nil }
