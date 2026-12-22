//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/user"
)

func adoptPackagedIdentity(configPath, dataDir string) error {
	if os.Geteuid() != 0 || configPath != packagedConfigPath {
		return nil
	}
	if _, err := user.Lookup("aflow"); err != nil {
		var missing user.UnknownUserError
		if errors.As(err, &missing) {
			return nil
		}
		return fmt.Errorf("could not look up the aflow service account: %w", err)
	}
	if dataDir == "" {
		dataDir = packagedDataDir
	}
	return ownServicePaths("/etc/aflow", dataDir, configPath)
}
