# Установка раннера

Соберите `aproximity-runner` из `./cmd/runner` или используйте Compose из `deploy/runner`. Нужен доступ к локальному Docker daemon. Для systemd настройте пользователя `aflow`, доступ к Docker socket и права `0600` на `/etc/aflow/runner.json`.

```sh
aproximity-runner enroll --server https://ci.example.com --token-stdin --config runner.json
aproximity-runner run --config runner.json
aproximity-runner doctor --config runner.json --json
```

Скопируйте токен из мастера, введите его в stdin и передайте EOF. В Unix-терминале это Ctrl+D на новой строке, в Windows — Ctrl+Z и Enter. После потери ответа запустите ту же команду с тем же каталогом данных и исходным токеном до окончания TTL. При замене токена мастер выводит инструкции для того же Runner ID.

Для Compose положите private `runner.json` в корень репозитория и запускайте `docker compose -f deploy/runner/compose.yaml up --build -d`. Не удаляйте именованный том `runner-state`. Адрес сервера должен быть доступен из контейнера. При собственной CA примонтируйте bundle и задайте `AFLOW_RUNNER_CA_FILE` с путём внутри контейнера. Linux service и Compose дают раннеру до 75 секунд на остановку.

Compose включает сеть задач и путь сокета. При регистрации раннера укажите метки `docker` и `docker-socket`, если он должен собирать образы. Задача без метки `docker-socket` сокет не получает. Чтобы снова изолировать сеть, задайте раннеру `AFLOW_JOB_NETWORK=none`.
