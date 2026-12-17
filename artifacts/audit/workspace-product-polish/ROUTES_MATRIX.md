# Маршруты

В `web/src/router/index.ts` 45 объявленных записей и 4 совместимых псевдонима переменных и секретов. Итого 49 шаблонов пути плюс `/:pathMatch(.*)*`.

Старые адреса сохранены:

| Старый путь | Куда ведёт |
| --- | --- |
| `/system` | `/admin/system` |
| `/runners`, `/runners/new`, `/runners/:id` | `/admin/runners` и карточка |
| `/admin/integrations`, `/admin/integrations/new`, `/admin/integrations/:id`, `.../deliveries` | `/integrations` и вложенные страницы |
| `/projects/:id/settings/variables`, `/projects/:id/variables` | Переменные проекта |
| `/projects/:id/settings/secrets`, `/projects/:id/secrets` | Секреты проекта |
| `/projects/:id/settings?tab=variables|secrets` и hash | Те же именованные маршруты |

`/projects/:id` больше не перенаправляет на список запусков. Это обзор. Список остаётся на `/pipelines?project=`.

Прямое открытие, F5 и новая вкладка читают проект из `params.id` или `query.project`. `/pipelines` без `project` не подставляет последний проект из props. Переключатель проекта сохраняет `status`, `q`, `ref` и hash, кроме карточки запуска и задачи: оттуда переход идёт на список выбранного проекта. Смена пользователя перемонтирует страницу по id сессии.

Проверено браузером: `/`, `/pipelines`, `/pipelines?status=running`, `/projects/:id`, `/organizations/:id`, `/admin`, `/admin/users`, `/admin/audit`, `/integrations`, отказ на `/admin` для участника без системной роли. Остальные шаблоны сверены с исходниками и существующими тестами маршрутов; отдельный клик по каждому псевдониму в этом прогоне не повторялся.
