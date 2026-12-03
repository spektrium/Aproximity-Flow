# Обновление раннера

Identity, `runner.json`, журнал `execution.json` и локальный spool логов сохраняются. Новая регистрация при обновлении не выполняется.

## Порядок

1. `aproximity-runner drain --config /etc/aflow/runner.json`.
2. Дождитесь, пока `status` покажет `busy false`.
3. Установите новую версию: `apt-get install --only-upgrade aproximity-runner` или замените бинарник командой `update`.
4. `systemctl restart aproximity-runner`.
5. Проверьте heartbeat в интерфейсе.
6. `aproximity-runner resume --config /etc/aflow/runner.json`.

`update` сверяет подпись и SHA-256, заменяет файл и умеет `--rollback`. Службу он сам не перезапускает.

## Если раннер занят

`apt` останавливает службу сигналом SIGTERM. Процесс не берёт новую задачу, ждёт текущую не дольше 60 секунд и выходит. Скрипты пакета сами не ждут задачу. Журнал остаётся на диске, следующий процесс продолжает известную попытку в пределах lease.

Бесконечного ожидания в `prerm` нет. Автоматического обновления парка нет.

`apt remove` identity не удаляет. `apt purge` удаляет её только если нет `execution.json` и файлов spool. Docker при этом не очищается.

Образ Compose обновляется сменой тега `AFLOW_RUNNER_IMAGE` и `docker compose up -d`. Тома `runner-config` и `runner-state` сохраняются.
