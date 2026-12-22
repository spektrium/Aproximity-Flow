# Upgrade matrix

| From | To | Identity | Result |
|---|---|---|---|
| `0.0.0-dev` | `0.0.1-dev` | `/etc/aflow/runner.json` checksum unchanged | PASS |
| `0.0.1~dev` | `0.0.2~dev` | checksum `c327c087cd870d824d48afb39f5d31e451c1671eecc7dc40bdf2d31f6589bfad` unchanged | PASS |
| remove | reinstall | config kept | PASS |
| purge, idle | — | idle identity removed | PASS |
| Docker image recreate | same volumes | runner id `dea4e93c-994f-4d44-97fd-4aeb86f1bbad` kept | PASS |
| systemd guest `0.0.2~dev` | `0.0.3~dev` | package upgrade | PASS |

## Semantics

Package upgrade sends SIGTERM. The runner drains for up to 60 seconds. `prerm` does not wait forever. The journal stays on disk. The next process continues a known attempt within the lease. Exactly-once execution is not claimed.

`apt remove` keeps identity. `apt purge` removes package identity only when no `execution.json` and no spool logs remain. Purge does not remove Docker images, volumes, or networks.

Host reboot after upgrade: BLOCKED. Guest restart after registration returned the enabled unit. Docker daemon restart kept the container runner identity.
