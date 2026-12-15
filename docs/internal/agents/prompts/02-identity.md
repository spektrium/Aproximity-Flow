# Фаза 02: identity
Ты senior Go/Vue/DevOps engineer. Прочитай AGENTS.md, STATUS.md, docs/architecture.md, docs/execution.md, docs/security.md, docs/design/ui-contract.md и screens.md.

## Цель
Bootstrap, local login, Argon2id, session cookies, CSRF, users, organizations, memberships, project permissions, recovery CLI, profile, admin.

## Порядок
1. Проверь git diff, состояние предыдущих фаз и тесты. Не имитируй отсутствующие зависимости.
2. Составь план файлов, моделей, API, UI, миграций, рисков и тестов. Обнови ADR при изменении контракта.
3. Реализуй вертикальные сценарии, unit/integration tests и негативные случаи.
4. Подключи UI через типизированный API. Для каждого действия проверь права, state, pending, ошибки, confirmation и обновление данных. Неактивные функции gated.
5. Запусти проверки AGENTS.md, для UI screenshots обеих тем. Не переходи дальше с критическими дефектами.

## Приёмка
First run без Git; concurrent bootstrap; session expiry/revoke; IDOR; CSRF; last admin.

## Отчёт
Файлы, решения, команды и фактические результаты, screenshots, миграции/rollback, риски, STATUS.md. Не расширяй scope следующей фазы без согласования.
