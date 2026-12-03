# Deployments

An environment belongs to one project. Create it in the product UI or `POST /api/v1/projects/{id}/environments`. The name matches `^[a-z][a-z0-9-]{0,40}$`. `kind` is `development`, `testing`, `staging`, `production`, or `custom`. Protection, allowed refs, the network profile, and the approval count are separate fields.

A pipeline names the environment:

```yaml
jobs:
  ship:
    environment: production
    concurrency: production
    network: deployment
```

The server stores that request on the job and resolves the name when the job becomes ready. Renaming the job does not change the environment. A pipeline file cannot set `protected`.

Approval is required only when `approval_policy.required_count` is greater than zero. The gate is a row in `approvals`, linked to the run, job, environment, snapshot, commit, payload digest, and policy revision. The job stays `awaiting_approval` and is not leased. Reject, expiry, and a changed payload or policy stop the deployment. Revocation is accepted until the attempt is leased.

The deployment row is created at lease time. `health` remains `unknown` until a configured `deployment_policy.healthcheck_url` returns a completed HTTP GET. A successful job does not mark the environment healthy.

Rollback is `POST /api/v1/environments/{id}/rollback` with `deployment_id`. Flow starts a new run of that snapshot. It does not invent an undo for Terraform, OpenTofu, database migrations, or Ansible.

Resource locks use the environment id and the optional concurrency group. The next deployment waits. An unknown external result keeps the lock. `POST /api/v1/locks/{id}/release` is an audited force release.

## Network profiles

| Name | What this build does |
|---|---|
| isolated, services-only, internal | One attempt network with Docker `--internal`. Requires a runner advertising service ABI 1. |
| standard, deployment | The runner policy remains. Bridge when the runner allows it, none when it does not. |
| restricted | Stored and shown. Not enforced. A job that requests it fails. |

The runner-to-server connection, checkout, job, service network, Docker daemon, BuildKit, and SSH are different paths. An internal job network does not disable the runner's own connection to Flow. Checkout still uses the helper image network. A trusted Docker socket is a separate grant and is not an isolation boundary.

## Trust and storage

`PUT /api/v1/instance/trust` accepts PEM certificates, proxy URLs without userinfo, IP addresses for private DNS, and SSH known hosts. The job container mounts the job CA at `/etc/ssl/aflow-ca.pem` and sets `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`, `GIT_SSL_CAINFO`, and `CURL_CA_BUNDLE` when those names are not already set. Debian, Ubuntu, and Alpine do not all read the same store, and Java does not use these variables unless the image imports the bundle itself.

`AFLOW_STORAGE_BACKEND=s3` needs `AFLOW_S3_ENDPOINT` (`https://`), bucket, region, access key, and secret key. `AFLOW_S3_PATH_STYLE` defaults to true. `AFLOW_S3_ALLOW_HTTP` is off. The server streams objects and checks the checksum by reading the object back. `POST /api/v1/instance/storage/migrate` with `{"dry_run": true}` reports local rows. A real migration copies, verifies, and then updates `backend` and `object_key`. It does not delete the local file.

## Queue

Assignment uses `FOR UPDATE ... SKIP LOCKED` to take a run that no other claim holds. If every matching run is locked, the claim waits, so a second job in that run is not skipped. A lost `pg_notify('aflow_queue')` does not drop work: the sweeper still runs every five seconds. An expired lease marks the attempt unknown and does not retry a side effect. The environment lock stays unknown with it.
