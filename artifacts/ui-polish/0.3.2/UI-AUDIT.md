# Аудит Aproximity Flow 0.3.2

База сравнения — [e17264e](https://github.com/spektrium/Aproximity-Flow/commit/e17264ee351298ffbac7a9d9a6119e87316010a3). Сравнение сделано в Chromium на production-сборках с настоящим сервером, PostgreSQL и одноразовыми тестовыми организациями. Для журнала запуска использованы настоящие runner и Docker.

| Область | Наблюдение на базе | Изменение |
| --- | --- | --- |
| Навигация | Хранилище, артефакты и окружения смешаны с командами CI/CD. Свернутая панель скрывает действия проекта. | Отдельная группа ресурсов, доступ к проектным разделам из компактного режима, клавиатурные подсказки, фокус мобильного меню. |
| Формы | Раскрытый select использует внешний вид системного меню. Несколько вариантов запуска занимают отдельную строку на каждый флаг. | Общие состояния и палитра select, нативная клавиатура и валидация, компактный список нескольких значений с поиском. |
| Диалоги | Диалоги без встроенного триггера могут терять фокус при закрытии. | Возврат к открывающему элементу и обработка Escape при незавершённой отправке. |
| Уведомления | Success/error имеют одинаковую длительность. Повторы занимают экран, а фокус не приостанавливает закрытие. | Четыре типа, очередь, дедупликация, ручное закрытие и приостановка таймера. |
| Pipeline DAG | Фильтры и граф уже используют фактические `needs`. Узкий заголовок может переносить статус на отдельную строку. | Сохранены связи и навигация. Группировка сделана за один проход. На телефоне статус выровнен с названием. |
| Выполнение V3 | Браузер показывает Running до появления вывода, который поступает после плана. Журнал не показывает открытое соединение. | Поток из исполняемой команды, независимый uploader, восстановление из последней последовательности и индикатор соединения. |

## Скриншоты

| Сценарий | До | После |
| --- | --- | --- |
| Боковое меню | [Развёрнуто](before/sidebar-expanded.png), [свёрнуто](before/sidebar-collapsed.png) | [Развёрнуто](after/sidebar-expanded.png), [свёрнуто](after/sidebar-collapsed.png) |
| Пайплайны | [Список](before/project-pipelines.png), [граф](before/pipeline-graph.png) | [Список](after/project-pipelines.png), [граф](after/pipeline-graph.png) |
| Shell V3 | [Выполнение](before/shell-running-job-logs.png), [завершение](before/shell-completed-job-logs.png) | [Выполнение](after/shell-running-job-logs.png), [завершение](after/shell-completed-job-logs.png) |
| Формы | [Select](before/dropdown.png), [несколько вариантов](before/multiselect.png) | [Select](after/dropdown.png), [MultiSelect](after/multiselect.png) |
| Диалоги | [Drawer](before/drawer.png), [запуск](before/dialog.png) | [Drawer](after/drawer.png), [запуск](after/dialog.png) |
| Уведомления | [Toast](before/toast.png) | [Toast](after/toast.png) |
| Настройки | [Variables](before/variables.png), [Secrets](before/secrets.png), [Runner](before/runner-settings.png) | [Variables](after/variables.png), [Secrets](after/secrets.png), [Runner](after/runner-settings.png) |
| Мобильный экран | [Пайплайн](before/mobile.png), [меню](before/mobile-navigation.png) | [Пайплайн](after/mobile.png), [меню](after/mobile-navigation.png) |
| Темы | [Светлая](before/light.png), [тёмная](before/dark.png) | [Светлая](after/light.png), [тёмная](after/dark.png) |

Остальные снимки в `before/` и `after/` включают onboarding, профиль, организации, пользователей, Git, инфраструктуру, проекты, конфигурацию, модули, хранилища и статусы сервера. Журнал Ansible снят [во время выполнения](after/ansible-running-job-logs.png) и [после завершения](after/ansible-completed-job-logs.png).

Карточки интеграции и deliveries сняты с подключённой тестовой Gitea. Список и форма подключения также покрыты штатным браузерным прогоном.
