# Ошибки и действия

Фразы в таблице передают смысл. Дословные строки интерфейса находятся в [каталоге](../../../web/src/i18n/messages.ts). Проверка общего обработчика не означает, что проверена каждая кнопка.

| Операция | HTTP или код | RU / EN | Где и что дальше | Проверка |
|---|---|---|---|---|
| Импорт, занятая цель | 200, item error conflict | Имя или привязка заняты / Name or binding in use | В списке неудач сверить проект и отметить только нужные строки | PASS HTTP + Chromium |
| Импорт, цель скрыта | 200, not_found | Проект или репозиторий недоступен / Repository or project unavailable | Обновить каталог и доступ, чужой проект не назван | PASS HTTP |
| Импорт, нет прав или неверный запрос | forbidden, invalid | Недостаточно прав, проверьте настройки / Insufficient permissions, check repository settings | В списке неудач проверить права или входные параметры | NOT RUN отдельно для обеих локалей |
| Привязка создана, hook отсутствует | imported, setup_required | Настройте webhook / Set up the webhook | В группе успешных перейти в подключение. Не создавать проект повторно | PASS Chromium fixture |
| Проверка Git | 401, git_credential_rejected | Проверьте подключение и права токена / Check the connection and token permissions | Карточка Git, сессия сохраняется | PASS TestGitConnectionsIsolateNamesAndStartOnce и session.test.ts |
| Восстановление hook | 503, unavailable | Операция недоступна / Service unavailable | Карточка, проверить URL и разрешения, перечитать статус | PASS отказ провайдера в HTTP |
| Ротация подписи | 200, repair_required | Секрет изменён, восстановите вебхуки / Signing secret changed, repair hooks | Сохранить показанный один раз секрет и проверить настройки | NOT RUN end-to-end |
| Изменение Infisical | 403, 409, 422, 503 | Проверьте права, версию и поля / Check permissions, revision and fields | Видимый alert, безопасное имя сохранено, последующий GET не скрывает ошибку | PASS providerDetail.test.ts, 4 ответа, одна запись на действие |
| Провайдер A → B | поздний ответ | Отображать только B / Show only B | Очистить ввод секрета и выбор | PASS providerDetail.test.ts |
| Сессия Flow | 401 без признака Git, 403 | Войдите или проверьте права / Sign in or check permissions | Одно завершение устаревшей сессии. При 403 сохранить вход | PASS identity.spec.ts, session.test.ts |
| Компиляция | 400/422 | Исправьте YAML / Correct the YAML | Проверить строку и путь, сохранить редактор | PASS базовая валидация, все положения ошибки NOT RUN |
| Таймаут POST, 429, ошибочный JSON, обрыв SSE | транспорт | Сверьте состояние / Check current state | Перечитать фактическое состояние до повторной мутации. Для SSE проверить sequence | PASS переподключение shell и matrix. Остальная матрица NOT RUN |

Не вставлять тело ответа upstream в уведомление. Для поиска сбоя использовать request ID и ID запуска. Показ request ID, сохранность каждого поля после отказа и доступность фокуса на всех маршрутах не подтверждены.
