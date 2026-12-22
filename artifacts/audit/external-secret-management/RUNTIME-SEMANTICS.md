# Runtime semantics

Resolution happens in `variables.ForAttempt` after the lease exists and after the variable rows are closed. Provider HTTP calls are outside the PostgreSQL transaction.

A required external secret that cannot be fetched fails the leased attempt through `abandonGrant`, which marks the attempt failed and releases the lease. The user command does not start. An empty string is not substituted.

A new attempt reads the current provider value. A replay of the same attempt compares an HMAC-SHA256 digest stored in `secret_attempt_deliveries`. The key is the credential key. The message binds the attempt id and the alias. A changed value fails closed. Plaintext is not stored for reconnect.

Disabling a provider blocks new resolutions. A value already inside a running process is not revoked. Server restart drops in-memory masks; the runner still masks values it received.

Compile, lint, and the module catalog do not call the provider.
