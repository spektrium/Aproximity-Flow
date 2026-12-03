# ADR 0019: Pipeline language version 3

## Status

Accepted. Version 1 and version 2 documents keep their previous semantics and digests.

## Context

The compiler, snapshot, queue, and runner already exist. A module system has to use that path. A second compiler, executor, or queue would split recovery and trust.

## Decision

Version 3 is a third decoder in the same compiler. New snapshot fields are omitted for version 1 and 2, so those digests do not change. The runner protocol stays at 2. A runner advertises module ABI 1 only after the server says `module_abi_max` is at least 1. The scheduler does not give a version 3 snapshot to a runner whose ABI is 0.

A step contains `run` or `uses`, not both. `uses: name@major` resolves to the highest matching built-in version and stores that version and digest. `latest` is rejected. External plugins use `uses: ext.name@version` and run only when an organization allowlist pins a sha256 digest. The first plugin runtime is a separate executable with a clean environment. It is not a Go plugin and it is not given the Docker socket, runner credentials, or the project secret set.

Hooks are ordinary step lists. An absent hook inherits the default. An empty list disables it. `inherit: true` appends. `after` runs only when the main sequence succeeded. `finally` is attempted on success, failure, cancellation, and timeout, with its own timeout, and it does not replace an earlier error. It is not claimed to run if the runner process or the host is gone.

One `run` step is one shell process. The workspace remains. `export` and `cd` do not cross processes. Values move through step `env`, module-published environment, and `AFLOW_OUTPUT`. Output files are not executed. Secret references stay as names until the runner resolves them from the existing protected-variable path.

The local context is the job container. The SSH context is one dialed host. Nested SSH is rejected. A lost remote command is unknown and is not retried. Docker, Compose, Ansible, Terraform, and OpenTofu modules share the module descriptor and executor. A local Docker module requests the existing `docker-socket` tag and does not mount a socket by itself.

## Consequences

Old runners keep running version 1 and 2. A version 3 job waits until a runner of ABI 1 heartbeats. Side-effecting modules are not retried automatically. Unknown remains a terminal job result and still requires confirmation before retry.
