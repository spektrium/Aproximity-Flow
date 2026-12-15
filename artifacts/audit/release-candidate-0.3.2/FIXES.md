# Исправления

| Изменение | Зачем | Проверка |
|---|---|---|
| Требование манифеста `Module ABI: 1-3` | Строка `Module ABI: 1` не описывала ABI 2 и 3 | `go test ./internal/release/` |
| `TestUpgradeFromV031TagKeepsHistory` | Репетиция файлов тега v0.3.1 до схемы 30, отказ понижения и `pg_restore` | `go test -tags integration -run TestUpgradeFromV031TagKeepsHistory` |
| Документация установки, обновления, копий, troubleshooting и примечаний rc.1 | Тексты указывали схему 21 или останавливались на схеме 29 | Файлы в `docs/` |
| Индекс `acceptance/0.3.2-rc.1` | Сценарии 01–11 без второй копии пайплайнов | `sh acceptance/0.3.2-rc.1/scripts/pack.sh` собрал девять ZIP |

Политика планировщика, YAML v1/v2/v3, протокол и номер схемы не менялись. Второй механизм релиза не добавлялся.
