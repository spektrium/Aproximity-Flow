# Provider capability matrix

| Provider | Status | Auth | Read values | Metadata | Version pin in bindings | Write |
|---|---|---|---|---|---|---|
| Built-in Flow | Supported | Local AES-GCM | At attempt issue | Name and policy only | Replace value | Project secret management |
| Infisical Cloud US/EU and self-hosted | Supported | Universal Auth machine identity | At attempt issue | `viewSecretValue=false` | Not wired; latest value | Not used |
| Vault, OpenBao, AWS Secrets Manager | Not implemented | — | — | — | — | — |

Infisical endpoints used: `POST /api/v1/auth/universal-auth/login`, `GET /api/v1/identities/details`, `GET /api/v4/secrets/{name}`, `GET /api/v4/secrets`, `GET /api/v1/projects`, `GET /api/v2/folders`.
