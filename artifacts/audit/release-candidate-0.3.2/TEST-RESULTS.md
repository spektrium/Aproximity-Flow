# Результаты проверок

Среда: PostgreSQL 16.16, Go 1.27.5, dpkg. Docker нет. systemd как PID 1 нет.

| Команда | Результат |
|---|---|
| `go test -tags integration -count=1 -run 'TestUpgradeFromV031TagKeepsHistory\|TestStorageUpgradeFromSchema23KeepsLegacyCache' ./tests/integration/` | PASS, 0.947s |
| `go test -count=1 ./internal/release/` | PASS |
| `make release` для `0.3.2-rc.1` / `ef3f0228f9b2` | PASS, пять файлов |
| `make verify-release` с одноразовым публичным ключом | `signature ok`, `release verified` |
| `dpkg -i` v0.3.1, затем `0.3.2~rc.1`, `dpkg -r`, `dpkg -P` | PASS на amd64 |
| `aproximity-server version` | `0.3.2-rc.1` |
| `make images`, Playwright, soak, JFrog, Proxmox | NOT RUN |

Полный `go test ./...`, frontend и GitHub Actions на ветке `release/0.3.2-rc.1` к моменту этой записи ещё не запускались. Их результат появится в checks PR.

Контрольные суммы — `distribution/BUILD.md`.
