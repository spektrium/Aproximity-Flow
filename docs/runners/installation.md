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

## Пользователь

`aproximity-runner service install` на корне файловой системы Linux создаёт системного пользователя `aflow`, если его ещё нет, и пишет юнит от этого пользователя. Доступ процесса раннера к сокету Docker — высокий доступ к хосту: через сокет можно запускать контейнеры. Обычная задача этот сокет не получает. Доверенная сборка описана отдельно и требует защищённый раннер, метку `trusted-docker` и `AFLOW_TRUSTED_DOCKER=true`.

Юнит, который пишет установщик:

```ini
[Unit]
Description=Aproximity Flow runner
After=network-online.target docker.service
StartLimitIntervalSec=360
StartLimitBurst=5

[Service]
ExecStart=/usr/local/bin/aproximity-runner run --config /etc/aflow/runner.json --data-dir /var/lib/aflow
StateDirectory=aflow
StateDirectoryMode=0700
Restart=on-failure
RestartSec=10
TimeoutStopSec=75
User=aflow

[Install]
WantedBy=multi-user.target
```

Посмотреть текст без записи в систему: `aproximity-runner service install --print`.

Проверка на чистой виртуальной машине в этой среде не выполнялась. Команда `service install --root` покрыта тестом с временным корнем и не вызывает `useradd`, пока корень не равен `/`.
