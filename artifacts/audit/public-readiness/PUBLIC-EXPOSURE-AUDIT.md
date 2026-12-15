# Public exposure audit

## Current result

Reviewed on the working tree that starts from `5362f311c727181c4c9f5f20beae8a11c2b3f5bb`, after `git fetch origin --tags --prune`. 26 remote branches and tags `v0.2.0`, `v0.3.0`, `v0.3.1`. `git rev-list --all` counted 176 commits. No history was rewritten and no remote branch or tag was deleted.

Gitleaks 8.30.0, `gitleaks git --redact --log-opts=--all`, reported no leaks and 158 commits scanned. The scanner count is lower than the reachable-commit count. A separate `git grep` over all 176 commits found no private-key blocks, AWS access-key IDs, GitHub personal-access-token prefixes or Slack token prefixes. That search does not prove every binary, Actions log, review thread or release asset is clean.

JFrog and Woodpecker names appear in documentation, examples and `.woodpecker/*.yaml`. The current files name secrets (`from_secret`, `ARTIFACTORY_TOKEN`) and use placeholders such as `artifacts.example`. They do not contain a token value that this scan could read. `.tfstate` hits are ignore rules and a compiler source name, not a state file in the tree.

Git author domains on `--all`: `gmail.com`, `cursor.com`, `users.noreply.github.com`, `istc-miet.ru`. Addresses are not copied here. Publishing the repository publishes this metadata. The owner confirms that is acceptable.

GitHub issue search for `AKIA`, `ghp_`, `PRIVATE KEY` and `xoxb-` returned issue 13 only. Its body matches the words "private key" in a feature request about secret providers. The credential patterns above were not present in that body. Full historical Actions logs, artifact bytes, review threads and attachments were not downloaded in this pass and stay **NOT VERIFIED**.

No secret value is recorded in this report. No rotation is indicated by the scans that ran. Public visibility stays blocked until the owner accepts the unverified GitHub surfaces and the historical reference images.

## Previous record

Baseline be77e86b2d893a13cb2cff29842e80155646a59a. Fetched 26 remote branches and three tags, including v0.3.1. The clone is complete (174 reachable commits). Gitleaks 8.24.3 reported zero findings and 156 scanned commits with `gitleaks git --log-opts=--all --redact`. The scanner count differs from the graph count. Its result does not cover every byte of binary attachments or prove the absence of secrets.

- Reviewed tracked paths, dotfiles, CI, Docker, release metadata and examples. No tracked private key, real .env, state or plan file identified. Fixture passwords and bootstrap values are public test data. Never reuse them. Development Compose binds host ports and is unsuitable for a shared network.
- Private IPv4 pattern hits in HEAD were limited to transport and health tests and the portal scanner. Review historical service names, Git author metadata, license contacts, registry paths and screenshots before visibility changes. Four distinct author email identities require review. No personal details reproduced here.
- Queried GitHub issue and PR search (47 and 24 records respectively). Checked returned records and the ordinary comment endpoints for 24 PRs and five sampled issues for high-signal token and key markers. No matches. Checked five returned main job logs from runs 49545242731 and 49545242845 the same way. Listed docs-preview and docs-screenshots artifacts. Full historical logs, artifact contents, review threads, removed refs, attachments and private reports remain **NOT VERIFIED**.
- New screenshots use disposable data. Historical screenshots, reference image rights, internal reports and named environments need owner review. Moving prompts under docs/internal/agents excludes them from navigation only. Move any restricted material to private storage and review its history separately. The portal uses an allowlist and omits the historical audit from the stable build.
- If anything sensitive is found, halt public access, revoke and rotate first, identify affected refs, caches, logs, artifacts and forks, then obtain explicit authorization for coordinated history cleanup. Rescan from a fresh clone. No history was rewritten.

Gitleaks dir also found no leaks in a clean index export of 16f6768. OCR triage of historical PNGs flagged a date-shaped string in a mobile screenshot. No credential was confirmed. OCR is not a substitute for human review.
