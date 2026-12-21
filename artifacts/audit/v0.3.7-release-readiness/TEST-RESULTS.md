# Протокол проверок

База `21bfb9cb81f6fcf7fe172769a87f40a8d698d94f`. Локально Linux amd64, Go 1.27.5, Node 24.22.3, Docker 29.9.2, PostgreSQL 18.7, Chromium, 2 CPU и 8 GiB. Секунды округлены по журналам процессов. 0 означает менее секунды. Если указано PASS без числа, единица учёта — выход команды 0. Время CI рассчитано по первому и последнему timestamp лога, без очереди.

## Контрольный CI кода поставки

HEAD `ee6bc88658c82f574dc6312f87ade2e8400fbbaa`, checkout `7169c913881af14631c9a7ed2fda57ad632e3998`, 13 success, 0 failed, 0 skipped jobs. Ubuntu GitHub-hosted. Команды заданы в [ci.yml](../../../.github/workflows/ci.yml), [docs.yml](../../../.github/workflows/docs.yml), [package.yml](../../../.github/workflows/package.yml). Отдельные шаги publish и Pages неприменимы для PR. Переменные S3 и soak в обычном CI отсутствуют. Полное локальное покрытие этих групп приведено ниже. Последний commit отчёта имеет другой SHA. Для него точный итог записывается в [PR #86](https://github.com/spektrium/Aproximity-Flow/pull/86) после Actions.

Задание и лог | Секунды | Итог
---|---:|---
[security](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156410963901) | 29 | success
[images](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156410964069) | 97 | success
[web](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156410964086) | 38 | success
[go](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156410964120) | 554 | success
[workflows](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156410964153) | 42 | success
[browser](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790419/job/156411243478) | 261 | success
[verify](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156410964747) | 101 | success
[rehearsal / build](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156411594687) | 397 | success
[stable-rehearsal / build](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156411594786) | 419 | success
[rehearsal / native (arm64, ubuntu-24.04-arm)](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156413849881) | 72 | success
[rehearsal / native (amd64, ubuntu-24.04)](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156413849976) | 68 | success
[stable-rehearsal / native (amd64, ubuntu-24.04)](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156413973457) | 67 | success
[stable-rehearsal / native (arm64, ubuntu-24.04-arm)](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/job/156413973467) | 64 | success

## Локальный прогон

`c9e30431f3663e2c1479d09417b59e15805be1c7` включает дополнительные проверки восстановления private data и CSV между страницами. Продакшен-код совпадает с ee6bc88. Для полной интеграции использованы изолированные PG, S3-compatible VersityGW с TLS, CA и bucket через AFLOW_TEST_S3_*, подготовленные Ansible image и Alpine с Git, reachable Docker host, Terraform и OpenTofu в PATH. Доступ к БД через AFLOW_TEST_DATABASE_URL. Для checkout адрес локального Git добавлен к NO_PROXY контейнера без изменения прокси для других узлов.

Команда | Секунды | Итог
---|---:|---
`AFLOW_SOAK_RUNNERS=3 AFLOW_SOAK_RUNS=10 go test -count=1 -timeout 40m -v -tags=integration ./tests/integration` | 507.701 | 99 верхнего уровня, 132 с под-тестами, 0 fail, 0 skip. [Поимённо](integration.tsv)
`GOMAXPROCS=2 go test -race ./internal/engine ./internal/agent ./internal/identity ./internal/platform/health` | 40 | 4 пакета PASS
`git ls-files -z '*.go'` через xargs -0 gofmt -l | 0 | список пуст
`go test -count=1 ./...` | 7 | PASS
`go vet ./...` и `go vet -tags=integration ./tests/integration` | 0 и 5 | PASS
`sh scripts/ci/validate-config.sh compose` | 1 | PASS
`actionlint` и `shellcheck -S warning scripts/github/*.sh` | 0 и 1 | PASS
`DOCS_WORK_DIR="$(mktemp -d)" sh scripts/docs/check.sh` | 3 | PASS, 96 HTML, ссылки и якоря, проверка публичного текста. Включает последующую правку пояснения scope
`bash scripts/github/test.sh` | 30 | PASS, дерево ee6bc88, локальные policy fixtures
`sh scripts/licenses/check.sh` | <1 | PASS, AGPL-3.0-only, дерево ee6bc88

## Web, документация и диагностика

Версия кода UI `6b2f053034cbc9d7e50327975c96695fe5fa6c44`. `f1038eb54c85fa25e4e7f3ecc7f92a7bde4f9277` добавил сгенерированные страницы. Часть работ выполнялась во время коммита справочников. Указаны соответствующие исходники, без приписывания результата следующим ревизиям.

Команда | Секунды | Итог
---|---:|---
web, `npm ci --prefer-offline`, `npm run typecheck`, `npm run lint` | 8, 16, 7 | PASS
web, `npm run generate:api`, `git diff --exit-code src/api/schema.d.ts` | 1, 0 | PASS
web, `npm test` | 59 | 59 passed в 15 файлах
web, `npm run build` и `npm run build:preview` | 36, 25 | PASS
web, `npm audit --audit-level=high` | 1 | 0 уязвимостей
`make build VERSION=0.3.7-rc.1 CHANNEL=testing` | 85 | PASS, readyz revision 6b2f053034cb
web, `node_modules/.bin/playwright test --workers=2` | 353 | 36 passed, 0 failed, 0 skipped. Отдельный каталог для снимков
`sh scripts/ci/validate-config.sh source` | 2 | PASS
`python -m unittest discover -s scripts/docs -p 'test_*.py'` | 1 | 6 passed
`sh scripts/docs/backfill-released.sh` | 77 | PASS
`govulncheck ./...` | 13 | PASS
`gitleaks git --redact --log-opts=--all` в v8.30.0 | 5 | PASS на исходной истории, повтор в security job
Архивы тегов и процессы migrate | 33 | [6 из 6](MIGRATION-AND-RECOVERY.md)

## Промежуточные ошибки и повторы

- На c25720d20b56aeedeaf14b67aad3fe54f8a8b327 typecheck 8 с и build 7 с остановились из-за неподдерживаемого Promise.withResolvers в тесте. После исправления прошли. В первом CI на 6b2f053, merge 62f4cbf3b12bd66e93bb826000ac36cb95853c61, verify остановился на устаревших справочниках. Новый push отменил незавершённые jobs. После регенерации f1038eb, merge 80e0e517323ef8088d27525cbc41368f1858d96b, прошли [CI](https://github.com/spektrium/Aproximity-Flow/actions/runs/50687635980) и [обе сборки](https://github.com/spektrium/Aproximity-Flow/actions/runs/50687635942).
- Первая локальная интеграция на промежуточном дереве, 655.467 с, 92 PASS и 4 FAIL. TestHierarchyUpgrade требовал старую границу Down, два теста checkout не достигали fixture в локальной сети, восстановление раннера не дождалось succeeded. Во втором наборе 698.282 с остался один FAIL v2 из-за прокси. Отдельный v2 после исправления адреса и локального NO_PROXY прошёл за 17.52 с. Итоговый чистый прогон выше включает все четыре сценария.
- Первый запуск браузерного стенда 1 с остановился до тестов из-за несовместимой libpq локального psql. Использован клиент PostgreSQL 18 в контейнере. Повтор прошёл. Policy suite один раз упал через 17 с из-за раннего выхода тестовой команды login. Исправлен ввод, повторы 36 и 30 с успешны. Повторная сборка портала отказалась использовать непустую staging-директорию. Новый временный каталог прошёл за 3 с.
- Полноценная публикация, anonymous GHCR, публичная установка, Pages deploy и исторический публичный DEB upgrade пропущены по причинам, указанным в [ограничениях](KNOWN-LIMITATIONS.md).
