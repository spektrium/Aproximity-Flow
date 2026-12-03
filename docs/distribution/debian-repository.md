# Debian-репозиторий

Создайте в Artifactory локальный репозиторий типа Debian. Подпись `Release` настраивается в самом репозитории: у разных версий Artifactory это GPG-ключ репозитория. Этот репозиторий не подставляет вымышленный API.

Загрузка пакета — документированный PUT с matrix-параметрами:

```text
PUT /artifactory/<repo>/pool/<file>.deb;deb.distribution=bookworm;deb.component=main;deb.architecture=amd64
```

Команда:

```sh
export ARTIFACTORY_URL=https://artifactory.example/artifactory
export ARTIFACTORY_TOKEN=...
export DEBIAN_REPOSITORY=debian-local
export DEBIAN_DISTRIBUTION=bookworm
export DEBIAN_COMPONENT=main
VERSION=0.2.0 make publish-deb
```

После загрузки скрипт запрашивает `dists/bookworm/InRelease`, а если его нет — `Release`. Отсутствие обоих файлов останавливает публикацию. `trusted=yes` не используется.

На сервере Flow задайте `AFLOW_RUNNER_APT_URL`, `AFLOW_RUNNER_APT_DISTRIBUTION`, `AFLOW_RUNNER_APT_COMPONENT`, `AFLOW_RUNNER_APT_KEY_URL`, `AFLOW_RUNNER_APT_KEY_FINGERPRINT` и `AFLOW_RUNNER_APT_PACKAGE`. Адрес ключа должен быть на том же хосте, что и репозиторий.

Для закрытого репозитория клиент создаёт `/etc/apt/auth.conf.d/aproximity-flow.conf` с правами `0600`. Пароль не входит в строку `deb`. Достаточно учётной записи с правом чтения.
