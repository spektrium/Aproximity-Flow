# Регистрация раннера

Сервер создаёт раннер, имя, метки, исполнитель и признак защиты. CLI эти поля не назначает. После регистрации он печатает значения, которые вернул сервер.

## Интерактивно

На терминале Linux:

```sh
sudo aproximity-runner
aproximity-runner register
```

Без флагов команда спрашивает адрес и токен. Токен не отображается. Имя, метки, concurrency и защиту задаёт сервер, CLI их не спрашивает. HTTP принимается только после явного подтверждения и флага сервера `AFLOW_RUNNER_ALLOW_HTTP`. По умолчанию identity пишется в `/etc/aflow/runner.json`, если каталог доступен, иначе в `./runner.json`. Процесс root и служба systemd не читают `./runner.json` из рабочего каталога.

## Без терминала

```sh
printf '%s' "$TOKEN" | aproximity-runner enroll \
  --server https://flow.example --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow
```

Токен можно прочитать из файла `--token-file`. В аргументы по умолчанию его не передают. `--token` оставлен для совместимости.

Повторный запуск с тем же адресом печатает `already_enrolled` и не меняет identity. Другой адрес требует `--force`.

JSON и код выхода:

```sh
aproximity-runner enroll --server https://flow.example --token-stdin --config /etc/aflow/runner.json --json
```

0 — успех или уже зарегистрирован, 2 — неверные аргументы, 1 — отказ сервера или диска. Токен в JSON не входит.

## Служба

```sh
sudo systemctl enable --now aproximity-runner
aproximity-runner doctor --config /etc/aflow/runner.json --json
aproximity-runner status --config /etc/aflow/runner.json
```

Сервер принимает для раннера только `concurrency` 1. Один процесс протокола 2 выполняет одну задачу. Параллельность дают отдельные экземпляры с разными identity, конфигурацией и каталогом состояния.

`drain` перестаёт брать новые задачи и сообщает это серверу следующим heartbeat. `resume` снимает локальный запрос. Права администратора организации этим не обходятся: серверный drain остаётся отдельным действием в интерфейсе.
