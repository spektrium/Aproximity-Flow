# Раннер

`compose.yaml` берёт образ из `AFLOW_RUNNER_IMAGE`. Сборка из исходников — `compose.dev.yaml`.

```sh
cp .env.example .env
chmod 0600 .env
printf '%s' "$TOKEN" | docker compose run --rm runner register \
  --server https://flow.example --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
docker compose up -d
```

Тома `runner-config` и `runner-state` переживают перезапуск. Токен в Compose не остаётся.

`compose.trusted.yaml` добавляет переменные, без которых сервер не отдаёт задаче сокет. `compose.nosocket.yaml` сокет не монтирует. Текущий исполнитель без Docker задачу не выполняет.

Процесс работает от root. Учётная запись `runner` в образе есть, но сокет хоста ей обычно недоступен. Rootless Docker не проверялся.

Подробности: [установка](../../docs/installation/runner-docker.md), [обновление](../../docs/upgrades/runner.md).
