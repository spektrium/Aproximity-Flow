# Регистрация раннера

Сервер создаёт раннер, имя, метки, исполнитель и признак защиты. CLI эти поля не назначает. После регистрации он печатает значения, которые вернул сервер.

## Интерактивно

На терминале Linux:

```sh
aproximity-runner register --config /etc/aflow/runner.json --data-dir /var/lib/aflow
```

Без флагов команда спрашивает адрес и токен. Токен не отображается. HTTP принимается только после явного подтверждения и флага сервера `AFLOW_RUNNER_ALLOW_HTTP`.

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

`drain` перестаёт брать новые задачи и сообщает это серверу следующим heartbeat. `resume` снимает локальный запрос. Права администратора организации этим не обходятся: серверный drain остаётся отдельным действием в интерфейсе.
