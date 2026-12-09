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
