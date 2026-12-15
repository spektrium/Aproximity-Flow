# Матрица приёмки 0.3.2-rc.1

Commit продукта: `ef3f0228f9b2e12977c3e920fcab6665461cd7ed`. Версии, которые реально запускались: сервер и раннер `0.3.2-rc.1` / `ef3f0228f9b2`, пакет v0.3.1 / `6ca19e538274`, PostgreSQL 16.16. BLOCKED и NOT RUN не являются успехом.

| ID | Компонент | Описание | Предусловия | Действие | Ожидание | Факт | Evidence | Severity |
|---|---|---|---|---|---|---|---|---|
| A-01 | Язык | v1/v2/v3 smoke | Отдельный проект и раннер | Импорт `acceptance/language-smoke` | Запуск завершается, артефакт скачивается | NOT RUN на стенде. Компилятор примеров влит в main ранее | `acceptance/language-smoke` | P2, если стенд не пройдёт |
| A-02 | Docker | Сборка образа | Docker runner и тестовый registry | `acceptance/application-deployment` | Образ с digest, не только tag latest | NOT RUN. Демон Docker отсутствует | README фикстуры | P1 для RC-образов |
| A-03 | Матрица | Статическая матрица | Раннер | `acceptance/matrix-demo` | Все комбинации, exclude не исполняется | NOT RUN на стенде | `acceptance/matrix-demo` | P2 |
| A-04 | Ansible | Повторный playbook | Образ с Ansible | `acceptance/ansible-matrix` | Второй прогон `changed=0` | NOT RUN. Нет `AFLOW_TEST_ANSIBLE_IMAGE` | фикстура | P2 |
| A-05 | OpenTofu | Proxmox plan/apply | Тестовый Proxmox, ABI 3, approval | `acceptance/infrastructure` | Apply только одобренного плана, destroy отдельно | NOT RUN. Доступа к Proxmox нет, успех VM не имитировался | `acceptance/infrastructure/README.md` | P1 для stable |
| A-06 | Private data | Файл между задачами | Два раннера ABI 3 | `examples/v3/private-job-data.yaml` | Потребитель читает файл | NOT RUN в этой среде. На main ранее тест остановился без Docker | пример | P1 |
| A-07 | Project storage | Версия между запусками | ABI 3 | `examples/v3/project-storage.yaml` | Повторный запуск читает закреплённую версию | NOT RUN | пример | P1 |
| A-08 | Тег | Push и tag release | Тестовый registry и protected env | `examples/release` | Версия из `AFLOW_GIT_TAG`, сдвинутый тег не защищён | NOT RUN на Git. Правила тега покрыты тестами main, не этим прогоном стенда | `examples/release/tag-release.yaml` | P1 |
| A-09 | Deploy | Защищённый deployment | Окружение с approval | `examples/v3/deploy-production.yaml` | Без approval apply не начинается | NOT RUN | пример | P1 |
| A-10 | Runner | Рестарт и сеть | systemd или процесс раннера | Остановить раннер во время задачи | Нет второго внешнего deployment | NOT RUN на хосте. Автотесты восстановления есть в main, здесь не перезапускались | `tests/integration/runner_recovery_test.go` | P1 |
| A-11 | Backup | Восстановление | Отдельная установка | Дамп базы, тома и ключей | Те же запуски и суммы | База: PASS. Том и S3: NOT RUN | `TestUpgradeFromV031TagKeepsHistory` | P1 для тома |
| A-12 | Пакет | DEB amd64 | dpkg | Установка 0.3.1, обновление до 0.3.2~rc.1, remove, purge | Версия меняется, `runner.json` сохраняется до purge | PASS | `distribution/BUILD.md` | — |
| A-13 | Пакет | DEB arm64 | ARM-хост | Установка и `version` | Версия 0.3.2-rc.1 | NOT RUN. Проверены control и тип ELF | `dpkg-deb -I` | P2 |
| A-14 | OCI | Образы server/runner/docs | Docker | `make images` и digest | Один commit, не только latest | Частично. Actions job `images` собрал `0.0.0-integration` и прогнал Compose smoke. Образы `0.3.2-rc.1` не опубликованы | [run 49536765041](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536765041) | P1 для релизного tag |
| A-15 | JFrog | Публикация | Отдельные publisher и consumer | Woodpecker release в тестовый namespace | Checksums и digest, повтор не портит релиз | NOT RUN. Credentials нет | `docs/ci/release-process.md` | P1 для публикации |
| A-16 | Схема | 23 → 30 | PostgreSQL | Тест обновления | История цела, непустой context не понижается | PASS | интеграционный тест | — |
| A-17 | Ключ | Чужой ключ | 32 байта | `variables.OpenBox` | Ошибка, plaintext не возвращается | PASS | тот же тест | — |
| A-18 | CI | GitHub Actions | PR | Дождаться checks | `ci / go`, `ci / web`, `ci / browser`, `ci / images`, `documentation / verify` | PASS, 9 checks success на `45408548b12355767abae55b703741386df51d9e` | [push](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536730724), [PR](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536765041), [docs](https://github.com/spektrium/Aproximity-Flow/actions/runs/49536765051) | — |
