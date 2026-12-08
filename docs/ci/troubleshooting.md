# Диагностика bootstrap CI и релизов

| Симптом | Проверка и восстановление |
|---|---|
| Workflow не включён в план | Проверьте Config Path, событие, ветку, `AFLOW_CI_ACTION`, зависимые workflow и теги. Публичное подключение использует только `check.yaml` |
| Workflow ждёт агента | Сверьте серверные agent filters, репозиторий и `aflow-tier`. Убедитесь, что последний агент online и поддерживает Docker |
| Docker socket permission denied | Проверьте Trusted Volumes только на приватном подключении и путь сокета. Не выдавайте Trusted открытым PR |
| Go fixture не виден из job | Проверьте адрес Docker bridge и сетевую политику dedicated VM. `AFLOW_TEST_DOCKER_HOST` должен быть доступным из тестовых job-контейнеров IPv4. Проверьте `NO_PROXY` |
| Buildx не стартует или переполняет диск | Проверьте daemon и BuildKit, свободное место и поддержку storage driver. Остановившийся builder удаляйте по имени конкретного запуска |
| TLS/x509 | Сверьте registry host, сертификаты и цепочку в Docker, BuildKit, curl и runners. Обновите CA store. Проверьте, что Docker registry endpoint обслуживает `/v2/` |
| 401/403 JFrog | Проверьте hostname, срок и scope токена, права repo и path. После ротации запустите повтор с той же сборкой. Отдельно проверяйте ACL на immutable и channel paths |
| 404 на GET | Для нового versioned файла это ожидаемо до PUT. Для выложенного файла проверьте путь, permission target, индексацию и read endpoint |
| DEB есть, APT его не видит | Проверьте `deb.distribution`, `deb.component`, `deb.architecture`, checksum и подпись APT `InRelease`. Дождитесь индексатора и повторите с теми же файлами |
| Manifest signature rejected | Сверьте опубликованный key ID и вручную доверенный публичный PEM. Повторите после исправления пары ключей. Не продвигайте версию с неправильной подписью |
| Conflict / immutable artifact differs | Сравните Git SHA и файлы из исходного job. Чужие или другие байты нельзя заменять. При необходимости выпустите новую prerelease-версию |
| Локальная ошибка после части PUT | Сверьте текущий Generic pointer и OCI aliases. Повторите с сохранёнными исходными артефактами. Publisher пропускает идентичное содержимое и проверяет все репозитории снова |
| `aflow-ci-publish-lock` уже существует | Убедитесь, что другой publisher не работает. После аварийного снятия задачи проверьте `docker inspect aflow-ci-publish-lock` на выделенном хосте, затем удалите только этот контейнер |
| Сервер не ready | `docker compose logs server postgres`, сертификат/права ключа PG, DSN, миграции и data volume. После рестарта проверьте `/readyz` |
| Раннер зарегистрирован, но не online | `aproximity-runner doctor`, HTTPS route `/runner/v1/`, CA, время VM и состояние Docker socket. Проверьте сохранённый config и его права |
| Логи не обновляются за Traefik | Проверьте SSE response forwarding без buffering, write/response timeouts и доверенные адреса прокси |

Docker, Debian и Generic обновляются раздельно. До приёмки обновлённого Generic pointer потребители продолжают использовать предыдущий подписанный канал. Для отката системы используйте предыдущие проверенные versioned refs. При несовместимых схемах сначала восстановите резервную копию согласно инструкции по обновлению.
