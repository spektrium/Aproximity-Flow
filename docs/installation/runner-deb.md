# Локальный пакет DEB

Пакет скачивается командой из мастера. В команде короткоживущий допуск Flow, не постоянный токен Artifactory.

```sh
curl -fsSL -H "Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN" -o aproximity-runner.deb "$URL"
sha256sum -c <<<"$SHA256  aproximity-runner.deb"
sudo apt-get install ./aproximity-runner.deb
```

Публичный файл GitHub Release называется `aproximity-runner_<version>_amd64.deb` или `aproximity-runner_<version>_arm64.deb`. Сверьте его со строкой в `SHA256SUMS` до `apt-get install`. Подписанный канал JFrog использует те же имена пакетов и Debian-порядок `0.4.0~beta.1`, затем `0.4.0~rc.1`, затем `0.4.0`.

Ожидаемый результат: `dpkg -l aproximity-runner` показывает запрошенную версию, бинарник лежит в `/usr/bin/aproximity-runner`, юнит установлен, служба не запущена.

Регистрация — отдельный шаг. Пакет раннер не регистрирует и сервер во время `apt-get install` не требует. После установки на терминале:

```sh
sudo aproximity-runner
```

Команда запускает интерактивную регистрацию, если `/etc/aflow/runner.json` ещё нет. Для автоматизации используйте `aproximity-runner enroll --token-stdin`.
