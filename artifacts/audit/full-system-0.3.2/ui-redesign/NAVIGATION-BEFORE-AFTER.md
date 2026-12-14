# Навигация и рабочие сценарии

Исходная точка — коммит `a6aa2f6` в PR #68. В полученном дополнении к ТЗ был текст без четырёх указанных вложений. Для сравнения обе серии сняты в Chromium на работающей сборке с PostgreSQL. Тестовые организации и время запуска различаются.

| Сценарий | До | После |
|---|---|---|
| Вход из рабочего пространства | [Первый проект и документы](screenshots/before/global.png) | [Все доступные запуски, название проекта в каждой строке](screenshots/after/global-runs.png) |
| Вход в проект | [Два набора навигации](screenshots/before/project.png) | [Меню проекта, переключатель и возврат](screenshots/after/project-runs.png) |
| Документы | На странице исполнения | [Обнаружение и управление в конфигурациях](screenshots/after/configurations.png) |
| Новое окружение | [Постоянная форма](screenshots/before/environments.png) | [Пустой список](screenshots/after/environments-empty.png) и [панель создания](screenshots/after/environment-drawer.png) |
| Действующее окружение | [Общий блок управления](screenshots/before/populated.png) | [Список](screenshots/after/environments-list.png), [история](screenshots/after/environment-details.png), [согласование](screenshots/after/environment-approval.png), [блокировка](screenshots/after/deployment-lock.png) |
| Хранилище | [Форма над списком](screenshots/before/storage.png) | [Первый объект](screenshots/after/storage-empty.png), [создание](screenshots/after/storage-drawer.png), [версии](screenshots/after/storage-history.png) |
| Узкий экран | [390 px](screenshots/before/mobile.png) | [Окружения](screenshots/after/mobile.png), [файлы](screenshots/after/project-storage-dark-ru-390.png), [пагинация](screenshots/after/runs-page-2.png) |

В проекте раздел CI/CD открывает историю, документы, YAML, переменные и секреты. Развёртывание объединяет окружения и состояния инфраструктуры. Хранилища разделяют артефакты задач и объекты проекта. Для возврата служит ссылка над переключателем. Боковая панель сохраняет свёрнутые группы, компактный режим и подсказки. Профиль остаётся в меню пользователя.

[Маршруты](ROUTE-MAPPING.md) · [Контекст и доступ](PROJECT-CONTEXT.md) · [Ресурсы](RESOURCE-PAGES-AUDIT.md) · [Компоненты](COMPONENT-CONSISTENCY.md) · [Проверки](BROWSER-TESTS.md)
