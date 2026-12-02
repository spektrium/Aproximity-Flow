# Миграция на версию 2

Документ версии 1 менять не нужно. Его смысл и digest не изменились. Новый файл начинается с `version: 2`. Автоматической переписи нет.

| Версия 1 | Версия 2 |
|---|---|
| `when: manual` | `manual: true` |
| `optional: true` только вместе с manual | `manual.blocking: false` |
| `tags` на задаче | `runner.tags` |
| `steps` обязательны | `run` или `steps`, но не оба |
| `needs` — список имён | имя или `{job, optional}` |
| нет `if` | `if` на задаче |
| нет inputs | `inputs` с типом и default |
| push запускает последний снимок | version 2 без push/tag/schedule от push не стартует |
| `include` — digest снимка | в version 2 include пока отклонён |

`script`, `commands` и `when: always` не добавлялись. Команда одна: `run`.

Проверка файла без запуска:

```text
go build -o bin/flow ./cmd/flow
bin/flow lint examples/hello/pipeline.yml
bin/flow compile examples/dispatch/pipeline.yml
```

Код выхода 0 — файл принят. Код 1 — ошибка схемы или графа. Код 2 — неверные аргументы или файл не прочитан. `flow lint` не исполняет задачи.
