# Real Infisical end-to-end

Verdict: NOT COMPLETE. The adapter contract passed. The Flow product lifecycle did not.

## Environment

- Date: 2026-12-21.
- Host: this agent VM.
- Image: `infisical/infisical:v0.167.29`.
- Digest: `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`.
- Infisical PostgreSQL: database `infisical` on the local PostgreSQL 16 instance.
- Redis: local Redis, `PONG`.
- Listen: `http://127.0.0.1:8085` with `--network host`.
- Credentials: synthetic. They are not in this report.
- Flow Server, Flow Runner, and the Flow UI were not pointed at this instance.

`GET /api/status` returned 200. SMTP to localhost:587 failed and is unused. The process still served the API.

## What passed

Command:

```sh
go test -tags infisical -count=1 -timeout 60s -run TestInfisicalLiveContract ./internal/secretprovider
```

Exit 0. Duration about 0.13s. The test authenticated with Universal Auth, called identity details, listed projects, resolved `USED` at `/` in `dev`, resolved multiline `FILEKEY` at `/deploy`, listed root metadata without the nested key, listed the `deploy` folder, rejected `MISSING`, and rejected a second project the identity does not belong to.

Direct HTTP probes before the Go test confirmed the same login, get, list, project, and folder shapes. See `INFISICAL-API-COMPATIBILITY.md`.

## What did not run

The Phase 12 lifecycle is still open:

- Flow provider connection, TLS, mapping, catalog, and references.
- v1, v2, and v3 pipelines on a real runner.
- Env and file delivery, non-root executor, native modules.
- Manual job with no early fetch, then a changed Infisical value.
- Permission revoke, secret delete and restore, Infisical stop and start, credential rotation without a Flow restart.
- Ansible, OpenTofu, and registry jobs.
- Redaction across PostgreSQL, spool, logs, and artifacts for values that came from this Infisical.

Cloud US and Cloud EU: NOT RUN.

Until those runs exist, real self-hosted acceptance stays a merge blocker.
