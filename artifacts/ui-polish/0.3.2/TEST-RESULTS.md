# Результаты проверок

Исходный commit — `e17264ee351298ffbac7a9d9a6119e87316010a3`. Ветка — `feature/ui-polish-0.3.2`.

| Проверка | Результат |
| --- | --- |
| `go test ./...` и `go vet ./...` | Прошли. |
| TypeScript, ESLint, Vitest | Прошли, включая 22 теста Vitest. |
| Production и preview build | Прошли. Rollup сообщает о размере основного чанка свыше 500 кБ до gzip. |
| Playwright | 21 тест прошёл в общем прогоне. Оставшийся тест журнала прошёл отдельно после уточнения селекторов для очереди уведомлений. |
| Playwright shell V3 и Ansible | Оба теста прошли с PostgreSQL 18, Docker и реальным runner. На обоих сценариях браузер увидел первую строку и догнал пропущенную после разрыва SSE, пока задача была Running. |
| Runner и PostgreSQL | Регрессии проверяют журнал shell hooks, маскирование частей секрета до хранения, сохранение вывода при отмене, чтение истории и повтор последовательности. |
| Responsive | Chromium, EN и RU в обеих темах. Viewports 1920, 1440, 1280, 1024, 768 и 390 px. Мобильный снимок 390×844, основные настольные снимки 1440×900. |
| Accessibility | Клавиатурные сценарии проверяют навигацию, поиск, MultiSelect, вкладки, фокус диалога и drawer, переключение попыток и режим reduced motion. |
| Документация | Прошли Python unit tests, strict MkDocs для архива 0.3.1 и preview, проверка 93 HTML-страниц, YAML-примеров и ссылок. |
| Схема | Миграция не добавлялась. Тестовые PostgreSQL применили схему 29 штатным сервером. |

Проверка всего Go integration suite на Cloud выявила четыре сбоя, которые воспроизводятся на исходном коммите в том же Docker-окружении. `TestDockerFileSecretPreservesBytesForImageUser` и `TestDockerWorkspaceForImageUser` останавливаются при подготовке контейнера для непривилегированного пользователя. `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart` получает отказ от сети контейнера на адресе тестового сервера. `TestTrustedDockerBuildPushAndRun` останавливается на подготовке защищённого Docker build. Целевые регрессии журналов прошли на реальных процессах и отдельных тестовых базах. На GitHub Actions у исходного коммита также падали оба сценария с непривилегированным пользователем. Browser job собирает собственный сервер и запускается независимо от Go integration, поэтому даёт отдельный результат. [CI исходного коммита](https://github.com/spektrium/Aproximity-Flow/actions/runs/48795598810)

[Аудит и снимки](UI-AUDIT.md) · [Воспроизведение streaming](LIVE-LOGS.md)
