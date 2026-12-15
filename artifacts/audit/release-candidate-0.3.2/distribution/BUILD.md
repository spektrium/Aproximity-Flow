# Локальная сборка 0.3.2-rc.1

Исходный commit продукта: `ef3f0228f9b2e12977c3e920fcab6665461cd7ed`.
Команда: `make release` с `VERSION=0.3.2-rc.1`, `REVISION=ef3f0228f9b2`, `CHANNEL=testing`, `RELEASE_CHANNEL=testing`, `RELEASE_BASE_URL=https://artifacts.example/flow`.

`https://artifacts.example/flow` — адрес в манифесте для проверки формата. Публикации по этому адресу не было.

Подпись сделана одноразовым ключом Ed25519 в `/tmp/aflow-rc-keys`. Каталог удалён после `make verify-release`. Этот ключ не является ключом выпуска и в репозиторий не входит.

`make verify-release` напечатал `signature ok` и `release verified`. `sha256sum -c` принял пять файлов.

| Артефакт | SHA256 | Размер |
|---|---|---|
| linux/amd64 binary | `755e08142c0c86e5c9b9d09950ac50f48019dd08546d69b2dd0a7d15ecc563f4` | 10317984 |
| linux/amd64 deb | `0d6df1732955a6a9092c748769000d8c9ddc287ade4b181344bed3f36d40ee94` | 3435814 |
| linux/arm64 binary | `2326cf1ffaf34069b0c04da4fa2d5209a4723817e67b3b055edf659cb1f70e55` | 9502880 |
| linux/arm64 deb | `262f0b2ca95d63f54a6a2701ea13f6fc406be03385d7c7741d90bf8f130e8720` | 3070042 |
| sbom | `be15f959dca206423a09adee5200a8ff8f5127cfef8dbbff5049f61bd2a0f5c3` | 163348 |

Манифест: версия `0.3.2-rc.1`, канал `testing`, commit `ef3f0228f9b2`, протокол 1–2, требование `Module ABI: 1-3`. Debian-версия обоих пакетов — `0.3.2~rc.1`.

Отдельно собраны и не включены в манифест, потому что текущий `cmd/release` их не упаковывает:

- `cmd/server` для linux/amd64, `aproximity-server version` напечатал `0.3.2-rc.1`. SHA256 `2133e93a5132d3463adf906a0b601392dc1e566698df2a5b96d50cd0c4d036a2`.
- `cmd/flow` для linux/amd64. SHA256 `1735a0250ce9cbf4875ec47db786fdaa859f5557fc3e2058350ad83c849fb180`.

Локально OCI не собирались: `docker version` в этой среде недоступен. Позже job `images` в GitHub Actions собрал `aflow-ci/server:0.0.0-integration` и `aflow-ci/runner:0.0.0-integration` и прогнал Compose smoke. Эти образы не имеют версии `0.3.2-rc.1` и не публиковались. JFrog не использовался.

## Пакет amd64

Собран пакет v0.3.1 из тега `6ca19e538274ddb280cf9970db566e86c6950b68` командой `make deb` в отдельном worktree.

1. `dpkg -i aproximity-runner_0.3.1_amd64.deb` создал пользователя `aflow` и каталоги. `aproximity-runner version` напечатал `0.3.1`.
2. В `/etc/aflow/runner.json` записан маркер. SHA256 `690f721bcbe24dfb65377fbe624075a744ffb09af06042b3346ad9e52f505c7b`.
3. `dpkg -i aproximity-runner_0.3.2-rc.1_amd64.deb` обновил пакет с `0.3.1` на `0.3.2~rc.1`. Версия бинарника стала `0.3.2-rc.1`. SHA256 маркера не изменился.
4. `dpkg -r` удалил бинарник и сохранил `/etc/aflow/runner.json` и `/var/lib/aflow`.
5. `dpkg -P` при отсутствии `execution.json` удалил маркер, `/var/lib/aflow` и пользователя `aflow`.

Unit `aproximity-runner.service` в пакете есть. `systemctl` в этой среде не работает: PID 1 не systemd. Запуск службы, enrollment и повторный старт службы не проверялись.

Пакет arm64 прочитан через `dpkg-deb -I`. Установка arm64 на этой машине невозможна. Бинарник опознан как ELF aarch64 и не запускался.

Каталог `dist/release` не коммитится.
