# Раннер через APT

Подходит для Debian и Ubuntu, когда администратор Flow уже проверил релиз и заполнил APT-настройки. Команды берутся из мастера. Ниже — тот же порядок.

## Подготовка

Нужны права root, `ca-certificates` и `curl`. Docker для выполнения задач устанавливается отдельно. Пакет его не ставит.

## Ключ и репозиторий

```sh
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL "$KEY_URL" -o /tmp/aproximity-flow.asc
gpg --show-keys --with-fingerprint /tmp/aproximity-flow.asc
```

Сверьте отпечаток с `AFLOW_RUNNER_APT_KEY_FINGERPRINT`. Только после этого:

```sh
sudo install -m 0644 /tmp/aproximity-flow.asc /etc/apt/keyrings/aproximity-flow.asc
echo "deb [signed-by=/etc/apt/keyrings/aproximity-flow.asc] $APT_URL $DISTRIBUTION $COMPONENT" | sudo tee /etc/apt/sources.list.d/aproximity-flow.list
sudo apt-get update
sudo apt-get install aproximity-runner
```

Для закрытого репозитория создайте `/etc/apt/auth.conf.d/aproximity-flow.conf` с правами `0600`:

```text
machine artifacts.example
login reader
password REPLACE
```

Пароль в URL репозитория не входит.

## Дальше

Зарегистрируйте раннер и включите службу. Пока нет `/etc/aflow/runner.json`, systemd условие не даёт службе крутиться в цикле.

```sh
systemctl status aproximity-runner --no-pager
```

Обновление: `sudo apt-get install --only-upgrade aproximity-runner`. Если служба включена и identity сохранена, пакет запускает её снова. Журнал остаётся на диске.
