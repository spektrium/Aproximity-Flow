# Pipeline cookbook

Start with a disposable project and an online Docker worker. Save one YAML file as a pipeline definition. Run `bin/flow lint examples/docs/first-run.yaml` to validate before saving. The [recipe guide](../docs/portal/recipes.md) explains the corresponding UI and policies. CI checks every YAML file here and the acceptance pipelines with the Flow compiler. Compilation cannot check remote credentials, inventory or runner tools.

## Local exercises

No credentials or input variables are required. Allow the worker to pull the referenced Alpine image. Use a runner with v3 support for v3 files.

| File | Expected result and cleanup |
| --- | --- |
| [First run](docs/first-run.yaml) | A greeting in the job log |
| [Manual gate](docs/manual-job.yaml) | Start review after prepare or cancel the run |
| [Artifacts](v3/acceptance-artifacts.yaml) | Produce and fetch report.txt. Apply the project's artifact retention policy |
| [Project storage](v3/project-storage.yaml) | Publish and consume infrastructure/inventory. Use a new project and remove the test object afterward |

## Configure before running

| File | Inputs and worker | Expected result and cleanup |
| --- | --- | --- |
| [Matrix](v3/matrix-deploy.yaml) | Create test-01 through test-03 environments. No secrets | Three optional deployment jobs. Cancel unused jobs and archive test environments |
| [Tag release](release/tag-release.yaml) | Connected Git project with a matching tag. No registry secret needed | Derive the version from the pinned tag. Use a test repository. This example only prints metadata |
| [Docker](v3/docker-build.yaml) | Supply a Dockerfile, Docker CLI and dedicated protected worker with an explicitly granted socket | Local image build. Remove the test image from the worker |
| [Protection](docs/protected-secret.yaml) | Configure DEPLOY_TOKEN and trusted scope before launch | Check permitted delivery. Revoke the test credential |
| [Ansible](v3/acceptance-ansible.yaml) | Supply site.yml, hosts.ini, an image with Ansible and scoped SSH credentials | Check inventory and apply a playbook only to disposable targets. Revert changes there |
| [OpenTofu](v3/acceptance-opentofu.yaml) | Supply infra/, backend, sandbox provider credentials and production environment policy on a test project | Review then apply in one job. Destroy sandbox resources through the same backend |
| [Plan approval](v3/approved-infrastructure-plan.yaml) | Provision managed state, project access and environment approval as described in the file | Inspect the approval summary before applying. Retire the plan and revoke temporary access |

Review runner tags and required module ABI before dispatch. Never give a shared runner unrestricted Docker access for an untrusted repository.
