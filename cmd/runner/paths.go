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
	return discoverConfig(os.Getenv("AFLOW_RUNNER_CONFIG"), os.Geteuid(), os.Getenv("INVOCATION_ID") != "")
}

func configFilePresent(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func discoverConfig(env string, euid int, systemd bool) string {
	if env != "" {
		return env
	}
	candidates := []string{packagedConfigPath}
	// A privileged process or a systemd unit must not load a working-directory file.
	if euid != 0 && !systemd {
		candidates = append(candidates, localConfigName)
	}
	for _, candidate := range candidates {
		info, err := os.Lstat(candidate)
		if err == nil && info.Mode().IsRegular() {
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
	// Leave dataDir empty so the saved configuration wins over the packaged default.
	// Flags and AFLOW_RUNNER_DATA_DIR are already copied into opts.dataDir.
	return opts, nil
}
