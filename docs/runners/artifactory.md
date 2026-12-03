# JFrog Artifactory

Обязательный сценарий — generic-репозиторий по HTTPS. API JFrog не вызывается.

Раскладка:

```text
{AFLOW_RUNNER_DISTRIBUTION_URL}/{channel}/{version}/manifest.json
{AFLOW_RUNNER_DISTRIBUTION_URL}/{channel}/{version}/linux-amd64/aproximity-runner
{AFLOW_RUNNER_DISTRIBUTION_URL}/{channel}/{version}/linux-arm64/aproximity-runner
```

Если `AFLOW_RUNNER_MANIFEST_URL` пуст, сервер читает `{корень}/{канал}/manifest.json`. Для канала, который указывает на конкретную версию, задайте полный URL манифеста этой версии. Не используйте один изменяемый `latest/manifest.json` как единственный источник.

Учётные данные чтения задаются `AFLOW_RUNNER_DISTRIBUTION_TOKEN` или полем в администрировании. Токен не встраивается в бинарник, установщик и показанную команду. Для Artifactory это токен или пароль пользователя только с правом read на этот репозиторий. Короткоживущие ссылки Artifactory в этой сборке не запрашиваются: коротко живёт допуск Flow, а не ссылка Artifactory.

Свой CA Artifactory — `AFLOW_RUNNER_DISTRIBUTION_CA_FILE`. HTTP только при `AFLOW_RUNNER_DISTRIBUTION_INSECURE=true`.

Пример пайплайна публикации: [`examples/release/artifactory.yaml`](../../examples/release/artifactory.yaml). Адрес и токен публикации берутся из защищённых переменных проекта `ARTIFACTORY_URL` и `ARTIFACTORY_TOKEN`. В файл пайплайна они не записаны. Заливка не перезаписывает существующий объект: перед `PUT` скрипт проверяет, что объекта ещё нет.
