# Pipeline language version 3

Version 3 uses the same compiler and the same execution snapshot as versions 1 and 2. A document selects it with `version: 3`. Versions 1 and 2 are unchanged.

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

## Hooks

`before`, the main steps, `after`, and `finally` run in that order. `after` runs only after the main sequence succeeds. `finally` is attempted afterwards when the execution context is still available. Its default timeout is 5 minutes and its maximum is 30 minutes. A finally failure does not hide an earlier failure. If the main sequence succeeded and finally failed, the job fails.

An omitted hook uses the default. An empty list disables it. `{inherit: true, steps: [...]}` appends to the default.

## Shell

Each `run` is one `sh` or `bash` process. The workspace and files remain. Aliases, `cd`, and `export` do not. Pass a value to a later step with `env` or by writing `KEY=VALUE` lines to `$AFLOW_OUTPUT` for a declared output. The runner does not execute that file.

`${{ }}` inside `run` is rejected. A whole string `${{ steps.id.outputs.name }}` in `env` or a string input becomes a binding. A secret input must be the whole string `${{ secrets.NAME }}`. The plan stores the name, not the value.

## Limits

A job expands to at most 64 steps, nesting depth 4, 4 remote connections, and a 512 KiB plan. A component that calls itself is rejected.

## Modules

Built-in modules are version 1.0.0. The compiled plan stores the resolved version and implementation digest. The catalog is `GET /api/v1/modules` and is the same registry the runner executes. Examples live in `examples/v3/`.

SSH, Docker, Compose, Ansible, Terraform, OpenTofu, files, HTTP, Git, secrets, artifacts, and notifications are descriptors in that registry. A module whose validation fails does not start. Side-effecting modules reject an automatic `retry`.

## Contexts

`local` is the job container. `ssh` is the host opened by `ssh.session`. A module that does not list the active context is a compile error. It is not moved to the local container. Nested SSH sessions are not enabled.

## Recovery

A finished step is not repeated when the runner reconnects. A side-effecting step that had started without a confirmed result stays unknown and is not repeated. The runner can finish a job as `unknown`. Retry of that job still requires confirmation.
