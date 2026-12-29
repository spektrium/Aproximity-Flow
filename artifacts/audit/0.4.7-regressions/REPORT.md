# Приёмка 0.4.7 · NOT READY

База main и v0.4.6 совпали на `509d92c5ac40309e9b902e2cd9f5307204471d31`. Исходный checkout чистый. Выбранный для локальной сборки срез кода — `7438a6ae841e7192df1b98c228f26d8187dd21d3`. HEAD PR и результаты CI относятся к ветке отдельно. Схема PostgreSQL 37, протокол 2, Module ABI 1–3 и YAML v1/v2/v3 сохранены. Миграций нет.

## Происхождение

| Версия | Ревизия | Наблюдение |
|---|---|---|
| 0.4.0 | 3bb374886eb1d9f4c27648dfd98abec5f115348c | DashboardView.vue:30,56,74. Последние шесть зависели от days и организации. График оставался. Отдельная чистая БД, [HTTP 200 и тот же SVG](historical.http). |
| 0.4.5 | 4f755c05badfeb853d7ee73deaa108ac57ae3d22 | #96 (984bc5f), #97 (squash 4f755c0). Глобальная выдача, очередь задач и права. Отдельная чистая БД, [HTTP 200 и тот же SVG](historical.http). |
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
export VERSION=0.4.7-rc.2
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

Локальный Docker image ID `sha256:210869e50a295ec91a2a2abf20586ecdc9c3550c344d08ba413572a46e76c953` для amd64, не digest релизного индекса. После установки поверх отдельного Compose 0.4.6 сверены контрольные суммы полных строк по таблицам pipeline_runs (16), job_runs (16), organizations (3 с системной), memberships (3), projects (4), pipeline_snapshots (4). Совпали также после pg_dump и pg_restore в отдельную базу. В этой фикстуре не было содержимого attempts, логов, артефактов, расписаний, зеркал, нестандартных ролей, Infisical и state. Для данных с реальным исполнением проведена вторая репетиция.

### Обновление с действующим раннером

На отдельном Compose с сервером и раннером 0.4.6 (revision 509d92c, индекс runner sha256:a4b3db297c0bcc9a8bd95eb9a28f942ddbb5a4a1abd0cf8fdf8421b3f1a1cc34) выполнен сценарий регистрации и артефакта из scripts/ci/smoke-test.sh, с добавленной строкой вывода. Перед заменой сервера сохранены pg_dump и контрольные суммы. При замене изменился случайно назначенный внешний порт loopback, первый запрос на прежний порт не подключился. После чтения актуального порта из Compose тот же cookie и прежний артефакт работали. Контейнер раннера не пересоздавался, RestartCount=0. Внутренний адрес сервера не менялся. После обновления до 7438a6a существующий раннер выполнил ещё один явно запрошенный запуск. Перед ним старый запуск имел ровно одну попытку. После него стало две попытки на два запуска, два артефакта и два фрагмента логов. Восстановление дампа в отдельную БД совпало с исходными строками. Проверено чтение прежнего файла из сохранённого тома. Восстановление самих файлов из бэкапа тома не проверено.

[Сопоставление строк обеих репетиций](upgrade.tsv). Контрольный отпечаток отсортированных хешей строк использовался только для проверки равенства в лаборатории. Полная репетиция с расписаниями, зеркалами и primary bindings, нестандартными ролями, Infisical и состояниями инфраструктуры остаётся открытой.

[Файлы до](assets-before) · [после](assets-after) · [HTTP после](after.http) · [Chromium до](before-browser.log) · [после](after-browser.log). Для direct есть 304. В записи HTTPS до обновления условный запрос без даты дал 200 из-за строчного last-modified у прокси. Для сравнения заголовков использовался allowlist. Снимки делались в новом профиле. Сохранение сессии при обновлении отдельно проверяется в dashboard-oci.

## Проверки и первые ошибки

Ревизия приложения 7438a6a. Ветка и результаты последующих коммитов с тестами и материалами проверки — [PR #102](https://github.com/spektrium/Aproximity-Flow/pull/102). SHA итогового коммита и статус проверок надо сопоставлять с head PR. Сборка по SHA до внесения отчёта не доказывает совпадения релизного архива.

| Проверка | Результат и граница вывода |
|---|---|
| go test ./... | PASS, 29 пакетов и 8 без тестов. Сначала FAIL в TestValidatePrivateKeyFileFailsFast при umask 077. Повтор при umask 022, проверка режима файла осталась прежней. |
| go vet ./..., race engine/server | PASS, оба пакета под race. |
| web-api, проверка diff, npm ci, typecheck, lint, Vitest, build, обязательный TestBuiltFrontend | PASS, 123 Vitest, включая 11 новых. Lint без ошибок, 17 прежних предупреждений. Прогон до финальной правки селектора. Для неё повторная сборка и [CI web](https://github.com/spektrium/Aproximity-Flow/actions/runs/52621152257/job/162835889644) прошли. |
| Полный локальный integration | FAIL на промежуточном срезе, 116 PASS / 9 FAIL / 4 SKIP верхнего уровня. Ещё 6 пропущенных подслучаев CLI Terraform/OpenTofu. Без настроенных Ansible, S3 и soak соответствующие тесты NOT RUN. TestOpenTofuLocalStatePlanAndApply в Docker прошёл. |
| Выборочные повторы | PASS 6/6 для DashboardStreams, DashboardIdentityAndRetry, DashboardVisibility, WorkspaceHistory, AccessibleHistoryIsGloballyChronological, AttentionApprovalUsesRealCapability. Список проверяет в том числе сравнение с GetRun, глобальный порядок и отзыв доступа. |
| Git и секреты | PASS TestGitTalksToLocalGiteaAndForgejo, TestGitDefinitionLaunchUsesTheCommit, TestGitHubHTTPProbeUsesGitHubAPI с тестовым HTTP-сервером, TestExternalSecretProviderLifecycle, ACL и проверки отзыва внешних секретов. Живые GitHub и Infisical NOT RUN. |
| Playwright общего профиля | Первый прогон 7 PASS, 1 FAIL, 38 NOT RUN. В момент GET /runners/new получен 404 при одновременной пересборке web/dist. На отдельной копии dist все 4 identity прошли. При повторном старте Vite остался lock завершённого процесса. В отдельном запуске preview обнаружена гонка в compiler.spec.ts, ожидание ссылки началось до отображения редактора. Теперь тест дожидается редактора или ссылки без увеличения тайм-аута. |
| Playwright dashboard-oci | PASS 6/6 локально и в [CI images](https://github.com/spektrium/Aproximity-Flow/actions/runs/52621152257/job/162835889841) для b9aebaa. На старте было превышение 60 с в длинном тесте. Этапы разделены с общей вкладкой. Затем FAIL на style-src, после исправления один FAIL при перегрузке локальной БД, запросы проектов заняли до 11 с. Повтор прошёл без изменения тайм-аутов. |
| Упаковка | PASS scripts/github/test.sh на временных фикстурах, workflow_graph.py, smoke Compose в images на b9aebaa. Проверка публикации использовала тестовый реестр. Настоящая публикация и проверка native на релизном архиве NOT RUN. |

Пять из девяти ошибок integration вызваны отсутствием pg_dump в PATH первого процесса. После подключения утилит PostgreSQL 18.7 отдельно прошли TestRestoreLocalInstallation, TestProjectSourceRoundTrip и TestSchema31UpgradeAndHierarchyRestore. Остальные два случая — TestRestorePrivateDataBeforeManualConsumer и TestUpgradeFromV031TagKeepsHistory. Четыре ошибки с Docker — ожидание MatrixDemoRunner и RunnerProcessRecoversDockerWithoutRepeatingCommand, недоступный адрес хоста в PipelineV2RunsCheckoutNetworkArtifactsAndRestart и сбой сборки TrustedDockerBuildPushAndRun. Повтор PipelineV2 с адресом хоста прошёл сетевую пробу, затем прервался при подготовке контейнера. Для следующего повтора использован AFLOW_TEST_DOCKER_HOST с доступным из Docker адресом и AFLOW_CHECKOUT_IMAGE на Alpine 3.22 с установленным Git.

[Первый общий браузерный CI с новой проверкой контейнера](https://github.com/spektrium/Aproximity-Flow/actions/runs/52621152257/job/162836455061) на b9aebaa дал 47 PASS и 1 FAIL. В redesign.spec.ts ожидалась строка таблицы в обновлённом списке. Проверка теперь находит ссылку по названию проекта, сверяет Queued и точный URL с обоими ID. Сценарии клавиатуры, графа, тем и панелей оставлены. Итоговые проверки PR см. во вкладке [Checks](https://github.com/spektrium/Aproximity-Flow/pull/102/checks).

### Почему прежняя проверка пропустила дефекты

Три одинаковые карточки, ответ 200 на days=30 и заголовок Recent runs не проверяли наличие строк и точные числа. TestBuiltFrontend мог пропускаться без dist. Smoke открывал первый JS. В новой проверке сравниваются все файлы и MIME, проверяются декодирование знака, старая история, вся первая восьмёрка по ID, очередь и ссылки, смена периода, сессия, активный запуск и отдельный пользователь без доступа. Контрольный прогон через HTTPS выявил запрещённый встроенный CSS из Reka SelectViewport. Хеш sha256-60LHlRjW/B3CtzIoE/Lf1/NEDvko9efWMFaGVhHu/cs= совпал с текстом вставленного style. Для AppSelect в режиме popper заменён только контейнер прокрутки, стили перенесены в main.css. Политика CSP сохранена.

### Ограничения семантики

Неоднозначный legacy Git и rerun без доказуемой связи с определением остаются отдельными. Это может сохранить лишнюю ошибку. Очередь считает отдельные элементы, связанные задачи соседствуют внутри приоритета. Нет отдельного сворачивания группы по запуску, полной расшифровки причин блокировки manual или отдельной метки неоднозначного legacy. Can_act служит подсказкой. Окончательные разрешения, квота согласований, актуальность плана и fencing перепроверяются при действии. Для новых правил выборки потребуется поддерживать соответствие SQL и проверок движка.

## Решение

**NOT READY.** Для приёмки требуются точный релизный OCI-архив обеих архитектур, зелёный CI финального SHA, проверка инсталляции владельца по SVG и визуальный просмотр P2. Native arm64, публикация, живые GitHub и Infisical, 125% browser zoom и эталон с согласованным порогом пиксельного сравнения здесь NOT RUN. Внешние сервисы и данные владельца не изменялись.
