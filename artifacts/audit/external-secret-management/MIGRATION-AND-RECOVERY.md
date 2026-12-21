# Migration and recovery

Migration `00034_external_secret_providers.sql` adds network policy, providers, mappings, external columns on `variables`, and attempt digests. It does not store secret values or access tokens.

Upgrade from schema 33 is additive. Downgrade is refused when providers or external bindings exist. Restore needs the same `AFLOW_CREDENTIAL_KEY`. Without the key, provider credentials cannot be opened and resolution fails closed.

Infisical data is outside the Flow backup.
