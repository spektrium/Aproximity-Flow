# Readiness decision

Baseline `5362f311c727181c4c9f5f20beae8a11c2b3f5bb`. The final SHA is the commit that contains this section, recorded on PR #73 after push. No migration, runner protocol, Module ABI or product version change. Schema remains 30.

| Decision | Verdict | Reason |
| --- | --- | --- |
| PR merge readiness | GO after the new GitHub checks pass | Local tests that can run here passed. Docker-backed jobs run on the PR. Do not merge from this checklist |
| Licensing readiness | NO-GO | AGPL-3.0-only is applied. Contributor rights, the Debian contact, logo, social preview and historical screenshots are still owner decisions |
| Public repository exposure | NO-GO | No secret value was found in the scans that ran. Actions logs, artifacts, review threads and 18 commits not reported by gitleaks are not fully verified. Visibility stays a separate owner action |
| Documentation build | GO | Strict local build, 0.3.1 archive, preview home and search exclusion |
| Live GitHub Pages | NO-GO | The public site updates only from a later main deploy |
| Release automation build-only | NO-GO until the PR rehearsal job is green | Local policy tests passed. The rehearsal on GitHub is the build-only evidence |
| Actual release publication | NO-GO | No tag or publish is authorized. Checksums are not signatures |
| Public installation | NO-GO | GHCR images are not published. Compose points at those images |
| Stable production readiness | NO-GO | The project is in active development. First public versions are for testing and evaluation |

## Previous record

Source baseline be77e86b2d893a13cb2cff29842e80155646a59a. The PR records the final SHA, CI runs and any follow-up changes. No migration or product version change.

| Decision | Verdict | Reason |
| --- | --- | --- |
| Repository exposure | NO-GO | Owner license, brand, provenance, history, GitHub metadata and permissions review outstanding |
| Documentation | GO for review | Strict local build and links verified. Live Pages and external downloads pending |
| Release automation | NO-GO | Complete build-only dispatch, multiarch checks and controlled recovery verification outstanding |
| Public installation | NO-GO | Anonymous access and independent clean install unverified |
| Stable product | NO-GO | Outstanding native, full recovery and operational acceptance |

See the [tests](TEST-MATRIX.md), [owner actions](OWNER-CHECKLIST.md), [exposure](PUBLIC-EXPOSURE-AUDIT.md), [license](LICENSE-REVIEW.md), [automation](RELEASE-AUTOMATION-REPORT.md), [documentation](DOCUMENTATION-REPORT.md) and [installation](INSTALLATION-ACCEPTANCE.md).
