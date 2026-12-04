# Секреты и параметры Woodpecker

Добавляйте секреты уровня репозитория только в приватное release-подключение. Укажите разрешённые события **manual** и **tag**. Имена в таблице соответствуют `from_secret` в [.woodpecker/release.yaml](../../.woodpecker/release.yaml).

| Secret | Переменная шага | Источник и назначение |
|---|---|---|
| `registry_username` | `REGISTRY_USERNAME` | Имя технической учётной записи Docker в JFrog |
| `registry_token` | `REGISTRY_TOKEN` | Ограниченный токен этой записи для OCI read/deploy и записи только разрешённых channel tags |
| `artifactory_token` | `ARTIFACTORY_TOKEN` | Ограниченный bearer token для Generic, Debian, read-back и записи только channel pointers |
| `release_private_key` | `RELEASE_PRIVATE_KEY` | Однострочный base64 приватного PEM Ed25519, только для шага `sign-and-publish` |
| `release_public_key` | `RELEASE_PUBLIC_KEY` | Однострочный base64 соответствующего публичного PEM Ed25519, для проверки и server bundle |

```sh
umask 077
make keys
base64 -w0 keys/release-private.pem > keys/private.b64
base64 -w0 keys/release-public.pem > keys/public.b64
```

Перенесите содержимое этих файлов в хранилище секретов Woodpecker через защищённый интерфейс. Не выводите ключи в терминал, CI-журнал или Git. Publisher создаёт временный каталог `DOCKER_CONFIG`, выполняет `docker login --password-stdin`, удаляет приватный PEM сразу после подписи и удаляет временные файлы при выходе. Подписывать и проверять нужно одной доверенной парой ключей. Публичный PEM передайте администраторам deployment независимо от архива.

Токен read-only для Flow и установки APT/Docker создаётся отдельно в JFrog, если чтение закрыто. Он не требуется как вход Woodpecker и не входит в архивы. Токены публикации, приватный release key и токен Woodpecker агента на сервер Flow и раннеры не передаются.

## Собственный CA

Установите CA в Docker hosts, в агент и в trust store check images согласно локальной политике. Для выделенного release agent можно примонтировать read-only файл как `/etc/aflow-ci/ca-bundle.pem` в шаги через `WOODPECKER_BACKEND_DOCKER_VOLUMES=/path/on/docker-host/ca-bundle.pem:/etc/aflow-ci/ca-bundle.pem:ro`. Локально worker использует `BUILD_CA_FILE`. Этот PEM содержит доверенные корни и промежуточные сертификаты без закрытых ключей. BuildKit использует его для TLS к Docker Hub и передаёт как secret `build-ca` в скачивающие зависимости. Publisher доверяет CA в runtime. Для зеркал и частных registry установите CA также в trust store Docker daemon. Для публичного HTTPS дополнительный PEM можно опустить.

## Обычные настройки

Один файл [`scripts/ci/release.env`](../../scripts/ci/release.env) задаёт адреса и значения по умолчанию. Значения окружения могут быть заданы оператором для локальной приёмки. Не передавайте ключи и пароли через manual variables.

| Переменная | Значение или назначение |
|---|---|
| `REGISTRY` | Обязательный hostname Docker endpoint с опциональным портом, без схемы |
| `IMAGE_NAMESPACE` | `aproximity`, namespace для `server` и `runner` |
| `ARTIFACTORY_URL` | Обязательный HTTPS base для загрузки, обычно `https://artifacts.example/artifactory` |
| `GENERIC_REPOSITORY` | `flow-generic` |
| `RELEASE_BASE_URL` | HTTPS base для чтения Generic снаружи, по умолчанию `ARTIFACTORY_URL/GENERIC_REPOSITORY` |
| `DEBIAN_REPOSITORY` | `flow-debian-local` |
| `DEBIAN_DISTRIBUTION` | `noble` |
| `DEBIAN_COMPONENT` | `main` |
| `SOURCE`, `LICENSE` | HTTPS URL проекта и OCI license label |
| `AFLOW_CI_ACTION` | Для ручного запуска `integration` или `release`; без значения — check |
| `VERSION` | `X.Y.Z[-prerelease]`, обязателен для manual release; для тега вычисляется из `vX.Y.Z` |
| `RELEASE_CHANNEL` | Manual по умолчанию `testing`; защищённый тег публикует в `stable` |
| `TARGET_PLATFORMS` | `linux/amd64` или `linux/amd64,linux/arm64` |
| `BUILD_CA_FILE` | Необязательный файл CA для локального worker, см. выше |
| `AFLOW_TEST_DOCKER_HOST` | Необязательный IPv4 тестового host, доступный из Docker bridge |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` | Прокси сети агента, включая исключения для тестового хоста |
| `CI_PIPELINE_EVENT`, `CI_COMMIT_{SHA,REF,TAG,BRANCH}` | Метаданные автоматически передаёт Woodpecker; используются для проверки версии и checkout |
| `REVISION`, `CREATED`, `SOURCE_DATE_EPOCH` | Вычисляются из проверенного Git commit и используются при сборке |

## Ротация

Создайте новый ограниченный JFrog token, обновите secret и проверьте testing выпуск. Затем отзовите старый. При ротации Ed25519 доверенный публичный ключ заранее доставляют администраторам. Flow использует один настроенный ключ. Согласуйте переключение с выпуском, иначе клиенты со старым ключом будут отклонять новые манифесты. Для аварийного отзыва ключа удалите его из CI и обновите trust store потребителей перед возобновлением публикации.
