# ADR 0032 — public runner install catalog

Status: accepted

## Context

A clean Flow install has no private artifact repository and no Ed25519 distribution key. The runner wizard previously required that private channel, so a published GitHub Release could not be installed from the product UI. The public `release-manifest.json` is an integrity document. It is not the signed JFrog manifest.

## Decision

- `Current()` remains the signed private channel used by runner updates. GitHub is never substituted there.
- `InstallCatalog()` serves the wizard and Distribution admin page. A configured private source fails closed. GitHub Releases and GHCR are used only when no custom source is configured and the public catalog is enabled.
- Public URLs are fixed to `spektrium/Aproximity-Flow`. They are not stored as user Distribution settings.
- The recommended runner version is the published stable release that matches the server, when that release exists and the protocol and Module ABI are compatible. Drafts, prereleases, empty assets, and unpublished versions are not offered.
- Download grants for the private channel are bound to OS, architecture, artifact kind, checksum, and source. Schema 36 revokes outstanding 15-minute grants instead of guessing their kind.
- Public install commands download a named asset, verify SHA-256, and stop before install on failure. Checksums are not publisher identity. Attestations are documented separately and are not required for a DEB install.
- This catalog is install metadata. It does not update registered runners.

## Consequences

Air-gapped instances set `AFLOW_PUBLIC_RUNNER_CATALOG=off` and install from a trusted local copy. A private source with a missing key or invalid signature shows that error and does not fall back to GitHub.
