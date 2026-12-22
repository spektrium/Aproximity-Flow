# Отдельный бинарник

Дополнительный способ, если пакет не используется.

Публичный архив GitHub Release, когда он есть: `aproximity-runner_<version>_linux_amd64.tar.gz` или `aproximity-runner_<version>_linux_arm64.tar.gz`. Внутри лежат `aproximity-runner`, `LICENSE` и `THIRD_PARTY_NOTICES.md`. Сверьте `SHA256SUMS` скачанного архива, распакуйте его и проверяйте бинарник из архива. `aproximity-runner version` печатает версию. Windows и macOS этим архивом не поставляются.

```sh
curl -fsSL -H "Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN" -o aproximity-runner "$URL"
sha256sum -c <<<"$SHA256  aproximity-runner"
chmod 0755 aproximity-runner
sudo install -m 0755 aproximity-runner /usr/local/bin/aproximity-runner
sudo /usr/local/bin/aproximity-runner service install
```

`service install` создаёт пользователя `aflow`, если его нет, записывает юнит и назначает `/etc/aflow` и `/var/lib/aflow` этому пользователю с режимом `0700`. Существующий `/etc/aflow/runner.json` не затирается.

Доступ к Docker для пользователя `aflow` настраивается отдельно: `sudo usermod -aG docker aflow`. Это доступ к демону хоста.

Службу включайте после регистрации.
