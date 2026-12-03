# Отдельный бинарник

Дополнительный способ, если пакет не используется.

```sh
curl -fsSL -H "Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN" -o aproximity-runner "$URL"
sha256sum -c <<<"$SHA256  aproximity-runner"
chmod 0755 aproximity-runner
sudo install -m 0755 aproximity-runner /usr/local/bin/aproximity-runner
sudo /usr/local/bin/aproximity-runner service install
```

`service install` создаёт пользователя `aflow`, если его нет, и записывает юнит. Существующий `/etc/aflow/runner.json` не затирается.

Доступ к Docker для пользователя `aflow` настраивается отдельно: `sudo usermod -aG docker aflow`. Это доступ к демону хоста.

Службу включайте после регистрации.
