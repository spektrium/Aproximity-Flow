# Реестр дефектов 0.3.2

База проверки: `e39adda`.

| ID | Severity | Компонент | Состояние | Суть |
|---|---|---|---|---|
| F-01 | P0 | RBAC, очередь | Исправлено | Play защищённой задачи с `environment` не требовал `pipeline.run_protected` |
| F-02 | P1 | Ansible | Исправлено | `--list-hosts` принимал playbook, если цели были хотя бы у одного play |
| F-03 | P2 | Ansible, журналы | Исправлено | Успешный `ansible.inventory` записывал JSON inventory, включая host variables |
| F-04 | P2 | Docker workspace | Исправлено, CI подтвердил регрессию chown | `chmod a+rwx /workspace` и `chmod -R a+rwX` после checkout делали каталог world-writable. Ansible в таком каталоге игнорирует `ansible.cfg`. Первый вариант `chown` при `--cap-drop ALL` не менял владельца |
| F-05 | P2 | Docker helper | Исправлено в коде, Docker не запускался | `WriteFile` и `ReadFile` проверяли symlink только у последнего компонента пути |
| F-06 | P2 | Deploy | Зафиксировано тестом | Отзыв deploy у инициатора запуска завершает задачу с `environment_forbidden`, даже если оператор имеет право |
| F-07 | P2 | Ansible | Отложено | Динамический inventory разрешается отдельно при проверке и при выполнении |
| F-08 | P3 | Docker workspace | Отложено | Именованный `USER` без `id` в образе не получает workspace; подготовка завершается ошибкой |

## F-01. Play защищённой задачи

Воспроизведение: участник с ролью `write` и строкой `environment_access` `deploy` вызывает Play для `job_runs.protected = true`, если у задачи задано окружение. До исправления `authorizeJobAction` пропускал `pipeline.run_protected`, когда `retry == false` и имя окружения непустое. Retry ту же задачу отклонял.

Причина: условие `protected && (retry || environment == "")` в `internal/engine/store.go`. ADR 0021 оставляет защищённый запуск у owner и admin. Право deploy выдаётся отдельно и не должно открывать защищённые секреты и защищённое выполнение.

Защищённая задача получает секреты по `pipeline_runs.protected` и защищённости раннера, а не по роли нажавшего кнопку. Поэтому обход кнопки Play доводил защищённые credentials до раннера.

Исправление: Play и Retry проверяют `pipeline.run_protected` для любой защищённой задачи. Окружение дополнительно требует deploy у оператора. `Place` и `Credentials` по-прежнему проверяют инициатора запуска.

Тест: `TestProtectedPlayAndRetryRequireTheSamePermission`.

## F-02. Частично пустой playbook

`ansible-playbook --list-hosts` завершался успехом, если хотя бы один play имел цели. Второй play без целей не останавливал модуль, и pipeline мог стать успешным, не применив часть конфигурации.

Ожидаемый контракт: по умолчанию `require_hosts: any` сохраняет намеренно пропускаемый play. `require_hosts: all` отклоняет playbook до выполнения задач, если любой play имеет ноль целей. Пример `examples/docs/ansible-deploy.yaml` использует `all` для check и deploy.

Тест политики: `TestRequirePlayHosts`. Интеграционный прогон с образом Ansible в этой среде не запускался.

## F-03. Журнал inventory

`ansible.inventory` возвращал stdout `ansible-inventory --list`. В этом JSON бывают `vars` и `_meta.hostvars`, включая пароли. Маскирование журнала закрывает только известные секреты проекта.

Исправление: в журнал попадают числа хостов по группам. Имена хостов и переменные не пишутся.

Тест: `TestInventorySummaryOmitsHostVariables`.

## F-04. Права workspace

Volume попытки называется `aflow-<attempt>` и удаляется вместе с попыткой. Другая задача его не монтирует. До исправления пустой volume получал `chmod a+rwx`, а checkout — `chmod -R a+rwX`. Каталог с битом записи для «остальных» заставляет Ansible пропустить `ansible.cfg`.

Исправление: числовой или root `USER` образа становится владельцем `/workspace` с режимом `0755`. Checkout меняет владельца через `chown -h` и снимает запись группы и остальных, не следуя по symlink. Именованный пользователь читается командой `id` в образе.

CI `go test -tags=integration` на `fe83086` уронил `TestDockerWorkspaceForImageUser` и `TestDockerFileSecretPreservesBytesForImageUser`: helper с `--cap-drop ALL` не имеет `CAP_CHOWN`, поэтому `chown` на пользователя `65534` завершался с кодом 1. Для того же uid `0` ядро разрешает chown без capability, поэтому root-образы этот отказ не показывали. Подготовка теперь ставит `0755` до смены владельца и добавляет только `CAP_CHOWN`. Чтение и запись файла после этого выполняются от владельца volume, без дополнительных capabilities.

## F-05. Symlink в пути helper

`CopyPrivateFile` обходил путь по компонентам. Обычные `WriteFile`, `ReadFile`, `CopyFile` и `WriteFileFrom` проверяли только конечный компонент. Symlink в промежуточном каталоге позволял helper-контейнеру читать или писать вне volume, внутри собственной файловой системы контейнера.

Исправление: те же операции используют покомпонентный обход и для чтения сверяют `/proc/self/fd` с путём внутри `/workspace`.

## F-06. Инициатор и оператор

Модель после исправления:

1. Создание защищённого запуска проверяет инициатора существующим trust decision.
2. Play и Retry проверяют оператора: защищённая задача требует `pipeline.run_protected`, задача с окружением требует deploy.
3. `Place` и выдача credentials окружения повторно проверяют текущее право deploy инициатора (`pipeline_runs.created_by`).

`TestRevokedInitiatorBlocksDeployment`: администратор проекта создаёт ручную выкладку, затем его роль снижается до `write` без `environment_access`. Play владельца организации завершает задачу со статусом `failed` и причиной `environment_forbidden`. Это отказ в закрытую сторону, не обход.

## F-07. Снимок динамического inventory

Проверка `--list-hosts` и последующий `ansible-playbook` запускают inventory отдельно. Набор целей может измениться между ними. Фиксация через `ansible-inventory --list` записала бы host variables в workspace. Для стабилизации выбран явный контракт: статический файл inventory, если набор целей нельзя менять. Отдельный снимок не добавлялся.

## F-08. Образ без `id`

Если `Config.User` — имя, а в образе нет `id`, подготовка workspace завершается ошибкой вместо `chmod 0777`. Числовой `USER` и root этот путь не используют.
