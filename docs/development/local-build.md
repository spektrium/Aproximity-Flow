# Локальная сборка

Сборка выполняется на машине с исходниками. Production-сервер исходники не клонирует.

## Требования

- Go 1.27.5.
- Node.js 24, если собирается клиент или образ сервера.
- `dpkg-deb` для пакетов.
- Docker и BuildKit для образов. Без Docker цели `images` и `publish-images` не выполняются.

## Команды

Из корня репозитория:

```sh
make help
make test
VERSION=0.2.0 RELEASE_CHANNEL=testing RELEASE_BASE_URL=https://artifacts.example/artifactory/flow-generic make release
```

`make release` кладёт бинарники, пакеты, `SHA256SUMS`, `sbom.spdx.json` и `manifest.json` в `dist/release/`. Каталог `dist/` не коммитится.

Подпись:

```sh
make keys
VERSION=0.2.0 RELEASE_CHANNEL=testing RELEASE_BASE_URL=https://artifacts.example/artifactory/flow-generic \
  RELEASE_SIGNING_KEY_FILE=$PWD/keys/release-private.pem make release
RELEASE_SIGNING_PUBLIC_KEY_FILE=$PWD/keys/release-public.pem make verify-release
```

Закрытый ключ остаётся в `keys/`. В пакет и в образ он не входит.

## Параметры

`VERSION`, `REVISION`, `CHANNEL`, `CREATED`, `TARGET_ARCH`, `TARGET_PLATFORMS`, `REGISTRY`, `IMAGE_NAMESPACE`, `ARTIFACTORY_URL`, `DEBIAN_REPOSITORY`, `GENERIC_REPOSITORY`, `RELEASE_CHANNEL`, `RELEASE_BASE_URL`, `BUILD_CA_FILE`.

`CREATED` — время сборки в метке OCI и в бинарнике, формат `2026-12-03T16:08:00Z`. Пустое значение метку времени в бинарник не пишет. Для повторяемой сборки задайте одно и то же значение.

`make images` собирает локальные образы. Если сборка через прокси требует дополнительного доверенного CA, передайте `BUILD_CA_FILE` с путём к PEM-bundle. BuildKit использует его при загрузке зависимостей без добавления файла в итоговый образ.

`make verify-release` проверяет подпись и сверяет фактические бинарники и DEB с подписанными размером и SHA-256. `SHA256SUMS` переносим вместе с каталогом `dist/release/` и проверяется из его корня. Ручной workflow GitHub Actions сохраняет результат сборки в Actions artifacts. Публикация в registry и Artifactory выполняется отдельной командой.

Учётные данные в Makefile не записаны. Публикация читает `REGISTRY_USERNAME`, `REGISTRY_TOKEN` и `ARTIFACTORY_TOKEN` из окружения.

## Ожидаемый результат

`make test` завершается кодом 0. `dist/release/binaries/linux-amd64/aproximity-runner` печатает заданную версию. `dpkg-deb -I` показывает пакет `aproximity-runner`.

## Если сборка не прошла

- `VERSION=dev` или пустой `RELEASE_BASE_URL` не создают манифест. Задайте версию и базовый HTTPS-адрес.
- `dpkg-deb: command not found`: пакет Debian на этой машине не собрать.
- `docker: command not found`: образы на этой машине не собрать. Бинарник и пакет от Docker не зависят.

## Build and run from source

Use Go from go.mod, Node 24 with npm, Make, Git, Docker with Compose v2 and PostgreSQL 18.7. On Linux install dpkg tools for packaging. From a clean checkout run the following in a disposable environment. The development stack has fixture credentials and publishes ports 5432 and 8080. Keep it off shared networks.

```sh
make web-install
make check build
docker compose -f deployments/compose/compose.yaml up -d postgres
export AFLOW_DATABASE_URL='postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable'
export AFLOW_AUTO_MIGRATE=true AFLOW_WEB_DIR=web/dist AFLOW_HTTP_ADDR=127.0.0.1:8080
export AFLOW_CREDENTIAL_KEY="$(openssl rand -base64 32)"
export AFLOW_BOOTSTRAP_TOKEN="$(openssl rand -hex 32)"
bin/aproximity-server
```

Save the generated token privately before starting the process. Use it at /setup. In another terminal run the following.

```sh
bin/flow lint examples/docs/first-run.yaml
bin/aproximity-runner --help
make deb sbom images VERSION=0.3.2-rc.1 CHANNEL=testing
```

Use a dedicated empty test database for `AFLOW_TEST_DATABASE_URL` and run `make integration`. The [CI workflow](../../.github/workflows/ci.yml) supplies browser test settings and the optional Ansible fixture. Follow the [documentation build](../portal/contributing.md) for the hash-pinned Python environment and strict MkDocs checks. GitHub release dispatch is build-only. Protected version tags can publish after required checks and release environment approval.
