# Architecture

Responsibilities stay in the server:

1. Registry: compiled Infisical adapter only.
2. Configuration: organization-owned `secret_providers`.
3. Authentication: in-memory Universal Auth tokens, keyed by provider ID and configuration revision.
4. References: `variables.source_type = external` without a stored value.
5. Resolution: `ResolveBinding` immediately before secret delivery.
6. Authorization: existing secret policy plus project mappings.
7. Delivery: existing typed runner grant. Provider credentials are not included.
8. Masking: in-memory attempt masks plus existing runner pre-mask.
9. Audit and low-cardinality metrics.

Built-in secrets remain. Pipeline YAML is unchanged.
