package engine

import (
	"fmt"
	"strings"
)

func installText(server string, customCA bool) map[string]string {
	quotedServer := "'" + strings.ReplaceAll(server, "'", "'\\''") + "'"
	options := ""
	if strings.HasPrefix(server, "http://") {
		options = " --allow-insecure-http"
	}
	if customCA {
		options = " --ca-file ./aflow-ca.pem"
	}
	return map[string]string{
		"cli": fmt.Sprintf("aproximity-runner enroll --server %s --token-stdin%s --config runner.json\naproximity-runner run --config runner.json", quotedServer, options),
		"systemd": `[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
StateDirectory=aflow
StateDirectoryMode=0700
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
User=aflow

[Install]
WantedBy=multi-user.target
`,
		"compose": `docker compose -f deploy/runner/compose.yaml up --build -d`,
	}
}
