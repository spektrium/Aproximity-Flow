# Дорожная карта

## Public roadmap

- **Released** · Tagged versions through 0.3.1. See the [changelog](CHANGELOG.md).
- **In development** · 0.3.2 execution diagnostics, storage and public release tooling.
- **Planned** · Policy management, retention and audit improvements. No target dates.
- **Experimental** · Multi-architecture distribution and recovery testing. HA and automatic scaling remain research topics.

## Historical milestones

## 0.3.1 — готовность к эксплуатации

- Сверить первоначальные фазы с кодом и тестами. Закрыть блокирующие дефекты Path Filters, привязки снимка, безопасности и релизной упаковки.
- Прогнать v1/v2/v3, PostgreSQL, браузер, Docker, подпись, пакеты и обновление. Проверить реальные GitHub, Forgejo, Proxmox, S3 и JFrog в пределах доступного стенда.
- Свести документацию и зафиксировать протокол приёмки. Текущий статус и остаток работ отражены в [аудите](docs/audit/release-0.3.1-readiness.md).

## После 0.3.1 — эксплуатация собственных проектов

- Перенести pipeline CloudyConnect с сохранением выбора компонентов, release manifest и поддержки целевых платформ.
- Выполнить реальные циклы OpenTofu/Proxmox/S3, Ansible, Docker и JFrog. Собрать фактические показатели долгих задач, восстановления, сетевых отказов и нагрузки нескольких раннеров.
- Уточнить эксплуатационные ограничения на основе измерений и результатов внешней приёмки.

## Следующий функциональный этап

- Внешние провайдеры секретов и Infisical.
- Группы и статическая матрица с `include`/`exclude` описаны в [ADR 0025](docs/adr/0025-job-groups-and-matrix.md). Динамическая матрица по зарегистрированным окружениям и матрица больше 128 задач остаются следующими.

## Дальнейшее развитие

- Готовность к работе команд, эксплуатационные метрики и усиление безопасности.
- Масштабирование очереди и раннеров, подготовка публичной беты.
