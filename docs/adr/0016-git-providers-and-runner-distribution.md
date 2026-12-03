# ADR 0016 — Git providers and runner distribution

Status: accepted.

## Context

Flow already stores a Gitea or Forgejo connection, an encrypted token, an imported repository identified by the connection plus the external id, and one webhook secret per connection. The runner already enrolls with a one-time token, keeps a persistent credential, and opens only outbound connections. The binary name is `aproximity-runner`. Paths already used by systemd and Compose are `/usr/local/bin/aproximity-runner`, `/etc/aflow/runner.json`, and `/var/lib/aflow`.

The product needs several connections, including more than one of the same provider, GitHub, repository import that survives rename, and a way to install and update runners from a private artifact repository. Names in the request were proposals. This ADR binds them to the existing model.

## Decision

- A Git provider adapter is code. A Git integration is the existing `git_integrations` row. Credentials stay in `git_credentials` and are sealed with `AFLOW_CREDENTIAL_KEY`. An external repository is not stored until import. A Flow project still has at most one repository binding. A webhook registration is a hook this server created; other hooks on the Git host are not deleted.
- The binary stays `aproximity-runner`. `register` is `enroll`. `version`, `verify`, `doctor`, `run`, `service`, `update`, and `unregister` are subcommands of that binary. A `flow-runner` name is an optional symlink, not a second implementation.
- Runner distribution is instance configuration. Environment variables override database settings and the API marks those fields `environment`. The names are `AFLOW_PUBLIC_URL` (already present), `AFLOW_RUNNER_DISTRIBUTION_URL`, `AFLOW_RUNNER_MANIFEST_URL`, `AFLOW_RUNNER_RELEASE_CHANNEL`, `AFLOW_RUNNER_IMAGE`, `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE`, `AFLOW_RUNNER_DISTRIBUTION_CA_FILE`, and `AFLOW_RUNNER_DISTRIBUTION_TOKEN`. The token is not a pipeline variable and is not returned to the browser.
- Artifact repositories are plain HTTPS. JFrog Artifactory Generic is the required layout, not a required API. The release manifest is schema 1 and is signed with ed25519. A checksum downloaded from the same untrusted host is not accepted unless that signature verifies with the configured public key.
- Download URLs generated for operators point at Flow. A short-lived download grant authorizes one Flow URL. The artifact-repository token stays on the server. The proxy refuses a URL whose host is not the configured distribution host.
- Checkout of a private repository may receive the integration token only inside the checkout container. The job container does not receive it. Public repositories are unchanged.
- OAuth, GitHub App, and SSH deploy keys are not implemented. The adapter does not report those operations as available. SSH clone URLs can be stored as a manual binding and are not checked out by the current executor.
- Automatic fleet updates are not implemented. `update` is an operator command on the runner host.

## Consequences

Migrations `00015_git_providers.sql` and `00016_runner_distribution.sql` are required. They follow `00014_trust_and_snapshots.sql`. The server refuses a schema older than 16. Rolling `00016` back drops distribution settings and download grants. Rolling `00015` back drops webhook registrations and the added repository columns.

GitHub uses the API root the administrator enters (`https://api.github.com` or `https://host/api/v3`). Gitea and Forgejo keep the site root. HTTP and private addresses still require `AFLOW_GIT_ALLOWLIST`. TLS verification stays on unless a custom CA is stored for that integration.

An integration with an empty `AFLOW_PUBLIC_URL` can be saved and used for import. Flow does not register a webhook until that public URL is set, because the webhook target must not be taken from the request Host header.
