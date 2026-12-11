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

Первый прогон GitHub Actions на этой ветке воспроизвёл два сбоя исходного коммита: `TestDockerFileSecretPreservesBytesForImageUser` и `TestDockerWorkspaceForImageUser`. Исправление из [PR #22](https://github.com/spektrium/Aproximity-Flow/pull/22) оставляет `CAP_CHOWN` только helper подготовки volume. Чтение и запись выполняются от владельца workspace без дополнительных capabilities. Оба теста прошли локально после исправления.

Первый общий прогон на Cloud также воспроизвёл на исходном коммите отказ сетевого подключения в `TestPipelineV2RunsCheckoutNetworkArtifactsAndRestart` и ошибку подготовки в `TestTrustedDockerBuildPushAndRun`. Browser job собирает собственный сервер и выполняется независимо от Go integration. [CI исходного коммита](https://github.com/spektrium/Aproximity-Flow/actions/runs/48795598810)

[Аудит и снимки](UI-AUDIT.md) · [Воспроизведение streaming](LIVE-LOGS.md)
