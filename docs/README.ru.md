# Aproximity Flow

Самостоятельная CI/CD-платформа с отдельными Docker-раннерами. Сервер хранит очередь в PostgreSQL, принимает события Git и показывает журнал, граф задач и согласования в браузере.

Последний опубликованный стабильный выпуск — [v0.4.5](https://github.com/spektrium/Aproximity-Flow/releases/tag/v0.4.5). Эта ветка готовит 0.4.6 и требует схему PostgreSQL 36. Тег, черновик релиза или репетиция сборки сами по себе не подтверждают поставку. Ставьте опубликованную версию по точному тегу или digest из `release-manifest.json`. Тег `latest` не является рабочей установкой. Публичный манифест GitHub не заменяет подписанный частный канал Distribution. Для знакомства используйте изолированный стенд. Проект в активной разработке и не заявлен как готовый к production. Лицензия: [AGPL-3.0-only](../LICENSE). Изменённая сетевая версия должна предлагать пользователям соответствующий исходный код. Название и знак оформления описаны в [TRADEMARKS.md](../TRADEMARKS.md).

[Первый запуск](portal/quickstart.md) · [Обзор экранов](portal/tour.md) · [Установка из релиза](installation/public.md) · [Сборка](development/local-build.md) · [Примеры](../examples/README.md)

![Граф задач и журнал сборки](assets/screenshots/pipeline.png)

После настройки создайте проект и раннер. Организация `Default` появляется при первом bootstrap, если других организаций ещё нет. После первого heartbeat сохраните [первый пайплайн](../examples/docs/first-run.yaml), запустите его вручную и откройте журнал задачи hello. Для сборок по событиям подключите [Git](integrations/git.md).

[Версии YAML](pipeline/capability-matrix.md) · [Окружения](portal/approvals.md) · [Хранилища](unified-storage.md) · [Ограничения](../KNOWN_LIMITATIONS.md) · [Безопасность](../SECURITY.md) · [Помощь](../SUPPORT.md)
