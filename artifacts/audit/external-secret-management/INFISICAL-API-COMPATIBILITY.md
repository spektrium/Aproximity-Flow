# Infisical API compatibility

Checked instance: `infisical/infisical:v0.167.29`.

Image digest: `sha256:f734ecff139662a9fe37af530706fda2cbef8510ddd35a360ef427a71385542a`.

Official reference: <https://infisical.com/docs/api-reference/overview/introduction>.

The running instance served its own contract at `GET /api/docs/json` (`openapi: 3.0.3`, info version `0.0.1`). The checks below use that document and real HTTP calls. They are not a substitute for the fake-server unit tests, and the fake-server tests are not a substitute for these calls.

## Endpoints used by the adapter

| Operation | Method and path | Result on v0.167.29 |
| --- | --- | --- |
| Universal Auth login | `POST /api/v1/auth/universal-auth/login` | 200. Body fields `accessToken`, `expiresIn`, `accessTokenMaxTTL`, `tokenType=Bearer`. |
| Identity details | `GET /api/v1/identities/details` | 200. Body contains `identityDetails`. The adapter treats any 200 JSON object as success. |
| Get secret | `GET /api/v4/secrets/{secretName}` | 200. `secret.secretKey`, `secret.secretValue`, `secret.version`, `secret.secretPath` matched the request. Query uses `projectId`, `environment`, `secretPath`, `type=shared`, `viewSecretValue=true`, `expandSecretReferences=false`, `includeImports=false`. |
| List secrets | `GET /api/v4/secrets` | 200. With `viewSecretValue=false` the value field is the placeholder `<hidden-by-infisical>`, and `secretValueHidden` is true. The adapter does not decode `secretValue` on this call. |
| List projects | `GET /api/v1/projects?type=secret-manager` | 200. `projects[].id`, `name`, `slug`, and `environments[].slug` are present. Default slugs on a new project: `dev`, `staging`, `prod`. |
| List folders | `GET /api/v2/folders` | 200. Folder objects have `name` and do not include `relativePath`. The adapter builds the child path from the requested path and the name. |

A missing secret name returned HTTP 404. A project the machine identity cannot access also returned HTTP 404 (`Project with ID ... not found during bot lookup`). The adapter maps 404 to `secret_not_found` and does not return the response body.

## Bootstrap used for the lab

`POST /api/v1/admin/bootstrap` created the first organization. Project creation is `POST /api/v1/projects`. Machine identity creation is `POST /api/v1/identities` with `role=no-access`, then `POST /api/v1/projects/{projectId}/memberships/identities/{identityId}` with the `member` role. Universal Auth attachment is `POST /api/v1/auth/universal-auth/identities/{identityId}`. The client secret is `POST /api/v1/auth/universal-auth/identities/{identityId}/client-secrets`. The client id is on `GET /api/v1/auth/universal-auth/identities/{identityId}` as `identityUniversalAuth.clientId`.

`member` is broader than a read-only secret role. A narrower custom role was not created in this run.

## Encryption key

`ENCRYPTION_KEY` for this image must be a 32-byte key (`openssl rand -base64 32`). A 64-character hex string is rejected during migration: "resolves to 64 bytes, but 32 are required."

## Not verified

Cloud US and Cloud EU were not called. No sanctioned cloud account was available. Pagination of large secret lists, secret version query, and a custom project role were not exercised against this instance.
