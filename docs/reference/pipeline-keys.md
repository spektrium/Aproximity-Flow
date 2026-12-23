# Справочник ключей YAML

Таблицы извлечены из трёх схем. Путь `*` означает имя в словаре, а `[]` — элемент списка. «Да» относится к непосредственному родителю поля. Знак «—» в default означает, что схема его не задаёт. Компилятор проверяет связи между полями.

Поля модулей в `with` зависят от `uses`. Смотрите [рецепты](../portal/recipes.md) и [спецификацию v3](../pipeline/v3/specification.md).

## Версия 1

[JSON Schema](../../schemas/pipeline-v1.schema.json)

| Ключ | Тип | Обязательный | Default в схеме | Ограничения |
|---|---|---|---|---|
| `defaults` | object | нет | — | — |
| `defaults.image` | string | нет | — | — |
| `defaults.tags` | array | нет | — | maxItems `10` |
| `defaults.timeout` | string / integer | нет | — | — |
| `include` | array | нет | — | — |
| `jobs` | object | да | — | — |
| `jobs.*.allow_failure` | boolean | нет | — | — |
| `jobs.*.artifacts` | object | нет | — | — |
| `jobs.*.artifacts.paths` | array | да | — | minItems `1`, maxItems `20` |
| `jobs.*.group` | string | нет | — | minLength `1`, maxLength `32`, pattern `"^[a-z][a-z0-9-]{0,31}$"` |
| `jobs.*.image` | string | нет | — | — |
| `jobs.*.matrix` | object | нет | — | 1–4 static axes, up to 128 jobs after exclusions and additions. Each rule must specify all axes. |
| `jobs.*.matrix.exclude` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.matrix.include` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.needs` | array | нет | — | maxItems `100` |
| `jobs.*.optional` | boolean | нет | — | — |
| `jobs.*.stage` | string | да | — | — |
| `jobs.*.steps` | array | да | — | minItems `1`, maxItems `50` |
| `jobs.*.steps[].name` | string | нет | — | — |
| `jobs.*.steps[].run` | string | да | — | minLength `1`, maxLength `16384` |
| `jobs.*.tags` | array | нет | — | maxItems `10` |
| `jobs.*.timeout` | string / integer | нет | — | — |
| `jobs.*.when` | по контексту | нет | — | enum `["manual"]` |
| `name` | string | нет | — | — |
| `stages` | array | да | — | minItems `1`, maxItems `20` |
| `version` | по контексту | да | — | const `1` |

## Версия 2

[JSON Schema](../../schemas/pipeline-v2.schema.json)

| Ключ | Тип | Обязательный | Default в схеме | Ограничения |
|---|---|---|---|---|
| `defaults` | object | нет | — | — |
| `defaults.env` | object | нет | — | — |
| `defaults.image` | string | нет | — | — |
| `defaults.runner` | object | нет | — | — |
| `defaults.runner.tags` | array | нет | — | maxItems `10` |
| `defaults.timeout` | string / integer | нет | — | — |
| `id` | string | нет | — | — |
| `inputs` | object | нет | — | — |
| `inputs.*.default` | по контексту | нет | — | — |
| `inputs.*.description` | string | нет | — | maxLength `400` |
| `inputs.*.group` | string | нет | — | — |
| `inputs.*.label` | string | нет | — | maxLength `80` |
| `inputs.*.maximum` | number | нет | — | — |
| `inputs.*.minimum` | number | нет | — | — |
| `inputs.*.options` | array | нет | — | — |
| `inputs.*.order` | integer | нет | — | — |
| `inputs.*.pattern` | string | нет | — | — |
| `inputs.*.required` | boolean | нет | — | — |
| `inputs.*.type` | string | нет | — | — |
| `jobs` | object | да | — | — |
| `jobs.*.allow_failure` | boolean | нет | — | — |
| `jobs.*.artifacts` | object | нет | — | — |
| `jobs.*.artifacts.paths` | array | да | — | minItems `1`, maxItems `20` |
| `jobs.*.changes` | object | нет | — | — |
| `jobs.*.changes.exclude` | array | нет | — | maxItems `64` |
| `jobs.*.changes.exclude` | по контексту | да | — | minItems `1` |
| `jobs.*.changes.include` | array | нет | — | maxItems `64` |
| `jobs.*.changes.include` | по контексту | да | — | minItems `1` |
| `jobs.*.concurrency` | string / object | нет | — | — |
| `jobs.*.description` | string | нет | — | — |
| `jobs.*.dotenv` | array | нет | — | — |
| `jobs.*.env` | object | нет | — | — |
| `jobs.*.environment` | string / object | нет | — | — |
| `jobs.*.group` | string | нет | — | minLength `1`, maxLength `32`, pattern `"^[a-z][a-z0-9-]{0,31}$"` |
| `jobs.*.if` | string | нет | — | — |
| `jobs.*.image` | string | нет | — | — |
| `jobs.*.manual` | boolean / object | нет | — | — |
| `jobs.*.manual.blocking` | boolean | нет | — | — |
| `jobs.*.manual.confirmation` | string | нет | — | — |
| `jobs.*.matrix` | object | нет | — | 1–4 static axes, up to 128 jobs after exclusions and additions. Each rule must specify all axes. |
| `jobs.*.matrix.exclude` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.matrix.include` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.name` | string | нет | — | — |
| `jobs.*.needs` | array | нет | — | maxItems `30` |
| `jobs.*.needs[].job` | string | да | — | — |
| `jobs.*.needs[].optional` | boolean | нет | — | — |
| `jobs.*.network` | string / object | нет | — | — |
| `jobs.*.run` | string / array | нет | — | — |
| `jobs.*.runner` | object | нет | — | — |
| `jobs.*.runner.tags` | array | нет | — | maxItems `10` |
| `jobs.*.services` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.stage` | string | нет | — | — |
| `jobs.*.steps` | array | нет | — | minItems `1`, maxItems `50` |
| `jobs.*.steps[].id` | string | нет | — | — |
| `jobs.*.steps[].name` | string | нет | — | — |
| `jobs.*.steps[].run` | string | да | — | minLength `1`, maxLength `16384` |
| `jobs.*.timeout` | string / integer | нет | — | — |
| `name` | string | нет | — | — |
| `on` | object | нет | — | — |
| `on.manual` | boolean | нет | — | — |
| `on.pull_request` | object | нет | — | Compile only. This build does not deliver pull request events or start runs for them. |
| `on.pull_request.branches` | array | нет | — | — |
| `on.pull_request.paths` | object | нет | — | — |
| `on.pull_request.paths.exclude` | array | нет | — | maxItems `64` |
| `on.pull_request.paths.exclude` | по контексту | да | — | minItems `1` |
| `on.pull_request.paths.include` | array | нет | — | maxItems `64` |
| `on.pull_request.paths.include` | по контексту | да | — | minItems `1` |
| `on.push` | object | нет | — | — |
| `on.push.branches` | array | нет | — | — |
| `on.push.paths` | object | нет | — | — |
| `on.push.paths.exclude` | array | нет | — | maxItems `64` |
| `on.push.paths.exclude` | по контексту | да | — | minItems `1` |
| `on.push.paths.include` | array | нет | — | maxItems `64` |
| `on.push.paths.include` | по контексту | да | — | minItems `1` |
| `on.schedule` | array | нет | — | — |
| `on.schedule[].cron` | string | да | — | — |
| `on.schedule[].ref` | string | нет | — | — |
| `on.schedule[].timezone` | string | да | — | — |
| `on.tag` | object | нет | — | — |
| `on.tag.patterns` | array | нет | — | — |
| `stages` | array | нет | — | minItems `1`, maxItems `20` |
| `version` | по контексту | да | — | const `2` |

## Версия 3

[JSON Schema](../../schemas/pipeline-v3.schema.json)

| Ключ | Тип | Обязательный | Default в схеме | Ограничения |
|---|---|---|---|---|
| `components` | object | нет | — | — |
| `defaults` | object | нет | — | — |
| `defaults.after` | array / object | нет | — | — |
| `defaults.after.inherit` | boolean | нет | — | — |
| `defaults.after.steps` | array | да | — | — |
| `defaults.after.steps[].continue_on_error` | boolean | нет | — | — |
| `defaults.after.steps[].env` | object | нет | — | — |
| `defaults.after.steps[].finally` | array / object | нет | — | — |
| `defaults.after.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.after.steps[].id` | string | нет | — | — |
| `defaults.after.steps[].if` | string | нет | — | — |
| `defaults.after.steps[].name` | string | нет | — | — |
| `defaults.after.steps[].outputs` | object | нет | — | — |
| `defaults.after.steps[].retry` | object | нет | — | — |
| `defaults.after.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.after.steps[].secrets` | array / object | нет | — | — |
| `defaults.after.steps[].steps` | array | нет | — | — |
| `defaults.after.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.after.steps[].timeout` | string / integer | нет | — | — |
| `defaults.after.steps[].uses` | string | нет | — | — |
| `defaults.after.steps[].with` | object | нет | — | — |
| `defaults.after.steps[].workdir` | string | нет | — | — |
| `defaults.after[].continue_on_error` | boolean | нет | — | — |
| `defaults.after[].env` | object | нет | — | — |
| `defaults.after[].finally` | array / object | нет | — | — |
| `defaults.after[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.after[].id` | string | нет | — | — |
| `defaults.after[].if` | string | нет | — | — |
| `defaults.after[].name` | string | нет | — | — |
| `defaults.after[].outputs` | object | нет | — | — |
| `defaults.after[].retry` | object | нет | — | — |
| `defaults.after[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.after[].secrets` | array / object | нет | — | — |
| `defaults.after[].steps` | array | нет | — | — |
| `defaults.after[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.after[].timeout` | string / integer | нет | — | — |
| `defaults.after[].uses` | string | нет | — | — |
| `defaults.after[].with` | object | нет | — | — |
| `defaults.after[].workdir` | string | нет | — | — |
| `defaults.before` | array / object | нет | — | — |
| `defaults.before.inherit` | boolean | нет | — | — |
| `defaults.before.steps` | array | да | — | — |
| `defaults.before.steps[].continue_on_error` | boolean | нет | — | — |
| `defaults.before.steps[].env` | object | нет | — | — |
| `defaults.before.steps[].finally` | array / object | нет | — | — |
| `defaults.before.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.before.steps[].id` | string | нет | — | — |
| `defaults.before.steps[].if` | string | нет | — | — |
| `defaults.before.steps[].name` | string | нет | — | — |
| `defaults.before.steps[].outputs` | object | нет | — | — |
| `defaults.before.steps[].retry` | object | нет | — | — |
| `defaults.before.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.before.steps[].secrets` | array / object | нет | — | — |
| `defaults.before.steps[].steps` | array | нет | — | — |
| `defaults.before.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.before.steps[].timeout` | string / integer | нет | — | — |
| `defaults.before.steps[].uses` | string | нет | — | — |
| `defaults.before.steps[].with` | object | нет | — | — |
| `defaults.before.steps[].workdir` | string | нет | — | — |
| `defaults.before[].continue_on_error` | boolean | нет | — | — |
| `defaults.before[].env` | object | нет | — | — |
| `defaults.before[].finally` | array / object | нет | — | — |
| `defaults.before[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.before[].id` | string | нет | — | — |
| `defaults.before[].if` | string | нет | — | — |
| `defaults.before[].name` | string | нет | — | — |
| `defaults.before[].outputs` | object | нет | — | — |
| `defaults.before[].retry` | object | нет | — | — |
| `defaults.before[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.before[].secrets` | array / object | нет | — | — |
| `defaults.before[].steps` | array | нет | — | — |
| `defaults.before[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.before[].timeout` | string / integer | нет | — | — |
| `defaults.before[].uses` | string | нет | — | — |
| `defaults.before[].with` | object | нет | — | — |
| `defaults.before[].workdir` | string | нет | — | — |
| `defaults.env` | object | нет | — | — |
| `defaults.finally` | array / object | нет | — | — |
| `defaults.finally.inherit` | boolean | нет | — | — |
| `defaults.finally.steps` | array | да | — | — |
| `defaults.finally.steps[].continue_on_error` | boolean | нет | — | — |
| `defaults.finally.steps[].env` | object | нет | — | — |
| `defaults.finally.steps[].finally` | array / object | нет | — | — |
| `defaults.finally.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.finally.steps[].id` | string | нет | — | — |
| `defaults.finally.steps[].if` | string | нет | — | — |
| `defaults.finally.steps[].name` | string | нет | — | — |
| `defaults.finally.steps[].outputs` | object | нет | — | — |
| `defaults.finally.steps[].retry` | object | нет | — | — |
| `defaults.finally.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.finally.steps[].secrets` | array / object | нет | — | — |
| `defaults.finally.steps[].steps` | array | нет | — | — |
| `defaults.finally.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.finally.steps[].timeout` | string / integer | нет | — | — |
| `defaults.finally.steps[].uses` | string | нет | — | — |
| `defaults.finally.steps[].with` | object | нет | — | — |
| `defaults.finally.steps[].workdir` | string | нет | — | — |
| `defaults.finally[].continue_on_error` | boolean | нет | — | — |
| `defaults.finally[].env` | object | нет | — | — |
| `defaults.finally[].finally` | array / object | нет | — | — |
| `defaults.finally[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `defaults.finally[].id` | string | нет | — | — |
| `defaults.finally[].if` | string | нет | — | — |
| `defaults.finally[].name` | string | нет | — | — |
| `defaults.finally[].outputs` | object | нет | — | — |
| `defaults.finally[].retry` | object | нет | — | — |
| `defaults.finally[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `defaults.finally[].secrets` | array / object | нет | — | — |
| `defaults.finally[].steps` | array | нет | — | — |
| `defaults.finally[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `defaults.finally[].timeout` | string / integer | нет | — | — |
| `defaults.finally[].uses` | string | нет | — | — |
| `defaults.finally[].with` | object | нет | — | — |
| `defaults.finally[].workdir` | string | нет | — | — |
| `defaults.image` | string | нет | — | — |
| `defaults.runner` | object | нет | — | — |
| `defaults.runner.tags` | array | нет | — | maxItems `10` |
| `defaults.shell` | по контексту | нет | — | enum `["sh", "bash"]` |
| `defaults.timeout` | string / integer | нет | — | — |
| `defaults.workdir` | string | нет | — | — |
| `id` | string | нет | — | — |
| `inputs` | object | нет | — | — |
| `inputs.*.default` | по контексту | нет | — | — |
| `inputs.*.description` | string | нет | — | maxLength `400` |
| `inputs.*.group` | string | нет | — | — |
| `inputs.*.label` | string | нет | — | maxLength `80` |
| `inputs.*.maximum` | number | нет | — | — |
| `inputs.*.minimum` | number | нет | — | — |
| `inputs.*.options` | array | нет | — | — |
| `inputs.*.order` | integer | нет | — | — |
| `inputs.*.pattern` | string | нет | — | — |
| `inputs.*.required` | boolean | нет | — | — |
| `inputs.*.type` | string | нет | — | — |
| `jobs` | object | да | — | — |
| `jobs.*.after` | array / object | нет | — | — |
| `jobs.*.after.inherit` | boolean | нет | — | — |
| `jobs.*.after.steps` | array | да | — | — |
| `jobs.*.after.steps[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.after.steps[].env` | object | нет | — | — |
| `jobs.*.after.steps[].finally` | array / object | нет | — | — |
| `jobs.*.after.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.after.steps[].id` | string | нет | — | — |
| `jobs.*.after.steps[].if` | string | нет | — | — |
| `jobs.*.after.steps[].name` | string | нет | — | — |
| `jobs.*.after.steps[].outputs` | object | нет | — | — |
| `jobs.*.after.steps[].retry` | object | нет | — | — |
| `jobs.*.after.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.after.steps[].secrets` | array / object | нет | — | — |
| `jobs.*.after.steps[].steps` | array | нет | — | — |
| `jobs.*.after.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.after.steps[].timeout` | string / integer | нет | — | — |
| `jobs.*.after.steps[].uses` | string | нет | — | — |
| `jobs.*.after.steps[].with` | object | нет | — | — |
| `jobs.*.after.steps[].workdir` | string | нет | — | — |
| `jobs.*.after[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.after[].env` | object | нет | — | — |
| `jobs.*.after[].finally` | array / object | нет | — | — |
| `jobs.*.after[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.after[].id` | string | нет | — | — |
| `jobs.*.after[].if` | string | нет | — | — |
| `jobs.*.after[].name` | string | нет | — | — |
| `jobs.*.after[].outputs` | object | нет | — | — |
| `jobs.*.after[].retry` | object | нет | — | — |
| `jobs.*.after[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.after[].secrets` | array / object | нет | — | — |
| `jobs.*.after[].steps` | array | нет | — | — |
| `jobs.*.after[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.after[].timeout` | string / integer | нет | — | — |
| `jobs.*.after[].uses` | string | нет | — | — |
| `jobs.*.after[].with` | object | нет | — | — |
| `jobs.*.after[].workdir` | string | нет | — | — |
| `jobs.*.allow_failure` | boolean | нет | — | — |
| `jobs.*.approval` | object | нет | — | — |
| `jobs.*.approval.plan` | object | да | — | — |
| `jobs.*.approval.plan.from` | string | да | — | — |
| `jobs.*.approval.plan.name` | string | да | — | — |
| `jobs.*.approval.required` | по контексту | нет | — | const `true` |
| `jobs.*.artifacts` | object | нет | — | — |
| `jobs.*.artifacts.paths` | array | да | — | minItems `1`, maxItems `20` |
| `jobs.*.before` | array / object | нет | — | — |
| `jobs.*.before.inherit` | boolean | нет | — | — |
| `jobs.*.before.steps` | array | да | — | — |
| `jobs.*.before.steps[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.before.steps[].env` | object | нет | — | — |
| `jobs.*.before.steps[].finally` | array / object | нет | — | — |
| `jobs.*.before.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.before.steps[].id` | string | нет | — | — |
| `jobs.*.before.steps[].if` | string | нет | — | — |
| `jobs.*.before.steps[].name` | string | нет | — | — |
| `jobs.*.before.steps[].outputs` | object | нет | — | — |
| `jobs.*.before.steps[].retry` | object | нет | — | — |
| `jobs.*.before.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.before.steps[].secrets` | array / object | нет | — | — |
| `jobs.*.before.steps[].steps` | array | нет | — | — |
| `jobs.*.before.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.before.steps[].timeout` | string / integer | нет | — | — |
| `jobs.*.before.steps[].uses` | string | нет | — | — |
| `jobs.*.before.steps[].with` | object | нет | — | — |
| `jobs.*.before.steps[].workdir` | string | нет | — | — |
| `jobs.*.before[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.before[].env` | object | нет | — | — |
| `jobs.*.before[].finally` | array / object | нет | — | — |
| `jobs.*.before[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.before[].id` | string | нет | — | — |
| `jobs.*.before[].if` | string | нет | — | — |
| `jobs.*.before[].name` | string | нет | — | — |
| `jobs.*.before[].outputs` | object | нет | — | — |
| `jobs.*.before[].retry` | object | нет | — | — |
| `jobs.*.before[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.before[].secrets` | array / object | нет | — | — |
| `jobs.*.before[].steps` | array | нет | — | — |
| `jobs.*.before[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.before[].timeout` | string / integer | нет | — | — |
| `jobs.*.before[].uses` | string | нет | — | — |
| `jobs.*.before[].with` | object | нет | — | — |
| `jobs.*.before[].workdir` | string | нет | — | — |
| `jobs.*.changes` | object | нет | — | — |
| `jobs.*.changes.exclude` | array | нет | — | maxItems `64` |
| `jobs.*.changes.exclude` | по контексту | да | — | minItems `1` |
| `jobs.*.changes.include` | array | нет | — | maxItems `64` |
| `jobs.*.changes.include` | по контексту | да | — | minItems `1` |
| `jobs.*.concurrency` | string / object | нет | — | — |
| `jobs.*.data` | object | нет | — | — |
| `jobs.*.data.consume` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.data.consume[].from` | string | да | — | — |
| `jobs.*.data.consume[].name` | string | да | — | — |
| `jobs.*.data.consume[].path` | string | да | — | — |
| `jobs.*.data.consume[].required` | boolean | нет | `true` | — |
| `jobs.*.data.publish` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.data.publish[].name` | string | да | — | — |
| `jobs.*.data.publish[].path` | string | да | — | — |
| `jobs.*.data.publish[].sensitive` | по контексту | нет | — | const `true` |
| `jobs.*.description` | string | нет | — | — |
| `jobs.*.dotenv` | array | нет | — | — |
| `jobs.*.env` | object | нет | — | — |
| `jobs.*.environment` | string / object | нет | — | — |
| `jobs.*.finally` | array / object | нет | — | — |
| `jobs.*.finally.inherit` | boolean | нет | — | — |
| `jobs.*.finally.steps` | array | да | — | — |
| `jobs.*.finally.steps[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.finally.steps[].env` | object | нет | — | — |
| `jobs.*.finally.steps[].finally` | array / object | нет | — | — |
| `jobs.*.finally.steps[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.finally.steps[].id` | string | нет | — | — |
| `jobs.*.finally.steps[].if` | string | нет | — | — |
| `jobs.*.finally.steps[].name` | string | нет | — | — |
| `jobs.*.finally.steps[].outputs` | object | нет | — | — |
| `jobs.*.finally.steps[].retry` | object | нет | — | — |
| `jobs.*.finally.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.finally.steps[].secrets` | array / object | нет | — | — |
| `jobs.*.finally.steps[].steps` | array | нет | — | — |
| `jobs.*.finally.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.finally.steps[].timeout` | string / integer | нет | — | — |
| `jobs.*.finally.steps[].uses` | string | нет | — | — |
| `jobs.*.finally.steps[].with` | object | нет | — | — |
| `jobs.*.finally.steps[].workdir` | string | нет | — | — |
| `jobs.*.finally[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.finally[].env` | object | нет | — | — |
| `jobs.*.finally[].finally` | array / object | нет | — | — |
| `jobs.*.finally[].finally` | рекурсивный объект | — | — | Схема `#/$defs/hook` |
| `jobs.*.finally[].id` | string | нет | — | — |
| `jobs.*.finally[].if` | string | нет | — | — |
| `jobs.*.finally[].name` | string | нет | — | — |
| `jobs.*.finally[].outputs` | object | нет | — | — |
| `jobs.*.finally[].retry` | object | нет | — | — |
| `jobs.*.finally[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.finally[].secrets` | array / object | нет | — | — |
| `jobs.*.finally[].steps` | array | нет | — | — |
| `jobs.*.finally[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.finally[].timeout` | string / integer | нет | — | — |
| `jobs.*.finally[].uses` | string | нет | — | — |
| `jobs.*.finally[].with` | object | нет | — | — |
| `jobs.*.finally[].workdir` | string | нет | — | — |
| `jobs.*.group` | string | нет | — | minLength `1`, maxLength `32`, pattern `"^[a-z][a-z0-9-]{0,31}$"` |
| `jobs.*.if` | string | нет | — | — |
| `jobs.*.image` | string | нет | — | — |
| `jobs.*.manual` | boolean / object | нет | — | — |
| `jobs.*.manual.blocking` | boolean | нет | — | — |
| `jobs.*.manual.confirmation` | string | нет | — | — |
| `jobs.*.matrix` | object | нет | — | 1–4 static axes, up to 128 jobs after exclusions and additions. Each rule must specify all axes. |
| `jobs.*.matrix.exclude` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.matrix.include` | array | нет | — | minItems `1`, maxItems `128` |
| `jobs.*.name` | string | нет | — | — |
| `jobs.*.needs` | array | нет | — | maxItems `30` |
| `jobs.*.needs[].job` | string | да | — | — |
| `jobs.*.needs[].optional` | boolean | нет | — | — |
| `jobs.*.network` | string / object | нет | — | — |
| `jobs.*.outputs` | object | нет | — | — |
| `jobs.*.runner` | object | нет | — | — |
| `jobs.*.runner.protection` | по контексту | нет | — | enum `["ordinary", "protected"]` |
| `jobs.*.runner.tags` | array | нет | — | maxItems `10` |
| `jobs.*.secrets` | array | нет | — | maxItems `50` |
| `jobs.*.services` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.shell` | по контексту | нет | — | enum `["sh", "bash"]` |
| `jobs.*.stage` | string | нет | — | — |
| `jobs.*.state` | object | нет | — | — |
| `jobs.*.state.name` | string | да | — | pattern `"^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$"` |
| `jobs.*.steps` | array | да | — | minItems `1`, maxItems `64` |
| `jobs.*.steps[].continue_on_error` | boolean | нет | — | — |
| `jobs.*.steps[].env` | object | нет | — | — |
| `jobs.*.steps[].finally` | array / object | нет | — | — |
| `jobs.*.steps[].finally.inherit` | boolean | нет | — | — |
| `jobs.*.steps[].finally.steps` | array | да | — | — |
| `jobs.*.steps[].finally.steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.steps[].finally[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.steps[].id` | string | нет | — | — |
| `jobs.*.steps[].if` | string | нет | — | — |
| `jobs.*.steps[].name` | string | нет | — | — |
| `jobs.*.steps[].outputs` | object | нет | — | — |
| `jobs.*.steps[].retry` | object | нет | — | — |
| `jobs.*.steps[].run` | string | нет | — | minLength `1`, maxLength `16384` |
| `jobs.*.steps[].secrets` | array / object | нет | — | — |
| `jobs.*.steps[].steps` | array | нет | — | — |
| `jobs.*.steps[].steps[]` | рекурсивный объект | — | — | Схема `#/$defs/step` |
| `jobs.*.steps[].timeout` | string / integer | нет | — | — |
| `jobs.*.steps[].uses` | string | нет | — | — |
| `jobs.*.steps[].with` | object | нет | — | — |
| `jobs.*.steps[].workdir` | string | нет | — | — |
| `jobs.*.storage` | object | нет | — | — |
| `jobs.*.storage.consume` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.storage.consume[].name` | string | да | — | — |
| `jobs.*.storage.consume[].path` | string | да | — | — |
| `jobs.*.storage.consume[].version` | string | нет | — | — |
| `jobs.*.storage.publish` | array | нет | — | minItems `1`, maxItems `8` |
| `jobs.*.storage.publish[].name` | string | да | — | — |
| `jobs.*.storage.publish[].path` | string | да | — | — |
| `jobs.*.timeout` | string / integer | нет | — | — |
| `jobs.*.workdir` | string | нет | — | — |
| `name` | string | нет | — | — |
| `on` | object | нет | — | — |
| `on.manual` | boolean | нет | — | — |
| `on.pull_request` | object | нет | — | Compile only. This build does not deliver pull request events or start runs for them. |
| `on.pull_request.branches` | array | нет | — | — |
| `on.pull_request.paths` | object | нет | — | — |
| `on.pull_request.paths.exclude` | array | нет | — | maxItems `64` |
| `on.pull_request.paths.exclude` | по контексту | да | — | minItems `1` |
| `on.pull_request.paths.include` | array | нет | — | maxItems `64` |
| `on.pull_request.paths.include` | по контексту | да | — | minItems `1` |
| `on.push` | object | нет | — | — |
| `on.push.branches` | array | нет | — | — |
| `on.push.paths` | object | нет | — | — |
| `on.push.paths.exclude` | array | нет | — | maxItems `64` |
| `on.push.paths.exclude` | по контексту | да | — | minItems `1` |
| `on.push.paths.include` | array | нет | — | maxItems `64` |
| `on.push.paths.include` | по контексту | да | — | minItems `1` |
| `on.schedule` | array | нет | — | — |
| `on.schedule[].cron` | string | да | — | — |
| `on.schedule[].ref` | string | нет | — | — |
| `on.schedule[].timezone` | string | да | — | — |
| `on.tag` | object | нет | — | — |
| `on.tag.patterns` | array | нет | — | — |
| `stages` | array | нет | — | minItems `1`, maxItems `20` |
| `version` | по контексту | да | — | const `3` |
