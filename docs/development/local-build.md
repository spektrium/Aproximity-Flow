# Локальная сборка

Сборка выполняется на машине с исходниками. Production-сервер исходники не клонирует.

## Требования

- Go 1.27.4.
- Node.js 24, если собирается клиент или образ сервера.
- `dpkg-deb` для пакетов.
- Docker и BuildKit для образов. Без Docker цели `images` и `publish-images` не выполняются.

## Команды

Из корня репозитория:

```sh
make help
make test
VERSION=0.3.0 RELEASE_CHANNEL=stable RELEASE_BASE_URL=https://artifacts.example/artifactory/flow-generic make release
```

`make release` кладёт бинарники, пакеты, `SHA256SUMS`, `sbom.spdx.json` и `manifest.json` в `dist/release/`. Каталог `dist/` не коммитится.

Подпись:

```sh
make keys
VERSION=0.3.0 RELEASE_CHANNEL=stable RELEASE_BASE_URL=https://artifacts.example/artifactory/flow-generic \
  RELEASE_SIGNING_KEY_FILE=$PWD/keys/release-private.pem make release
RELEASE_SIGNING_PUBLIC_KEY_FILE=$PWD/keys/release-public.pem make verify-release
```

Закрытый ключ остаётся в `keys/`. В пакет и в образ он не входит.

## Параметры

`VERSION`, `REVISION`, `CHANNEL`, `CREATED`, `TARGET_ARCH`, `TARGET_PLATFORMS`, `REGISTRY`, `IMAGE_NAMESPACE`, `ARTIFACTORY_URL`, `DEBIAN_REPOSITORY`, `GENERIC_REPOSITORY`, `RELEASE_CHANNEL`, `RELEASE_BASE_URL`.

`CREATED` — время сборки в метке OCI и в бинарнике, формат `2026-12-03T16:08:00Z`. Пустое значение метку времени в бинарник не пишет. Для повторяемой сборки задайте одно и то же значение.

Учётные данные в Makefile не записаны. Публикация читает `REGISTRY_USERNAME`, `REGISTRY_TOKEN` и `ARTIFACTORY_TOKEN` из окружения.

## Ожидаемый результат

`make test` завершается кодом 0. `dist/release/binaries/linux-amd64/aproximity-runner` печатает заданную версию. `dpkg-deb -I` показывает пакет `aproximity-runner`.

## Если сборка не прошла

- `VERSION=dev` или пустой `RELEASE_BASE_URL` не создают манифест. Задайте версию и базовый HTTPS-адрес.
- `dpkg-deb: command not found`: пакет Debian на этой машине не собрать.
- `docker: command not found`: образы на этой машине не собрать. Бинарник и пакет от Docker не зависят.
