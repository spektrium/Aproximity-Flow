# 0021. Deployments, execution services, and single-instance limits

## Status

Accepted.

## Context

Protected refs, protected project variables, the PostgreSQL queue, leases, fencing, and local artifacts already exist. Environments, approvals, service containers, network profiles, S3, and evaluated path filters did not. The queue stays in PostgreSQL. A second deployment queue is not added.

## Decision

- An environment is a project row with a stable id. `kind` does not set `protected` or an approval count. Archive does not delete deployment rows.
- Pipeline YAML may name an environment, a network profile, a concurrency group, services, and changed paths. The server resolves the name. A missing name fails the job. Protected status is still computed by the existing trust decision.
- Permissions follow the existing roles. `pipeline.run` and `pipeline.retry` allow owner, admin, and write. Protected runs, environment management, secrets, and runner management stay with owner and admin. A writer deploys or approves an environment only with an `environment_access` row. Instance administrator is not a bypass.
- An approval is its own row, bound to the job, snapshot, commit, payload digest, and policy revision. It is not a manual job and it does not take a runner slot. A changed payload or policy requires a new approval. Expiry is durable.
- A deployment row is written when the attempt is leased. Health stays `unknown` unless `deployment_policy.healthcheck_url` is set. That GET refuses metadata, link-local, and loopback addresses and does not follow redirects. Private deployment addresses are still fetched. `image_digest` and `artifact_refs` are not filled. Rollback creates a new run from the recorded snapshot and is subject to the current policy. It is not an undo of the previous apply.
- Resource locks serialize an environment and an optional concurrency group. An expired lease does not release the lock. An unknown result leaves the lock `unknown` until an administrator releases it. The release is audited. These locks are not Terraform state locks.
- Service containers and their network belong to one attempt. They carry the existing ownership labels. The runner does not prune the Docker daemon and does not publish service ports.
- Network profiles `isolated`, `services-only`, and `internal` are Docker `--internal` networks and require service ABI 1. `standard` and `deployment` keep the runner policy. `restricted` is visible and not enforced; a job that requests it fails. An untrusted pull request does not receive protected secrets. Pull-request delivery itself is still not implemented.
- Trust material is an instance setting: CA bundles, proxy URLs without userinfo, private DNS addresses, and SSH known hosts. The job container receives the job CA file and the usual environment variables. Java and other runtimes that ignore those variables are not configured automatically. TLS verification is not disabled.
- Artifact metadata stays in PostgreSQL. Bytes go to the local directory or to S3 through the server. Runners do not receive S3 credentials. A copied object updates its backend only after the checksum matches. The source is not deleted by migration.
- Path filters use the push payload when it contains every commit, and the provider compare API otherwise. A missing diff starts ordinary CI with a warning and blocks a job that names an environment.
- `LISTEN/NOTIFY` on `aflow_queue` wakes the sweeper. The queue table remains the source of truth. `FOR UPDATE ... SKIP LOCKED` lets a second server claim a job from a run that is not already locked. If every matching run is locked, the claim waits and can take another queued job from that run. That is not a high-availability claim: the local artifact directory is not shared, and sessions are valid on any server only when they share the database and the credential key.

## Consequences

Schema 21 is required. A runner that does not advertise `service_abi` 1 does not receive jobs with services or an internal network. Documents that do not use the new keys keep their digests.
