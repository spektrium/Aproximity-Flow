# Установка Aproximity Flow из релиза

Нужны Docker Engine и Docker Compose v2 на Linux и доступ к опубликованным HTTPS endpoints. Для DEB-раннера нужна Linux VM с systemd, Docker и APT. Для установки используйте конкретную версию. Публичный Ed25519-ключ сверяйте по доверенному каналу, например с администратором установки.

## Скачать и проверить

Подставьте адрес Generic из своего окружения, версию и нужный компонент `server` или `runner`.

```sh
generic=https://artifacts.example.net/artifactory/flow-generic
version=0.2.0-rc.1
component=server
base="$generic/releases/$version"
bundle="deployment/$component/aflow-$component-deploy-$version.tar.gz"
mkdir -p "$(dirname "$bundle")"
curl --fail --remote-name "$base/manifest.json"
curl --fail --remote-name "$base/SHA256SUMS"
curl --fail --output "$bundle" "$base/$bundle"
awk -v path="$bundle" '$2 == path { print; found++ } END { if (found != 1) exit 1 }' SHA256SUMS > bundle.sum
sha256sum -c bundle.sum
tar -xzf "$bundle"
```

На административной машине с release tool проверьте подпись `manifest.json` через `release verify --manifest manifest.json --key <доверенный-public.pem>`. Сравните ожидаемый Git SHA и хеш скачанного архива с полями `commit` и `artifacts[].sha256` подписанного JSON. В серверном архиве `release-public.pem` должен совпасть с доверенным ключом. Для закрытых репозиториев используйте read-only credentials в защищённом curl config или `.netrc` с правами 0600. Не записывайте их в команду, историю или архив.

## Сервер

```sh
cd server
cp .env.example .env
chmod 0600 .env
```

Укажите `AFLOW_PUBLIC_URL` с HTTPS, задайте новые `POSTGRES_PASSWORD`, `AFLOW_BOOTSTRAP_TOKEN` и `AFLOW_CREDENTIAL_KEY` (32 случайных байта в base64, `openssl rand -base64 32`). Обновите пароль в `AFLOW_DATABASE_URL` с URL-encoding, если нужны спецсимволы. Пример использует `sslmode=require`. Для проверки личности PostgreSQL используйте `verify-full` и доверенный CA. Подготовьте `postgres-tls/server.crt` и `server.key`. PostgreSQL должен иметь право читать ключ, например root:999 с режимом 0640 для официального Debian-образа, с проверкой UID/GID на вашем хосте. С external PostgreSQL задайте `COMPOSE_FILE=compose.external-db.yaml:compose.distribution.yaml` и DSN с TLS.

Внутренний CA Artifactory поместите в `certs/artifactory-ca.pem` и задайте `AFLOW_RUNNER_DISTRIBUTION_CA_FILE=/etc/aflow/distribution/artifactory-ca.pem`. Для приватного Generic сохраните только read-only `AFLOW_RUNNER_DISTRIBUTION_TOKEN` в `.env`. Публичный release PEM уже подключён read-only. Registry CA установите в Docker daemon хоста.

```sh
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
curl --fail http://127.0.0.1:8080/readyz
```

На первом запуске применяются миграции. Ожидаются healthy для сервера и PostgreSQL, HTML на `/` и готовность на `/readyz`. Завершите bootstrap администратора через HTTPS. Храните резервные копии PostgreSQL и тома артефактов. При обновлении сначала сделайте резервную копию, затем смените versioned tag и выполните `docker compose pull && docker compose up -d --wait`.

## Traefik и сеть

По умолчанию сервер опубликован на `127.0.0.1:8080`. Установите `traefik.dynamic.example.yaml` из server bundle, измените домен, `websecure` и имя resolver. Для Traefik на другом хосте укажите приватный IP сервера в `AFLOW_PUBLISH_ADDR` и разрешите этот порт только с адресов Traefik. Для Traefik в контейнере `127.0.0.1` означает сеть самого контейнера. Используйте доступный из его сети backend. Укажите точные CIDR reverse proxy в `AFLOW_TRUSTED_PROXIES`. PostgreSQL порт Compose наружу не публикуется.

Проксируйте `/api/v1/` и `/runner/v1/` от корня origin, включите TLS и корректный `X-Forwarded-Proto`. Оставьте потоковый вывод SSE без buffering, настройте write/response timeouts дольше long polling и потока логов. Ограничения на request body должны пропускать настроенный размер артефактов. Проверяйте readiness и runner `doctor` через публичный HTTPS. Сервис Flow в CI не должен использовать логины, ключи или токены production.

## Docker runner

Распакуйте runner bundle, создайте `.env` из `.env.example` с правами 0600 и укажите `AFLOW_RUNNER_SERVER`. Для частного CA сервера положите PEM в `certs/flow-ca.pem` и задайте `AFLOW_RUNNER_CA_FILE=/etc/aflow/tls/flow-ca.pem`. Авторизуйте Docker read-only identity через stdin при закрытом Docker registry.

Создайте enrollment token в UI Flow и передайте его через stdin один раз.

```sh
docker compose pull
printf '%s\n' "$TOKEN" | docker compose run --rm -T runner register \
  --server https://flow.example --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
unset TOKEN
docker compose up -d
docker compose exec -T runner doctor --config /etc/aflow/runner.json
```

Раннер должен появиться online. Сохраняйте `runner-config` и `runner-state` при обновлении. `compose.trusted.yaml:compose.ca.yaml` позволяет выделенному protected runner выдавать сокет только при гранте сервера. `compose.nosocket.yaml:compose.ca.yaml` подходит для регистрации и heartbeat, выполнение jobs требует Docker.

## DEB-раннер

Проверьте fingerprint JFrog GPG-ключа, поместите его в отдельный keyring и используйте настройку `signed-by=` для Debian repository. Пример без credentials.

```sh
sudo install -m 0644 flow-apt.gpg /usr/share/keyrings/flow-apt.gpg
printf '%s\n' 'deb [signed-by=/usr/share/keyrings/flow-apt.gpg] https://artifacts.example.net/artifactory/flow-debian-local noble main' |
  sudo tee /etc/apt/sources.list.d/aproximity-flow.list >/dev/null
sudo apt-get update
sudo apt-get install aproximity-runner=0.2.0-rc.1
printf '%s\n' "$TOKEN" | sudo -u aflow aproximity-runner register \
  --server https://flow.example --token-stdin \
  --config /etc/aflow/runner.json --data-dir /var/lib/aflow/state
unset TOKEN
sudo usermod -aG docker aflow
sudo systemctl enable --now aproximity-runner
sudo -u aflow aproximity-runner doctor --config /etc/aflow/runner.json
```

При закрытом APT передайте read-only credentials через `/etc/apt/auth.conf.d/` с правами 0600. Установка отдельного DEB возможна через `sudo apt-get install ./aproximity-runner_<version>_<arch>.deb` после проверки подписанного checksum. Пакет сохраняет существующую identity. Для обновления выберите целевую версию, дождитесь завершения попыток и перезапустите сервис после установки.

## Первый запуск

Создайте проект в UI. Если организаций ещё не было, bootstrap уже создал `Default`. Добавьте тестовый документ, сохраните его и запустите вручную. Убедитесь, что задача завершилась успешно и файл `smoke.txt` скачивается.

```yaml
version: 2
on:
  manual: true
jobs:
  smoke:
    image: alpine:3.22
    steps:
      - run: echo release-smoke-ok > smoke.txt
    artifacts:
      paths: [smoke.txt]
```
