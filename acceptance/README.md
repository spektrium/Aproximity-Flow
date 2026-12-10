# Приёмка 0.3.1

Запускайте проверки на отдельном экземпляре Flow или в выделенном тестовом проекте. Сохраните SHA запуска, имя стенда, версию сервера, версию и протокол раннера, результаты проверок и связанные журналы. Для A–I ниже исходные файлы или автоматизированные тесты уже находятся в репозитории. Статус приёмки ведётся в [отчёте](../docs/audit/release-0.3.1-readiness.md).

| Сценарий | Фикстура и ожидаемый результат |
|---|---|
| A. Pipeline language | [Самостоятельный репозиторий](language-smoke/README.md) для v1/v2/v3, push, manual, условий, артефактов, outputs, failure, cancel и retry. |
| B. Secrets Laboratory | [Самостоятельный репозиторий](secrets-laboratory/README.md). Типизированная выдача подтверждается [тестом ABI](../tests/integration/scoped_secrets_test.go); сохранение байтов и прерывание staging — [File Secret tests](../tests/integration/file_secret_test.go). |
| C. Path Filters Monorepo | [Самостоятельный репозиторий](path-filters/README.md). Прогоните таблицу выборки и повтор событий отдельно в GitHub и Forgejo. |
| D. OpenTofu и Proxmox | [Инфраструктурная фикстура](infrastructure/README.md). Проверьте provision в отдельном S3 namespace, передачу IP, повторный plan и удаление тестового ресурса через отдельное одобрение. |
| E. Ansible | [Инфраструктурная фикстура](infrastructure/README.md) + [модули Ansible](../docs/pipeline/cookbook.md). Проверьте доверенный host key, отказ при другом ключе и `changed=0` при повторе. Для JFrog запустите `ansible.collection_install@1` с адресом отдельного Galaxy-compatible репозитория и requirements с зафиксированной версией. |
| F. Docker Release | [Docker Artifactory](../examples/v3/acceptance-docker-artifactory.yaml) и [deploy](../examples/v3/deploy-production.yaml). Используйте отдельные staging image paths, защищённое окружение, доверенный Docker runner и явный secret scope. После push сверьте digest, после deploy — отдельный health check. Повторите запись той же версии и проверьте запрет перезаписи в registry. |
| G. End-to-End Infrastructure | [Инфраструктурная фикстура](infrastructure/README.md) уже связывает OpenTofu, IP output и Ansible. На созданном тестовом хосте отдельно выполните шаг F и проверьте health. Удалите VM отдельной одобренной операцией, а disposable tag и state — по правилам стенда. |
| H. Recovery | [Матрица отказов](../docs/testing/fault-injection.md) и [soak](../tests/integration/runner_soak_test.go). Проверяйте restart сервера и раннера, потерю сети, lease expiry, drain, прерывание staging, журнала и upload. На состоянии `unknown` сначала проверьте внешний результат. |
| I. Multi-component Application | [Схема переноса CloudyConnect](../examples/cloudyconnect/release.yml) + [монорепозиторий](path-filters/README.md). Для сборки Linux, Windows и Android нужны адаптированные команды из [плана CloudyConnect](../docs/pipeline/cloudyconnect-migration.md). Сверяйте выбор компонентов, их версии, manifests, объём контекста и duration каждой стадии. |

Для чистки удаляйте только ресурсы собственного тестового проекта и зарезервированные для него ресурсы провайдеров. Скачайте результаты до удаления стенда. Процедуры полного обновления и публикации описаны в [upgrade guide](../docs/upgrades/server.md) и [release process](../docs/ci/release-process.md).
