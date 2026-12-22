# Выпуск и приёмка релиза

## GitHub

A version tag push is the release. `workflow_dispatch` builds the same packaging path and writes a plan. It does not push to GHCR, create a GitHub Release, or move documentation. The candidate for that rehearsal is `v<changelog>-rc.1`. While the changelog starts at 0.4.0, the candidate is `v0.4.0-rc.1`. That string is not a published product version until the owner tags it. The owner inserts the next heading with `scripts/github/prepare-changelog.sh`, replaces the placeholder notes, and runs `scripts/github/prepare-release.sh X.Y.Z` before tagging. This repository does not assign that number here. Do not create an empty GitHub Release by hand. The pipeline creates or completes a draft after the quality gate.

Supported tags are `vX.Y.Z`, `vX.Y.Z-rc.N` and `vX.Y.Z-beta.N`. Debian orders them as `X.Y.Z~beta.N`, then `X.Y.Z~rc.N`, then `X.Y.Z`. Alpha and build metadata are not release channels.

The release workflow calls reusable CI, documentation verification and packaging, then a quality gate. Publication runs only for a tag push in `spektrium/Aproximity-Flow`, after the gate, in the `release` environment. It publishes three images, `server`, `runner` and `docs`, from the already built OCI archives. Pages deployment is a separate workflow and is not part of the release job. Recovery is [release-recovery.md](../operations/release-recovery.md). The signed Woodpecker and JFrog channel below stays separate. Do not mirror public prerelease tags into the stable-only Woodpecker tag trigger.

## Обязательные проверки GitHub

Имена jobs: `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `ci / security`, `ci / workflows`, `documentation / verify`. На `main` публикация Pages — `pages / deploy` после `pages / documentation / verify`. Workflow `release` на pull request не запускается и required check для `main` не заменяет.

Настройки репозитория этим текстом не меняются. Владелец включает их в ruleset ветки `main` и отдельный ruleset тегов `v*`. Пошаговый список — [owner checklist](../../artifacts/audit/production-release-pipeline/OWNER-CHECKLIST.md).

1. Откройте Settings → Rules → Rulesets → New branch ruleset.
2. Enforcement: Active. Target: branch `main`.
3. Restrict deletions. Block force pushes.
4. Require a pull request before merging. Один maintainer должен иметь возможность одобрить собственный выпуск через environment `release` без второго обязательного рецензента, которого в проекте нет.
5. Require status checks to pass. Добавьте семь имён выше именно так, как их показывает GitHub после хотя бы одного зелёного прогона.
6. Сохраните ruleset. Проверка — pull request в `main` не мержится, пока эти checks не зелёные, а `git push --force` в `main` отклоняется.

`paths-ignore` у `ci` не запускает эти jobs, если diff состоит только из документации. Для такого PR обязательной остаётся `documentation / verify`. Не помечайте docs-only PR успешным по отсутствию CI jobs.

Фиксированные HIGH и CRITICAL в release-образах останавливают сборку. Неисправленные записываются и сами по себе сборку не останавливают. Исключение в `security/vulnerability-exceptions.json` содержит id, причину, срок и принявшего риск. Просроченное исключение останавливает сборку. Уровень SLSA не заявляется.

## Запуск

У Woodpecker CLI 3.21.0 `pipeline create` принимает `--branch` и повторяемый `--var`. Установите `WOODPECKER_SERVER` и `WOODPECKER_TOKEN` через локальное защищённое окружение. Имя в командах — приватный release-репозиторий Woodpecker.

```sh
release_repo=platform/Aproximity-Flow-release
woodpecker-cli pipeline create --branch main "$release_repo"
woodpecker-cli pipeline create --branch main --var AFLOW_CI_ACTION=integration "$release_repo"
woodpecker-cli pipeline create --branch main --var AFLOW_CI_ACTION=release \
  --var VERSION=0.3.1-rc.1 --var RELEASE_CHANNEL=testing "$release_repo"
```

Для multiarch укажите `TARGET_PLATFORMS=linux/amd64,linux/arm64` в UI Manual Variables или в `scripts/ci/release.env`. CLI использует CSV-разделение для `--var`. Выберите prerelease-версию для первого testing выпуска, чтобы оставить финальный `0.3.1` свободным.

Выпускайте stable из одобренного SHA защищённой ветки приватного репозитория. Пример использует настроенный Git remote `release`.

```sh
git fetch release main
git tag -a v0.3.1 release/main -m 'Aproximity Flow 0.3.1'
git push release refs/tags/v0.3.1
```

Версия в имени DEB, OCI tag и манифесте остаётся `0.3.1-rc.1`. Метаданные APT используют `0.3.1~rc.1`, поэтому стабильная версия `0.3.1` устанавливается как обновление. Publisher проверяет именно Debian-версию в индексе.

Тег сверяется с ref и SHA checkout. Manual release сверяет ветку и SHA. Push без тега выполняет только check. В CI Buildx создаёт OCI archives, amd64-образ из этих слоёв запускается в production Compose, а publisher переносит OCI manifests без изменения digest. В режиме multiarch проверяется манифест arm64 и его architecture. Приёмка arm64 runtime проводится на ARM VM.

## Порядок публикации

1. Check проверяет Go и frontend, примеры пайплайнов, shell и Compose. Integration выполняется на изолированной базе PostgreSQL с реальным Docker.
2. Build собирает два бинарника, пакеты DEB, SPDX и OCI. Smoke устанавливает и обновляет amd64 DEB, проверяет метаданные обоих пакетов, запускает production Compose с PostgreSQL TLS, открывает frontend, регистрирует раннер и проверяет запуск с артефактом.
3. Publisher проверяет OCI, готовит Compose bundles, подписывает манифест Ed25519, сверяет подписанные файлы и SHA256SUMS. Сначала проверяются все immutable paths на отсутствие или совпадение. Затем файлы загружаются и считываются обратно с проверкой байтов, OCI manifests сверяются по digest, APT индекс проверяется по версии, архитектуре и SHA256.
4. Обновляются OCI channel tags, после них — подписанный указатель Generic `<channel>/manifest.json`. Указатель Generic определяет текущее состояние канала для Flow. Все versioned URLs продолжают работать независимо от указателя.

Хеш commit, номер версии и digest обоих образов печатаются в конце. Манифест содержит протокол 1–2, требование Module ABI 1–3, платформы OCI, URL, размеры и SHA256 подписанных файлов. Флаг сборки `--module-abi 1` по-прежнему только включает это требование: единица здесь не номер ABI. Сервер объявляет раннеру `module_abi_max` 3. Файлы `SHA256SUMS` и `manifest.json` лежат рядом, контрольные суммы артефактов подписаны внутри манифеста.

## Воспроизводимая приёмка на тестовой инфраструктуре

Используйте одноразовый проект и JFrog репозитории с правами, идентичными release. Результат каждого пункта помечайте **PASS**, **FAIL**, **BLOCKED** или **NOT RUN**.

Перед подключением JFrog проверьте publisher локально. Нужны Docker, Compose, Skopeo, Python 3 и каталог `dist` после шага `build-and-smoke`.

```sh
sh tests/ci/publish-acceptance.sh /path/to/dist
```

Стенд запускает временный TLS OCI registry и локальную имитацию Generic и Debian API. Он использует тестовые ключи и проверяет порядок продвижения, digest, отклонение перезаписи и повтор после отказа Debian. Проверку GPG-подписи настоящего APT индекса и права Artifactory выполните на staging.

| Проверка | Как воспроизвести | Ожидаемый результат |
|---|---|---|
| YAML | `woodpecker-cli lint --strict .woodpecker` | Все три конфигурации валидны |
| Push, PR, manual check | По одному запуску каждого события, проверьте план и агент в UI | Только check, без секретов и host volumes. Попытка добавить Docker mount в PR main-подключения отклонена Woodpecker |
| Manual integration | Команда выше | Check и integration зелёные; Docker/PG и Compose реально стартовали |
| Manual release | Команда выше с тестовой версией | Есть все три workflow, версия и SHA совпадают с настройкой |
| Тег | Защищённый тег в отдельном staging release-репозитории | Три workflow, канал stable, SHA соответствует тегу |
| Build и smoke | Логи Woodpecker | Go, frontend, Docker/PG, OCI, DEB, подпись, SHA256, bundles и pipeline smoke успешны |
| JFrog | Read-only GET Generic, APT `apt-cache policy aproximity-runner`, OCI `docker buildx imagetools inspect <ref>` | SHA/размеры совпадают, подписанный APT индекс принят, Docker digest совпадает с JSON |
| Порядок и частичный сбой | На отдельном staging-канале временно отнимите Deploy у publisher для Debian, затем верните | Job падает, Generic pointer сохраняет прежний digest, ранее записанные OCI version tags остаются. Повтор с исходными байтами завершает публикацию |
| Неизменяемость | Повторите выпуск того же номера с другим SHA через manual | Ошибка preflight или запрет записи Artifactory. Mutable pointer не меняется |
| Чистые VM | Выполните [bootstrap deployment](bootstrap-deployment.md) для сервера, DEB и Docker runner | Зарегистрированные раннеры online, успешная задача, скачиваемый артефакт |

Артефакты можно сверить локально из скачанного полного каталога версии командой `sha256sum -c SHA256SUMS` и `go run ./cmd/release verify --manifest <path> --key <trusted-pem> --root <download-dir> --version <version> --channel <channel>` из checkout. Проверяйте ключ независимо от источника скачивания через доверенный канал.

При сбое не меняйте канал вручную. Сохраните точный workspace с `dist/ci` и `dist/release`, включая OCI archives, если нужен повтор с идентичными данными. Сборка фиксирует timestamp Git commit, но базовые теги и mirrors могут обновиться. Если точные байты недоступны и повторная сборка отличается, выберите новую testing-версию. Межрепозиторной транзакции нет, а изменение OCI aliases до ошибки Generic pointer может быть видимым. [Диагностика](troubleshooting.md).

