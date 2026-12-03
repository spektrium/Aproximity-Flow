# Аудит готовности к ежедневному использованию — 2026-12-03

Точка отсчёта — `main` на момент аудита. Галерея экранов и успешный lint не считаются работающей функцией. Статусы: implemented, partial, missing, untested.

## Сводка

| Требование | Статус | Где видно |
|---|---|---|
| Локальный вход, организации, проекты, RBAC | implemented | `internal/identity`, проверено интеграционными тестами фаз 02 и 11 |
| Компилятор v1 и v2, inputs, условия, матрица | implemented | `internal/compiler`. Секреты, сервисы, блокировки и `concurrency` в YAML отклоняются |
| Очередь, lease, fencing, восстановление одной попытки | implemented | `internal/engine`, `cmd/runner`. Протокол 2 держит один слот |
| Webhook push с подписью и точным SHA | implemented | Защищён, только если ref есть в `protected_refs` |
| Ручной и плановый запуск с защищёнными секретами | missing | `internal/engine/trust.go` явно возвращает false для `schedule`. HTTP не принимает ref и не ходит в Git |
| Несколько определений пайплайна и YAML из SHA | missing | У проекта один активный снимок `configuration` |
| Окно ручного запуска | partial | Кнопка на списке запусков вызывает `POST` без inputs, ref и предпросмотра |
| Дистрибуция раннера и JFrog Generic | partial | Код манифеста, подписи, прокси и команд есть. Живой Artifactory и чистая VM не прогонялись |
| Приватный registry и служебный образ checkout | missing | Checkout зашит как `alpine:3.22`. Реестр `registries` выключен |
| Сеть и CA по слоям | partial | TLS раннера к серверу есть. Контейнер задачи не получает CA и прокси |
| Файловые секреты, SSH, known_hosts | missing | Есть только переменные проекта, в том числе protected |
| Блокировки ресурсов | missing | Ключ `concurrency` отклоняется компилятором |
| Несколько слотов на одном раннере | missing | `executionSlots` для протокола 2 возвращает 1. Журнал раннера — один `execution.json` |
| Приёмочные Docker, OpenTofu, Ansible, сборка приложения | partial | Примеры YAML есть. Живой push в приватный registry, Ansible по SSH и OpenTofu apply в этой среде не выполнялись |

## Доверие запуска

Сделано и сохраняется:

- Тело `POST /api/v1/projects/{id}/pipelines` не принимает `protected`, `sha` и `repository`.
- Webhook берёт clone URL из базы. Пустой список `protected_refs` не защищает ничего. Pull request не защищён.
- Повтор пересчитывает политику. Снимок inputs имеет роль `execution` и не становится конфигурацией следующего запуска.
- Сокет Docker по-прежнему требует защищённый раннер, метку `trusted-docker` и `AFLOW_TRUSTED_DOCKER`.

Не сделано:

- Сервер не разрешает имя ветки в SHA через API Git. Поэтому ручной запуск не может доказать, что он идёт с защищённой ветки, и секреты ему не выдаются.
- Расписание не хранит ref и не проверяет права автора в момент срабатывания.
- Клиентский `protected=true` уже отвергается. Этого недостаточно для ежедневного деплоя с main.

## Дистрибуция раннеров

Реализация есть, приёмки на стенде нет.

- Имя бинарника `aproximity-runner`. Второго CLI нет.
- Настройки `AFLOW_RUNNER_DISTRIBUTION_URL`, `AFLOW_RUNNER_MANIFEST_URL`, `AFLOW_RUNNER_RELEASE_CHANNEL`, `AFLOW_RUNNER_IMAGE`, `AFLOW_RUNNER_SIGNING_PUBLIC_KEY_FILE`, `AFLOW_RUNNER_DISTRIBUTION_CA_FILE`, `AFLOW_RUNNER_DISTRIBUTION_TOKEN`.
- Манифест схемы 1 подписывается ed25519. Команда установки ссылается на Flow и читает одноразовый допуск из `$AFLOW_DOWNLOAD_TOKEN`. Постоянный токен Artifactory в браузер не отдаётся.
- `update` сверяет подпись и SHA-256 и не создаёт новую identity. Службу он сам не перезапускает.
- Пример `examples/release/artifactory.yaml` публикует linux/amd64 и linux/arm64, но не собирает бинарники и OCI-образ сам.
- Страница дистрибуции ходит в API. Это не подтверждение, что JFrog отдал байты.

## Что не переписывается

Компилятор, протокол аренды, fencing, идентичность и визуальная система остаются. Новые возможности добавляются миграциями после схемы 16 и существующими пакетами `engine`, `git`, `compiler`, `executor`.
