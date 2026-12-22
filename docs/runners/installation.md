# Установка раннера

Бинарник называется `aproximity-runner`. Имя `flow-runner` можно сделать символической ссылкой. Второй реализации нет.

Команды установки берутся из реального манифеста релиза и адреса сервера. Если артефакт не опубликован или подпись не сходится, интерфейс показывает ошибку и не подставляет вымышленную ссылку. Постоянный токен репозитория артефактов в команду не входит. В команде есть короткоживущий допуск Flow в переменной `AFLOW_DOWNLOAD_TOKEN`.

Не запускайте скачанный скрипт через `curl | bash`. Скачайте бинарник, проверьте SHA-256 из подписанного манифеста и только потом копируйте его в `/usr/local/bin/aproximity-runner`.

## Каталоги

| Путь | Назначение |
|---|---|
| `/usr/local/bin/aproximity-runner` | Бинарник |
| `/etc/aflow/runner.json` | Конфигурация, режим `0600` |
| `/var/lib/aflow` | Состояние, identity и recovery |
| `/etc/systemd/system/aproximity-runner.service` | Юнит |

Повторная установка не удаляет `/etc/aflow/runner.json` и каталог состояния. Дополнительные пакеты установщик не ставит.

## Docker Compose

Соберите CLI из `./cmd/runner` или возьмите проверенный бинарник. Создайте раннер в интерфейсе Flow, затем выполните команды из корня репозитория и передайте токен регистрации через stdin.

```sh
printf '%s' "$TOKEN" | docker compose -f deploy/runner/compose.yaml run --rm runner register \
  --server https://ci.example.com --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
docker compose -f deploy/runner/compose.yaml up -d
docker compose -f deploy/runner/compose.yaml logs --tail=80 runner
```

Production-файл берёт готовый образ из `AFLOW_RUNNER_IMAGE`. Сборка из исходников — `deploy/runner/compose.dev.yaml`. [Раннер в Docker](../installation/runner-docker.md)

Запишите origin, доступный из контейнера. `127.0.0.1` внутри контейнера указывает на сам контейнер. Для контролируемой локальной сети включите `AFLOW_RUNNER_ALLOW_HTTP` на сервере и передайте `--allow-insecure-http` при регистрации. Сохраняйте `runner.json` с режимом `0600` и том `runner-state`. В контейнере файл доступен по `/etc/aflow/runner.json`, а рабочее состояние — по `/var/lib/aflow/state`. Для своего CA примонтируйте сертификат отдельным томом только для чтения и задайте `AFLOW_RUNNER_CA_FILE` с путём внутри контейнера. [Конфигурация раннера](configuration.md)

Обычный Compose даёт доступ к Docker-сокету процессу раннера для создания контейнеров. Чтобы выдать сокет защищённой задаче, используйте `deploy/runner/compose.trusted.yaml` вместо обычного файла. Зарегистрируйте отдельный защищённый раннер с меткой `trusted-docker`, отдельным файлом конфигурации и отдельным томом состояния. [Условия доверенной сборки](security.md)

## Linux и systemd

Для пакета Debian сначала выполните `sudo aproximity-runner`: мастер регистрирует раннер и может включить службу. Ручные команды ниже нужны для отдельного бинарника или автоматизации. Диагностика после установки: `aproximity-runner doctor`, `aproximity-runner health --ready`, `aproximity-runner config show` и `aproximity-runner logs`.

Установите Docker на хост и скопируйте проверенный бинарник в `/usr/local/bin/aproximity-runner`. Для пакета Debian `service install` использует `/usr/bin/aproximity-runner` и юнит пакета. Для отдельного бинарника команда копирует его в `/usr/local/bin/aproximity-runner` и записывает юнит в `/etc/systemd/system`. Команда создаёт системного пользователя `aflow`, если он отсутствует. Убедитесь, что пользователь может обращаться к Docker. Для стандартного сокета с группой `docker` это можно настроить явно командой `sudo usermod -aG docker aflow`. Такой доступ позволяет управлять контейнерами на хосте.

```sh
sudo /usr/local/bin/aproximity-runner service install
sudo install -d -o aflow -m 0700 /etc/aflow /var/lib/aflow
sudo -u aflow /usr/local/bin/aproximity-runner register \
  --server https://ci.example.com --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow
sudo -u aflow /usr/local/bin/aproximity-runner doctor \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow
sudo systemctl enable --now aproximity-runner
sudo journalctl -u aproximity-runner -n 80 --no-pager
```

На хосте с уже существующим `/etc/aflow/runner.json` сохраните текущую identity и проверьте владельца файла. Запускайте регистрацию только для нового раннера. После запуска мастер подтверждает heartbeat, а в списке раннер получает состояние Online.

Юнит, который пишет установщик:

```ini
[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service
Wants=network-online.target
ConditionPathExists=/etc/aflow/runner.json
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
WorkingDirectory=/var/lib/aflow
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
KillSignal=SIGTERM
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
User=aflow
Group=aflow
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/aflow /etc/aflow
RestrictSUIDSGID=true
LockPersonality=true

[Install]
WantedBy=multi-user.target
```

Пакет `aproximity-runner` ставит тот же юнит с `ExecStart=/usr/bin/aproximity-runner`. Пока `/etc/aflow/runner.json` нет, условие не даёт службе запускаться. [Пакет APT](../installation/runner-apt.md)

Посмотреть текст без записи в систему: `aproximity-runner service install --print`.

`service install --root DIR` подходит для подготовки файлов в отдельном корне. Он создаёт бинарник и юнит без обращения к systemd хоста.
