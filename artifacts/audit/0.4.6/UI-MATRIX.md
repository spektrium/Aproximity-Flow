# Проверка интерфейса

Сборка 94ab3ef, Chromium 156, реальный сервер dff72d5 и отдельная база. Администратор тестового экземпляра. 55 маршрутов из [router](../../../web/src/router/index.ts), 110 снимков при 100%. RU dark 1366×768 и EN light 1920×1080. Статика из локальной сборки, API без подмены. Переходы через History API, включая старые пути. Для login, setup и profile использована прямая загрузка. Первый обход с полной перезагрузкой остановлен из-за двух таймаутов на загруженном стенде, эти результаты не заменены успешными.

**PASS** ниже означает только наличие заголовка и отсутствие горизонтального выхода документа за viewport и обнаруженного переполнения кнопок со скрытым содержимым. Не проверяет каждую роль, окончательную загрузку всех запросов, контраст и отсутствие наложений. Вручную просмотрена выборка. В столбцах указано число запросов к API до снимка. **FAIL** означает сигнал консоли, ошибки страницы или геометрии, требующий проверки. Для **BLOCKED** нет заполненной карточки, открывался отсутствующий ID. Цифра после ! означает число ошибок консоли или страницы, включая HTTP. В выборке нет ответов API 5xx. Код маршрута и ID подставлялись локально, адреса объектов не сохранялись.

| Маршрут | RU | EN |
|---|---|---|
| `/` | PASS 8 | PASS 5 |
| `/system` | PASS 2 ↗ | PASS 4 ↗ |
| `/admin` | PASS 0 | PASS 0 |
| `/admin/system` | PASS 0 | PASS 1 |
| `/admin/audit` | PASS 1 | PASS 1 |
| `/admin/organizations` | PASS 1 | PASS 1 |
| `/admin/organizations/:id` | PASS 3 | PASS 2 |
| `/organizations/:id/access/:group?` | PASS 0 | PASS 1 |
| `/projects/:id/access` | PASS 3 | PASS 3 |
| `/projects/:id/audit` | PASS 1 | PASS 1 |
| `/projects/:id` | PASS 5 | PASS 5 |
| `/projects/:id/schedules` | PASS 2 | PASS 2 |
| `/schedules` | PASS 0 | PASS 0 |
| `/login` | PASS 5 ↗ | PASS 4 ↗ |
| `/setup` | PASS 5 ↗ | PASS 5 ↗ |
| `/profile` | PASS 6 | PASS 5 |
| `/admin/users` | PASS 1 | PASS 1 |
| `/admin/integrations` | PASS 3 ↗ | PASS 3 ↗ |
| `/integrations` | PASS 0 | PASS 1 |
| `/secret-providers` | PASS 2 | PASS 2 |
| `/secret-providers/new` | PASS 2 | PASS 1 |
| `/secret-providers/:id` | BLOCKED 1 !1 | BLOCKED 1 !1 |
| `/admin/secret-providers/network` | PASS 1 | PASS 1 |
| `/admin/integrations/new` | PASS 2 ↗ | PASS 2 ↗ |
| `/integrations/new` | PASS 0 | PASS 0 |
| `/admin/integrations/:id/deliveries` | BLOCKED 1 !1 ↗ | BLOCKED 1 !1 ↗ |
| `/integrations/:id/deliveries` | BLOCKED 0 | BLOCKED 0 |
| `/admin/integrations/:id` | BLOCKED 3 !2 ↗ | BLOCKED 3 !2 ↗ |
| `/integrations/:id` | BLOCKED 0 | BLOCKED 0 |
| `/admin/distribution` | PASS 1 | PASS 1 |
| `/organizations` | PASS 1 | PASS 1 |
| `/organizations/:id` | PASS 3 | PASS 3 |
| `/projects` | PASS 0 | PASS 0 |
| `/projects/new` | PASS 0 | PASS 0 |
| `/projects/import` | PASS 3 | PASS 3 |
| `/projects/:id/settings` | FAIL 6 !1 | FAIL 6 !1 |
| `/projects/:id/pipelines/variables` | PASS 2 | PASS 2 |
| `/projects/:id/pipelines/secrets` | PASS 2 | PASS 2 |
| `/configuration` | PASS 0 | PASS 0 |
| `/modules` | PASS 1 | PASS 1 |
| `/pipelines` | PASS 0 | PASS 0 |
| `/pipelines/:id` | PASS 5 | PASS 6 |
| `/jobs/:id` | PASS 4 | PASS 4 |
| `/artifacts` | PASS 3 | PASS 2 |
| `/project-storage` | PASS 0 | PASS 2 |
| `/infrastructure/states` | PASS 2 | PASS 4 |
| `/environments` | PASS 3 | PASS 0 |
| `/admin/infrastructure` | PASS 4 | PASS 3 |
| `/runners` | PASS 1 ↗ | PASS 1 ↗ |
| `/runners/new` | PASS 2 ↗ | PASS 2 ↗ |
| `/runners/:id` | BLOCKED 3 !1 ↗ | BLOCKED 3 !1 ↗ |
| `/admin/runners` | PASS 1 | PASS 1 |
| `/admin/runners/new` | PASS 2 | PASS 2 |
| `/admin/runners/:id` | BLOCKED 3 !1 | BLOCKED 3 !1 |
| `/:pathMatch(.*)*` | PASS 0 | PASS 0 |

↗ означает смену пути. Сеанс уже активен. Настоящий bootstrap, гостевая навигация, 403 и одновременные 401 проверялись отдельно в identity.spec.ts. На settings есть сигнал в обеих локалях. По одним агрегатам причина не установлена.

## Поведение и доказательства

- [До](screens/import-before.png) и [после](screens/import-after.png) — фрагмент реальной сборки, RU dark, 1440×1180. Данные каталога и частичный ответ здесь контролируемые. Проверка выбора повторяет только второй из трёх элементов, затем меняет источник при совпадающих ID. Стендовые снимки без cookies и личного меню.
- [Сценарий наблюдателя](../../../web/e2e/logs.spec.ts#L133) — один сеанс, два независимых контекста. До изменения в A оставалась первая неудача спустя 22 с. После B → retry наблюдатель получил новую попытку за 15,454 с и один запрос состояния, в составе полного прогона за 15,539 с и один запрос. Это наблюдения, без SLA. На видимую повторяемую неудачу приходится до четырёх периодических проверок в минуту без учёта фокуса. Для работы в процессе интервал 2 с. Скрытие отменяет таймер. Для успешного закрытого запуска с полностью успешными задачами постоянного опроса нет.
- Вкладки, граф, журнал, поиск, выбор попытки и SSE проверены выборочно. На 160 задачах один замер перехода занял 3153 мс, раскрытия и выбора 1627 мс, поиска 278 мс. Heap в точке замера 18 436 573 байта. Равного baseline и профиля утечки нет.
- NOT RUN для каждой строки во всех сочетаниях — viewer, оператор, custom, пользователь без проектов, все диалоги и состояния загрузки, клавиатура, масштаб, отказ сети и смена организации. Нет оснований заявлять полную визуальную приёмку.
- Повторяемые сценарии доступны в [web/e2e](../../../web/e2e). Ссылки на запуски Actions и состояние точного SHA указаны в PR. Дополнительный очищенный архив CI не опубликован. Приватные traces, storage state и массовый экспорт снимков не включены.

## Переход между проектами

У длинного составного имени в RU dark 1366×768 сетка занимала 356 px при доступных 223 px. Проверка ширины всего документа пропускала локальное обрезание. После ограничения колонки в браузере та же сетка заняла 223 px. Полное имя доступно в подсказке, осталась видна стрелка. [Фрагмент до](screens/nav-before.png) · [Фрагмент после](screens/nav-after.png). При сравнении CSS применён к одной сборке через локальный обработчик ресурса. Полный обход 110 состояний проводился до этой последней правки.

## M1 · карточка Git-подключения

PASS Playwright, EN light, Chromium 1440×900, роль owner, управляемый HTTP API. Выбор репозитория, сравнение, заблокированная кнопка до подтверждения, переход и возврат с новым подтверждением. После возврата проверено предупреждение о необходимости очистки. [Перенос](screens/switch-to-github.png) и [возврат](screens/return-to-mirror.png). Серверная проверка выполнена отдельно. Независимая приёмка всех сочетаний прав, языков и тем этого диалога не проводилась.
