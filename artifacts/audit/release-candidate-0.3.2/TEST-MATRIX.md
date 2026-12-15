# Сводка матрицы

Подробные строки стенда — `acceptance/0.3.2-rc.1/TEST-MATRIX.md`.

| Класс | PASS | NOT RUN |
|---|---|---|
| Локальная схема и `pg_restore` | A-16, A-17 | том, S3 |
| Пакет | A-12 amd64 | A-13 arm64, служба |
| Образы и registry | — | A-14, A-15 |
| Стенд 01–10 | — | A-01 … A-10 |
| GitHub Actions этой ветки | A-18 | — |
| Образы `0.0.0-integration` и Compose smoke в Actions | job `images` | релизный tag `0.3.2-rc.1` |

Предыдущие зелёные прогоны main и PR #70 не подставляются как прогон этого commit.
