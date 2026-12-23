# Acceptance

This patch is ready for review. It is not a release.

## What was checked

- Trust policy can be viewed and edited from project settings.
- Project membership and organization members are shown as tables, with a drawer for assignment.
- Environment approval fields are editable and survive reload.
- A pending approval is visible from the pipeline run. The author sees the self-approval denial. The reviewer sees Approve and Reject.
- Partial discovery lists valid and invalid documents with file, field, line, and suggestion.
- Launch diagnostics name the document, field, and line, and offer copy.
- A boolean input shows its label, description, and technical name.
- A five-job chain lays out left to right in DAG mode.
- A local OpenTofu plan shows a running note without a percentage, then a safe review with resource action, checksum, and provider lock digest.
- A delete plan shows the destructive notice.
- Environment locks and state locks show type and available context.

Screenshots are in `screenshots/`. They come from the patched UI and a live local server. They are not mockups.

## Required scenarios

| Scenario | Evidence |
|---|---|
| Protected refs settings | `screenshots/01-protected-refs-light-en-1440.png` |
| Project membership | `screenshots/02-project-membership-light-en-1440.png` |
| Organization members | `screenshots/03-organization-members-light-en-1440.png` |
| Effective permissions | `screenshots/04-effective-permissions-light-en-1440.png` |
| Environment policy editor | `screenshots/05-environment-policy-editor-light-en-1440.png` |
| Pending approval, author | `screenshots/06-pending-approval-author-light-en-1440.png` |
| Pending approval, reviewer | `screenshots/07-pending-approval-reviewer-light-en-1440.png` |
| Infrastructure plan summary | `screenshots/08-infrastructure-plan-summary-light-en-1440.png` |
| Destructive plan notice | `screenshots/09-destructive-plan-notice-light-en-1440.png` |
| Environment locks | `screenshots/10-environment-locks-light-en-1440.png` |
| State locks | `screenshots/11-state-locks-light-en-1440.png` |
| Invalid pipeline discovery | `screenshots/12-invalid-pipeline-discovery-light-en-1440.png` |
| Launch compiler diagnostics | `screenshots/13-launch-compiler-diagnostics-light-en-1440.png` |
| Boolean pipeline input | `screenshots/14-boolean-pipeline-input-light-en-1440.png` |
| Sequential five-job DAG | `screenshots/15-sequential-five-job-dag-light-en-1440.png` |
| Parallel DAG | `screenshots/16-parallel-dag-light-en-1440.png` |
| Running plan | `screenshots/17-running-plan-light-en-1440.png` |
| CA and proxy settings | `screenshots/18-ca-proxy-light-en-1440.png` |

Dark and Russian captures exist for trust, discovery, DAG, members, environments, and CA/proxy. Viewports 1280, 1440, 1920, and 2560 were captured for trust and the DAG.

## Limits

See `residual-risks.md`. Real Proxmox was not available.
