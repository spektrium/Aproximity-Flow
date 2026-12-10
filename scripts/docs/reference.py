"""Render references sourced from Flow schemas and process configuration."""
import json
import re


def cell(value):
    return str(value).replace("|", "&#124;").replace("\n", " ")


def code(value):
    return f"`{cell(value)}`"


def pipeline(repo):
    lines = [
        "# Справочник ключей YAML", "",
        "Таблицы извлечены из трёх схем. Путь `*` означает имя в словаре, "
        "а `[]` — элемент списка. «Да» относится к непосредственному родителю поля. "
        "Знак «—» в default означает, что схема его не задаёт. Компилятор проверяет связи между полями.", "",
        "Поля модулей в `with` зависят от `uses`. Смотрите [рецепты](../portal/recipes.md) "
        "и [спецификацию v3](../pipeline/v3/specification.md).", "",
    ]
    for version in (1, 2, 3):
        file = f"pipeline-v{version}.schema.json"
        root = json.loads((repo / "schemas" / file).read_text())
        rows = set()

        def resolve(ref):
            target = root
            for segment in ref.removeprefix("#/").split("/"):
                target = target[segment]
            return target

        def walk(node, scope="", refs=()):
            ref = node.get("$ref")
            if ref:
                if ref not in refs:
                    walk(resolve(ref), scope, (*refs, ref))
                elif scope:
                    rows.add((scope, "рекурсивный объект", "—", "—", f"Схема {code(ref)}"))
                return
            for key, prop in node.get("properties", {}).items():
                path = f"{scope}.{key}".lstrip(".")
                schema = resolve(prop["$ref"]) if "$ref" in prop else prop
                variants = schema.get("oneOf", schema.get("anyOf", []))
                kind = schema.get("type") or " / ".join(
                    str(v.get("type", v.get("$ref", "вариант").split("/")[-1])) for v in variants
                ) or "по контексту"
                if isinstance(kind, list):
                    kind = " / ".join(kind)
                required = "да" if key in node.get("required", []) else "нет"
                default = code(json.dumps(schema["default"], ensure_ascii=False)) if "default" in schema else "—"
                notes = []
                for item in ("const", "enum", "minLength", "maxLength", "minimum", "maximum", "minItems", "maxItems", "pattern"):
                    if item in schema:
                        notes.append(f"{item} {code(json.dumps(schema[item], ensure_ascii=False))}")
                if "description" in schema:
                    notes.insert(0, cell(schema["description"]))
                rows.add((path, cell(kind), required, default, ", ".join(notes) or "—"))
                walk(prop, path, refs)
            if isinstance(node.get("items"), dict):
                walk(node["items"], f"{scope}[]", refs)
            if isinstance(node.get("additionalProperties"), dict):
                walk(node["additionalProperties"], f"{scope}.*".lstrip("."), refs)
            for prop in node.get("patternProperties", {}).values():
                walk(prop, f"{scope}.*".lstrip("."), refs)
            for branch in (*node.get("oneOf", []), *node.get("anyOf", []), *node.get("allOf", [])):
                walk(branch, scope, refs)

        walk(root)
        lines.extend([
            f"## Версия {version}", "", f"[JSON Schema](../../schemas/{file})", "",
            "| Ключ | Тип | Обязательный | Default в схеме | Ограничения |",
            "|---|---|---|---|---|",
        ])
        for name, kind, required, default, notes in sorted(rows):
            lines.append(f"| {code(name)} | {kind} | {required} | {default} | {notes} |")
        lines.append("")
    return "\n".join(lines)


SERVER_NOTES = {
    "DATABASE_URL": "DSN PostgreSQL, обязательна для запуска рабочего сервера",
    "CREDENTIAL_KEY": "Base64 для 32 байт ключа, храните отдельно от БД",
    "BOOTSTRAP_TOKEN": "Одноразовый стартовый секрет администратора",
    "TRUSTED_PROXIES": "CIDR доверенных прокси через запятую",
    "GIT_ALLOWLIST": "Список разрешённых приватных Git-хостов через запятую",
    "RUNNER_MAINTENANCE": "Останавливает выдачу новых задач",
    "RUNNER_ALLOW_HTTP": "Допускает HTTP у протокола раннеров",
    "RUNNER_DISTRIBUTION_INSECURE": "Политика HTTP дистрибуции, если явно задана",
    "ARTIFACT_MAX_BYTES": "Лимит одного потокового артефакта, ноль оставляет лимит хранилища",
    "ARTIFACT_QUOTA": "Квота проекта, ноль оставляет лимит хранилища",
    "S3_ENDPOINT": "HTTPS origin, обязателен для s3",
    "S3_BUCKET": "Бакет, обязателен для s3",
    "S3_ACCESS_KEY": "Серверный идентификатор ключа, обязателен для s3",
    "S3_SECRET_KEY": "Серверный секрет, обязателен для s3",
    "S3_ALLOW_HTTP": "Исключение из правила HTTPS",
    "STORAGE_BACKEND": "local или s3",
    "WEB_DIR": "Путь к собранному интерфейсу",
    "MIGRATIONS_DIR": "Каталог внешних миграций, иначе встроенные",
    "AUTO_MIGRATE": "Применяет миграции при запуске",
    "PUBLIC_URL": "Внешний HTTPS-адрес сервера",
}
RUNNER = {
    "RUNNER_CONFIG": ("Путь", "См. CLI", "Файл конфигурации, параметр --config"),
    "RUNNER_DATA_DIR": ("Путь", "См. CLI", "Каталог identity и локального журнала, параметр --data-dir"),
    "RUNNER_CA_FILE": ("Путь", "Не задан", "CA для TLS до сервера, параметр --ca-file"),
    "RUNNER_ALLOW_HTTP": ("Boolean", "См. конфигурацию", "Допускает HTTP при разрешении сервера"),
    "RUNNER_SERVER": ("URL", "Не задан", "Адрес при регистрации, параметр --server"),
    "RUNNER_ENROLLMENT_TOKEN": ("Строка", "Не задан", "Одноразовый токен, параметр --token"),
    "RUNNER_SIGNING_PUBLIC_KEY_FILE": ("Путь", "Не задан", "Ключ проверки обновления, параметр --public-key"),
    "CHECKOUT_IMAGE": ("Образ", "alpine:3.22", "Образ helper для checkout и workspace"),
    "JOB_NETWORK": ("Строка", "bridge", "Профиль Docker раннера: bridge или none"),
    "JOB_CPUS": ("Число", "2", "Лимит CPU Docker"),
    "JOB_MEMORY": ("Размер Docker", "1g", "Лимит памяти задачи"),
    "JOB_PIDS": ("Целое", "512", "Лимит PID задачи"),
    "JOB_BUILD_MEMORY": ("Размер Docker", "2g", "Лимит памяти для разрешённой сборки"),
    "TRUSTED_DOCKER": ("Boolean", "false", "Учитывать отдельный серверный grant на сокет"),
    "DOCKER_SOCKET": ("Путь", "См. конфигурацию", "Локальный сокет доверенного Docker"),
}


def environment(repo):
    source = (repo / "internal/platform/config/config.go").read_text()
    server = {}
    pattern = r'\b(lookup\w*)\(env, "(AFLOW_[A-Z_]+)"(?:, ("[^"]*"|[^)\n]+))?\)'
    for method, name, default in re.findall(pattern, source):
        kind = {"lookupBool": "Boolean", "lookupDuration": "Интервал Go", "lookupBytes": "Целое"}.get(method, "Строка")
        default = default.replace("EnvDevelopment", "development").strip('"')
        if method == "lookupBytes":
            default = "0"
        default = default.replace("*time.Second", "s").replace("*time.Minute", "m").replace("*time.Hour", "h")
        default = {"14*24h": "336h"}.get(default, default)
        server[name] = (kind, default or "Не задан")
    for name in re.findall(r'env\["(AFLOW_[A-Z_]+)"\]', source):
        server.setdefault(name, ("Список CIDR" if name.endswith("PROXIES") else "Boolean", "Не задан"))

    print_names = {name for name in re.findall(r'"(AFLOW_[A-Z_]+)"', source)}
    if not print_names <= server.keys():
        raise ValueError(f"Unknown Go config readers: {sorted(print_names - server.keys())}")
    runner_files = [*sorted((repo / "cmd/runner").glob("*.go")), repo / "internal/executor/docker.go"]
    runner_names = {
        name.removeprefix("AFLOW_") for path in runner_files if not path.name.endswith("_test.go")
        for name in re.findall(r'os\.(?:Getenv|LookupEnv)\("(AFLOW_[A-Z_]+)"\)', path.read_text())
    }
    if runner_names != RUNNER.keys():
        raise ValueError(f"Runner environment reference differs: {sorted(runner_names ^ RUNNER.keys())}")
    lines = [
        "# Переменные окружения", "",
        "Defaults сервера прочитаны из Go. Compose может задавать другие значения. "
        "Смотрите [шаблоны сервера](../../deploy/server/) и [раннера](../../deploy/runner/). "
        "Для интервалов используйте значения Go duration, например `30s`.", "",
        "## Сервер", "", "| Переменная | Тип | По умолчанию | Назначение |", "|---|---|---|---|",
    ]
    for name, (kind, default) in sorted(server.items()):
        key = name.removeprefix("AFLOW_")
        note = SERVER_NOTES.get(key, "См. параметры сервера" if not key.startswith("RUNNER_") else "Настройка дистрибуции или аренды раннеров")
        lines.append(f"| {code(name)} | {kind} | {code(default)} | {cell(note)} |")
    lines.extend(["", "## Раннер", "", "| Переменная | Тип | По умолчанию | Назначение |", "|---|---|---|---|"])
    for name, (kind, default, meaning) in sorted(RUNNER.items()):
        lines.append(f"| {code('AFLOW_' + name)} | {kind} | {code(default)} | {cell(meaning)} |")
    lines.extend(["", "[Файл конфигурации раннера](../runners/configuration.md)", ""])
    return "\n".join(lines)

if __name__ == "__main__":
    from pathlib import Path

    root = Path(__file__).resolve().parents[2]
    output = root / "docs/reference"
    (output / "pipeline-keys.md").write_text(pipeline(root))
    (output / "environment.md").write_text(environment(root))
