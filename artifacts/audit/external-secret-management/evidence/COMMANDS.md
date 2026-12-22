# Commands and versions

Date: 2026-12-22. Code under test: `f7fbb249e58d429f8e49a834def6b3140e4bff87`. Earlier commands below were first recorded on 2026-12-21.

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
- SeaweedFS: `chrislusf/seaweedfs:3.80`, digest `sha256:1055999e08eed1789b0ae45d235126e4495e23d3fb9d6396293fd42539b1ae6a`
- nginx TLS proxy: `nginx:1.27-alpine`, digest `sha256:65645c7bb6a0661892a8b03b89d0743208a18dd2f3f17a54ef4b76fb8e2f2a10`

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
AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable \
AFLOW_TEST_ANSIBLE_IMAGE=aflow-ssh:ci \
AFLOW_TEST_S3_ENDPOINT=https://127.0.0.1:9443 \
AFLOW_TEST_S3_BUCKET=flow-lab \
AFLOW_TEST_S3_CA_FILE=/tmp/flow-s3/certs/ca.crt \
AFLOW_SOAK_RUNNERS=1 \
go test -timeout 40m -tags=integration -count=1 -json ./tests/integration
```

The S3 access key and secret key were loaded from a file outside the repository.

Secret values, client secrets, and tokens are not recorded here.
