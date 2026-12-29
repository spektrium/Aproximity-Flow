# Приёмка 0.4.7 · NOT READY

База main и v0.4.6 совпали на `509d92c5ac40309e9b902e2cd9f5307204471d31`. Исходный checkout чистый. Выбранный для локальной сборки срез кода — `e703286cce583eb70548bb3b5464e29e07576df0`. HEAD PR и результаты CI относятся к ветке отдельно. Схема PostgreSQL 37, протокол 2, Module ABI 1–3 и YAML v1/v2/v3 сохранены. Миграций нет.

## Происхождение

| Версия | Ревизия | Наблюдение |
|---|---|---|
| 0.4.0 | 3bb374886eb1d9f4c27648dfd98abec5f115348c | DashboardView.vue:30,56,74. Последние шесть зависели от days и организации. График оставался. Только исходники, чистая установка NOT RUN. |
| 0.4.5 | 4f755c05badfeb853d7ee73deaa108ac57ae3d22 | #96 (984bc5f), #97 (squash 4f755c0). Глобальная выдача, очередь задач и права. Только исходники, чистая установка NOT RUN. |
| 0.4.6 | 509d92c | 35 коммитов, включая #98 (9b414a4) и #99 (509d92c). Блобы DashboardView и history.go не менялись после 0.4.5. Чистая установка amd64 из GHCR и локальная сборка проверялись раздельно. |

Релизный release-manifest.json подтверждает stable, commit и схему. Репозиторий образа `ghcr.io/spektrium/aproximity-flow/server`. Индекс `sha256:7f77c19238bfabaab6bf99afb0b96b4d712f15f57121a1370c38e2c5c55890db`, linux/amd64 `sha256:d95fd3f167af6aeb9ad01c2d96647f939d757074577d72645640fd9902eb494d`, linux/arm64 `sha256:295553f6f7a460465f44be8bc979bcfdda92b0c0480986034d8f9ada3f3ac9e9`. На amd64 проверены labels version 0.4.6, revision 509d92c…, source spektrium/Aproximity-Flow. PostgreSQL 18.7 `sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`. Go 1.27.5, Node 24.22.3, Vite 8.4.1, Vitest 5.1.2.

## Дефекты и доказательства

| Приоритет | Источник в 0.4.6 | Как увидеть и проверить |
|---|---|---|
| P1, SVG владельца UNRESOLVED | deploy/server/Dockerfile:59–60 (ec73194), internal/server/handler.go staticHandler.ServeHTTP, AppShell.vue:174, AuthLayout.vue:27 | [GHCR](before.http) отдал канонический SVG по HTTP и HTTPS, 312 байт, sha256 959f470775dcc9ef27206897228975598b8896d3f75a2432d15e59cd5c62f0cd. Chromium decode прошёл на login, странице обзора и при повторном открытии /pipelines?attention=1, natural 150×150. До входа ожидаем 401 /auth/me. Тестовый HTTPS-прокси без переписывания путей, сертификат лабораторный. У владельца не было HAR. |
| P1, доказанный сбой локальной сборки | Та же COPY сохраняет режим исходных файлов web/public через Vite. | При checkout 0600 локальный образ с исходниками 0.4.6 отдаёт [404](local-restricted.http) для SVG и theme-init.js. UID 65532 не читает root:root 0600. В опубликованном amd64 режиме 0644 ошибки нет. Исправлены права директорий и файлов, импорт исходного favicon.svg?inline для двух макетов. CSP, nosniff и статический маршрут сохранены. Проверка — check_web и декодирование в браузере. |
| P1, ложная пустота и KPI | DashboardView.vue:31,82–96 (3275f9c, 6474463, 2ffcddc), api/history.ts:25–45 | 16 запусков старше 30 дней, один успешный. Без days API возвращает 16, с days=7 пустую страницу и active=0. Раньше 500 Attention выглядел как 0, network скрывал историю. Отдельные запросы и состояния проверяет DashboardView.test.ts. |
| P1, архив ошибок | internal/engine/history.go:394–428,487–537 (6474463, 4f755c0) | TestDashboardStreams на history.go из тега через go test -overlay упал на второй ошибке одного потока, total=2 вместо 1. На исправлении проходит. [Контракт](CONTRACT.md) и [матрица](MATRIX.md). |
| P2, компоновка | DashboardView.vue:183–356, main.css:819,1248,1620 (изменения #96) | Восемь строк очереди вне сетки и скрытый график. Теперь до пяти действий справа, последние запуски и постоянная шкала слева. [Снимки](screenshots/manifest.md). |

## Воспроизведение

В корне репозитория с Docker Compose, OpenSSL, jq, Node и Go из CI. Команда ui создаёт временный проект с отдельными volumes и PostgreSQL TLS, получает 0.4.6 по digest, загружает данные через API и ставит контролируемые статусы и даты только в этой БД. Для воспроизведения первой ошибки сборки используйте отдельную копию исходников 0.4.6 с правами 0600 у web/public/*.

```sh
make web-install web-api web-build
git diff --exit-code -- web/src/api/schema.d.ts
AFLOW_REQUIRE_WEB_BUILD=1 go test -count=1 -run '^TestBuiltFrontend$' ./internal/server
go test ./...
go vet ./...
go test -race ./internal/engine ./internal/server
go test -count=1 -timeout 40m -tags=integration ./tests/integration
(cd web && npm run typecheck && npm run lint && npm test && npx playwright install chromium)
bash scripts/github/test.sh
export VERSION=0.4.7-rc.1
docker build -f deploy/server/Dockerfile --build-arg VERSION="$VERSION" --build-arg REVISION="$(git rev-parse HEAD)" -t "aflow-lab/server:$VERSION" .
sh scripts/ci/smoke-test.sh ui aflow-lab
```

Для integration задайте AFLOW_TEST_DATABASE_URL отдельной тестовой БД с правом создания БД. Нужны pg_dump и pg_restore той же версии. Полный браузерный профиль запускается по .github/workflows/ci.yml, job browser. В package.yml оба native job используют проверенный OCI-архив с проверкой индекса и revision. Ошибка возвращается через build в существующий gate релиза. Местный тег образа нужен только для проверки, git tag не создаётся.

## Диагностика у владельца без доступа к данным

Сравните ответы напрямую и через публичный корень. Используйте адрес без префикса пути и без параметров авторизации. В каталоге установленного Compose выполните команды чтения.

```sh
docker compose exec -T server sh -c 'id; echo "$AFLOW_WEB_DIR"; ls -ld /app/web /app/web/favicon.svg /app/web/theme-init.js; sha256sum /app/web/favicon.svg'
docker inspect --format '{{.Image}} {{range .Mounts}}{{.Destination}} {{end}}' "$(docker compose ps -q server)"
curl -fsSI "$ORIGIN/favicon.svg" | grep -Ei '^(HTTP|Content-Type:|Content-Length:|Cache-Control:|Last-Modified:|Content-Security-Policy:|X-Content-Type-Options:)'
curl -fsS "$ORIGIN/favicon.svg" | sha256sum
```

Проверьте, что mount не закрывает /app/web, прокси сохраняет /favicon.svg, нет 30x или HTML. Сравните с чистым профилем после перезагрузки и отключения кеша в DevTools. Не передавайте cookies, HAR с токенами, полный inspect и переменные окружения. Поддержка subpath не заявлена.

## Локальный образ и ограничения

Локальный Docker image ID `sha256:568bb85314092c0c5ff13b21b04e93ed3a6bf397cedd6633fb3b6709d6b11b2f` для amd64, не digest релизного индекса. После установки поверх отдельного Compose 0.4.6 сверены контрольные суммы полных строк по таблицам pipeline_runs (16), job_runs (16), organizations (3 с системной), memberships (3), projects (4), pipeline_snapshots (4). Совпали также после pg_dump и pg_restore в отдельную базу. В этой фикстуре не было содержимого attempts, логов, артефактов, расписаний, зеркал, нестандартных ролей, Infisical и state. Полная репетиция с этими данными и совместимость с уже зарегистрированным раннером 0.4.6 остаются открытыми.

[Файлы до](assets-before) · [после](assets-after) · [HTTP после](after.http) · [Chromium до](before-browser.log) · [после](after-browser.log). Для direct есть 304. В записи HTTPS до обновления условный запрос без даты дал 200 из-за строчного last-modified у прокси. Для сравнения заголовков использовался allowlist. Снимки делались в новом профиле. Сохранение сессии при обновлении отдельно проверяется в dashboard-oci.

## Решение

**NOT READY.** Для приёмки требуются точный релизный OCI-архив обеих архитектур, зелёный CI финального SHA, проверка инсталляции владельца по SVG и визуальный просмотр P2. Native arm64, публикация, живые GitHub и Infisical, 125% browser zoom и эталон с согласованным порогом пиксельного сравнения здесь NOT RUN. Внешние сервисы и данные владельца не изменялись.
