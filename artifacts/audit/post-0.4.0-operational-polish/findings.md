# Post-0.4.0 operational polish — findings

Base SHA: `3bb374886eb1d9f4c27648dfd98abec5f115348c` (`origin/main`, merge of PR #92).

Investigation status was recorded before the patch. The final column is the status after the patch on this branch.

| ID | Investigation | Final | Cause | Fix | Test |
|---|---|---|---|---|---|
| F-01 | confirmed | fixed | Trust policy was API-only. | Project settings tab for trusted branches and tags, using `GET/PUT /protected-refs`. Provider protection stays unknown unless checked. | `protectedRefs` unit tests and existing trust integration tests |
| F-02 | confirmed | fixed | Frontend kept only the error code. | Shared safe diagnostic parser keeps code, message, field, file, line, column, suggestion, and request id. | `web/src/api/errors.test.ts` |
| F-03 | confirmed | fixed | Environment editor omitted existing approval fields. | Editor binds required count, prevent self, TTL, refs, network profile, and allowed approvers. Unknown policy keys are preserved. | Environment editor visual check |
| F-04 | confirmed | fixed | Approval actions lived only on the environments page. | Shared `ApprovalPanel` on the run, job inspector, and environments page. Server eligibility remains authoritative. | Approval screenshots and existing deploy tests |
| F-05 | confirmed | fixed | Run banner said a manual job was waiting. | Banner is derived from job wait reasons. Pipeline status `blocked` is unchanged. | `waitReason` unit tests |
| F-06 | confirmed | fixed | Plan UI had no honest progress context. | Flow notes for start, still running, elapsed time, and finish. No percentage and no raw plan stdout. | Local OpenTofu plan run #17 |
| F-07 | confirmed | fixed | Locks showed only a key and a locked flag. | Lock type, holder, time, and run link when the payload has them. Force unlock and force release stay separate. | Lock screenshots and lock context tests |
| F-08 | confirmed | fixed | Member forms required an exact login. | Project grant picks organization members. Organization invite keeps exact login unless the actor is a platform administrator. | Membership screenshots |
| F-09 | confirmed | fixed | Hierarchy-off state was not explained. | Organization and project screens show the actual hierarchy status and the legacy path. Hierarchy is not enabled automatically. | Existing hierarchy tests |
| F-10 | confirmed | fixed | Member lists hid role source and effective permissions. | Tables, assignment drawer, and a link to effective permissions. | Visual acceptance |
| F-11 | confirmed | fixed | CA and proxy shared one fieldset. | Separate CA and proxy sections with the actual scope. | CA/proxy screenshots |
| F-12 | confirmed | fixed | Graph columns followed stage, so a sequential chain stacked vertically. | DAG mode uses dependency depth, left to right. Stages mode remains. | `jobGroups.dag.test.ts` |
| F-13 | confirmed | fixed | Plan review omitted resource rows and treated missing counts poorly. | Allowlisted resource type, address, and action. No-op is distinct from unknown. No raw plan JSON. | `planreport` tests and local plan review |
| F-14 | confirmed | fixed | Same banner defect as F-05. | Distinct waiting banners for approval, lock, manual action, and dependencies. | Same as F-05 |
| F-15 | already-fixed for the byte path | documentation updated | Bytes were already preserved. UI did not explain string versus file secrets. | Hint and documentation only. No trim or newline rewrite. | Existing secret byte tests |
| F-16 | confirmed | fixed | Ansible waited on SSH before checking the private key. | The job checks the key file before the network wait. Secret bytes are not copied back to the runner; the container uses `ssh-keygen` and does not print the key. Strict host checking is unchanged. | `internal/modules/sshkey_test.go` and `TestAnsibleFileSecretAndKnownHost` |
| F-17 | confirmed | fixed | Launch dialog ignored input description. | Label, description, and technical name. Input name is unchanged. | Launch dialog screenshot |
| F-18 | confirmed | fixed | Discovery failures used untagged JSON keys, so the alert was empty. | Tagged diagnostics and a partial-discovery summary with file, line, field, and suggestion. | Discovery integration and screenshot |
| F-19 | confirmed | fixed | Launch dialog asked to check highlighted fields that were not shown. | Structured compiler diagnostics, copy action, and selection kept on a recoverable error. | Launch screenshot and compiler tests |

## Additional defects

| ID | Final | Notes |
|---|---|---|
| D-01 | fixed | Specification no longer says the launch form is not built from inputs. |
| D-02 | fixed | Approval eligibility, including self-approval, is shown from the server. |
| D-03 | fixed | Environment create and edit keep allowed refs and unknown policy fields. |
| D-04 | not-reproduced as data loss | File secret bytes remain preserved. The Proxmox SSH failure is not proof that Flow mutated the key. |
| D-05 | fixed | A job without an environment gate did not receive instance trust. A managed-state plan over a private CA failed TLS. Jobs without a gate now receive job CA, proxy, known hosts, and private DNS. Environment secrets stay behind the gate. |
| D-06 | fixed | The runner stored the job CA as an owner-only file. Job containers drop capabilities, so the job could not read the mounted CA. The CA and known-hosts files are now readable by the job. |

## Out of scope

- Enabling `AFLOW_HIERARCHY` by default.
- New RBAC, registry mirror service, or YAML version.
- Changing application version, tags, or release publication.
- Real Proxmox E2E. This environment has no Proxmox access.
