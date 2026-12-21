# Контроль выпуска владельцем

1. **Review PR #86.** Прочитать [риски](KNOWN-LIMITATIONS.md), изменение базы образа и [порядок восстановления](MIGRATION-AND-RECOVERY.md). Проверить исходники 00033, выдачу Viewer вместе с custom role, политики доступа и GHCR, доступность среды release, защиту main и тегов. Измерить миграцию и выполнить пробное восстановление на копии целевого объёма. Не включать hierarchy по умолчанию.
2. **Merge.** Сопоставить текущие head и merge SHA с финальной таблицей PR, проверить CI, обе сборки, native jobs и отсутствие новых P0/P1. Только владелец принимает решение о merge. При изменении main, кода или конфликте повторить проверки для нового кандидата.
3. **Post-merge CI.** Дождаться CI, проверки документации и Pages на фактическом main. Проверить ссылки, stable и preview. Использовать чистую копию и обновить refs. На main можно повторить workflow_dispatch с input tag `v0.3.7` в режиме build only. Отдельно сохранить результаты, manifest и новый SHA.
4. **Подготовка.** На проверенном main выполнить блок ниже. Проверить единственность версии, отсутствие заглушек и конфликта тега. Не создавать пустой Release вручную.

```sh
set -eu
git fetch origin main --tags
test -z "$(git status --porcelain)"
test "$(git branch --show-current)" = main
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
test "$(git ls-remote origin refs/heads/main | cut -f1)" = "$(git rev-parse HEAD)"
remote_tag=$(git ls-remote origin refs/tags/v0.3.7)
test -z "$remote_tag"
sh scripts/github/prepare-release.sh 0.3.7
git rev-parse HEAD
```

5. **Только после решения о выпуске** сверить выведенный commit с зелёным CI. Создать новый тег `git tag -a v0.3.7 -m "Aproximity Flow 0.3.7" <проверенный-SHA>`, проверить `git rev-parse 'v0.3.7^{commit}'` и отправить только его командой `git push origin refs/tags/v0.3.7`. При конфликте остановиться. Не использовать force.
6. **Workflow release.** Push тега запускает публикацию. Проверить правильный workflow, фактический SHA и stable. Дождаться gate и native. Проверить и одобрить этапы release по правилам репозитория. Контролировать draft, загрузку 32 файлов, versioned OCI, attestations, anonymous read, undraft и aliases. При ошибке сохранить черновик, проверить состояние и перезапускать нужные jobs с исходным verified-release. Если комплект утрачен, остановиться и выбрать новую версию.
7. **Проверка поставки.** Сверить опубликованный release-manifest.json с verified-release фактического тега, контрольные суммы, версию, commit, build attestations, индекс и обе платформы каждого образа. Сравнить Latest и алиасы с комплектными версиями. RC и beta не должны менять stable.
8. **Независимая установка.** На двух новых хостах без исходников и учётных данных проверить анонимное получение только публичных артефактов, trusted CA и reverse proxy. Не подставлять OCI из PR.
9. **Приёмка.** Выполнить [post-release](POST-RELEASE-ACCEPTANCE.md). Записать дату, SHA, digest, архитектуру, результат и проблему каждого непрошедшего шага. Только затем объявлять публичную установку проверенной.
