# Integration matrix

One local run on the tree of `f7fbb249e58d429f8e49a834def6b3140e4bff87`:

```sh
AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable \
AFLOW_TEST_ANSIBLE_IMAGE=aflow-ssh:ci \
AFLOW_TEST_S3_ENDPOINT=https://127.0.0.1:9443 \
AFLOW_TEST_S3_BUCKET=flow-lab \
AFLOW_TEST_S3_CA_FILE=/tmp/flow-s3/certs/ca.crt \
AFLOW_SOAK_RUNNERS=1 \
go test -timeout 40m -tags=integration -count=1 -json ./tests/integration
```

S3 access key and secret key were set from a lab file outside the repository. They are not recorded here.

Result: exit 0, 115 passed, 0 failed, 0 skipped. Elapsed 435.087 seconds. Raw events: `evidence/integration.json`.

| Area | Result | Evidence |
| --- | --- | --- |
| External secret lifecycle, barriers, ACL, rotation, replay | PASS | named tests in `REQUIREMENTS-TRACEABILITY.md` |
| Migration rollback and upgrade from 0.3.1 | PASS | `TestMigrationReadinessRollback`, `TestUpgradeFromV031TagKeepsHistory`, `TestSchema31UpgradeAndHierarchyRestore` |
| Local restore | PASS | `TestRestoreLocalInstallation` |
| Ansible file secret | PASS | suite completed with `aflow-ssh:ci` |
| S3 TLS upload and local migration | PASS | `TestReleaseS3TLSUploadAndLocalMigration` in the full run; separate rerun `evidence/s3-tests.txt` |
| Managed state on S3 | PASS | `TestManagedStateS3` in the full run; separate rerun `evidence/s3-tests.txt` |
| Runner soak | PASS | `TestRunnerSoak`, 1 runner, 10 runs, 40 attempts, 0 duplicate attempts. `evidence/soak.txt` |
| Infisical Cloud US | NOT RUN | no account |
| Infisical Cloud EU | NOT RUN | no account |
| Self-hosted Infisical through Flow Server and Runner | PASS | `REAL-INFISICAL-E2E.md` |

The S3 endpoint was SeaweedFS 3.80 on loopback, digest `sha256:1055999e08eed1789b0ae45d235126e4495e23d3fb9d6396293fd42539b1ae6a`, behind nginx TLS. This is a lab S3-compatible service, not a cloud bucket.

CI on `b430648` ran the integration package and reported `ok` in 446.551s. That job did not enable S3 or soak. See `evidence/ci-b430648.txt`.
