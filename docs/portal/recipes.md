# Рецепты пайплайнов

Впишите YAML целиком в определение проекта или сохраните в подключённом репозитории. Все полные примеры на этой странице проверяются компилятором той же ревизии. Адреса `example.com`, имена окружений, файлы и отпечатки в инфраструктурных примерах замените своими перед запуском. Проверка компиляции не выполняет внешние операции.

## Первый запуск { #minimum }

**Нужно:** Docker-раннер, способный получить `alpine:3.22`, и право ручного запуска проекта. **Результат:** в журнале одной задачи появится приветствие.

{{ recipe: examples/docs/first-run.yaml }}

## Условия и граф зависимостей { #dag }

**Нужно:** v2 и раннер. **Результат:** при `run_checks: false` задача checks пропущена, а summarize всё равно запускается после build. Если checks запустилась и упала, optional зависимость не скрывает её ошибку.

{{ recipe: examples/docs/conditional-dag.yaml }}

## Ручная задача { #manual }

**Нужно:** право запустить ручную задачу. **Результат:** после prepare задача review ожидает действия пользователя. Отдельная policy окружения настраивается в Flow.

{{ recipe: examples/docs/manual-job.yaml }}

## Согласование и окружение { #environment }

**Нужно:** Git webhook для main, тестовый коммит с изменениями в `deploy/`, заранее созданное окружение `production`, при необходимости policy согласования и сетевой профиль. **Результат:** задание появляется после подходящего push и выполняется после разрешения окружения. В примере операция только печатает маркер.

{{ recipe: examples/v3/acceptance-environment.yaml }}

## Сборка и отправка Docker-образа { #docker }

**Нужно:** checkout с Dockerfile, образ задачи с Docker CLI, отдельный защищённый раннер с разрешённым сокетом и доступом к registry. Замените `image`, registry и учётную запись в примере. Добавьте секрет `REGISTRY_PASSWORD`. **Результат:** при соблюдении prerequisites образ собирается и отправляется в указанный registry.

{{ recipe: examples/v3/acceptance-docker-artifactory.yaml }}

## SSH { #ssh }

**Нужно:** удалённая машина, проверенный публичный host key и секрет SSH_KEY. Строка ключа в примере является заглушкой. **Результат:** `hostname` выполняется на сервере. Если канал оборвался, проверьте реальное состояние перед повтором.

{{ recipe: examples/v3/ssh-session.yaml }}

## Ansible { #ansible }

**Нужно:** подставьте образ с Ansible и ansible-lint, добавьте `site.yml` и `hosts.ini` в checkout, настройте known_hosts и доступ. Создайте тестовое окружение. **Результат:** после успешных lint, inventory и check запускается playbook. Проверяйте идемпотентность отдельно.

{{ recipe: examples/v3/acceptance-ansible.yaml }}

## OpenTofu Plan → Apply { #opentofu }

**Нужно:** `infra/` с lockfile, provider и подходящим backend. Создайте окружение и согласование до запуска. **Результат:** одна задача создаёт сохранённый план, затем применяет этот файл по checksum. Подтверждение относится к запуску задания.

{{ recipe: examples/v3/acceptance-opentofu.yaml }}

## Terraform Plan → Apply { #terraform }

**Нужно:** `infra/` с lockfile, provider и backend, тестовое окружение `infrastructure-test` и соответствующий доступ. **Результат:** init, validate, сохранение плана и apply выполняются в одной попытке с проверкой SHA-256.

{{ recipe: examples/docs/terraform.yaml }}

## PostgreSQL и Redis как сервисы задания { #services }

**Нужно:** раннер с service ABI 1, образы сервисов и `POSTGRES_PASSWORD` из разрешённой политики. **Результат:** healthchecks должны пройти, контейнер задания разрешает DNS-алиасы обоих сервисов. Профиль services-only ограничивает сеть попытки.

{{ recipe: examples/v3/acceptance-services.yaml }}

## Передача обычного файла { #artifacts }

**Нужно:** доступ к storage Flow. **Результат:** зависимая задача проверяет наличие `report.txt`, который опубликовала задача pack. [Контракт артефактов](artifacts.md)

{{ recipe: examples/v3/acceptance-artifacts.yaml }}

## Защищённый секрет { #protected-secret }

**Нужно:** защищённый ref, подходящий раннер и `DEPLOY_TOKEN` с выдачей как переменная окружения. **Результат:** команда проверяет наличие значения без вывода в журнал. [Области выдачи](../variables.md)

{{ recipe: examples/docs/protected-secret.yaml }}

## Существующий пайплайн v1 { #version-one }

**Нужно:** обычный Docker-раннер и право запустить ручное задание. **Результат:** build и test выполняются последовательно. Deploy ожидает ручного запуска.

{{ recipe: examples/pipeline.yaml }}
