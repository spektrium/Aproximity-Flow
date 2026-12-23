# Pipeline language version 3

Version 3 uses the same compiler and the same execution snapshot as versions 1 and 2. A document selects it with `version: 3`. Versions 1 and 2 remain supported. See the [capability matrix](../capability-matrix.md) for version differences.

`group` labels a job inside its stage. A matrix expands into ordinary jobs before scheduling. `include` and `exclude` name every axis. `${{ matrix.* }}` can set the environment name, concurrency key, display name, runner tags, workdir, and module inputs. The server resolves the environment; the file does not create it. A matrix that discovers registered environments is rejected. The contract is [ADR 0025](../../adr/0025-job-groups-and-matrix.md).

## Document

```yaml
version: 3
name: Example
defaults:
  image: alpine:3.22
  env: {}
  shell: sh
  before: []
  after: []
  finally: []
jobs:
  work:
    steps:
      - name: Hello
        run: echo hello
```

`on` and `inputs` match version 2. A step has either `run` or `uses`. `uses` is `namespace.name@1`, `namespace.name@1.0`, or `namespace.name@1.0.0`. `latest` is rejected.

## Managed infrastructure state

`jobs.<id>.state.name` selects an existing state in the same project. A job that declares managed state requires a protected ref, a protected runner with Module ABI 2 and typed secret delivery, and a launch identity with `state.write`. The server supplies the HTTP backend variables at assignment time. Use `backend "http" {}` and leave the backend password in the environment. Jobs without the field can keep their existing backend. [Configuration and operations](../../infrastructure-state.md)

## Hooks

`before`, the main steps, `after`, and `finally` run in that order. `after` runs only after the main sequence succeeds. `finally` is attempted afterwards when the execution context is still available. Its default timeout is 5 minutes and its maximum is 30 minutes. A finally failure does not hide an earlier failure. If the main sequence succeeded and finally failed, the job fails.

An omitted hook uses the default. An empty list disables it. `{inherit: true, steps: [...]}` appends to the default.

## System context

The server pins Git metadata, the run, the project, and the actor when the run is created. Job attempt and runner identity are added when the attempt is leased. Every public `AFLOW_*` name is present in the shell of versions 1, 2, and 3, including hooks. An unknown fact is an empty string. The same fact is `null` in a typed expression, except `git.ref_type` (`unknown`) and `run.protected` (`false`). A project variable, secret, input, matrix value, dotenv line, or step output cannot replace these names.

`AFLOW_SHA` remains the checkout revision and is the same commit as `AFLOW_GIT_SHA`. `AFLOW_GIT_SHORT_SHA` is 12 hex characters and is not a unique id. SSH and service containers receive the public names only. Checkout helpers such as `AFLOW_OUTPUT` stay with the job. The catalog is [system variables](../../reference/system-variables.md). The decision is [ADR 0027](../../adr/0027-system-ci-context.md).

## Shell

Each `run` is one `sh` or `bash` process. Flow enables `set -e` for each step and shell hook. Use `if`, `||`, or an explicit `set +e` to handle expected failures. Enable `set -u` explicitly when needed. Use `shell: bash` and `set -o pipefail` when a pipeline must fail on an upstream error. A step with `continue_on_error: true` still reports a nonzero exit, and the next step can run. Versions 1 and 2 continue to use their existing shared `sh` script with `set -eu`. The workspace and files remain. Aliases, `cd`, and `export` do not. Pass a value to a later step with `env` or by writing `KEY=VALUE` lines to `$AFLOW_OUTPUT` for a declared output. The runner does not execute that file.

The runner creates `$AFLOW_OUTPUT` inside the step's working directory in the active execution context, reads up to 64 KiB, and removes the file. Shell output and module messages go to the attempt log, which retains at most 8 MiB. Output from a step is delivered after it returns. A valid runtime condition that evaluates to false skips the step. An evaluation error or a missing output required by a binding fails the step. The runner receives the inherited job workdir and honors explicit overrides.

`${{ }}` inside `run` is rejected. A whole string `${{ steps.id.outputs.name }}` in `env` or a string input becomes a binding. A secret input must be the whole string `${{ secrets.NAME }}`. The plan stores the name. See [project secret policies and delivery](../../variables.md). File secrets provide a path to shell steps. Modules that consume credentials can read this materialized file or receive the original secret bytes, depending on the input contract.

## Credentials and dependency outputs

`secrets: [NAME]` on a job or local shell step scopes credential issuance to named requests and module secret references. A step receives file secrets as paths. YAML cannot grant release of a credential denied by project policy. These fields require runner protocol 2. The built-in modules use Module ABI 1.

Documents with `version: 1` or `version: 2` have no `secrets` list and no explicit secret request. Those jobs receive every project secret allowed by the attempt policy: protected ref, protected runner, environment, and trigger source. A v3 job receives only the secrets named by the trusted plan, and only when that same policy allows them.

Declare public job outputs as `outputs: {address: '${{ steps.result.outputs.address }}'}`. A consumer lists the producer in `needs`, then references `${{ needs.provision.outputs.address }}` as a whole value in a step's `env`. Outputs are bound to the producer's latest successful attempt, and consumption is pinned to the assignment. A missing required output or an invalid scalar causes failure. Sensitive step outputs cannot be exported as job outputs.

## Limits

A job expands to at most 64 steps, nesting depth 4, 4 remote connections, and a 512 KiB plan. A component that calls itself is rejected.

## Modules

Built-in modules are version 1.0.0. The compiled plan stores the resolved version and implementation digest. The catalog is `GET /api/v1/modules` and is the same registry the runner executes. Examples live in `examples/v3/`.

SSH, Docker, Compose, Ansible, Terraform, OpenTofu, files, HTTP, Git, secrets, artifacts, and notifications are descriptors in that registry. A module whose validation fails does not start. Side-effecting modules reject an automatic `retry`. Use `ansible.collection_install@1` for local or Galaxy collections and `ansible.install@1` for roles. OpenTofu exposes a saved destroy plan through `tofu.destroy_plan@1` and a single non-sensitive scalar state output through `tofu.output@1`. [Cookbook](../cookbook.md)

Use `artifacts.paths` and `needs` to transfer artifacts between jobs with the standard runner. `artifact.verify` checks an existing workspace file. Direct `artifact.upload` and `artifact.download` require an artifact transport outside the standard runner.

### Ansible inventory and targets

Use `ansible.inventory@1` for a nonempty explicit inventory and `ansible.playbook@1` to check or apply to selected hosts. Flow runs `ansible-playbook --list-hosts` with the actual inventory, limit, tags and variables before execution. An inventory source that cannot be parsed, a playbook with no matching hosts, or an unreadable host listing fails the module. `require_hosts` defaults to `any`: one play with targets is enough, so an intentionally skipped play can remain. Set `require_hosts: all` on an infrastructure deployment so a play with zero targets fails before any task runs. Implicit localhost is supported when the play targets it and omits the inventory. The real invocation resolves dynamic inventory again. Flow does not freeze that inventory between the check and the playbook, so use a static inventory file when the target set must not change. The inventory check records group host counts. It does not write host variables or credentials into the job log. Provision the CLI required by each module in its execution context. For OpenSSH connections, include the OpenSSH client. [Ansible recipe](../../portal/recipes.md#ansible)

## Contexts

`local` is the job container. `ssh` is the host opened by `ssh.session`. A module that does not list the active context is a compile error. It is not moved to the local container. Nested SSH sessions are not enabled.

## Recovery

The runner keeps the confirmed plan result and resumes any unfinished artifact uploads after reconnecting within the lease. A stopped runner with an unconfirmed v3 plan marks the attempt `unknown`. Its steps and cleanup hooks are not replayed. A step that loses contact with its execution context also leaves the plan `unknown`; a subsequent `finally` could otherwise run alongside an unconfirmed command. Retry of an unknown job requires confirmation.

## Saved OpenTofu plans

In the supported workflow, a protected environment approval permits a job to run plan and apply together. Pass the checksum from the plan step to `tofu.apply@1` in the same workspace. The runner verifies the saved plan before applying it. A binary plan and state may contain credentials or sensitive outputs. Keep them out of general artifacts.

For approval after generating the plan, use the split workflow under [Approved infrastructure plans](#approved-infrastructure-plans).

## Private job data

Use `jobs.<id>.data.publish` to name files relative to the workspace root. Downstream jobs use `data.consume` with `from`, `name`, and the destination `path`. Inputs are required unless `required: false` is set. The consumer must list the producer in `needs`. Each declaration is scoped to the current pipeline run and its execution snapshot. The server pins object IDs to the consumer attempt and reuses them during assignment replay. A protected consumer cannot read a publication from an untrusted producer.

Files are always encrypted with an authenticated, domain-separated key. Published objects are available to authorized runner attempts through the Flow server. Only project administrators can view metadata in the job screen. Up to eight inputs and eight publications per job are supported, with 16 MiB per object and 256 MiB per project. These jobs require Module ABI 3 and the server credential key. V1 and v2 retain their existing contract.

The producer and consumer workspace is the trust boundary. Job code can disclose any bytes it can read, so access policy must control which code and runners execute the job. Flow refuses symlink and hardlink sources, refuses to overwrite a consumer destination, and checks the published digest after transfer. Private uploads use the regular job workspace volume, which remains isolated per attempt. [Example](../../../examples/v3/private-job-data.yaml)

## Approved infrastructure plans

`approval.plan.from` and `approval.plan.name` select a native Terraform/OpenTofu plan published as private job data. The producer uses the same managed state, image and working directory as the apply job. The apply job names an environment with an approval policy and uses `plan_checksum: approved` to receive the digest from Flow. The compiler adds the required private input when the apply job omits it. Both jobs use protected refs and protected runners. The apply job reuses the saved plan and checks the CLI version, provider lock file and digest. The state backend checks the captured version when the apply process obtains its lock. Native stale-plan checks remain active.

Flow shows structured counts from `show -json`, plus allowlisted resource type, address and action. Before/after values, outputs, variables, state and raw plan JSON stay unpublished. An address that is not safe to show is replaced with the resource type. Old reports that contain only counts remain valid. A verified plan with zero create/update/delete/replace is a no-op; an absent report is unknown. [Approved plan example](../../../examples/v3/approved-infrastructure-plan.yaml)

## Project storage

Create an object in **Project storage** before referring to it by name in a pipeline. Use `storage.publish` to write a new immutable version and `storage.consume` to read `latest` or pin a version UUID. Paths are workspace-relative. Flow resolves `latest` into an immutable ID when it claims the job. Lease replay and a retry of the same job use that version. A separate pipeline run resolves its own version. Publication compares against the revision observed when the job was assigned. Concurrent modifications return a conflict. Protected objects also require a protected run and runner with a project administrator as the launch identity. [Project storage example](../../../examples/v3/project-storage.yaml)

## Static matrix safety in 0.3.2

Use one to four direct axes. The compiler bounds the product before allocating rows, then checks the 128-instance and 160-job limits. Repeating an exclusion is invalid. The compiler specializes module inputs such as Ansible `limit` per instance. Keep the private key in a typed secret reference and set `require_hosts: all` for strict playbooks. Use a separate artifact path per instance for fan-in. Outputs belong to a producer and an attempt. Do not expect an array of outputs for a logical job name.

An approved private publication can target only one environment. A producer with an explicit environment must match its consumer. Use separate producers, state names, paths and approval bindings for separate targets. Keep the approved apply job limited to the supported native operations. Run custom verification against a declared non-sensitive output in a downstream job. See the [two-state example](../../../acceptance/tofu-pair/README.md).
