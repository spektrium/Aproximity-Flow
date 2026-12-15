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
| `make images` локально, soak, JFrog, Proxmox | NOT RUN |

На commit `45408548b12355767abae55b703741386df51d9e` GitHub Actions завершил 9 checks со статусом success. Имена jobs: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `documentation / verify`. Прогоны: [push ci 49536730724](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536730724), [pull request ci 49536765041](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536765041), [documentation 49536765051](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536765051).

Job `images` собирает образы `aflow-ci/server:0.0.0-integration` и `aflow-ci/runner:0.0.0-integration`, затем `scripts/ci/smoke-test.sh images`. Успех этого job означает, что Compose, PostgreSQL TLS, enrollment и доставка артефакта прошли для образов с версией `0.0.0-integration`. Это не образы `0.3.2-rc.1` и не публикация в registry.

Контрольные суммы — `distribution/BUILD.md`.
