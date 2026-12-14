# Aproximity Flow 0.3.2 · исходное состояние

Проверка 14 декабря 2026 года, Linux amd64. Ветка `fix/full-system-hardening-0.3.2` создана от [bd938b3b8f8fdfe5640da60eb66994fca4a22715](https://github.com/spektrium/Aproximity-Flow/commit/bd938b3b8f8fdfe5640da60eb66994fca4a22715) после fetch. В исходном рабочем дереве был 5f0bd84. На main новых коммитов поверх #24 при повторной сверке не было. Метка v0.3.1 указывает на `6ca19e538274ddb280cf9970db566e86c6950b68`. Ветка релиза не создавалась.

| Проверка до правок | Статус | Наблюдение |
|---|---|---|
| [ci](https://github.com/spektrium/Aproximity-Flow/actions/runs/49263395774) и [documentation](https://github.com/spektrium/Aproximity-Flow/actions/runs/49263395651) | PASS | Базовый SHA, исторические результаты |
| Go 1.27.4, `go test ./...` | PASS | Включая компилятор и схемы |
| Typecheck, ESLint, Vitest и production build | PASS | 27 тестов в 11 файлах. Чанк входа 542,41 kB, gzip 164,69 kB, предупреждение Vite |
| Chromium против сборки базового SHA | PASS | 5 тестов с зависимостью identity и добавленным сценарием фильтра. 43,5 с. [Светлая](screenshots/before-matrix-light.png) и [тёмная](screenshots/before-matrix-dark-mobile.png) темы |
| PostgreSQL и Docker | FAIL | В начале холодного прогона сорвался interrupted credential bootstrap, сеть v2 не видела локальный Git, общий предел 600 с истёк в PrivateDataBetweenIndependentRunners |
| Проверка зависимостей | FAIL | Пять достижимых предупреждений Go на старых версиях. npm audit без находок |

## Что проверялось повторно

- [#18](https://github.com/spektrium/Aproximity-Flow/pull/18) и ADR 0024. Зависимости объектов от попытки, восстановление версии, совместимость схемы 23, состояние и планы.
- [#19](https://github.com/spektrium/Aproximity-Flow/pull/19). Отдельный портал, стабильный архив и preview. У архива остаётся версия 0.3.1.
- [#20](https://github.com/spektrium/Aproximity-Flow/pull/20), [#21](https://github.com/spektrium/Aproximity-Flow/pull/21). SSH, Ansible, проверки контейнеров, ограничения стенда.
- [#22](https://github.com/spektrium/Aproximity-Flow/pull/22), [#23](https://github.com/spektrium/Aproximity-Flow/pull/23). UID/GID workspace, потеря соединения, темы, компоненты и реальные журналы.
- [#24](https://github.com/spektrium/Aproximity-Flow/pull/24), [Issue 12](https://github.com/spektrium/Aproximity-Flow/issues/12). Статический контракт ADR 0025 заменяет ранний лимит 16 из ADR 0011. [Разбор](ISSUE-12-COVERAGE.md).

Источники ограничений — STATUS, отчёты [Storage](../../../docs/audit/unified-storage-0.3.2.md), [0.3.1](../../../docs/audit/release-0.3.1-readiness.md), [портала](../../../docs/audit/documentation-portal-15.md), старые артефакты аудита. Выносные сервисы, реальная публикация и эксплуатационный restore требуют отдельного доказательства. [Результаты этой ветки](TEST-RESULTS.md).
