package main

import (
	"os"
	"path/filepath"
)

const (
	packagedConfigPath = "/etc/aflow/runner.json"
	packagedDataDir    = "/var/lib/aflow"
	localConfigName    = "runner.json"
)

func discoverConfigPath() string {
	if value := os.Getenv("AFLOW_RUNNER_CONFIG"); value != "" {
		return value
	}
	for _, candidate := range []string{packagedConfigPath, localConfigName} {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

func defaultEnrollConfigPath() string {
	if value := os.Getenv("AFLOW_RUNNER_CONFIG"); value != "" {
		return value
	}
	if dirWritable(filepath.Dir(packagedConfigPath)) || os.Geteuid() == 0 {
		return packagedConfigPath
	}
	return localConfigName
}

func defaultDataDir(configPath string) string {
	if value := os.Getenv("AFLOW_RUNNER_DATA_DIR"); value != "" {
		return value
	}
	if configPath == packagedConfigPath {
		return packagedDataDir
	}
	return ""
}

func dirWritable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	file, err := os.CreateTemp(path, ".aflow-write-*")
	if err != nil {
		return false
	}
	name := file.Name()
	file.Close()
	_ = os.Remove(name)
	return true
}

func resolveCommandPath(command string, opts options) (options, error) {
	if opts.path == "" {
		if command == "enroll" {
			opts.path = defaultEnrollConfigPath()
		} else {
			opts.path = discoverConfigPath()
		}
	}
	if opts.path == "" {
		return options{}, errConfigRequired
	}
	if opts.dataDir == "" {
		opts.dataDir = defaultDataDir(opts.path)
	}
	return opts, nil
}
