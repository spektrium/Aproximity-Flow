# Локальный пакет DEB

Если частный Distribution не настроен, мастер скачивает публичный пакет GitHub Release. Команда останавливается при ошибке загрузки или неверной сумме.

```sh
(
  set -eu
  curl -fsSL -o aproximity-runner_0.4.5_amd64.deb 'https://github.com/spektrium/Aproximity-Flow/releases/download/v0.4.5/aproximity-runner_0.4.5_amd64.deb'
  echo 'SHA256  aproximity-runner_0.4.5_amd64.deb' | sha256sum -c -
  sudo apt-get install ./aproximity-runner_0.4.5_amd64.deb
)
```

Подставьте SHA-256 из `release-manifest.json` или `SHA256SUMS` того же релиза. Для arm64 используйте `aproximity-runner_0.4.5_arm64.deb`. Архитектуру удалённого хоста смотрите командами `dpkg --print-architecture` или `uname -m`, не по браузеру.

Если настроен частный подписанный источник, пакет скачивается командой из мастера. В команде короткоживущий допуск Flow, не постоянный токен Artifactory. Допуск привязан к типу артефакта.

```sh
(
  set -eu
  curl -fsSL -H "Authorization: Bearer $AFLOW_DOWNLOAD_TOKEN" -o aproximity-runner.deb "$URL"
  echo "$SHA256  aproximity-runner.deb" | sha256sum -c -
  sudo apt-get install ./aproximity-runner.deb
)
```

Публичный файл GitHub Release называется `aproximity-runner_<version>_amd64.deb` или `aproximity-runner_<version>_arm64.deb`. Сверьте его со строкой в `SHA256SUMS` до `apt-get install`. Подписанный канал JFrog использует те же имена пакетов и Debian-порядок `0.4.5~beta.1`, затем `0.4.5~rc.1`, затем `0.4.5`.

Ожидаемый результат: `dpkg -l aproximity-runner` показывает запрошенную версию, бинарник лежит в `/usr/bin/aproximity-runner`, юнит установлен, служба не запущена.

Регистрация — отдельный шаг. Пакет раннер не регистрирует и сервер во время `apt-get install` не требует. После установки на терминале:

```sh
sudo aproximity-runner
```

Команда запускает интерактивную регистрацию, если `/etc/aflow/runner.json` ещё нет. Для автоматизации используйте `aproximity-runner enroll --token-stdin`.
