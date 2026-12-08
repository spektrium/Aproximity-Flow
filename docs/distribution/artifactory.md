# JFrog Artifactory

Нужны три локальных репозитория: Docker, Debian и Generic. Имена задаются параметрами и не зашиты в один формат URL.

Для выпуска всех компонентов и продвижения канала используйте [Woodpecker release](../ci/release-process.md). Ниже описана отдельная ручная операция с Generic.

## Generic

`ARTIFACTORY_URL` — корень Artifactory, например `https://artifactory.example/artifactory`. `GENERIC_REPOSITORY` — имя репозитория.

```sh
export ARTIFACTORY_URL=https://artifactory.example/artifactory
export ARTIFACTORY_TOKEN=...
export GENERIC_REPOSITORY=flow-generic
VERSION=0.2.0 RELEASE_CHANNEL=testing RELEASE_SIGNING_PUBLIC_KEY_FILE="$PWD/keys/release-public.pem" make publish-release
```

Токен передаётся заголовком. Скрипт проверяет подпись, канал, версию и файлы по подписанным контрольным суммам. Объекты версии загружаются только при ответе 404 на проверку наличия. Манифест версии публикуется после файлов, затем обновляется указатель `testing/manifest.json`.

На сервере Flow:

```text
AFLOW_RUNNER_DISTRIBUTION_URL=https://artifactory.example/artifactory/flow-generic
AFLOW_RUNNER_RELEASE_CHANNEL=stable
```

Токен чтения, если репозиторий закрытый, задаётся `AFLOW_RUNNER_DISTRIBUTION_TOKEN`. В браузер и в команду установки он не попадает.

## Сеть

Допускается частный адрес Artifactory. Адреса metadata `169.254.169.254` и `metadata.google.internal` отклоняются. Загрузка манифеста идёт напрямую на настроенный хост и не использует HTTP-прокси: так проще удержать проверку адреса.
