# Раннер в Docker

Нужен опубликованный образ и Docker на хосте. Сокет хоста монтируется в процесс раннера, чтобы он создавал контейнеры задач. В сами задачи сокет не попадает, пока не использован `compose.trusted.yaml` и сервер не выдал грант.

## Файлы

```sh
cd deploy/runner
cp .env.example .env
chmod 0600 .env
```

`AFLOW_RUNNER_IMAGE` для публичного выпуска — `ghcr.io/spektrium/aproximity-flow/runner:<version>` или тот же образ с `@sha256:<digest>` из `release-manifest.json`. Тег `latest` для production не используйте.

## Регистрация и запуск

Токен в Compose не записывается.

```sh
printf '%s\n' "$TOKEN" | docker compose run --rm -T runner register \
  --server https://flow.example --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
docker compose up -d
docker compose logs --tail=80 runner
```

Повторный `up` использует `runner-config` для identity и `runner-state` для журнала. Контейнер не создаёт новую identity, если `/etc/aflow/runner.json` уже есть. Для первой регистрации без отдельной команды смонтируйте файл токена только для чтения, задайте `AFLOW_RUNNER_TOKEN_FILE` путём внутри контейнера и укажите `AFLOW_RUNNER_SERVER`. При смене образа сохраните оба тома и используйте тот же Compose project. Для собственного CA примонтируйте сертификат только для чтения и запишите путь внутри контейнера в `AFLOW_RUNNER_CA_FILE`.

Проверка процесса:

```sh
docker compose exec runner aproximity-runner health --live --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
docker compose exec runner aproximity-runner health --ready --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
```

`--live` проверяет, что процесс раннера удерживает lock, конфигурация читается и Docker отвечает. Временная недоступность сервера не делает процесс неготовым. `--ready` дополнительно проверяет регистрацию, связь с сервером и совместимость протокола. Compose использует `restart: unless-stopped`, чтобы контейнер вернулся после перезапуска Docker daemon или хоста.

Образ checkout по умолчанию — `alpine:3.22`. Для зеркала задайте `AFLOW_CHECKOUT_IMAGE`.

## Варианты

- `compose.yaml` — обычный раннер. Сокет есть у процесса, не у задачи.
- `compose.trusted.yaml` — дополнительно разрешает выдать сокет задаче. Раннер должен быть защищённым и иметь метку `trusted-docker`.
- `compose.nosocket.yaml` — сокета нет. Текущий исполнитель без Docker задачу не выполнит. Файл годится только чтобы проверить регистрацию.

`privileged: true` не задаётся. Группа Docker на хосте — это полный доступ к демону, не изоляция.

Процесс в образе выполняется от root, потому что сокет хоста обычно принадлежит root. Учётная запись `runner` (uid 65532) в образе есть. Rootless Docker этой сборкой не проверялся.

## Проверка нескольких стендов

Проверьте возвращаемые раннером теги, защиту и ABI до запуска матрицы. Каждый экземпляр получает отдельное рабочее пространство. Для проверки параллельности используйте два независимых раннера. Не монтируйте Docker socket в обычные задания. Если helper не может получить Git из сети, подготовьте доверенный образ с Git и сертификатами заранее и задайте AFLOW_CHECKOUT_IMAGE. Проверьте чтение и запись в workspace от имени пользователя образа задания.
