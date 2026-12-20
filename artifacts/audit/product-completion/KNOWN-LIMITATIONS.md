# Known limitations

- Hierarchy remains off unless `AFLOW_HIERARCHY=on` or `aflow.hierarchy=on`. The acceptance matrix passed; default-on still waits for the owner.
- Custom roles still include implicit Viewer read. Removing that requires a compatibility migration.
- `on.pull_request` compiles with a warning and does not start a pipeline.
- Analytics is not in this build.
- Infisical and other external secret providers are not implemented. See the integration plan below.
- Audit retention is not an automatic deletion job. Export is capped at 1000 rows.
- Impact preview returns at most 200 named pairs and a digest for the rest.
- Group variable inheritance is not implemented. Project variables remain the source.
- Started attempts keep their lease. External actions already performed are not rolled back.
- Published releases `v0.3.3`, `v0.3.5`, and `v0.3.6` are not republished by this change.
- Native arm64, public GHCR, systemd, and independent install remain owner acceptance.
- HA, autoscaling, SSO, and a policy-as-code engine are out of scope.

## Infisical integration plan for issue #13

Do not treat this plan as an implemented provider.

1. Keep project secrets encrypted at rest. An external provider supplies values only at attempt issue time.
2. Store provider configuration as organization metadata. Never return secret values through management APIs.
3. Require `secret.manage` to bind a provider path. Require a trusted protected run before issuing the value to a runner.
4. Record audit events for bind, rotate, and failed fetch without the secret value.
5. Fail closed if the provider is unreachable. Do not fall back to an unprotected variable.
6. Revalidate the initiator and operator before issuing the external secret, using the same runtime authorization as local secrets.
7. Implement the provider in a later pull request, after this ACL change is reviewed.
