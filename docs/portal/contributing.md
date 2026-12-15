# Работа с документацией

Markdown хранится в `docs/`. Навигация в `mkdocs.yml` задаёт перечень публикуемых страниц. Материалы для внутреннего ревью остаются вне этого списка. Ссылки на внешние материалы репозитория разрешаются на исходную ревизию. Исходные пути в Git остаются прежними.

1. Найдите код, схему или тест, подтверждающие контракт.
2. Исправляйте основную страницу. Для сочетаний шагов добавляйте рецепт с prerequisites, результатом и ограничениями.
3. Положите полный YAML в `examples/` и включите его через маркер recipe. Генератор разворачивает его в copyable block и проверяет через `flow lint`. Помечайте частичные фрагменты явно.
4. При изменении схемы или конфигурации пересоберите справочник через `python scripts/docs/reference.py`. Обновите русскую страницу. Навигацию и контент языка храните отдельно при добавлении английского портала. Английская спецификация в существующем портале помечена EN.
5. Соберите портал. Добавьте ссылку на доказательство поведения и результаты реальной проверки в ревью.

```sh
python3 -m venv .venv-docs
. .venv-docs/bin/activate
pip install --require-hashes -r documentation/requirements.txt
sh scripts/docs/check.sh
```

MkDocs и Material загружаются на этапе сборки. Портал использует локальные стили, шрифты системы и встроенный поиск. [Лицензия Material](https://github.com/squidfunk/mkdocs-material/blob/9.7.6/LICENSE)

## Product tour

Use an empty disposable database, a new credential key, a local development server at 127.0.0.1:3200 with AFLOW_RUNNER_ALLOW_HTTP=true, the production web build and a local Docker daemon. Install Chromium with `cd web && npx playwright install chromium`. From the project root, with the same AFLOW_BOOTSTRAP_TOKEN as the server, run `node scripts/docs/tour.mjs /tmp/flow-tour`. Review the PNGs for private data before copying into docs/assets/screenshots. The script creates the initial administrator, a project, isolated sample credentials and a runner. Dispose of the database after use. Regenerate the social preview with `node scripts/docs/brand.mjs`.
