# Фаза 04: engine
Ты senior Go/Vue/DevOps engineer. Прочитай AGENTS.md, STATUS.md, docs/architecture.md, docs/execution.md, docs/security.md, docs/design/ui-contract.md и screens.md.

## Цель
State machine, transactional queue, attempts, leases, fencing, outbox, scheduler matching, cancel/retry/manual.

## Порядок
1. Проверь git diff, состояние предыдущих фаз и тесты. Не имитируй отсутствующие зависимости.
2. Составь план файлов, моделей, API, UI, миграций, рисков и тестов. Обнови ADR при изменении контракта.
3. Реализуй вертикальные сценарии, unit/integration tests и негативные случаи.
4. Подключи UI через типизированный API. Для каждого действия проверь права, state, pending, ошибки, confirmation и обновление данных. Неактивные функции gated.
5. Запусти проверки AGENTS.md, для UI screenshots обеих тем. Не переходи дальше с критическими дефектами.

## Приёмка
Concurrent acquire, stale finish, restart recovery, manual no slot, lost runner unknown, cancellation races.

## Отчёт
Файлы, решения, команды и фактические результаты, screenshots, миграции/rollback, риски, STATUS.md. Не расширяй scope следующей фазы без согласования.
