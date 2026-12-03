# Реестр образов

`REGISTRY` — имя, которое принимает `docker login`. Для Artifactory это может быть поддомен репозитория или хост с путём, если так настроен Docker-клиент. Скрипт не разбирает внутренний формат Artifactory сам.

```sh
export REGISTRY=registry.example
export REGISTRY_USERNAME=publisher
export REGISTRY_TOKEN=...
export IMAGE_NAMESPACE=aproximity
VERSION=0.2.0 TARGET_PLATFORMS=linux/amd64,linux/arm64 RELEASE_CHANNEL=testing make publish-images
```

Токен читается через `--password-stdin`. Каталог Docker для этого запуска временный, если `DOCKER_CONFIG` не задан.

Публикуются теги `VERSION` и канал. Тег `latest` не ставится. Если тег версии уже есть, публикация останавливается. После push проверяется manifest через `docker buildx imagetools inspect`.

На сервере `AFLOW_RUNNER_REGISTRY` — адрес для инструкции входа. `AFLOW_RUNNER_IMAGE` — ссылка без digest. Мастер подставляет digest из подписанного манифеста и не показывает образ, которого в манифесте нет.

Образ сервера для Compose — `AFLOW_SERVER_IMAGE` и `AFLOW_SERVER_VERSION`. Это переменные Compose, не настройки приложения.
