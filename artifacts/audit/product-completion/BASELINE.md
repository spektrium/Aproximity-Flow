# Baseline

Проверка начата на `origin/main` `d04c4ac894fb63200940c959c15a4727966e2d25` (`Merge pull request #84`). Локальный checkout совпал с remote после `git fetch origin main`. Рабочее дерево было чистым.

## Что уже есть на этом SHA

- Схема PostgreSQL 31, миграция `00031_hierarchy.sql`. Сервер отказывается стартовать ниже 31.
- Протокол раннера 2. Module ABI 1–3.
- Иерархия выключена, пока соединение не передаёт `aflow.hierarchy=on`.
- Пользовательские роли принимают только `pipeline.run`, `pipeline.retry`, `pipeline.cancel`, `job.manual.run`.
- Расписания исполняются движком. Продуктового API и экрана нет. `/schedules` показывает «Not in this build».
- `on.pull_request` компилируется с предупреждением `pull_request_not_delivered`. Webhook обрабатывает только push.
- Внешний провайдер секретов (#13) не реализован.
- Первый заголовок `CHANGELOG.md` — `## 0.3.5`. Тег `v0.3.6` указывает на этот же commit.

## Предыдущие PR

Проверены описания и отчёты PR #18, #23, #24, #68, #70, #71, #72, #73, #81, #82, #83, #84. PR #82 не является предком `main`. Его дерево уже внесено squash-коммитом PR #83. Повторная интеграция не выполнялась.

Закрытый PR и зелёный CI не принимались как доказательство полной реализации. Выводы иерархии, workspace polish и production release pipeline перепроверены по текущему коду.

## Известный отказ релиза

Workflow [50286168074](https://github.com/spektrium/Aproximity-Flow/actions/runs/50286168074) для `v0.3.6` завершился `failure` на commit `d04c4ac`. Validate job сравнивает тег с первым заголовком CHANGELOG. На этом дереве заголовок `0.3.5`, тег `0.3.6`.

## Среда этой проверки

- Go 1.27.5, Node 22.24.0, npm 10.9.9
- PostgreSQL 16.16
- Docker 29.1.3, Compose 2.40.3
- Chrome 157 used for Playwright because the Playwright browser cache was empty
- Native arm64, public GHCR, systemd, and an independent install were not accepted here
