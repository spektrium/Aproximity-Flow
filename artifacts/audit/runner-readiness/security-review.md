# Security review

No Critical or High defect was confirmed in the runner changes. Server-side ACL, protection, and secret scope were not weakened.

## Confirmed controls

- TLS verification is not disabled. Missing custom CA against the lab HTTPS proxy returned `server TLS certificate verification failed`.
- Custom CA plus a dummy token reached the API and returned `invalid registration token or runner credential`.
- Invalid enrollment token is rejected. The token is not printed.
- `config show` and doctor JSON mask or omit credentials.
- Registration credentials and runtime credentials stay in the private identity file. Infisical values were absent from runner config after the live job.
- Job containers did not receive `/var/run/docker.sock` on the ordinary runner.
- A second process with the same data directory failed with `runner data directory is locked by another process`.
- Doctor is read-only and does not send a heartbeat.
- Protected execution and runner class remain server decisions. The CLI does not accept name, tags, concurrency, or protection from the operator.

## Residual risks

- The runner process needs Docker daemon access. That access is equivalent to host control.
- `--token` remains available for compatibility.
- Live symlink, archive traversal, and ACL-bypass attempts were not all re-executed as a separate host matrix. Existing integration tests cover protection, fencing, and secret scope; those results belong in the integration evidence.
- `update` installs a local binary only after a matching SHA-256, or a server binary only after a signed manifest and matching digest. It does not call a package manager.
- Root and systemd do not load `./runner.json` from the working directory. A configuration symlink is rejected.
- Infisical Cloud was not run.
- systemd hardening was reviewed in the unit files and exercised in a privileged Ubuntu guest where PID 1 is systemd. Host reboot was not executed.
- A built-in file secret was delivered on a verified Git ref. The value was absent from the job log. A manual launch without a verified ref refused secret delivery.

## Infisical path

Live self-hosted Infisical `v0.167.29` delivered env and file secrets through Flow to a runner job. Logs did not contain the secret values. Runner config did not store those values. The lab required an explicit loopback HTTP policy. That policy is not a production default.
