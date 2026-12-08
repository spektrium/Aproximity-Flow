# Bootstrap CI на Woodpecker

Aproximity Flow собирается и выпускается независимо от установленного Flow. Минимальная версия Woodpecker Server, Agent и CLI для этой конфигурации — **3.21.0**. Используйте Docker backend на Linux amd64. Для первого прогона выделите агентам 4 vCPU, 8 ГиБ ОЗУ и от 40 ГиБ свободного места на файловой системе Docker с `overlay2`. Сборка OCI для arm64 дополнительно требует рабочего binfmt/QEMU на release-хосте.

## Подключение

1. Создайте Docker, Debian и Generic репозитории и раздельные учётные записи чтения и публикации. Проверьте TLS и права по [инструкции JFrog](jfrog-setup.md).
2. Сгенерируйте ключи Ed25519 и сохраните приватный ключ вне Git. Подготовьте [пять секретов Woodpecker](woodpecker-secrets.md).
3. Активируйте основной репозиторий в Woodpecker с Config Path **`.woodpecker/check.yaml`**. Оставьте Trusted Volumes, Security и Network выключенными. Публичный репозиторий выполняет PR и проверки коммитов, без publishing secrets.
4. Создайте отдельный приватный release-репозиторий (зеркало или управляемый fork). Доступ на запись и запуск pipeline оставьте у release-операторов. Закройте приём PR на стороне Git forge или отключите их вебхуки и выберите **approval for all pull requests** в Woodpecker без одобрения таких PR. Включите сериализованное зеркалирование проверенных коммитов в `main` без автоматического зеркалирования тегов. Защитите `main` и namespace `v*`; защищённые теги создаёт release-оператор.
5. Активируйте приватный репозиторий с Config Path **`.woodpecker/`**. Включите только **Trusted → Volumes**. Настройте JFrog в [`scripts/ci/release.env`](../../scripts/ci/release.env) на защищённой ветке. Если значения отличаются от основного Git-репозитория, храните отдельный защищённый конфигурационный коммит и выпускайте именно его SHA. Укажите зеркало в `SOURCE`, если commit доступен только в нём.
6. Зарегистрируйте check agent с меткой `aflow-tier=check`. У него отдельный Docker daemon и нет глобальных mounts в job-контейнеры. Release agent работает на отдельной VM/daemon, имеет `WOODPECKER_AGENT_LABELS=aflow-tier=release` и `WOODPECKER_MAX_WORKFLOWS=1`. Создайте его как выделенного агента с отдельным токеном.
7. В **настройках release agent на сервере** задайте строгие фильтры `!aflow-tier=release,!repo=<owner>/<private-release-repo>`. В настройках check agent задайте `!aflow-tier=check`. Уберите доступ других агентов к release workflow. Не полагайтесь на метку, которую объявляет сам агент. Ожидаемый результат — check-агент исполняет проверки обоих репозиториев, а привилегированные шаги запускаются только из приватного репозитория.
8. Добавьте publishing secrets в приватный репозиторий только для событий `manual` и `tag`. У check, integration и build-only шагов нет этих переменных. У release agent нет credentials для production VM, PostgreSQL и production runners.
9. Сначала проверьте push или PR в основном репозитории, затем ручную интеграцию и testing release. Изолированная база и временные объекты Docker удаляются по завершении. Для публикации дополнительно резервируется имя lock-контейнера на daemon.

Trusted Volumes применяется ко всему репозиторию. Условие `when` в YAML не защищает от PR, изменившего сам YAML. Поэтому два подключения обязательны для сочетания недоверенных PR и release job с доступом к Docker socket. Закрытое зеркало включает все три workflow, основной репозиторий — только check.

## События

| Событие | Check | Integration | Release |
|---|---|---|---|
| Push или sync в `main` | Да | — | — |
| PR в основном репозитории | Да | — | — |
| Manual из любой ветки, без `AFLOW_CI_ACTION` | Да | — | — |
| Manual на `main`, `AFLOW_CI_ACTION=integration` | Да | Да | — |
| Manual на `main`, `AFLOW_CI_ACTION=release` | Да | Да | testing |
| Защищённый тег `vX.Y.Z` в release-репозитории | Да | Да | stable |

`integration` зависит от `check`, а `release` — от `integration`. Между ними передаётся только состояние успеха. Сборка и публикация в `release.yaml` передают друг другу подписываемые файлы и OCI-архивы через workspace этого workflow. [Процедура выпуска и приёмки](release-process.md).

## Зависимости и закрытая сеть

У check agent должны разрешаться версионные образы Go, Node.js и Docker CLI, Go module proxy/sumdb и npm. Release agent также загружает образы из существующих Dockerfile, BuildKit `v0.23.2`, PostgreSQL `18.7`, Git forge fixtures и Debian/APT. Выделите свободное место также для uncompressed OCI archives, снимков BuildKit и результатов Go. Используйте настроенный registry mirror, npm proxy и Go proxy организации с рабочей проверкой TLS. Bootstrap builder собирается из публичных базовых образов и не зависит от собственного JFrog Docker-репозитория. [Собственный CA и выдача токенов](woodpecker-secrets.md).
