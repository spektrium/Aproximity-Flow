# Deployments

An environment belongs to one project. Create it in the product UI or `POST /api/v1/projects/{id}/environments`. The name matches `^[a-z][a-z0-9-]{0,40}$`. `kind` is `development`, `testing`, `staging`, `production`, or `custom`. Protection, allowed refs, the network profile, and the approval count are separate fields.

A pipeline names the environment. This fragment belongs inside a full pipeline:

```yaml fragment
jobs:
  ship:
    environment: production
    concurrency: production
    network: deployment
```

The server stores that request on the job and resolves the name when the job becomes ready. Renaming the job does not change the environment. A pipeline file cannot set `protected`.

Protected environment values are issued only to protected runs and masked in the logs of the associated deployment attempt. A protected value cannot be replaced while an attempt for that environment is leased or running.

Approval is required only when `approval_policy.required_count` is greater than zero. The gate is a row in `approvals`, linked to the run, job, environment, snapshot, commit, payload digest, and policy revision. The job stays `awaiting_approval` and is not leased. Reject, expiry, and a changed payload or policy stop the deployment. Revocation is accepted until the attempt is leased.

The deployment row is created at lease time. `health` remains `unknown` until a configured `deployment_policy.healthcheck_url` completes. A successful job does not mark the environment healthy. The server performs that GET itself. It refuses a metadata name, a link-local address, and a loopback address, does not follow redirects, and does not use the process proxy. A public address and a private address are still fetched: the check is aimed at the deployment and is not an isolation boundary. `image_digest` and `artifact_refs` on the deployment row stay empty in this build.

Rollback is `POST /api/v1/environments/{id}/rollback` with `deployment_id`. Flow starts a new run of that snapshot. It does not invent an undo for Terraform, OpenTofu, database migrations, or Ansible.

Resource locks use the environment id and the optional concurrency group. The next deployment waits. An unknown external result keeps the lock. `POST /api/v1/locks/{id}/release` is an audited force release.

## Network profiles

`isolated`, `services-only`, and `internal` are the same Docker network flag. They are not a connection to a corporate or home LAN, and they are not a firewall in front of the runner.

| Name | What this build does |
|---|---|
| isolated, services-only, internal | One network per attempt, created with Docker `--internal`, named `aflow-net-<attempt>`. Requires a runner advertising service ABI 1. |
| standard, deployment | No attempt network unless the job also has service containers. The job then uses the runner policy: `bridge` when the runner allows it, `none` when it does not. |
| restricted | Stored and shown. Not enforced. A job that requests it fails with `network_profile_not_enforced`. |

What an internal attempt network does and does not reach:

| Target | On the attempt network | Outside it |
|---|---|---|
| Service containers | DNS aliases on that network resolve. Host ports are not published. Another attempt has its own network and container names. | A service is not placed on the runner bridge. |
| Private DNS | Docker's embedded DNS resolves aliases on the network. `--dns` is passed through when the address is an IP. `--internal` has no route to a DNS server outside the network, so that IP is not reached from the job or the service. | The runner process keeps the host resolver. |
| Private Git | The job container has no route. | Checkout runs a helper container on `bridge` and can reach the Git host. |
| Artifactory, Proxmox API, other private HTTP | The job container has no route. | A trusted Docker socket, when granted, talks to the daemon on the host. The daemon is not inside the attempt network. |
| SSH managed hosts | A command inside the job container has no route. | `ssh.session` is dialed by the runner process on the host network. The profile does not close that dial. |
| Internet | The job container and service containers have no default route. | Checkout, the runner heartbeat, and an SSH session from the runner still use their own paths. |

A job with sidecars on a runner configured with `AFLOW_JOB_NETWORK=none` uses an internal attempt network. It can reach its own sidecars. The runner setting still prevents egress from that network. Service startup failures report the service and failed phase without embedding raw container logs. Private service-image registry authentication is unsupported in this release.

A trusted Docker socket is a separate grant. `--cap-drop ALL` does not isolate a process that already has that socket. Live reachability of these paths was not executed in the acceptance run: this table is the code path, not a packet capture.

## Trust and storage

`PUT /api/v1/instance/trust` accepts PEM certificates, proxy URLs without userinfo, IP addresses for private DNS, and SSH known hosts. The job container mounts the job CA at `/etc/ssl/aflow-ca.pem` and sets `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`, `GIT_SSL_CAINFO`, and `CURL_CA_BUNDLE` when those names are not already set. The mounted CA and known-hosts files are readable by the job process. Job containers drop capabilities, so those files are not owner-only. A job without an environment still receives this instance trust, including a managed-state plan. Environment secrets stay behind the environment gate. Debian, Ubuntu, and Alpine do not all read the same store, and Java does not use these variables unless the image imports the bundle itself.

`AFLOW_STORAGE_BACKEND=s3` needs `AFLOW_S3_ENDPOINT` (`https://`), bucket, region, access key, and secret key. `AFLOW_S3_PATH_STYLE` defaults to true. `AFLOW_S3_ALLOW_HTTP` is off. The server streams objects and checks the checksum by reading the object back. `POST /api/v1/instance/storage/migrate` with `{"dry_run": true}` reports local rows. A real migration copies, verifies, and then updates `backend` and `object_key`. It does not delete the local file.

Local хранит все классы в постоянном серверном томе. У S3 credentials и CA остаются на сервере. Настройка retention, шифрования и совместного снимка описана в [Unified Storage](unified-storage.md). Задачи с `data`, `approval.plan` и `storage` требуют Module ABI 3.

## Queue

Assignment uses `FOR UPDATE ... SKIP LOCKED` to take a run that no other claim holds. If every matching run is locked, the claim waits, so a second job in that run is not skipped. A lost `pg_notify('aflow_queue')` does not drop work: the sweeper still runs every five seconds. An expired lease marks the attempt unknown and does not retry a side effect. The environment lock stays unknown with it.

## Path filters

Branch pushes use the two commit trees from the signed delivery. A manual run can enter the normal environment policy without a push diff. A retry or rerun keeps the original evidence. See [Path Filters](pipeline/path-filters.md) for admission, job decisions and diagnostic codes.

## Version ordering in 0.3.2

An older run cannot Play or Retry a deployment after a higher project run number has succeeded in that environment. Workers recheck freshness before assignment, including after a lock wait. A stale queued job fails without an attempt. Rerun checks the original pipeline for superseded deployments. Use the environment rollback operation with a successful record instead. Other environments in the snapshot are skipped, and a required dependency on such a deployment prevents rollback. Non-environment jobs can still run. Check their effects and the immutability of their inputs before confirming. Rollback itself cannot be replayed via Rerun.

Manual availability hints in run details are specific to the requesting actor and may change. The server checks authorization on every action. Cancel revokes pending approvals and releases queued locks. A running or uncertain attempt retains its existing safety rules.
