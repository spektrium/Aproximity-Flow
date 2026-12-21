# API contract

Routes are under `/api/v1` and require a session. Mutations require CSRF.

- Organization providers: list, create, get, update, test, rotate, activate, disable, enable, delete.
- Mappings: list, put, delete.
- Project mappings and metadata browse.
- Binding validation. The response is `{valid:true}` and does not include the value.
- Platform network policy and metrics.
- Provider types.

GET responses omit Client Secret, access tokens, and CA PEM. Create and update responses do the same.
