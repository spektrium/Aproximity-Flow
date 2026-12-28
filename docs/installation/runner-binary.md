# Отдельный бинарник

Дополнительный способ, если пакет не используется.

Публичный архив GitHub Release, когда он есть: `aproximity-runner_<version>_linux_amd64.tar.gz` или `aproximity-runner_<version>_linux_arm64.tar.gz`. Внутри лежат `aproximity-runner`, `LICENSE` и `THIRD_PARTY_NOTICES.md`. Сверьте `SHA256SUMS` скачанного архива, распакуйте его и проверяйте бинарник из архива. `aproximity-runner version` печатает версию. Windows и macOS этим архивом не поставляются.

Публичный архив сначала проверяют и распаковывают. Частный канал по-прежнему отдаёт бинарник через короткоживущий допуск Flow.

```sh
(
  set -eu
  curl -fsSL -o aproximity-runner_0.4.0_linux_amd64.tar.gz 'https://github.com/spektrium/Aproximity-Flow/releases/download/v0.4.0/aproximity-runner_0.4.0_linux_amd64.tar.gz'
  echo 'SHA256  aproximity-runner_0.4.0_linux_amd64.tar.gz' | sha256sum -c -
  tar -tzf aproximity-runner_0.4.0_linux_amd64.tar.gz | grep -qx aproximity-runner
  tar -xzf aproximity-runner_0.4.0_linux_amd64.tar.gz --no-same-owner aproximity-runner
  test -f aproximity-runner && test ! -L aproximity-runner
  chmod 0755 aproximity-runner
  sudo install -m 0755 aproximity-runner /usr/local/bin/aproximity-runner
  sudo /usr/local/bin/aproximity-runner service install
)
```

`service install` создаёт пользователя `aflow`, если его нет, записывает юнит и назначает `/etc/aflow` и `/var/lib/aflow` этому пользователю с режимом `0700`. Существующий `/etc/aflow/runner.json` не затирается.

Доступ к Docker для пользователя `aflow` настраивается отдельно: `sudo usermod -aG docker aflow`. Это доступ к демону хоста.

Службу включайте после регистрации.
