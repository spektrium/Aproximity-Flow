# Secret leakage report

Lab values are synthetic. This report does not repeat them.

## Real Flow lifecycle

`evidence/real-infisical-e2e.json` records:

- pipeline logs for v1, v2, v3, file delivery, manual job, reconnect, Ansible, OpenTofu, registry, and rotation did not contain the canaries
- `pg_dump` of `flow_e2e` did not contain the Infisical values that the lab never wrote into pipeline YAML, and did not contain the client secret
- server and runner logs did not contain the canaries
- artifact directory scan found 0 hits

The first dump scan also matched comparison strings that the lab itself wrote into pipeline YAML (`manual-new-canary`, `rotated-canary-91aa`, `file-canary-line2`). Those strings are job assertions, not values returned by Infisical. The recorded PASS uses the values that exist only as secrets.

`variables` rows for the six external bindings did not contain the plaintext values.

## Restart

After the Flow Server restart, log read for an attempt with recorded deliveries returned HTTP 500. The response body did not contain a canary. Historical logs of that attempt are unavailable until the process that holds the masks is the one serving the read. Masks are not rebuilt from the database because the values are not stored.

## UI

Browser checks of the provider list, empty list, create form, detail, mapping, network policy, and secret drawer found no client secret and no secret value. API responses exposed `has_credentials` and `has_value`, not the secret.

## Restore

The custom-format dump used for restore did not contain the client secret or the lab secret values listed in the backup scan.
