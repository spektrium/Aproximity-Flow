# Приёмка кандидата 0.3.2-rc.1

Этот каталог не копирует пайплайны. Каждый сценарий указывает существующий репозиторий или пример. Импортируйте указанный каталог в отдельный тестовый проект Forgejo. Подставляйте свои значения вместо плейсхолдеров. Не используйте боевые VM, registry и секреты.

Соберите ZIP для импорта:

```sh
sh acceptance/0.3.2-rc.1/scripts/pack.sh
```

Архивы появляются в `acceptance/0.3.2-rc.1/archives/`. В них нет credentials. Каталог `archives/` не коммитится.

Общий порядок для каждого сценария: создать проект, зарегистрировать раннер с нужными метками, завести переменные и секреты из README сценария, запушить пайплайн, сверить журнал и артефакты, выполнить негативную проверку, удалить только ресурсы этого проекта.

| ID | Каталог | Что проверяет |
|---|---|---|
| 01 | [language-smoke](../language-smoke/README.md) | v1, v2 и v3, push, manual, условия, артефакты |
| 02 | [application-deployment](../application-deployment/README.md) и `examples/v3/docker-build.yaml` | Сборка образа и публикация в тестовый registry |
| 03 | [matrix-demo](../matrix-demo/README.md) | Статическая матрица |
| 04 | [ansible-matrix](../ansible-matrix/README.md) | Ansible и повторный прогон |
| 05 | [infrastructure](../infrastructure/README.md) | OpenTofu, план, согласование, Ansible, отдельный destroy |
| 06 | `examples/v3/private-job-data.yaml` | Файл между задачами |
| 07 | `examples/v3/project-storage.yaml` | Версия файла проекта |
| 08 | `examples/release/` | Push и тег, версия из `AFLOW_GIT_TAG` |
| 09 | `examples/v3/deploy-production.yaml` | Защищённое окружение и approval |
| 10 | `tests/integration/runner_recovery_test.go` | Восстановление раннера в автоматических тестах |
| 11 | [Резервное копирование](../../docs/administration/backup-restore.md) | Дамп и восстановление |

## Плейсхолдеры

| Имя | Куда | Пример |
|---|---|---|
| `PROXMOX_VE_ENDPOINT` | секрет окружения | `https://pve.lab.example/api2/json` |
| `PROXMOX_VE_API_TOKEN` | секрет окружения | `user@pve!token=replace-me` |
| `PROXMOX_NODE` | переменная | `pve-lab` |
| `PROXMOX_TEMPLATE` | переменная | `debian-13-template` |
| `PROXMOX_STORAGE` | переменная | `local-lvm` |
| `PROXMOX_BRIDGE` | переменная | `vmbr0` |
| `PROXMOX_VLAN` | переменная | `0` |
| `PROXMOX_VMID` | переменная | незанятый ID стенда |
| `ANSIBLE_USER` | переменная | `debian` |
| `ANSIBLE_PRIVATE_KEY` | файловый секрет | отдельный ключ стенда |
| `ANSIBLE_KNOWN_HOSTS` | файловый секрет | отпечаток, сверенный вне пайплайна |
| `REGISTRY` | переменная | тестовый registry, не `latest` как единственный адрес |

Секреты не кладите в YAML и не публикуйте в артефакты. Системные имена `AFLOW_*` сервер перезаписывает. Попытка задать их во входных переменных не меняет закреплённый SHA.

## Очистка

Удаляйте VM только отдельным одобренным destroy из `acceptance/infrastructure/pipeline-managed-destroy.yaml`. Автоматический destroy не запускается. После сценария удалите тестовый проект, раннеры стенда и объекты registry с версией этого прогона.
