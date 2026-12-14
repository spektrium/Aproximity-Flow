# Практические сценарии пайплайнов

Загрузите пример в **Конфигурации** проекта и проверьте его компилятором перед запуском. Команда `flow lint --json first.yml second.yml` выдаёт диагностику по каждому файлу. Добавьте `--inputs inputs.json` перед именами файлов, чтобы подставить параметры запуска. `flow compile file.yml` печатает нормализованный план. Команды CLI компилируют YAML без подключения к раннеру.

## Начать с shell

| Сценарий | Пример | Образ и условия | Ожидаемый результат |
|---|---|---|---|
| Shell v1 | [build, test и deploy](../../examples/pipeline.yaml) | Alpine, Docker runner, `sh` | Задачи выводят названия стадий |
| Hello World v2 и inputs | Пример ниже | Alpine, Docker runner, `sh` | Приветствие с введённым именем. Параметр передаётся через env |
| Hello World v3 | [hello-world](../../examples/v3/hello-world.yaml) | Alpine, Docker runner с модульной поддержкой | Команды выполняются в отдельных shell-процессах |
| Переменная проекта | Создайте `GREETING` со значением `hello` и используйте `printf '%s\n' "$GREETING"` в shell | Доступна в v1–v3; сеть не нужна | В журнале появится значение обычной переменной |
| Лабораторный и production-секреты | [Настройки политики](../variables.md#политика) | Для лабораторного секрета нужен проверенный обычный ref. Для production включите защищённый ref и раннер | Доступ проверяется сервером. В журнале известное значение заменяется маской |

```yaml
version: 2
on: {manual: true}
inputs:
  name:
    type: string
    default: world
jobs:
  hello:
    image: alpine:3.22
    env:
      GREETING_NAME: ${{ inputs.name }}
    run:
      - export GREETING=hello
      - printf '%s %s\n' "$GREETING" "$GREETING_NAME"
```

Команды списка v2 выполняются в одном `sh` под `set -eu`. `cd` и `export` действуют для последующих команд этого shell. Для переносимых проверок статуса конвейера используйте явные проверки. POSIX `sh` не обещает `pipefail`. В v3 передавайте состояние между shell-процессами через файлы или объявленные outputs.

## SSH, Ansible и коллекции

- [Ansible v3](../../examples/v3/acceptance-ansible.yaml) показывает вызовы модулей. Для своего репозитория подготовьте inventory, playbook, образ с `ansible-core` и OpenSSH и сетевой доступ к целевой VM. Закрепите host key заранее. Для shell используйте в `--private-key` путь из [файлового секрета](../variables.md#использование).
- Для частного Galaxy создайте env-секрет `GALAXY_TOKEN` и добавьте шаг ниже. Образу нужна доверенная цепочка CA, DNS и маршрут к настроенному серверу. Проверьте появление установленной коллекции в указанном каталоге. Правила Artifactory и сервера Galaxy проверяйте на своей тестовой площадке.
- [SSH → Docker Compose](../../examples/v3/acceptance-ssh-compose.yaml) использует SSH-сессию и закреплённый host key. На целевом хосте нужны Docker, Compose и ограниченная учётная запись. Потребуется сетевой маршрут от раннера к хосту. Проверяйте состав сервисов командой `docker compose ps` на тестовой площадке.

```yaml
- uses: ansible.collection_install@1
  with:
    requirements: requirements.yml
    path: collections
    config: ansible.cfg
    server_id: internal
    token: ${{ secrets.GALAXY_TOKEN }}
```

В `ansible.cfg` объявите `galaxy_server.internal` с адресом вашего Galaxy. Для ролей используйте `ansible.install@1`.

## OpenTofu и развёртывания

- [OpenTofu v3](../../examples/v3/acceptance-opentofu.yaml) выполняет init, validate, plan и apply по контрольной сумме в одной задаче. Для Proxmox подготовьте `infra/`, используемый provider, lockfile, endpoint, тестовый state и переменную-секрет `TF_VAR_proxmox_api_token`. Раннеру нужен доступ к backend и API провайдера. Сохраните plan и state внутри контролируемого контекста. Пример использует согласование окружения перед задачей и блокировку `concurrency: production`.
- Для удаления в отдельной подтверждаемой задаче используйте `tofu.destroy_plan@1`, затем передайте путь и `steps.<id>.outputs.checksum` в `tofu.apply@1`. Локальный интеграционный тест выводит публичное значение state, проверяет повторный plan и удаляет только свой ресурс `terraform_data`.
- В цепочке OpenTofu → Ansible в одной v3 job получите публичный адрес через `tofu.output@1`. Используйте `steps.<id>.outputs.value` в следующем шаге. Для двух задач опубликуйте публичный адрес в job outputs и назовите задачу-производителя в `needs`. Передача бинарного plan/state через публичные артефакты исключена из примеров.
- [Docker build/push](../../examples/v3/docker-build.yaml) требует установленного Docker CLI, подходящего образа и разрешения администратора на доверенный сокет. Для внешнего registry нужны сетевой маршрут, TLS и отдельный секрет аутентификации. Локальный интеграционный сценарий строит образ, публикует его в отдельный test registry и запускает скачанный образ.
- [Ручная выкладка v2](../../examples/dispatch/pipeline.yml) демонстрирует blocking manual и optional needs. [Окружение и concurrency v3](../../examples/v3/acceptance-environment.yaml) передаются серверным политикам. Для approval создайте окружение заранее и настройте его правила на сервере.

Для хранения state в Flow используйте `state.name` в задании v3. [Порядок настройки](../infrastructure-state.md) · [Пример задания](../../examples/v3/managed-state.yaml)

## Группы и матрица

- [Группы v1](../../examples/groups/pipeline.yaml) подписывают задачи. Одинаковое имя группы в другой стадии остаётся отдельной группой. Рёбра задаёт только `needs`.
- [Матрица стендов v2](../../examples/groups/matrix.yaml) раскрывает ручные необязательные задачи. `exclude` убирает `test-02`, `include` добавляет `test-03`. Окружения должны уже существовать на сервере.
- [Матрица v3](../../examples/v3/matrix-deploy.yaml) передаёт значение оси в `$STAND` и в имя окружения. Запуск одного экземпляра не запускает остальные. Динамический список окружений в этой сборке не строится.

## Данные между шагами и задачами

[Outputs v3](../../examples/v3/module-outputs.yaml) показывают объявление и подстановку значения предыдущего шага. [Артефакты v3](../../examples/v3/acceptance-artifacts.yaml) передают файлы через `needs`. Для передачи незасекреченной пары `KEY=VALUE` v2 используйте `dotenv` как в [Dispatch](../../examples/dispatch/pipeline.yml). В v3 объявите job output в `outputs`, назовите задачу-производителя в `needs` и используйте `${{ needs.<job>.outputs.<name> }}` целиком в env шага. [Приёмка инфраструктуры](../../acceptance/infrastructure/README.md)

## Перенос существующего пайплайна

Оставьте v1 для небольшого shell-пайплайна с общей средой команд. Переходите на v2 для запуска с параметрами, условий до постановки в очередь, path-фильтров и ручных действий. Выбирайте v3, когда нужны контексты SSH, модули, шаги с отдельным workdir и outputs. При переходе из v1/v2 оставляйте взаимозависимые `cd` и `export` в одном многострочном `run` или передавайте данные явно.

Чтобы перенести credential, создайте зашифрованный секрет под новым именем, обновите ссылку в пайплайне, проверьте выдачу с разрешённым ref и удалите прежнюю обычную переменную. Имя уникально для обоих видов ресурса. Для ранее доступного обычного значения выполните ротацию у поставщика. Защищённые секреты схемы 21 переходят в схему 22 автоматически. [Руководство обновления](../upgrades/server.md)

### Файлы и планы в разных заданиях

- Используйте обычные [артефакты и `needs`](../../examples/v3/acceptance-artifacts.yaml) для публикации результатов сборки. Чувствительный инвентарь передавайте через [Private Job Data](../../examples/v3/private-job-data.yaml). Раннер-получатель запрашивает файл у сервера по активной аренде.
- [Раздельные Plan и Apply](../../examples/v3/approved-infrastructure-plan.yaml) используют сохранённый OpenTofu plan, approval и управляемый state. Для Terraform используйте [отдельный пример](../../examples/v3/approved-terraform-plan.yaml).
- [Версионируемое Project Storage](../../examples/v3/project-storage.yaml) делает файл доступным независимому запуску. [Proxmox и Ansible](../../acceptance/infrastructure/README.md) показывают интегрированный граф и его предпосылки.
