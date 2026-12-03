# Локальный пакет DEB

Пакет скачивается командой из мастера. В команде короткоживущий допуск Flow, не постоянный токен Artifactory.

```sh
curl -fsSL -H "Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN" -o aproximity-runner.deb "$URL"
sha256sum -c <<<"$SHA256  aproximity-runner.deb"
sudo apt-get install ./aproximity-runner.deb
```

Ожидаемый результат: `dpkg -l aproximity-runner` показывает запрошенную версию, бинарник лежит в `/usr/bin/aproximity-runner`, юнит установлен, служба не запущена.

Регистрация — отдельный шаг. Пакет раннер не регистрирует и сервер во время `apt-get install` не требует.
