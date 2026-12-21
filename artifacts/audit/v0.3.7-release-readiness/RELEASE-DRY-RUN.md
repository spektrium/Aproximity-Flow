# Сборки без публикации

[Проверки CI](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419) и [сборки и установка](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445) относятся к HEAD ee6bc88658c82f574dc6312f87ade2e8400fbbaa и merge 7169c913881af14631c9a7ed2fda57ad632e3998. Полный список с SHA-256 каждого файла и OCI digest находится в [инвентаре](RELEASE-INVENTORY.md). Все 13 jobs успешно завершены. Просмотрены исходные логи с checkout merge и маркерами зарегистрированной службы.

Версия | Канал | Сборка | Native amd64 | Native arm64
---|---|---|---|---
0.3.7-rc.1 | testing | 397 с | 68 с | 72 с
0.3.7 | stable | 419 с | 67 с | 64 с

## Что проверено

1. PR вызывает документацию и две изолированные сборки package.yml с разными именами артефактов. Buildx экспортирует OCI archives для server, runner и docs без push. Проверяются labels, версия, revision, лицензия, обе платформы, SBOM и build provenance в OCI. QEMU отдельно запускает arm64 smoke. Генерируются CLI и runner tar, DEB, исходники, docs, notices, Compose, env, checksums, manifest и release notes. `build-statement.json` не подписан.
2. Задания native скачали verified-release на чистые Ubuntu 24.04 amd64 и arm64. Продукт установлен из распакованных файлов. В checkout взяты скрипты приёмки. Skopeo сверяет индекс, локальный Docker получает нужную платформу из архива. Проверены версия CLI, docs health, PostgreSQL с TLS, файлы frontend, bootstrap и login, проект, Docker runner, pipeline и download артефакта. После restart сервера выполняется ещё один pipeline. Затем Docker runner остановлен, установленный DEB runner регистрируется через stdin, проходит start/restart, выполняет реальное задание и останавливается. Remove/purge проверяют сохранение незавершённого состояния. Тестовая VM одноразовая.
3. Исторического публичного DEB для обновления в этот прогон не передавали. Отдельный smoke использует пакет с более низкой тестовой версией. Это проверка сохранности identity при обновлении пакета, без заявления о совместимости со всеми прежними сборками.

## Воспроизведение native

В выделенной чистой VM с Docker Compose, dpkg, systemd, Skopeo, jq и sudo распаковать verified-release в пустой каталог. Из него вызвать `GITHUB_SHA=<проверенный-merge-SHA> VERSION=0.3.7 bash /path/to/scripts/github/native-acceptance.sh amd64`. Для arm64 передать arm64 на нативном хосте. Для RC изменить VERSION. Скрипт устанавливает и удаляет DEB, запускает Docker и оставляет проверку purge в логе. Не запускать на пользовательском хосте.

## Публикация

`workflow_dispatch` остаётся build only. Только push нового тега в upstream ведёт через validate, checks, docs, build, gate, draft, загрузку, versioned indexes, attestations, проверку provenance и SPDX, анонимное чтение config и layers, undraft и promotion. Перед записью сверяются тег и SHA. В policy-тестах покрыты неполные и новые старшие версии, повтор, конфликт, неполадки API, отсутствие blob и attestation, RC и beta. Локальные подмены gh/skopeo ограничены policy-тестами. Проверка живой публикации не запускалась.

Сериализация promotion общая для версий. GitHub может заменить ожидающий запуск при накоплении очереди. Следить за отменёнными jobs. Между Releases и GHCR нет транзакции. До undraft ошибка должна оставлять черновик, после undraft возможен частично обновлённый набор aliases. Продолжать с тем же verified-release и тем же SHA, повторно сверяя все версии. Не перезаписывать существующий digest.
