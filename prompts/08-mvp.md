# Фаза 08: mvp
Ты senior Go/Vue/DevOps engineer. Прочитай AGENTS.md, STATUS.md, docs/architecture.md, docs/execution.md, docs/security.md, docs/design/ui-contract.md и screens.md.

## Цель
Connect real UI/API across login, project import, runner enrollment, pipeline, jobs, logs, manual/retry/cancel. Variables and protected secrets.

## Порядок
1. Проверь git diff, состояние предыдущих фаз и тесты. Не имитируй отсутствующие зависимости.
2. Составь план файлов, моделей, API, UI, миграций, рисков и тестов. Обнови ADR при изменении контракта.
3. Реализуй вертикальные сценарии, unit/integration tests и негативные случаи.
4. Подключи UI через типизированный API. Для каждого действия проверь права, state, pending, ошибки, confirmation и обновление данных. Неактивные функции gated.
5. Запусти проверки AGENTS.md, для UI screenshots обеих тем. Не переходи дальше с критическими дефектами.

## Приёмка
Clean Compose → admin → Forgejo → runner → push → build/test → manual → logs; restart; permissions.

## Отчёт
Файлы, решения, команды и фактические результаты, screenshots, миграции/rollback, риски, STATUS.md. Не расширяй scope следующей фазы без согласования.
