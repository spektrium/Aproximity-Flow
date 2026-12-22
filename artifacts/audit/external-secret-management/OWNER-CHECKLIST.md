# Owner checklist

1. Review ADR 0030 and the threat model.
2. Apply schema 35 on a copy and confirm built-in secrets still issue. Schema 35 adds the network-policy revision.
3. Create a self-hosted Infisical machine identity with read-only access.
4. Set platform network policy before pointing Flow at a private address.
5. Create a provider, test the connection, map one project path, and add an alias.
6. Run a protected and an unprotected pipeline. Confirm the unprotected run does not receive a protected secret.
7. Rotate the client secret and confirm a failed probe keeps the previous credential.
8. Disable the provider and confirm a new attempt fails closed.
9. Confirm backups of Flow do not contain Infisical values and that Infisical itself is backed up.
10. Do not tag or publish a release from this branch.
