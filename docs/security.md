# Threat model и обязательные контроли
Границы доверия: браузер, API, Git providers, runner, job container, storage. Job code недоверенный; runner host доверенный только для назначенного scope. Docker не абсолютная sandbox; для враждебных multi-tenant jobs отдельные VM/изоляция. Не запускать untrusted jobs на инфраструктурных раннерах.

Bootstrap одноразовый секрет из локальной конфигурации, атомарное создание admin, отключение endpoint. Argon2id, secure HttpOnly SameSite cookies, CSRF для mutations, session rotation/revocation, rate limits, generic login errors. Recovery через защищённый CLI с аудитом. RBAC deny by default, object-level scope. Integration credentials envelope encryption с ключом вне DB, rotation, backup ключей; enrollment/API tokens hash at rest, show once. Secrets выдавать только authorized attempt, не возвращать в DTO. Маскирование best effort, не гарантия против злонамеренного job.

Защищённый статус запуска не приходит из JSON. Его считают активная интеграция, сохранённый clone URL, SHA, который сервер получил от Git или из подписанного webhook, и точное совпадение ref со списком `protected_refs`. Список меняет владелец или администратор организации. Пустой список не защищает ничего. Ручной запуск без ref и расписание без ref не защищены. Ручной запуск с ref защищён только у администратора и только после ответа Git. Расписание защищено, если его сохранил администратор, который сохранил право, и сервер снова разрешил ref. Pull request не защищён. Подмена repository, SHA или protected в теле запроса отклоняется. Имя ref в запросе не выбирает SHA. Webhook берёт адрес репозитория из базы, не из payload.

Webhook HMAC/secret согласно provider, raw body verification, replay/dedup, limits. SSRF: admin-managed allowlist для внутренних Git hosts, DNS/IP validation на connect и redirect, запрет metadata/link-local по умолчанию, TLS/custom CA. Clone URLs проверять отдельно. Log output plain text, ANSI allowlist, CSP. Artifacts: path traversal/symlink/zip bomb limits, scoped downloads, quotas. Checkout получает PAT через stdin одноразового helper-контейнера, процесс Git получает заголовок через окружение. Токен не прилагается к аргументам Docker и не передаётся в job-контейнер. Администратор раннера и демона Docker остаётся в доверенной границе. Audit actor/action/target/result/request ID без секретов. Protected branches, explicit trust policy для fork PR. Feature flags не заменяют permissions.

Release gate: тесты IDOR, CSRF, SSRF, token replay, webhook forgery, runner impersonation, race acquire, log XSS, artifact traversal, cross-org secrets. Документировать residual risks и модель доверия.

Внешний провайдер не обходит protected refs, trust policy, ограничения раннера, окружения и источника запуска. Право видеть метаданные не даёт право использовать секрет. Право использовать секрет не даёт право читать его значение. Право менять binding не даёт право менять Client Secret. Маскирование журнала не защищает от злонамеренного пайплайна, которому секрет уже выдан. [ADR 0030](adr/0030-external-secret-providers.md).

Типизированные credentials выдаются только совместимому раннеру с протоколом 2. Документы v1 и v2 не объявляют список секретов: задача получает все секреты проекта, разрешённые политикой попытки. Документ v3 запрашивает только явно названные секреты, и политика проекта, ref, раннера, окружения и источника всё равно ограничивает выдачу. Публичные `inputs` хранятся в снимке и видны пользователям с доступом к запуску. Для паролей, ключей и токенов используйте [проектные секреты](variables.md).

## Матрица и массовые операции

Отдельно проверяйте доступ к проекту, защищённому запуску, окружению и данным задачи. Группировка не меняет ни один из этих уровней. Список доступных задач в браузере может устареть после изменения ACL. Сохраняйте аудит по каждому действию, проверяйте ответ сервера и конечный статус попытки. Для плана инфраструктуры используйте отдельное приватное опубликованное значение на каждое окружение и согласование по актуальной версии state. Не передавайте ключи через оси матрицы, названия файлов и outputs.

## Отзыв прав

Проверьте [границы доступа и порядок отзыва](administration/hierarchical-access.md) для ролей, раннеров и окружений. Для очереди повторно проверяется инициатор перед выдачей задания. Действующая попытка имеет собственный lease.
