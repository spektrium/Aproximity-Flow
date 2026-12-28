"""Render references sourced from Flow schemas and process configuration."""
import json
import re

import yaml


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
    "HTTP_ADDR": "Адрес прослушивания HTTP",
    "CACHE_RETENTION": "Срок жизни записей кеша",
    "PRIVATE_DATA_RETENTION": "Срок хранения закрытых данных задания",
    "PROJECT_STORAGE_RETENTION": "Срок хранения прежних версий объектов проекта",
    "STATE_HISTORY_RETENTION": "Срок хранения истории управляемого состояния Terraform/OpenTofu",
    "ARTIFACT_DIR": "Постоянный локальный каталог обычных артефактов и кеша",
    "ENV": "development или production. Влияет на требования TLS и защиту сессии",
    "LOG_LEVEL": "Уровень журнала процесса",
    "S3_REGION": "Регион подписи S3-запросов",
    "S3_PREFIX": "Ключевой префикс объектов бакета",
    "S3_CA_FILE": "Файл корневого CA для endpoint S3",
    "S3_PATH_STYLE": "Адресация бакета в пути URL",
    "SHUTDOWN_TIMEOUT": "Время штатного завершения сервера",
    "REQUEST_TIMEOUT": "Бюджет обычного запроса",
    "READ_HEADER_TIMEOUT": "Таймаут чтения HTTP-заголовков",
    "READ_TIMEOUT": "Таймаут чтения запроса",
    "WRITE_TIMEOUT": "Таймаут записи ответа",
    "STREAM_TIMEOUT": "Бюджет потоковой передачи",
    "IDLE_TIMEOUT": "Срок простаивания HTTP-соединения",
    "READY_TIMEOUT": "Лимит подготовки ответа readiness",
    "SESSION_TTL": "Срок обычной браузерной сессии",
    "REMEMBER_TTL": "Срок запомненной браузерной сессии",
    "RUNNER_HEARTBEAT_INTERVAL": "Интервал heartbeat, назначаемый сервером",
    "RUNNER_HEARTBEAT_TTL": "Время актуальности heartbeat",
    "RUNNER_LEASE_TTL": "Срок аренды задания",
    "RUNNER_DISTRIBUTION_URL": "Базовый адрес дистрибуции",
    "RUNNER_MANIFEST_URL": "Адрес манифеста выпуска",
    "RUNNER_RELEASE_CHANNEL": "Канал выпусков раннера",
    "RUNNER_IMAGE": "Образ раннера в инструкциях установки",
    "RUNNER_REGISTRY": "Registry образа раннера",
    "RUNNER_APT_URL": "Адрес APT-репозитория",
    "RUNNER_APT_DISTRIBUTION": "Дистрибутив APT",
    "RUNNER_APT_COMPONENT": "Компонент APT",
    "RUNNER_APT_KEY_URL": "Адрес открытого ключа APT",
    "RUNNER_APT_KEY_FINGERPRINT": "Ожидаемый отпечаток ключа APT",
    "RUNNER_APT_PACKAGE": "Имя пакета раннера",
    "RUNNER_DISTRIBUTION_CA_FILE": "Корневой CA для дистрибуции",
    "RUNNER_DISTRIBUTION_TOKEN": "Токен чтения приватной дистрибуции, хранится на сервере",
    "RUNNER_SIGNING_PUBLIC_KEY_FILE": "Файл открытого ключа подписи манифеста",
    "DATABASE_URL": "DSN PostgreSQL, обязательна для запуска рабочего сервера",
    "CREDENTIAL_KEY": "Base64 для 32 байт ключа, храните отдельно от БД",
    "BOOTSTRAP_TOKEN": "Одноразовый стартовый секрет администратора",
    "TRUSTED_PROXIES": "CIDR доверенных прокси через запятую",
    "GIT_ALLOWLIST": "Список разрешённых приватных Git-хостов через запятую",
    "RUNNER_MAINTENANCE": "Останавливает выдачу новых задач",
    "RUNNER_ALLOW_HTTP": "Допускает HTTP у протокола раннеров",
    "RUNNER_DISTRIBUTION_INSECURE": "Политика HTTP дистрибуции, если явно задана",
    "PUBLIC_RUNNER_CATALOG": "Разрешает каталог официальных релизов GitHub, если частный источник не настроен. off отключает внешние запросы",
    "ARTIFACT_MAX_BYTES": "Лимит одного потокового артефакта, ноль оставляет лимит хранилища",
    "ARTIFACT_QUOTA": "Квота проекта, ноль оставляет лимит хранилища",
    "S3_ENDPOINT": "HTTPS origin, обязателен для s3",
    "S3_BUCKET": "Бакет, обязателен для s3",
    "S3_ACCESS_KEY": "Серверный идентификатор ключа, обязателен для s3",
    "S3_SECRET_KEY": "Серверный секрет, обязателен для s3",
    "S3_ALLOW_HTTP": "Исключение из правила HTTPS",
    "STATE_ENCRYPTION_KEY": "Base64 для 32 байт ключа шифрования state. Если не задан, используется ключ credentials",
    "STATE_PREVIOUS_KEYS": "До 16 прежних ключей Base64 по 32 байта, через запятую. Используются для чтения ранее зашифрованных данных",
    "STORAGE_BACKEND": "local или s3",
    "WEB_DIR": "Путь к собранному интерфейсу",
    "MIGRATIONS_DIR": "Каталог внешних миграций, иначе встроенные",
    "AUTO_MIGRATE": "Применяет миграции при запуске",
    "PUBLIC_URL": "Внешний HTTPS-адрес сервера",
    "SOURCE_URL": "HTTPS-адрес соответствующего исходного кода этой версии. Пустое значение оставляет адрес, записанный в бинарник при сборке. Изменённая сетевая версия должна указывать на исходники именно этой версии",
}
RUNNER = {
    "RUNNER_CONFIG": ("Путь", "См. CLI", "Файл конфигурации, параметр --config"),
    "RUNNER_DATA_DIR": ("Путь", "См. CLI", "Каталог identity и локального журнала, параметр --data-dir"),
    "RUNNER_CA_FILE": ("Путь", "Не задан", "CA для TLS до сервера, параметр --ca-file"),
    "RUNNER_ALLOW_HTTP": ("Boolean", "См. конфигурацию", "Допускает HTTP при разрешении сервера"),
    "RUNNER_SERVER": ("URL", "Не задан", "Адрес при регистрации, параметр --server"),
    "RUNNER_ENROLLMENT_TOKEN": ("Строка", "Не задан", "Одноразовый токен, параметр --token"),
    "RUNNER_TOKEN_FILE": ("Путь", "Не задан", "Файл одноразового токена, параметр --token-file"),
    "RUNNER_LOG_LEVEL": ("Строка", "info", "Уровень журнала процесса: debug, info, warn, error"),
    "RUNNER_ASCII": ("Строка", "Не задан", "Принудительный ASCII-вывод CLI"),
    "RUNNER_NO_COLOR": ("Строка", "Не задан", "Отключает цвет CLI вместе с NO_COLOR"),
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


def duration(expression):
    parts = [part.strip() for part in expression.split("*")]
    units = {"time.Second": "s", "time.Minute": "m", "time.Hour": "h"}
    if parts[-1] not in units or not all(part.isdecimal() for part in parts[:-1]):
        raise ValueError(f"Unknown Go duration default: {expression}")
    value = 1
    for part in parts[:-1]:
        value *= int(part)
    return f"{value}{units[parts[-1]]}"


def environment(repo):
    source = (repo / "internal/platform/config/config.go").read_text()
    server = {}
    pattern = r'\b(lookup\w*)\(env, "(AFLOW_[A-Z0-9_]+)"(?:, ("[^"]*"|[^)\n]+))?\)'
    for method, name, default in re.findall(pattern, source):
        kind = {"lookupBool": "Boolean", "lookupDuration": "Интервал Go", "lookupBytes": "Целое"}.get(method, "Строка")
        if method == "lookupDuration":
            default = duration(default)
        elif method == "lookupBytes":
            default = "0"
        else:
            default = default.replace("EnvDevelopment", "development").strip('"')
        server[name] = (kind, default or "Не задан")
    retention = re.search(
        r'for _, policy := range \[\]struct \{[^}]+\}\{(.*?)\n\s*\} \{\s*'
        r'if \*policy.target, err = lookupDuration\(env, policy.key, policy.period\)',
        source, re.S,
    )
    if retention:
        for name, default in re.findall(r'\{"(AFLOW_[A-Z0-9_]+)", ([^,]+), &cfg\.\w+\}', retention[1]):
            server[name] = ("Интервал Go", duration(default))
    for name in re.findall(r'env\["(AFLOW_[A-Z0-9_]+)"\]', source):
        kind = {
            "AFLOW_TRUSTED_PROXIES": "Список CIDR",
            "AFLOW_STATE_PREVIOUS_KEYS": "Список Base64",
            "AFLOW_PUBLIC_RUNNER_CATALOG": "Строка",
        }.get(name, "Boolean")
        server.setdefault(name, (kind, "Не задан"))

    print_names = {name for name in re.findall(r'"(AFLOW_[A-Z0-9_]+)"', source)}
    if not print_names <= server.keys():
        raise ValueError(f"Unknown Go config readers: {sorted(print_names - server.keys())}")
    undocumented = {name.removeprefix("AFLOW_") for name in server} - SERVER_NOTES.keys()
    if undocumented:
        raise ValueError(f"Undocumented Go config readers: {sorted(undocumented)}")
    runner_files = [*sorted((repo / "cmd/runner").glob("*.go")), repo / "internal/executor/docker.go"]
    runner_names = {
        name.removeprefix("AFLOW_") for path in runner_files if not path.name.endswith("_test.go")
        for name in re.findall(r'os\.(?:Getenv|LookupEnv)\("(AFLOW_[A-Z0-9_]+)"\)', path.read_text())
    }
    if runner_names != RUNNER.keys():
        raise ValueError(f"Runner environment reference differs: {sorted(runner_names ^ RUNNER.keys())}")
    lines = [
        "# Переменные окружения", "",
        "Defaults сервера прочитаны из Go. Compose может задавать другие значения. "
        "Смотрите [шаблоны сервера](../../deploy/server/) и [раннера](../../deploy/runner/). "
        "Интервалы используют формат Go duration, например `30s` или `168h` (семь суток). "
        "Единица `d` не поддерживается. Для сроков хранения отсутствие значения, пустая строка, "
        "ноль и отрицательные интервалы оставляют стандартный срок.", "",
        "## Сервер", "", "| Переменная | Тип | По умолчанию | Назначение |", "|---|---|---|---|",
    ]
    for name, (kind, default) in sorted(server.items()):
        key = name.removeprefix("AFLOW_")
        note = SERVER_NOTES[key]
        lines.append(f"| {code(name)} | {kind} | {code(default)} | {cell(note)} |")
    lines.extend(["", "## Раннер", "", "| Переменная | Тип | По умолчанию | Назначение |", "|---|---|---|---|"])
    for name, (kind, default, meaning) in sorted(RUNNER.items()):
        lines.append(f"| {code('AFLOW_' + name)} | {kind} | {code(default)} | {cell(meaning)} |")
    lines.extend(["", "[Файл конфигурации раннера](../runners/configuration.md)", ""])
    return "\n".join(lines)

class UniqueKeyLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        mapping = super().construct_mapping(node, deep=deep)
        if len(mapping) != len(node.value):
            raise ValueError(f"Duplicate YAML key at {node.start_mark}")
        return mapping


def api(repo):
    contract = yaml.load((repo / "schemas/openapi.yaml").read_text(), Loader=UniqueKeyLoader)
    lines = [
        "# Операции HTTP API", "",
        "Таблица сформирована из [OpenAPI](../../schemas/openapi.yaml). "
        "Пути приведены с префиксами маршрутов сервера. "
        "Проверьте аутентификацию, "
        "запрос и схему ответа в OpenAPI. [Введение в API](../portal/api.md)", "",
        "| Метод и путь | Операция | Назначение | Ответы в контракте |",
        "|---|---|---|---|",
    ]
    for path, path_item in sorted(contract["paths"].items()):
        for method in ("get", "post", "put", "patch", "delete", "head", "options"):
            if method not in path_item:
                continue
            operation = path_item[method]
            described = cell(operation.get("summary", ""))
            statuses = ", ".join(sorted(str(response) for response in operation.get("responses", {}))) or "—"
            lines.append(f"| {code(method.upper() + ' ' + path)} | "
                         f"{code(operation['operationId']) if 'operationId' in operation else '—'} | "
                         f"{described or '—'} | {statuses} |")
    lines.append("")
    return "\n".join(lines)


if __name__ == "__main__":
    from pathlib import Path

    root = Path(__file__).resolve().parents[2]
    output = root / "docs/reference"
    (output / "pipeline-keys.md").write_text(pipeline(root))
    (output / "environment.md").write_text(environment(root))
    (output / "api-operations.md").write_text(api(root))
