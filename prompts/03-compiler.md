# Фаза 03: compiler
Ты senior Go/Vue/DevOps engineer. Прочитай AGENTS.md, STATUS.md, docs/architecture.md, docs/execution.md, docs/security.md, docs/design/ui-contract.md и screens.md.

## Цель
Строгий YAML parser, schema, version, defaults, stages, jobs, needs, steps, manual, allow_failure, timeout, runner tags; immutable snapshot.

## Порядок
1. Проверь git diff, состояние предыдущих фаз и тесты. Не имитируй отсутствующие зависимости.
2. Составь план файлов, моделей, API, UI, миграций, рисков и тестов. Обнови ADR при изменении контракта.
3. Реализуй вертикальные сценарии, unit/integration tests и негативные случаи.
4. Подключи UI через типизированный API. Для каждого действия проверь права, state, pending, ошибки, confirmation и обновление данных. Неактивные функции gated.
5. Запусти проверки AGENTS.md, для UI screenshots обеих тем. Не переходи дальше с критическими дефектами.

## Приёмка
Golden tests, duplicate keys, aliases limits, cycle, explicit needs [], optional manual dependencies.

## Отчёт
Файлы, решения, команды и фактические результаты, screenshots, миграции/rollback, риски, STATUS.md. Не расширяй scope следующей фазы без согласования.
