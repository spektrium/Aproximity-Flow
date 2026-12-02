package engine

import (
	"fmt"
	"strings"
)

func installText(server, token string) map[string]string {
	quotedServer := "'" + strings.ReplaceAll(server, "'", "'\\''") + "'"

	return map[string]string{
		"cli": fmt.Sprintf("aproximity-runner enroll --server %s --token %s --config runner.json\naproximity-runner run --config runner.json", quotedServer, token),
		"systemd": `[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service

[Service]
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json
Restart=on-failure
User=aflow

[Install]
WantedBy=multi-user.target
`,
		"compose": `services:
  runner:
    build:
      context: .
      dockerfile: deploy/runner/Dockerfile
    command: ["run", "--config", "/etc/aflow/runner.json"]
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - ./runner.json:/etc/aflow/runner.json:ro
`,
	}
}
