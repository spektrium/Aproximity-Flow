# Образы выполнения

Соберите образ заранее, опубликуйте его в [OCI registry](../distribution/docker-registry.md) и укажите в `image` задачи или `defaults.image`. Для воспроизводимого запуска можно указать digest. Подключение к закрытому registry настраивается на хосте раннера.

Задача запускается с `USER` из образа. Flow монтирует отдельный volume `/workspace` на каждую попытку и применяет `--cap-drop ALL` и `no-new-privileges`. Каталог принадлежит пользователю образа и имеет режим `0755`, поэтому Ansible читает `ansible.cfg` в workspace. Смена владельца пустого volume — отдельная команда, которой остаётся только `CAP_CHOWN`: полный сброс capabilities не даёт выполнить `chown`. Режим ставится до смены владельца. Дальнейшие операции с файлами запускаются от этого пользователя и снова сбрасывают все capabilities. Именованный `USER` разрешается через `id` в образе; если пользователя нельзя определить, подготовка workspace завершается ошибкой. Числовой `USER` и root дополнительной команды не требуют. Volume удаляется вместе с попыткой и не передаётся другой задаче. Даже процесс с UID 0 может получить ошибку `apt` при попытке изменить владельца каталогов или переключиться на пользователя `_apt`. Непривилегированный процесс также не имеет прав на системные каталоги менеджера пакетов. Устанавливайте системные зависимости при сборке Dockerfile. Для Python virtualenv используйте путь внутри `/workspace`.

## Ansible

Пакет `ansible-core` Alpine включает `ansible`, `ansible-playbook` и `ansible-inventory`. Добавьте требуемые коллекции и Python-пакеты провайдеров при сборке собственного образа.

```dockerfile
FROM alpine:3.22
RUN apk add --no-cache ansible-core ca-certificates git openssh-client python3 py3-cryptography py3-paramiko py3-virtualenv
RUN adduser -D -u 10001 flow
USER flow
```

[Рецепт Ansible](recipes.md#ansible)

## Terraform и OpenTofu

```dockerfile
FROM alpine:3.22
RUN apk add --no-cache ca-certificates git
COPY --from=ghcr.io/opentofu/opentofu:1.10.6 /usr/local/bin/tofu /usr/local/bin/tofu
```

Для Terraform замените строку `COPY` на `COPY --from=hashicorp/terraform:1.12.2 /bin/terraform /usr/local/bin/terraform`. Закрепите lock-файл провайдеров в Git и используйте один и тот же digest образа для создания и применения согласованного плана.

## Shell

```dockerfile
FROM alpine:3.22
RUN apk add --no-cache bash ca-certificates curl git jq
```

По умолчанию Flow запускает `sh`. В v3 для Bash укажите `shell: bash` на уровне задачи, defaults или шага.
