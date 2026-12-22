//go:build linux

package main

import (
	"os"
	"os/user"
)

func adoptPackagedIdentity(configPath, dataDir string) {
	if os.Geteuid() != 0 || configPath != packagedConfigPath {
		return
	}
	if _, err := user.Lookup("aflow"); err != nil {
		return
	}
	_ = ownServicePaths("/etc/aflow", dataDir, configPath)
}
