package main

import "errors"

var errConfigRequired = errors.New("runner configuration is required; pass --config or create /etc/aflow/runner.json")
