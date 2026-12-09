# Pipeline DX, секреты и надёжность исполнения

Исходный SHA `f157ebc1c92aba659d55be5ac99dbf18a3317166`. Это HEAD `origin/main`, подтверждённый после fetch. В исходной истории проверены PR #10 и #11, ADR 0010, 0015–0021, миграции 8, 20 и 21, контракты компилятора, сервера, раннера и пользовательского интерфейса.

## Исходный патч

Ниже приведена приёмка исходного патча. Результаты доработки от `576f360` перечислены в конце документа.

## Подтверждённые дефекты и изменения

| Дефект и причина | Изменение | Воспроизводимая проверка |
|---|---|---|
| Один флаг одновременно управлял хранением и допуском | Ciphertext и вид сохранены, правила ref, раннера и окружения выделены в политику | `TestSecretPolicy`, `TestClientCannotGrantProtectedStatus` |
| Секреты отклоняли CR/LF и имена `TF_VAR_*` | Лимиты для env/file, shell identifiers по всей цепочке | `TestSecretStoragePreservesMultilineBytes`, `TestDockerFileSecretPreservesBytesForImageUser` |
| Раннер не мог выдать проектный секрет файлом | Добавлена переносимая типизированная выдача с tmpfs и UID образа | `TestDockerFileSecretPreservesBytesForImageUser` |
| Замена строки работала в пределах одного чанка | Раннер маскирует поток до spool, проверяет буквальные совпадения в артефактах и шагах | `TestStreamMasksCredentialsAcrossBoundaries` |
| Ошибка runtime-условия приводила к skipped, отсутствие env binding подставляло пустое значение | Runtime-ошибка останавливает шаг и получает отдельную диагностику | `TestRuntimeConditionDistinguishesFalseAndMissingOutput` |
| План хранил v3 workdir, но grant его не передавал. OpenTofu терял env, а план без изменений не имел checksum | Workdir передаётся через grant, команды используют контекст и контрольную сумму | `TestOpenTofuLocalStatePlanAndApply` |
| Установка коллекций использовала команду для ролей | Добавлен `ansible.collection_install`, прежний контракт ролей сохранён | `flow lint --json`, проверка каталога |
| Docker build мог обратиться к `tags[0]` при пустом списке | Обязательный непустой список проверяется компилятором и executor | `TestDockerBuildRejectsEmptyTags` |
| Причина очереди учитывала часть условий claim, пропуская ABI и доверие Docker socket | Диагностика использует те же SQL-предикаты выбора | Go integration и проверка статуса в Chromium |

## Матрица возможностей

Обозначения в ячейках указывают фактическую реализацию или его отсутствие. В графе «Проверка» указаны проверки этой правки и существующие воспроизводимые сценарии. Наличие строки в документации само по себе работу executor не подтверждает.

| Возможность | Компилятор v1 | Компилятор v2 | Компилятор v3 | Executor / интерфейс | Проверка и ограничения |
|---|---|---|---|---|---|
| Shell и workdir | `steps` | `run` в виде строки, блока или списка, либо `steps` | `run`, `workdir`, `shell` | v1/v2 выполняют общий `sh` с `set -eu`. v3 запускает отдельный shell на шаг. Редактор показывает YAML | OpenTofu и Docker проверены интеграционно. Для v3 `cd` и `export` ограничены шагом |
| Env, секреты и файлы | Проектный runtime env | Проектный runtime env, YAML env, dotenv | Дополнительно env шага и `secrets.NAME` в полях модулей | Drawer и таблица поддерживают выдачу и политику. Новые раннеры materialize file | API, PostgreSQL, Chromium и непривилегированный Docker |
| Inputs и defaults | Defaults образа и таймаута | Типизированные inputs, defaults и matrix | Inputs, defaults, matrix, локальные компоненты | Preview и редактор, defaults компилируются в план | Go compiler tests и `flow lint --inputs` |
| Needs, ручные задачи и условия | Needs и `when: manual` | Optional needs, manual, условия компиляции | Условия компиляции и runtime шага | Граф, повтор, подтверждения и допуски окружений | PostgreSQL, Chromium, отрицательные unit tests условий |
| Outputs | Артефакты | Артефакты и dotenv | Outputs внутри задачи. Полный межзадачный runtime-контракт отсутствует | Между задачами действуют объявленные зависимости и артефакты | OpenTofu checksum внутри job и передача безопасного fixture через артефакт |
| Модули и hooks | Shell | Shell | `uses`, `with`, `ssh.session`, `before`, `after`, `finally` | Каталог модулей, executor v3; отдельной истории шагов в API журналов пока нет | Go unit, Docker v3 и OpenTofu. Ansible с OpenSSH проверен в изолированных контейнерах. Частные Galaxy, JFrog и отдельная VM требуют стенд |
| Окружения, concurrency, network, services | Контракт v1 ограничен | Поддержка через deployments и runner ABI | Аналогично v2 | Серверные политики имеют приоритет над YAML; причина несовместимости runner показана в очереди | Тесты очереди, блокировок и Docker services |
| Переиспользование | Существующие include | Defaults и шаблоны существующей схемы | Локальные компоненты и зафиксированные зависимости | Отдельный marketplace отсутствует | Go compiler tests |

При конфликте ключей окружение deployments имеет приоритет, далее идут значения проекта, затем YAML уровня job. Dotenv заполняет свободные ключи. Для v3 env шага и bindings действуют, если ключ не заблокирован сервером. Встроенные временные значения шагов задаёт executor. Фиксированный namespace `AFLOW_` нельзя применять для новых проектных переменных.

## API, миграция и совместимость

Контракт формы, API и матрица политик описаны в [руководстве по переменным](../variables.md). Архитектурные решения, протокол и границы маскирования описаны в [ADR 0022](../adr/0022-project-secret-policy.md).

| Комбинация | Поведение |
|---|---|
| Сервер схемы 21 и БД 22 | Запросы проектных переменных завершаются ошибкой. Старые серверы останавливают перед миграцией |
| Сервер схемы 22 и прежние секреты | ID, описание и ciphertext сохраняются. Оба ограничения включены |
| Сервер 22 и старый раннер | Доступна прежняя выдача однострочных защищённых секретов |
| Сервер 22 и обновлённый раннер | Типизированная выдача, файлы и маскирование до spool |
| v1/v2 | Существующий синтаксис. Файловые секреты доступны как пути, v2 сохраняет все прежние формы `run` |
| v3 | Существующие `run` и `uses`, диагностика недоступных ресурсов, новые операции каталога. Ошибка условия больше не пропускает шаг |

Порядок обновления и отката приведён в [инструкции](../upgrades/server.md). Не храните обычный state или бинарные планы OpenTofu в публичных артефактах.

## Проверки и оставшиеся работы

Локальный OpenTofu воспроизводится командой `go test -tags=integration ./tests/integration -run '^TestOpenTofuLocalStatePlanAndApply$' -v`. Тест выполняет init, validate, plan, apply, повторный plan, получение публичного output, destroy plan и применение destroy plan к ресурсу `terraform_data` на изолированном локальном state. Для воспроизведения production-примера нужны настоящие конфигурация `infra/`, backend и политика окружения. [Пример](../../examples/v3/acceptance-opentofu.yaml)

Остаются отдельные работы по безопасным межзадачным outputs, пользовательскому списку источников для каждого секрета, явному списку секретов для v3 shell, внешним провайдерам и полной истории структурированных событий. Проверка буквального значения не распознаёт произвольные преобразования, архивы или сетевую передачу. Старый spool и Docker log driver имеют отдельные границы хранения.

Локальная приёмка Ansible использует `TestAnsibleFileSecretAndKnownHost`. Соберите образ командой `docker build -t aflow-ansible-lab:local tests/integration/testdata/ansible` и запустите `AFLOW_TEST_ANSIBLE_IMAGE=aflow-ansible-lab:local go test -tags=integration ./tests/integration -run '^TestAnsibleFileSecretAndKnownHost$' -v`. В проксированной среде добавьте доверенный CA из окружения в BuildKit secret `session_ca`. Тест устанавливает локальную коллекцию, выполняет playbook по SSH с заранее прочитанным публичным host key проверяет `changed=0` при повторном запуске и отклоняет SSH-хост с неизвестным ключом.

Сценарии Proxmox, удалённого S3 state, цепочки Proxmox → Ansible и JFrog нужно выполнять на целевых тестовых ресурсах. Для Ansible создайте отдельную VM, сверьте host key, запустите playbook с временным файловым ключом дважды и проверьте идемпотентность, отмену и очистку.

## Результаты проверки

| Проверка | Результат |
|---|---|
| `go test ./...` и `go vet ./...` | Прошли |
| TypeScript, ESLint, production/preview build и Vitest | Прошли. Vitest выполнил 22 теста. Vite сообщил о чанке свыше 500 КБ |
| Chromium, проект `redesign` и зависимость `identity` | 5 сценариев прошли. Проверены форма файлового секрета, выбор окружения, безопасные значения по умолчанию, замена, скрытие значения и обе темы |
| PostgreSQL и Docker | В общем прогоне 37 из 40 сценариев прошли. Тест Git-провайдеров получил занятый порт RootlessKit и прошёл при отдельном повторе. Сценарий S3 TLS и длительный soak пропущены по конфигурации |
| v2 checkout, сеть, артефакты и restart; trusted Docker build/push/run | Прошли с доступным адресом Git-фикстуры, точечным `NO_PROXY` и штатным CA bundle в тестовых контейнерах. TLS verification оставлена включённой |
| Ansible и SSH | Прошёл дополнительный локальный сценарий `TestAnsibleFileSecretAndKnownHost`. SSH-сервис работал в отдельном контейнере с проверяемым host key. Повторный запуск дал `changed=0` |
| OpenTofu | Прошёл локальный цикл с проверкой workdir, `TF_VAR_*`, checksum, пустого плана, публичного output и удаления из тестового state |

Снимки интерфейса доступны в [каталоге артефактов](../../artifacts/screenshots/pipeline-dx-hardening/).

## Доработка после независимого ревью

Основа `576f36091928bf14324f841023cb2d6ff0665940`, ветка `work`. Сервер и обновлённый раннер используют схему 23. Порядок обновления и ограничения совместимости описаны в [ADR 0023](../adr/0023-scoped-execution-credentials.md) и [руководстве обновления](../upgrades/server.md).

| Подтверждённый дефект | Исправление | Проверка |
|---|---|---|
| Docker CLI передавал env credentials в аргументах. Для job их сохраняла и метаинформация Docker | Env задачи и v3 exec доставляются через stdin и tmpfs. Checkout передаёт credential по stdin. Sidecar получает строки env через stdin | `TestCheckoutRequiresAnExactRevision`, `TestDockerFileSecretPreservesBytesForImageUser`, полный checkout v2 и доверенная сборка Docker |
| При restart assignment перечитывал Docker logs без списка масок | Повторный запрос живого lease восстанавливает маски и сверяет очищенный префикс spool. Старый spool без проставленного формата не отправляется повторно | `TestRunnerProcessRecoversDockerWithoutRepeatingCommand`, `TestDockerFileSecretPreservesBytesForImageUser`, существующее покрытие пересекающихся и разбитых совпадений |
| Остановка перед `.ready` могла оставить attempt ждать старта | Bootstrap ограничен по времени. При восстановлении незавершённой подготовки раннер останавливает попытку. Уже начатый v3 план не разыгрывается заново | `TestInterruptedCredentialBootstrapLeavesCommandUnstarted`, `TestRunnerProcessRecoversDockerWithoutRepeatingCommand` |
| Сопоставление `j.protected = runner.protected` связывало настройки ref и раннера | Класс по умолчанию сохранён. Другой класс доступен только при выборе в job и наличии тега оператора. Допуск Docker socket и окружений остаётся отдельным | `TestRunnerProtectionSelection`, существующие тесты допуска Docker socket и окружений |
| Поддержка credentials не участвовала в claim, а shell v3 получал весь автоматический набор | Claim сверяет capability и ABI до lease. Явный scope ограничивает выдачу. Источник можно ограничить в API и боковой панели | `TestScopedSecretsRequireCompatibleRunner`, `TestClientCannotGrantProtectedStatus`, Chromium `file secret policy is editable and values stay hidden` |
| Объявления outputs не передавались между задачами | Сервер атомарно принимает публичные outputs, сверяет типы и сохраняет идентификатор попытки. Потребитель использует только объявленные `needs` и набор конкретного lease | `TestJobOutputContractsRejectSensitiveAndUndeclaredDependencies`, `TestOpenTofuLocalStatePlanAndApply` |
| Литеральный сканер не распознавал бинарные планы | Известные пути state и объявленные пути планов запрещены для обычных артефактов. Литеральный сканер остаётся дополнительной проверкой | `TestPlanArtifactWithCustomNameIsPrivate`, полный прогон артефактов |
| В редакторах была только неполная схема v2 | Схемы v1–v3 и конфигурация для VS Code/Cursor. Структурные проверки сравниваются с компилятором на примерах | `TestPipelineEditorSchemaAcceptsCompilerExamples`, `TestPipelineEditorSchemaRejectsIncompatibleCommandShapes` |

### Границы и приёмка

Docker сохраняет исходные журналы для восстановления нового spool. Метаданные sidecar могут содержать значения его окружения. Старые неподтверждённые строки spool после обновления могут быть потеряны. Известные формирования state и plan отклоняются, но сканер не обнаруживает произвольно переименованные, зашифрованные или сжатые файлы. Схемы редактора проверяют структуру. Граф, политики и значения выражений проверяет компилятор.

Локально выполнены Ansible с SSH host key и повторным идемпотентным запуском, OpenTofu с локальным state и передачей output, S3 TLS на SeaweedFS 4.57 с миграцией и multipart, а также soak из 8 запусков на 3 раннерах. Soak зарегистрировал 24 попытки без дублей. Площадка Proxmox с удалённым state, JFrog и её операционные политики требуют внешних тестовых ресурсов. [Файлы для отдельного acceptance-репозитория](../../acceptance/infrastructure/README.md)

Итоговый общий прогон PostgreSQL и Docker прошёл все 43 интеграционных сценария без пропусков. Тест прерывания bootstrap прошёл отдельным прогоном после добавления. Также прошли `go test ./...`, `go vet ./...`, TypeScript, ESLint, 22 Vitest, production/preview build и 5 сценариев Chromium.

[Снимки боковой панели в Chromium](../../artifacts/screenshots/pipeline-dx-follow-up/)
