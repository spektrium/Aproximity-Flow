# Совместимость

| Контракт | Изменение |
|---|---|
| PostgreSQL | Схема 30. Новой миграции нет |
| Runner Protocol | 2. Поле grant не добавлялось |
| Module ABI | 3 для private data, approved plan и project storage. Порог не повышался |
| Pipeline YAML v1, v2, v3 | Синтаксис не менялся |
| `queue_reason` | Новые строковые категории. Поле остаётся свободной строкой OpenAPI, не enum |
| Старые причины | `dependencies`, `no_matching_runner`, `protected_runner_required`, `runner_capability_required`, `runners_offline`, `runners_paused`, `runners_draining`, `executor_unavailable`, `runners_busy` сохраняются |
| Downgrade | Этот PR не пишет новые колонки. Понижение схемы 30 по-прежнему невозможно, если запуск сохранил непустой `system_context` |

Клиент, который показывает неизвестную причину как текст ключа, получит новые ключи. Встроенные RU/EN сообщения их покрывают.
