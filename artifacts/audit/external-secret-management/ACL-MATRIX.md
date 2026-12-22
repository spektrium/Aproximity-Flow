# ACL matrix

| Action | Who |
|---|---|
| Provider list, create, update, delete, test, rotate, mappings | Organization owner or admin |
| Platform network policy and metrics | Platform administrator |
| Project mapping list, browse metadata | `secret.metadata` or `secret.manage` |
| Create or validate an external binding | `secret.manage` |
| Use a secret in a run | Existing execution policy: protected ref, runner, environment, source, and v3 secret scope |
| Read a secret value | Not exposed. Validation discards the value |

New permissions were not added. Existing organization management and secret permissions are reused. Deny-by-default remains: a member without organization management cannot manage providers, and a project reader cannot create bindings.
