# Security report

Covered by automated tests in this revision:

- Client secret and access token are absent from create and test responses.
- External secret values are not stored in `variables.value`.
- Path traversal outside a mapping is rejected.
- URL userinfo, non-HTTP schemes, metadata addresses, and HTTP without platform policy are rejected in unit tests.
- Credentials and tokens stringify as redacted.

Not completed here: DNS rebinding against a live resolver, cross-organization browser IDOR beyond the server 404 for a non-manager, lease expiry during an in-flight provider call, and secret exposure checks in a real browser store. Those remain on the owner checklist. No confirmed P0 was left open in the covered paths. The incomplete live checks keep the security verdict at PARTIAL.
