# Infrastructure acceptance repository

Copy this directory into a dedicated test repository. Configure Flow to load `pipeline.yaml` from its protected ref. Build the image used by Ansible and the JFrog probe on the assigned test runners.

```sh
docker build -t aflow-infrastructure-acceptance:local .
flow lint pipeline.yaml
```

Create a disposable Proxmox template with Python, DHCP, the QEMU guest agent and an SSH user. Reserve an unused VM ID for the acceptance VM. Supply the node, VM IDs and name in `infra/terraform.tfvars`. Configure a dedicated bucket and key in `infra/backend.hcl`. For an S3-compatible endpoint, add its endpoint configuration and path-style options according to your provider. Use the CA chain trusted on the test runner. Initialize the provider in the test repository, verify the resolved bpg/proxmox release and commit the resulting dependency lock file. Store state and binary plans in the private backend or the job workspace.

Supply parameters and backend configuration to the checkout through your test repository provisioning process. These files should contain identifiers and connection settings. Keep credentials in Flow. Use environment delivery for Proxmox, AWS and JFrog credentials shown in the pipeline. Use file delivery for `ANSIBLE_PRIVATE_KEY` and `ANSIBLE_KNOWN_HOSTS`. Create ordinary project variables for `ANSIBLE_USER` and the HTTPS `JFROG_ORIGIN`. Read the guest's SSH public host key through a trusted management channel. Provision the known-hosts entry before starting the configuration step. Use a disposable VM and scoped credentials for each service.

Configure the Flow environment `infrastructure-acceptance` with a protected ref, approval and a compatible network profile. Keep the two protection switches enabled for production-class secrets. The first job deliberately exercises a different runner class. A protected launch can assign it to an ordinary runner tagged `protected-refs` by the operator. Run the same fixture on a verified ordinary ref with a laboratory project and environment when checking ordinary credentials. The ordinary launch can request a protected runner only where the operator added `verified-refs` and the job has no deployment environment or Docker socket requirement.

Confirm `provision` and the environment approvals. Verify that only the published address reaches the dependent steps, the guest responds to Ansible with the expected host key, a second playbook run reports `changed=0`, and the JFrog test endpoint returns a successful response. For teardown, use a separately approved job that creates `tofu.destroy_plan@1` and applies its saved checksum with `tofu.apply@1`. Limit teardown to this acceptance stack.

This fixture was compiled locally. Remote Proxmox, S3 state and JFrog require the selected test endpoints, credentials and approved runner network.

## Managed state and separate plan approval

For the managed variant, change the backend declaration in the copied `infra/main.tf`
from `backend "s3" {}` to `backend "http" {}` before installing the pipeline. Commit
the provider lock file for the selected OpenTofu version and runner platforms.
Use `pipeline-managed.yaml`, HTTPS for the Flow public URL, and protected runners with
Module ABI 3. Register separate protected runners tagged `proxmox-plan` and
`proxmox-apply`. Create state `proxmox-acceptance`, project object
`infrastructure/proxmox-inventory` and an approval policy on the protected
`infrastructure-acceptance` environment. Give the approver the environment approval
role. Supply the guest SSH key through a verified host-key channel. Set
`PROXMOX_VE_ENDPOINT` and `PROXMOX_VE_API_TOKEN` as protected environment
secrets. Use a scoped token for the lab pool and grant only the rights for
cloning the template, configuring and deleting the disposable VM, and reading
guest-agent information. Copy `infra/terraform.tfvars.example` to
`infra/terraform.tfvars` and fill in the lab identifiers. The template must
also have Docker available to the guest SSH user for the verification playbook.

Run the fixture on the designated protected ref. Confirm the plan digest and
resource counts, approve it and confirm the apply attempt ran with the saved plan.
Verify the private inventory reached Ansible, the project storage version was written
and the verification playbook reads the acceptance marker and checks Docker.
Run the configure playbook again and confirm that it reports `changed=0`. Repeat with a state update between plan
and approval to exercise stale-plan rejection. Register the manual-only `pipeline-managed-destroy.yaml` for cleanup. Review
the destructive plan and confirm it targets the disposable VM before applying. The managed fixture has been linted, and
its provider-specific execution requires a Proxmox test environment.
