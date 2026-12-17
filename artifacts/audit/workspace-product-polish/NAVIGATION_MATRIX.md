# Навигация

Четыре контекста. Пустые страницы ради списка не добавлялись. Глобальные ресурсы остаются, пока пользователь не открыл проект.

| Контекст | Раздел | URL | Кто видит | Действия |
| --- | --- | --- | --- | --- |
| Workspace | Dashboard | `/` | Сессия | Счётчики и последние запуски выбранной организации |
| Workspace | Projects | `/projects` | Сессия | Создание, открытие обзора |
| Workspace | Import | `/projects/import` | Owner или admin организации | Импорт |
| Workspace | All pipelines | `/pipelines` | Сессия | Запуски проектов выбранной организации, без автовыбора проекта |
| Workspace | Running | `/pipelines?status=running` | Сессия | Фильтр |
| Workspace | Failed | `/pipelines?status=failed` | Сессия | Фильтр |
| Workspace | Manual | `/pipelines?status=manual` | Сессия | Фильтр |
| Workspace | Pipeline YAML | `/configuration` | Сессия | Документы выбранного проекта, если он задан |
| Workspace | Modules | `/modules` | Сессия | Каталог модулей |
| Workspace | Environments | `/environments` | Сессия | Глобальный список, query `project` по выбору |
| Workspace | Infrastructure states | `/infrastructure/states` | `state.read` в проектном меню | Глобальный список |
| Workspace | Artifacts | `/artifacts` | Сессия | Глобальный список |
| Workspace | Project storage | `/project-storage` | Сессия | Глобальный список |
| Workspace | Organizations | `/organizations` | Сессия | Список и переход |
| Organization | Overview | `/organizations/:id` | Участник | Участники и проекты |
| Organization | Groups | `/organizations/:id/access/:group?` | `hierarchy.enabled` | Группы, роли, назначения |
| Organization | Git integrations | `/integrations` | Owner или admin организации | Подключения |
| Project | Overview | `/projects/:id` | Чтение проекта | Факты, последние запуски, действия по правам |
| Project | Runs | `/pipelines?project=` | Чтение проекта | Запуски этого проекта |
| Project | Configurations | `/pipelines?project=#configurations` | Чтение проекта | Сохранённые документы |
| Project | YAML | `/configuration?project=` | Чтение проекта | Редактор |
| Project | Variables | `/projects/:id/pipelines/variables` | По правам переменных | CRUD |
| Project | Secrets | `/projects/:id/pipelines/secrets` | По правам секретов | CRUD без показа значения |
| Project | Environments | `/environments?project=` | Чтение проекта | Окружения |
| Project | States | `/infrastructure/states?project=` | `state.read` | State |
| Project | Artifacts | `/artifacts?project=` | Чтение проекта | Артефакты |
| Project | Storage | `/project-storage?project=` | Чтение проекта | Файлы проекта |
| Project | Effective access | `/projects/:id/access` | Чтение проекта | Действующие полномочия |
| Project | Settings | `/projects/:id/settings` | Управление проектом | Настройки |
| Administration | System status | `/admin`, `/admin/system` | Platform admin | Статус |
| Administration | Users | `/admin/users` | Platform admin | Учётные записи |
| Administration | Audit | `/admin/audit` | Platform admin | Журнал |
| Administration | Runners | `/admin/runners` | Platform admin | Список; управление ещё требует owner/admin организации |
| Administration | Distribution | `/admin/distribution` | Platform admin | Дистрибутив |
| Administration | Network profiles | `/admin/infrastructure` | Platform admin | Профили доступных организаций |
| Account | Profile, language, theme, logout | Меню аватара, `/profile` | Сессия | Личные настройки |

Возврат из Administration есть в шапке и первым пунктом бокового меню. Вход в проект заменяет боковое меню проектным и показывает переключатель проектов той же организации. Профиль убран из боковой группы рабочей области и остаётся в меню аватара и в подвале.
