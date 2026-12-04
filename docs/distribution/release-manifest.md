# Манифест релиза

Схема 1. Подпись Ed25519 находится в поле `signature`. ABI модулей и платформы OCI записаны в подписанный массив `requirements`, уже поддерживаемый клиентами схемы 1.

## Адрес

Неизменяемая копия:

```text
https://artifacts.example/artifactory/flow-generic/releases/0.2.0/manifest.json
```

Указатель канала, который читает сервер, если отдельный адрес манифеста не задан:

```text
https://artifacts.example/artifactory/flow-generic/stable/manifest.json
```

`AFLOW_RUNNER_DISTRIBUTION_URL` — каталог generic-репозитория. `AFLOW_RUNNER_MANIFEST_URL` перекрывает вычисленный адрес. Канал: `stable`, `beta` или `testing`.

## Содержимое

Версия, канал, SHA коммита, дата, протокол раннера, версии сервера, языки пайплайна 1, 2 и 3, бинарники, пакеты DEB, образы с digest, SHA-256 и требования. Woodpecker release также подписывает Compose-архивы, SPDX SBOM и release notes как артефакты с `arch: any`. API установки раннера по-прежнему выбирает бинарник или DEB по OS и архитектуре. Учётных данных в манифесте нет.

## Проверка

Контрольная сумма из того же каталога не заменяет подпись. Сервер принимает манифест, только если подпись совпадает с `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE`.

Статус в интерфейсе:

- Verified — подпись проверена и релиз совместим.
- Configured — адрес задан, манифест ещё не подтверждён.
- Unreachable, Invalid signature, Missing artifact, Incompatible release — результат реальной проверки.

Пока статус не Verified, мастер не показывает команды скачивания.
