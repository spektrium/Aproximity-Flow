# JFrog Artifactory

Нужны три локальных репозитория: Docker, Debian и Generic. Имена задаются параметрами и не зашиты в один формат URL.

## Generic

`ARTIFACTORY_URL` — корень Artifactory, например `https://artifactory.example/artifactory`. `GENERIC_REPOSITORY` — имя репозитория.

```sh
export ARTIFACTORY_URL=https://artifactory.example/artifactory
export ARTIFACTORY_TOKEN=...
export GENERIC_REPOSITORY=flow-generic
VERSION=0.3.0 RELEASE_CHANNEL=stable make publish-release
```

Токен передаётся заголовком. Скрипт не включает `set -x` и не печатает токен. Объект в `releases/0.3.0/` при ответе 200 не заменяется. Файл `stable/manifest.json` — указатель канала и может быть обновлён.

На сервере Flow:

```text
AFLOW_RUNNER_DISTRIBUTION_URL=https://artifactory.example/artifactory/flow-generic
AFLOW_RUNNER_RELEASE_CHANNEL=stable
```

Токен чтения, если репозиторий закрытый, задаётся `AFLOW_RUNNER_DISTRIBUTION_TOKEN`. В браузер и в команду установки он не попадает.

## Сеть

Допускается частный адрес Artifactory. Адреса metadata `169.254.169.254` и `metadata.google.internal` отклоняются. Загрузка манифеста идёт напрямую на настроенный хост и не использует HTTP-прокси: так проще удержать проверку адреса.
