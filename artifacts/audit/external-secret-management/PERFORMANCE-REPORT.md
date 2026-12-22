# Performance report

Five ordinary runners, concurrency 20 each, resolved one real Infisical secret per v3 job. The lab project used a verified `refs/heads/main` launch and a relaxed lab secret policy.

| Jobs | Succeeded | Failed | Unfinished | Enqueue seconds | Elapsed seconds | Log leak |
| --- | --- | --- | --- | --- | --- | --- |
| 10 | 10 | 0 | 0 | 0.377 | 14.735 | no |
| 50 | 50 | 0 | 0 | 2.565 | 36.127 | no |
| 100 | 100 | 0 | 0 | 3.888 | 70.567 | no |

Raw result: `evidence/load.json`.

This is a lab measurement on one VM. It is not a capacity guarantee for another host.
