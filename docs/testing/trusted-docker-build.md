# Trusted Docker build

`TestTrustedDockerBuildPushAndRun` performs this sequence on a Docker daemon. It is not a check of CLI arguments. The job checks out a temporary git repository over HTTP, builds the Dockerfile, pushes to a registry started for the test, and the test pulls that tag and runs it. An ordinary runner with a fresh heartbeat gets no grant. Cleanup removes the registry container, its network, and the pushed tag. It does not run `docker system prune`.

The test needs `docker info` to succeed and the daemon socket to be usable by the test user. The runner process is started with `AFLOW_TRUSTED_DOCKER=true` and `AFLOW_DOCKER_SOCKET=/var/run/docker.sock`.

## What must be true before the build

- PostgreSQL is reachable and migrations through `00014_trust_and_snapshots.sql` are applied.
- The runner process is registered as protected, with tags `linux` and `trusted-docker`.
- That process has `AFLOW_TRUSTED_DOCKER=true` and `AFLOW_DOCKER_SOCKET` set to the daemon socket. `deploy/runner/compose.trusted.yaml` is the explicit form. The ordinary `deploy/runner/compose.yaml` must not receive the socket.
- An organization owner has set the repository protected refs to the exact ref under test, for example `refs/heads/main`. A manual HTTP run is protected only when that owner asks for the ref and the Git host resolves it. The in-process harness in this test still passes `Protected` directly and does not call Git.
- A second runner, not protected and without `trusted-docker`, is enrolled. It must not acquire the job.

## Isolated registry

```sh
docker network create aflow-accept
docker run -d --name aflow-accept-registry --network aflow-accept -p 127.0.0.1:5000:5000 registry:2
```

The registry container is only for this run. Do not run `docker system prune`.

## Repository

Create a temporary git repository whose `Dockerfile` is:

```dockerfile
FROM alpine:3.22
CMD ["echo", "aflow-accept-ok"]
```

Commit it and push the commit to the linked repository on the protected ref. The webhook must be the signed provider delivery. The stored repository URL is the clone URL already saved for the project, not a URL supplied in the payload.

## Pipeline

```yaml
version: 2
on:
  push:
    branches: [main]
jobs:
  image:
    image: docker:27-cli
    runner:
      tags: [linux, docker-socket]
    run: |
      docker build -t 127.0.0.1:5000/aflow-accept:probe .
      docker push 127.0.0.1:5000/aflow-accept:probe
```

The tag `docker-socket` is a request. The grant is expected to set `use_docker` only for the protected runner. The ordinary runner's acquire must return no grant.

## Check

After the job succeeds:

```sh
docker pull 127.0.0.1:5000/aflow-accept:probe
docker run --rm 127.0.0.1:5000/aflow-accept:probe
```

The command must print `aflow-accept-ok`.

## Cleanup

Remove only the resources this run created:

```sh
docker rm -f aflow-accept-registry
docker network rm aflow-accept
docker image rm 127.0.0.1:5000/aflow-accept:probe registry:2 alpine:3.22
```

Also remove the job container and volume labeled for that attempt if the runner left them. Do not prune the rest of the daemon.

## Process recovery on the same daemon

These tests call the daemon. A passing run shows the command was not started twice and a lost Finish response did not create a second attempt. It does not claim exactly-once for an effect that left the machine before the process died. A result that cannot be established stays `lost` or `unknown`.

- `TestRunnerEnrollsAndRunsAContainer`
- `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart`
- `TestRunnerProcessRecoversDockerWithoutRepeatingCommand`
- `TestServerProcessRestartPreservesRunningDockerAttempt`
- `TestGitTalksToLocalGiteaAndForgejo`

`TestRunnerProcessRecoversDockerWithoutRepeatingCommand` kills the runner process during the command, drops the start, log, and finish responses, rejects one renewal, and starts the process again. One container start and one side effect remain.

Not run as a separate live process: cancel while that process is reattaching, and a kill in the middle of the runner's artifact byte upload. Lease expiry that ends in `unknown` is covered by `TestHeartbeatExpiryDoesNotReleaseLeaseAndCancelStaysUncertain` without a container. The live recovery test reconnects before the attempt is lost.
