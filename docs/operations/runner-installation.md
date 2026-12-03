# Установка раннера

Соберите `aproximity-runner` из `./cmd/runner` или используйте Compose из `deploy/runner`. Нужен доступ к локальному Docker daemon. Для systemd настройте пользователя `aflow`, доступ к Docker socket и права `0600` на `/etc/aflow/runner.json`.

```sh
aproximity-runner enroll --server https://ci.example.com --token-stdin --config runner.json
aproximity-runner run --config runner.json
aproximity-runner doctor --config runner.json --json
```

Скопируйте токен из мастера, введите его в stdin и передайте EOF. В Unix-терминале это Ctrl+D на новой строке, в Windows — Ctrl+Z и Enter. После потери ответа запустите ту же команду с тем же каталогом данных и исходным токеном до окончания TTL. При замене токена мастер выводит инструкции для того же Runner ID.

Для production Compose зарегистрируйте раннер через `docker compose run`, затем запустите сервис из того же каталога. Сохраняйте тома `runner-config` и `runner-state`. Для сборки из исходников используйте `deploy/runner/compose.dev.yaml` и приватный `runner.json` в корне репозитория. Адрес сервера должен быть доступен из контейнера. [Команды установки](../installation/runner-docker.md)

Обычный Compose даёт раннеру сокет демона, чтобы он создавал контейнеры задач. Этот сокет в задачу не монтируется, и `AFLOW_DOCKER_SOCKET` в обычном файле не задан. Доверенная сборка — отдельный файл `deploy/runner/compose.trusted.yaml`: он включает `AFLOW_TRUSTED_DOCKER=true` и путь сокета. Такой раннер регистрируют защищённым и с меткой `trusted-docker`. Недоверенный pull request он не должен брать. Для менее доверенной сборки используйте отдельную VM или rootless BuildKit. Сброс capabilities контейнер с сокетом не изолирует. Чтобы убрать сеть задачи, задайте `AFLOW_JOB_NETWORK=none`.
