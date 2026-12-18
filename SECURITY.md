# Security policy

Flow is in active development. Report issues on main or the newest tagged version with exact server and runner revisions. No maintenance window, backport policy or response time is guaranteed.

Release images are scanned for fixed HIGH and CRITICAL vulnerabilities. A fixed finding fails the release build. An unfixed finding is recorded and does not fail the build by itself. A reviewed exception lives in `security/vulnerability-exceptions.json` and needs an id, a reason, an expiry date and the person who accepted the risk. An expired exception fails the build. Checksums, GHCR authentication and GitHub artifact attestations are different checks. Checksums do not authenticate the publisher. This repository does not claim a SLSA level.

Use **Security → Report a vulnerability** on GitHub if available. If unavailable, request a private reporting channel from the maintainers without disclosing details. Do not file a public exploit report. Coordinate disclosure after triage and remediation.

Include the affected component, trust boundary, expected and actual behavior, minimal reproduction using synthetic inputs, impact and mitigations. Never include real passwords, tokens, private keys, registry credentials, database dumps, Terraform state or plans. Revoke exposed credentials immediately. Avoid testing on other people's systems.
