# JFrog Artifactory для релизов Flow

## Репозитории и адреса

| Репозиторий | Тип | Пример адреса для клиентов |
|---|---|---|
| `flow-docker-local` | Docker local | `docker.example.net/aproximity/server:0.2.0` |
| `flow-debian-local` | Debian local | `https://artifacts.example.net/artifactory/flow-debian-local` |
| `flow-generic` | Generic local | `https://artifacts.example.net/artifactory/flow-generic` |

Настройте Docker subdomain или выделенный port так, чтобы запрос к `https://docker.example.net/v2/` попадал в целевой Docker repository. `REGISTRY` принимает имя host и порт. С URI `https://artifacts.example.net/artifactory` работают HTTP PUT/GET и Debian index. Если JFrog доступен за read-only прокси или virtual repository, задайте публичный base для Generic в `RELEASE_BASE_URL` и проверьте его доступность клиентам.

На стороне Debian настройте дистрибутив `noble`, компонент `main`, архитектуры `amd64` и `arm64`. При загрузке CI выставляет matrix properties `deb.distribution`, `deb.component`, `deb.architecture`. Убедитесь, что после PUT JFrog публикует `dists/noble/main/binary-<arch>/Packages.gz` и Debian `InRelease` или `Release.gpg`. Настройте в JFrog отдельный GPG-ключ подписи индекса APT и передайте клиентам публичный ключ с fingerprint через доверенный канал. Ed25519-ключ Flow подписывает JSON-манифест релиза.

## Права

- Read-only identity читает Docker images, Debian indexes/packages и Generic manifests/artifacts. Отдельно проверьте, что попытка PUT этой identity отклоняется.
- Publisher получает Read и Deploy/Cache на versioned Generic paths, Debian pool и Docker. У него нет Delete/Overwrite на immutable paths. Для Generic `testing/manifest.json`, `stable/manifest.json` и Docker manifests конкретных тегов `testing`, `stable` используйте отдельные path-scoped permissions на обновление. Проверьте include/exclude patterns на тестовом наборе Docker и убедитесь, что они не открывают overwrite version-tags. Отдельные выдающие токены и GPG signing keys принадлежат техническим учётным записям.
- Проверьте с администратором поведение PUT уже существующего объекта и видимость 404 только при отсутствии объекта. Read-back запросам нужен прямой HTTPS endpoint. Редиректы publisher не проходит.

## Ожидаемые артефакты

```text
docker.example.net/aproximity/{server,runner}:0.2.0-rc.1
docker.example.net/aproximity/{server,runner}:testing
flow-debian-local/pool/aproximity-runner_0.2.0-rc.1_{amd64,arm64}.deb
flow-debian-local/dists/noble/main/binary-{amd64,arm64}/Packages.gz
flow-generic/releases/0.2.0-rc.1/binaries/linux-{amd64,arm64}/aproximity-runner
flow-generic/releases/0.2.0-rc.1/deb/aproximity-runner_0.2.0-rc.1_{amd64,arm64}.deb
flow-generic/releases/0.2.0-rc.1/deployment/{server,runner}/aflow-<component>-deploy-0.2.0-rc.1.tar.gz
flow-generic/releases/0.2.0-rc.1/{SHA256SUMS,manifest.json,sbom.spdx.json,release-notes.md}
flow-generic/testing/manifest.json
```

Первый выпуск проведите с отдельными проверочными репозиториями и hostname. Используйте [проверки целостности и приёмку](release-process.md).
