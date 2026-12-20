# Aproximity Flow

Самостоятельная CI/CD-платформа с отдельными Docker-раннерами. Сервер хранит очередь в PostgreSQL, принимает события Git и показывает журнал, граф задач и согласования в браузере.

Последний тег — [v0.3.6](https://github.com/spektrium/Aproximity-Flow/tree/v0.3.6). В этой ветке проверяется кандидат 0.3.7 со схемой 33. Тег сам по себе не подтверждает доступность поставки. У `v0.3.3` и `v0.3.5` нет файлов релиза. Публичные пакеты и образы появятся после выпуска workflow. Ставьте опубликованную версию по точному тегу или digest из `release-manifest.json`. Тег `latest` не является рабочей установкой. Для знакомства используйте изолированный стенд. Проект в активной разработке и не заявлен как готовый к production. Лицензия: [AGPL-3.0-only](../LICENSE). Изменённая сетевая версия должна предлагать пользователям соответствующий исходный код. Название и знак оформления описаны в [TRADEMARKS.md](../TRADEMARKS.md).

[Первый запуск](portal/quickstart.md) · [Обзор экранов](portal/tour.md) · [Установка из релиза](installation/public.md) · [Сборка](development/local-build.md) · [Примеры](../examples/README.md)

![Граф задач и журнал сборки](assets/screenshots/pipeline.png)

Создайте организацию, проект и раннер. После первого heartbeat сохраните [первый пайплайн](../examples/docs/first-run.yaml), запустите его вручную и откройте журнал задачи hello. Для сборок по событиям подключите [Git](integrations/git.md).

[Версии YAML](pipeline/capability-matrix.md) · [Окружения](portal/approvals.md) · [Хранилища](unified-storage.md) · [Ограничения](../KNOWN_LIMITATIONS.md) · [Безопасность](../SECURITY.md) · [Помощь](../SUPPORT.md)
