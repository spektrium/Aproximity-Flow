# GitHub

Адрес подключения — корень API, не страница репозитория.

- GitHub.com: `https://api.github.com`
- GitHub Enterprise Server: `https://ghe.example/api/v3`

Авторизация — `Authorization: Bearer`. Список репозиториев читается как `/user/repos`, организации как `/user/orgs`, вебхук и статус — под `/repos/{owner}/{repo}`.

Версия GitHub.com адаптером не заявляется: публичный API её не отдаёт тем же способом, что Gitea. Возможности в карточке подключения — только подтверждённые проверкой.

Для checkout приватного репозитория пользователь HTTP — `x-access-token`, пароль — токен подключения. Он остаётся в контейнере checkout. Задача его не видит.

GitHub App и OAuth в этой сборке нет. Fine-grained или classic personal access token хранится как персональный токен или токен сервисной учётной записи. Подпись вебхука читается из `X-Hub-Signature-256`, событие — из `X-GitHub-Event`, идентификатор доставки — из `X-GitHub-Delivery`.

`AFLOW_GIT_ALLOWLIST` нужен только для HTTP или частного адреса. `https://api.github.com` в список не добавляется.
