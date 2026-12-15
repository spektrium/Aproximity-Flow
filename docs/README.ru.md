# Aproximity Flow

Самостоятельная CI/CD-платформа с отдельными Docker-раннерами. Сервер хранит очередь в PostgreSQL, принимает события Git и показывает журнал, граф задач и согласования в браузере.

Последний тег — 0.3.1. Ветка разработки показывает 0.3.2. Публичные пакеты и образы ещё требуют проверки. Для знакомства используйте изолированный стенд. Лицензию должен утвердить владелец.

[Первый запуск](portal/quickstart.md) · [Обзор экранов](portal/tour.md) · [Установка из релиза](installation/public.md) · [Сборка](development/local-build.md) · [Примеры](../examples/README.md)

![Граф задач и журнал сборки](assets/screenshots/pipeline.png)

Создайте организацию, проект и раннер. После первого heartbeat сохраните [первый пайплайн](../examples/docs/first-run.yaml), запустите его вручную и откройте журнал задачи hello. Для сборок по событиям подключите [Git](integrations/git.md).

[Версии YAML](pipeline/capability-matrix.md) · [Окружения](portal/approvals.md) · [Хранилища](unified-storage.md) · [Ограничения](../KNOWN_LIMITATIONS.md) · [Безопасность](../SECURITY.md) · [Помощь](../SUPPORT.md)
