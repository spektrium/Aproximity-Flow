# Обязательные правила для coding agents

Исторические задания и материалы для агентов находятся в [docs/internal/agents](docs/internal/agents/). Не включайте их в навигацию портала. Перед публикацией пройдите [проверки владельца](artifacts/audit/public-readiness/OWNER-CHECKLIST.md).

Окружения, согласования и выполнение описаны в [docs/adr/0021-deployments-and-execution.md](docs/adr/0021-deployments-and-execution.md) и [docs/deployment.md](docs/deployment.md). Сервер требует схему 33.
Читайте README, STATUS, архитектуру, execution, security, UI contract и задание текущей фазы. При конфликте требований зафиксируйте ADR и не меняйте публичный контракт молча. Имена Git и дистрибуции раннеров зафиксированы в [docs/adr/0016-git-providers-and-runner-distribution.md](docs/adr/0016-git-providers-and-runner-distribution.md). Упаковка, пакет и обновление — в [docs/adr/0020-release-packaging.md](docs/adr/0020-release-packaging.md). Доверие запуска и роль снимка — в [docs/adr/0015-runtime-acceptance-trust.md](docs/adr/0015-runtime-acceptance-trust.md).
- Новый код, без зависимости от Woodpecker и его YAML. Изучать чужие решения допустимо; не переносить код без проверки лицензии.
- Не подменять реализацию моками. Preview fixtures только в отдельной сборке. Feature gates на сервере и клиенте, RBAC независимо от них.
- Перед изменениями изучить git diff, не перетирать чужую работу. План, малые изменения, тесты, документация, отчёт. Не выполнять destructive migration без согласования.
- Не заявлять, что тесты прошли, если не запускались. Не придумывать версии, URL образов, команды CLI. Секреты не коммитить.
- Каждый endpoint: проверка прав, scope, валидация, ошибки, аудит чувствительных операций. Каждая кнопка: permission, feature, state, pending, success/error.
- UI: ориентир — ui-contract и собственные экраны. Не копировать чужие логотипы и функции Git-хостинга. Файлы `docs/design/references/reference-0*.png` удалены из дерева: на них был знак Woodpecker.
- Обязательны светлая/тёмная темы, клавиатура, i18n RU/EN, реальные empty/error/loading states. Не менять глобальные токены ради отдельной страницы.
- После этапа: go test ./..., go vet ./..., frontend typecheck/lint/test/build, применимые integration/E2E, screenshots. Команды должны существовать; недоступные проверки отметить явно.
- Обновить STATUS.md: реализовано, тесты с результатами, миграции, риски, следующий шаг. Не отмечать preview как готовую функцию.
