# Базовая линия

- Репозиторий `spektrium/Aproximity-Flow`.
- `main` после PR #70: `70a6562c9d33e3330507725f8b75018dbc7b98b7`.
- Исходный SHA постановки: `6c2a169cb30885e2f2dd717776fde3261c64493c`.
- Тег `v0.3.1`: `6ca19e538274ddb280cf9970db566e86c6950b68`, схема 23, миграции по `00023`.
- Кандидат собран из `ef3f0228f9b2e12977c3e920fcab6665461cd7ed`.
- Схема PostgreSQL 30. Протокол раннера 2, минимум 1. Module ABI для новых задач хранилища — 3. Номера не повышались.
- PR A: https://github.com/spektrium/Aproximity-Flow/pull/70, влит. Отчёт runtime: `artifacts/audit/release-candidate-0.3.2/runtime/`.
- Открытые issues #13 и #25–#66 остаются backlog. #33 и #34 закрывать нельзя: в main есть только категория ожидания, без длительности и списка раннеров.
- PR #22 открыт. `CAP_CHOWN` уже описан в `internal/executor/workspace.go` на main. Повторно не реализовывался.
- API branch protection и rulesets ответили 403. Состояние защиты `main` этой проверкой не установлено.
