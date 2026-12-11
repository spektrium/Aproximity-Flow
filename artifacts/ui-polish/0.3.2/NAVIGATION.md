# Навигация

Таблица сверена с [реестром маршрутов](../../../web/src/router/index.ts) и [SidebarNavigation](../../../web/src/components/SidebarNavigation.vue).

| Назначение | Разделы и маршруты |
| --- | --- |
| Пространство | Dashboard `/`, проекты `/projects`, импорт `/projects/import`. |
| CI/CD | `/pipelines` и статусные фильтры, детали `/pipelines/:id`, задачи `/jobs/:id`, `/configuration`, `/modules`. |
| Ресурсы | `/project-storage`, `/artifacts`, `/environments`. |
| Инфраструктура | `/infrastructure/states`, `/runners`, `/runners/new`, `/runners/:id`. |
| Администрирование | `/admin/integrations`, `/admin/integrations/new`, детали интеграции и deliveries, `/admin/distribution`, `/admin/infrastructure`, `/organizations` и детали, `/admin/users`, `/system`. |
| Проектный контекст | Список запусков и конфигурации с фильтром по проекту, `/projects/:id/pipelines/variables`, `/projects/:id/pipelines/secrets`, `/projects/:id/settings`. |
| Заголовок и профиль | `/profile`, `/system`, глобальный поиск, тема, язык и выход. |
| Доступ | `/login` и `/setup`. |
| Недоступные маршруты | Catch-all ведёт на экран недоступности. Расписания остаются обозначены в навигации. |

Группы и секции сохраняют состояние через `aflow.navigation.groups`. При переходе открывается родительская ветка текущего экрана. Компактный режим сохраняется отдельно. Переключение раскрытой ветки управляется обычной кнопкой с `aria-expanded`. На мобильном открытие переносит фокус в навигацию, Escape возвращает его на триггер, переход переносит его в основной контент.

Расположение изменилось у хранилища проекта, артефактов и окружений. Существующий набор маршрутов, разрешений и условно доступных действий сохранён.
