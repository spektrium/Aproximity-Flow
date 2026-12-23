# Residual risks

- Real Proxmox, OpenTofu against that provider, and the original five-job infrastructure pipeline were not rerun. The local acceptance used OpenTofu 1.10.8, managed HTTP state, a protected runner, and a second approver against a `terraform_data` fixture.
- Terraform CLI was not installed, so `TestManagedInfrastructurePlanApproval/terraform` skips. The OpenTofu subtests ran.
- Git provider branch protection is shown as unknown. Flow does not query the provider for that status.
- Invalid Git documents stay listed with their previous enabled flag and snapshot. Discovery reports them as invalid and does not mark them missing. Launch recompiles the current Git file.
- Compiler diagnostic text remains in English when the UI language is Russian.
- Approval panels show pipeline, job, snapshot, and initiator identifiers. They do not replace those identifiers with display names.
- A state lock whose payload has no created time or pipeline stays without those fields. Unknown stays unknown.
- At 1280×800 a five-job DAG keeps readable card width and scrolls horizontally. The fifth card is reachable by scrolling the graph.
- Before screenshots of the 0.4.0 UI were not captured before the edits. After screenshots are from the patched UI against a live local server.
- `AFLOW_HIERARCHY` remains off unless the operator enables it.
- Missing final newline is not always rejected by the SSH parser used here. Malformed, encrypted, missing, empty, and overly open key files still fail before the SSH wait.
