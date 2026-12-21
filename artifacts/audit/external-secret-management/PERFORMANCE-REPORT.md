# Performance report

No production performance claim is made.

The token cache refreshes once per provider revision and skips refresh until 60 seconds before expiry. Provider calls use a process-wide limit of 8. Resolution does not scan the whole Infisical project. A short httptest login-and-read completed in the unit test process. Concurrent organizations and a live Infisical rate limit were not measured.
