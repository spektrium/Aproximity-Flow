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
		"cli": fmt.Sprintf("aproximity-runner enroll --server %s --token-stdin%s --config /etc/aflow/runner.json --data-dir /var/lib/aflow\naproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow", quotedServer, options),
		"systemd": `[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service
Wants=network-online.target
ConditionPathExists=/etc/aflow/runner.json
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
WorkingDirectory=/var/lib/aflow
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
KillSignal=SIGTERM
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
User=aflow
Group=aflow
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/aflow /etc/aflow
RestrictSUIDSGID=true
LockPersonality=true

[Install]
WantedBy=multi-user.target
`,
		"compose": "docker compose -f deploy/runner/compose.yaml up -d",
	}
}
