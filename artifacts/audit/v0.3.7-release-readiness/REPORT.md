# Aproximity Flow 0.3.7 · решение о выпуске

**Допустить к ревью кандидата. Публичная установка пока не подтверждена.** [PR #86](https://github.com/spektrium/Aproximity-Flow/pull/86) из release/v0.3.7-hardening. База main после #85 — `21bfb9cb81f6fcf7fe172769a87f40a8d698d94f`. Новый тег, публикация, merge и изменения настроек не выполнялись.

Код поставки ee6bc88 прошёл 13 jobs на merge 7169c91. На c9e3043 с двумя дополнительными интеграционными тестами локально прошли 99 тестов верхнего уровня и race четырёх пакетов. Финальные HEAD и merge и их собственные результаты фиксируются в теле PR, поскольку добавление отчёта меняет SHA. Вердикты описывают предел испытанных сценариев. Нерешённых подтверждённых P0/P1, утечки значений секретов или потери пользовательских данных в проверенной области не обнаружено.

Направление | Вердикт | Основание
---|---|---
Product completeness | PARTIAL | [Матрица](FEATURE-MATRIX.md). Остаются compile only и ограничения runtime
ACL | PARTIAL | [Акторы и границы](ACL-MATRIX.md). 26 грантов и отзыв, матрица UI/HTTP неполная
Runtime | PARTIAL | [Нагрузки и сбои](RUNTIME-ACCEPTANCE.md). Не все виды аварий и внешних интеграций
Data integrity | PARTIAL | CAS, immutable, сохранённый аудит и план. Нет полного испытания disk full и внешнего отказа
UI | PARTIAL | [36 Playwright и 8 снимков](UI-AUDIT.md). Нет полного покрытия accessibility
Security | PARTIAL | [Сканирование](SECURITY-REPORT.md). Не приняты внешние trust boundaries и live provenance
Upgrade | READY | Сервер и PostgreSQL в проверенном диапазоне до схемы 33. Для публичного DEB upgrade доказательства нет
Disaster recovery | PARTIAL | [Восстановление](MIGRATION-AND-RECOVERY.md) локальной БД, ключа, состояния, private data, артефактов и запуска. Нет комплексного внешнего восстановления
Release build | READY | [Обе сборки](RELEASE-DRY-RUN.md) и [инвентарь](RELEASE-INVENTORY.md), включая нативные amd64 и arm64
Live publication | NOT RUN | Нужен новый тег на проверенном main по решению владельца
Public installation | BLOCKED | Нужны публичные assets и успешное анонимное чтение GHCR

[Существенные находки](FINDINGS.md) · [Команды и результаты](TEST-RESULTS.md) · [Производительность](PERFORMANCE.md) · [Ограничения](KNOWN-LIMITATIONS.md)

Перед обновлением необходима согласованная резервная копия. Схема 33 не поддерживает downgrade. Иерархия остаётся выключенной. Обновить производные образы с учётом Alpine 3.25. Сохранена AGPL-3.0-only.

[Действия владельца](OWNER-CHECKLIST.md) · [Публичная приёмка](POST-RELEASE-ACCEPTANCE.md)
