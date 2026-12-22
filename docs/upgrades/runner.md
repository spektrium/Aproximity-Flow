# Обновление раннера

Identity, `runner.json`, журнал `execution.json` и локальный spool логов сохраняются. Новая регистрация при обновлении не выполняется.

## Порядок

1. `aproximity-runner drain --config /etc/aflow/runner.json`.
2. Дождитесь, пока `status` покажет `busy false`.
3. Установите новую версию: `apt-get install --only-upgrade aproximity-runner` или замените бинарник командой `update`.
4. `systemctl restart aproximity-runner`.
5. Проверьте heartbeat в интерфейсе.
6. `aproximity-runner resume --config /etc/aflow/runner.json`.

Для пакета предпочтителен `apt-get install --only-upgrade`. Команда `update --file` принимает локальный файл только при совпадении SHA-256, который передал оператор. Скачивание с сервера требует `--public-key` и проверяет подпись манифеста и digest артефакта. Команда заменяет бинарник, умеет `--rollback` и сама службу не перезапускает.

## Если раннер занят

`apt` останавливает службу сигналом SIGTERM. Процесс не берёт новую задачу, ждёт текущую не дольше 60 секунд и выходит. Скрипты пакета сами не ждут задачу. Журнал остаётся на диске. Пока lease действует, следующий процесс продолжает ту же попытку. Если сервер уже отклонил попытку как устаревшую, раннер сохраняет `unknown-<attempt>.json`, останавливает ресурсы этой попытки и не запускает задачу повторно.

Бесконечного ожидания в `prerm` нет. Автоматического обновления парка нет.

`apt remove` identity не удаляет. `apt purge` удаляет её только если нет `execution.json` и файлов spool. Docker при этом не очищается.

Образ Compose обновляется сменой тега `AFLOW_RUNNER_IMAGE` и `docker compose up -d`. Тома `runner-config` и `runner-state` сохраняются.
