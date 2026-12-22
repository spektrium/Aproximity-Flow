# Integration matrix

One run:

```sh
AFLOW_TEST_DATABASE_URL=postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable \
AFLOW_TEST_ANSIBLE_IMAGE=aflow-ssh:ci \
go test -timeout 40m -tags=integration -count=1 -json ./tests/integration
```

Result: exit 0, 112 passed, 0 failed, 3 skipped. Elapsed about 406 seconds. Raw events: `evidence/integration.json`.

| Area | Result | Evidence |
| --- | --- | --- |
| External secret lifecycle, barriers, ACL, rotation, replay | PASS | named tests in `REQUIREMENTS-TRACEABILITY.md` |
| Migration rollback and upgrade from 0.3.1 | PASS | `TestMigrationReadinessRollback`, `TestUpgradeFromV031TagKeepsHistory`, `TestSchema31UpgradeAndHierarchyRestore` |
| Local restore | PASS | `TestRestoreLocalInstallation` |
| Ansible file secret | PASS | suite completed with `aflow-ssh:ci` |
| S3 TLS upload and local migration | NOT RUN | `TestReleaseS3TLSUploadAndLocalMigration` skipped, no `AFLOW_TEST_S3_ENDPOINT` |
| Managed state on S3 | NOT RUN | `TestManagedStateS3` skipped, no `AFLOW_TEST_S3_ENDPOINT` |
| Runner soak | NOT RUN | `TestRunnerSoak` skipped, no `AFLOW_SOAK_RUNNERS` |
| Infisical Cloud US | NOT RUN | no account |
| Infisical Cloud EU | NOT RUN | no account |
| Self-hosted Infisical through Flow Server and Runner | PASS | `REAL-INFISICAL-E2E.md` |

Skipped tests are not recorded as passed.
