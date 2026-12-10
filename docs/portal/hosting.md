# Развёртывание портала

Портал состоит из неизменяемого контейнера с HTML, поисковым индексом и локальными ресурсами. Для него достаточно Docker Engine и Compose. Он работает на том же сервере или на отдельной VM. Сеть и контейнеры базы Flow ему не нужны.

## Локальная проверка

```sh
docker build -f documentation/Dockerfile -t aflow-docs:preview .
sh scripts/docs/smoke.sh aflow-docs:preview
docker run --rm -p 127.0.0.1:8090:8080 aflow-docs:preview
```

Откройте `http://127.0.0.1:8090`. Проверьте поиск по русскому тексту, мобильную навигацию и копирование YAML. Smoke-команда сама создаёт и удаляет проверочный контейнер. Для проверки HTML достаточно контейнера портала при выключенном Flow.

## Отдельная сеть с Traefik

1. Добавьте DNS A/AAAA в сторону своего прокси. Настройте Traefik с Docker provider и TLS resolver. Выделите внешнюю сеть, общую только с прокси и порталом.
2. Скопируйте [шаблон](../../documentation/.env.example) в `documentation/.env`. Укажите домен, сеть, имя HTTPS entrypoint, resolver и образ по digest.
3. Оставьте маршрут выключенным для первого запуска. Для внутренней проверки используйте локальный smoke или подключите поддерживаемый вашим Traefik middleware авторизации либо IP allowlist.
4. После [проверки публичного содержимого](publishing.md) включите `DOCS_TRAEFIK_ENABLED=true`. Если политика требует ограничения, задайте `DOCS_MIDDLEWARES` с указанием provider, например `docs-access@file`.

```sh
docker compose --env-file documentation/.env -f documentation/compose.yaml config -q
docker compose --env-file documentation/.env -f documentation/compose.yaml up -d --wait
```

Портал не публикует порт хоста. Traefik направляет запросы на порт контейнера 8080 и завершает TLS. Если готовый сертификат подключён в Traefik отдельно, можно оставить `DOCS_TLS_RESOLVER=` пустым. Не присоединяйте портал к сети PostgreSQL. [Compose](../../documentation/compose.yaml)

## Обновление и откат

Сохраните предыдущий `DOCS_IMAGE` (включая digest). Загрузите новый образ, запустите smoke до обновления, затем замените ссылку в `.env` и выполните `up -d --wait`. Compose пересоздаёт единственный экземпляр и может дать краткий перерыв. По финальному HTTPS-адресу проверьте `/healthz`, главную, поиск и версию. Если проверка не прошла, верните предыдущий digest и повторите `up -d --wait`.

Если Traefik отвечает 404, проверьте `DOCS_TRAEFIK_ENABLED`, Host rule и имя entrypoint. Если возникает 502, проверьте подключение обоих контейнеров к выбранной сети. При недоверенном сертификате проверьте A/AAAA, доступность портов, resolver и правила выпуска сертификата.

## Ссылка из интерфейса Flow

В рабочем интерфейсе ссылка размещается на экране **Состояние системы**. При сборке клиента задайте `VITE_AFLOW_DOCS_URL=https://docs.example.com/stable/`. Тот же параметр принимается как build argument в production Dockerfile сервера. Выберите `/stable/` как постоянную ссылку либо точный путь выпущенной версии, если этот снимок сохранён в образе. При пустом или недопустимом URL ссылка скрыта.
