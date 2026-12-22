# Commands and versions

Date: 2026-12-21. Commit under test before the UI follow-up: `24c9fe937d40183a0ebb536e0df14002f946f2c2`. The UI fixes are in the later commit on this branch.

## Versions

- Go: `go1.27.5 linux/amd64`
- Node: `v22.24.0` (README asks for Node 24; this VM has Node 22)
- PostgreSQL client: 16.16. CI uses PostgreSQL 18.7.
- Infisical: `infisical/infisical:v0.167.29`, digest `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`
- Gitea: `gitea/gitea:1.22`, digest `sha256:538658de667c5d098a274f2f63aa6ec891d88f670cdd5282cf27221ba747dda4`
- Registry: `registry:2`, digest `sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373`
- OpenTofu: `ghcr.io/opentofu/opentofu:1.8`, digest `sha256:5201379f7d79cdce8c475a0b2bb0c0aef742604c6a6ae3cd64c62a797d043714`
- Alpine: `alpine:3.22`, digest `sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f`
- Ansible image: `aflow-ssh:ci`, id `sha256:d7f9c77168f85bc3cf6c0eee776302f0432e7d08c3a452f988e3689bba40bae2`

## Commands

```sh
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./internal/engine ./internal/agent ./internal/secretprovider ./internal/variables ./internal/secretbridge ./internal/logs
AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable \
AFLOW_TEST_ANSIBLE_IMAGE=aflow-ssh:ci \
go test -timeout 40m -tags=integration -count=1 -json ./tests/integration
cd web && npm run typecheck && npm run lint && npm test && npm run build
AFLOW_E2E_BASE_URL=http://127.0.0.1:3000 AFLOW_E2E_RUNNER=../bin/aproximity-runner \
AFLOW_E2E_ANSIBLE_IMAGE=aflow-e2e-ansible:local AFLOW_E2E_CHROMIUM_PATH=/usr/bin/google-chrome \
npx playwright test --workers=2
python3 /tmp/flow-infisical-e2e.py
python3 /tmp/flow-load.py
pg_dump --format=custom flow_e2e
pg_restore --dbname=flow_restore flow_e2e.dump
```

Secret values, client secrets, and tokens are not recorded here.
