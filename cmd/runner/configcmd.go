package main

import (
	"encoding/json"
	"fmt"
	"io"
)

func configCommand(args []string, stdout, stderr io.Writer) int {
	action := "show"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		action = args[0]
		args = args[1:]
	}
	opts, err := parseOptions("config", args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	switch action {
	case "path":
		fmt.Fprintln(stdout, opts.path)
		return 0
	case "show":
		cfg, err := loadConfig(opts)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		view := map[string]any{
			"server":              cfg.Server,
			"token":               maskSecret(cfg.Token),
			"runner_id":           cfg.RunnerID.String(),
			"allow_insecure_http": cfg.AllowHTTP,
			"ca_file":             cfg.CAFile,
			"data_dir":            cfg.DataDir,
			"config":              opts.path,
		}
		if opts.jsonOutput {
			if err := json.NewEncoder(stdout).Encode(view); err != nil {
				return 1
			}
			return 0
		}
		fmt.Fprintf(stdout, "config %s\nserver %s\ntoken %s\nrunner %s\ndata_dir %s\n", opts.path, cfg.Server, view["token"], cfg.RunnerID, cfg.DataDir)
		if cfg.CAFile != "" {
			fmt.Fprintf(stdout, "ca_file %s\n", cfg.CAFile)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "config needs show or path")
		return 2
	}
}

func maskSecret(value string) string {
	if value == "" {
		return ""
	}
	return "********"
}
