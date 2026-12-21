# Каталог v3

Из ответа локального API получено 65 записей, пространств имён 12. Проверена уникальность, структура полей и наличие контекстов. Колонка примеров отражает буквальные ссылки uses в examples/v3. Все 19 файлов отправлены в серверный lint и получили HTTP 200. Это проверка компиляции файлов, без выполнения команд.

На сборке 6502208 в Chromium при ширине 390 px последовательно выбраны все 65 записей. У каждой сверены заголовок с версией и имена полей, включая вложенные. Пропусков, переполнения документа, pageerror и дополнительных запросов API при смене модуля не обнаружено. Сводка в [module-render.csv](module-render.csv). Примеры в API пусты. Форма отражает известные типы, вложенные объекты и конфликты. Секреты допускают только ссылки. Для ssh.session поддерживается один дочерний шаг. Компилятор проверяет пробную задачу, реальный граф нужно проверить отдельно. Сквозной тест вставки покрывает fs.mkdir. Генерация всех комбинаций и специализированные ограничения каждого модуля не проверены.

|Модуль|Контекст|Входы (* обязательный)|Выходы|Возможности|Примеры|
|---|---|---|---|---|---|
|ssh.setup@1.0.0|local|host∗, port, user∗, auth∗, known_hosts, pinned_host_key, timeout, workdir|config|ssh|—|
|ssh.session@1.0.0|local|host∗, port, user∗, auth∗, known_hosts, pinned_host_key, timeout, workdir|—|ssh|acceptance-ssh-compose, ssh-session|
|ssh.exec@1.0.0|local|host∗, port, user∗, auth∗, known_hosts, pinned_host_key, timeout, command∗, workdir|exit_code|ssh|—|
|ssh.upload@1.0.0|local|host∗, port, user∗, auth∗, known_hosts, pinned_host_key, timeout, local∗, remote∗|—|ssh|—|
|ssh.download@1.0.0|local|host∗, port, user∗, auth∗, known_hosts, pinned_host_key, timeout, remote∗, local∗|path|ssh|—|
|docker.login@1.0.0|local, ssh|registry∗, username∗, password∗|—|docker|acceptance-docker-artifactory|
|docker.logout@1.0.0|local, ssh|registry∗|—|docker|—|
|docker.build@1.0.0|local, ssh|context∗, dockerfile, target, tags∗, labels, build_args, secrets, platforms, cache_from, push, load|digest|docker|acceptance-docker-artifactory, docker-build|
|docker.push@1.0.0|local, ssh|image∗|digest|docker|acceptance-docker-artifactory|
|docker.pull@1.0.0|local, ssh|image∗|digest|docker|—|
|docker.tag@1.0.0|local, ssh|source∗, target∗|—|docker|—|
|docker.run@1.0.0|local, ssh|image∗, command, detach|container|docker|—|
|docker.stop@1.0.0|local, ssh|container∗, timeout|—|docker|—|
|docker.remove@1.0.0|local, ssh|container∗|—|docker|—|
|docker.inspect@1.0.0|local, ssh|target∗|id|docker|—|
|compose.validate@1.0.0|local, ssh|files, project, directory, env_files, profiles|—|docker|acceptance-ssh-compose|
|compose.pull@1.0.0|local, ssh|files, project, directory, env_files, profiles, services|—|docker|—|
|compose.build@1.0.0|local, ssh|files, project, directory, env_files, profiles, services|—|docker|—|
|compose.up@1.0.0|local, ssh|files, project, directory, env_files, profiles, services, detach, wait, remove_orphans|—|docker|acceptance-ssh-compose|
|compose.down@1.0.0|local, ssh|files, project, directory, env_files, profiles, services, volumes|—|docker|—|
|compose.restart@1.0.0|local, ssh|files, project, directory, env_files, profiles, services|—|docker|—|
|compose.ps@1.0.0|local, ssh|files, project, directory, env_files, profiles, services|—|docker|—|
|compose.logs@1.0.0|local, ssh|files, project, directory, env_files, profiles, services, tail|—|docker|—|
|ansible.install@1.0.0|local, ssh|requirements∗, path, token, server, ca|—|ansible|—|
|ansible.collection_install@1.0.0|local, ssh|requirements∗, path, config, server_id, server, ca, token|—|ansible|—|
|ansible.inventory@1.0.0|local, ssh|inventory∗|—|ansible|acceptance-ansible|
|ansible.playbook@1.0.0|local, ssh|playbook∗, inventory, limit, tags, skip_tags, extra_vars, check, diff, forks, verbosity, vault_password, private_key, become, require_hosts, timeout|—|ansible|acceptance-ansible|
|ansible.lint@1.0.0|local, ssh|playbook∗|—|ansible|acceptance-ansible|
|fs.mkdir@1.0.0|local, ssh|path∗|—|—|—|
|fs.copy@1.0.0|local, ssh|source∗, destination∗|—|—|—|
|fs.remove@1.0.0|local, ssh|path∗, recursive|—|—|—|
|fs.archive@1.0.0|local, ssh|paths∗, destination∗|path|—|—|
|fs.extract@1.0.0|local, ssh|archive∗, destination∗|—|—|—|
|fs.exists@1.0.0|local, ssh|path∗|exists|—|—|
|http.request@1.0.0|local, ssh|url∗, method, authorization, timeout, expect, max_bytes, body|status, body|—|—|
|http.download@1.0.0|local, ssh|url∗, method, authorization, timeout, expect, max_bytes, destination∗|path|—|—|
|http.healthcheck@1.0.0|local, ssh|url∗, method, authorization, timeout, expect, max_bytes|status|—|—|
|git.clone@1.0.0|local, ssh|url∗, destination∗, revision|—|—|—|
|git.fetch@1.0.0|local, ssh|repository∗, remote|—|—|—|
|git.tag@1.0.0|local, ssh|repository∗, name∗, message|—|—|—|
|git.push@1.0.0|local, ssh|repository∗, remote, ref∗|—|—|—|
|secret.file@1.0.0|local|value∗, name∗|path|—|—|
|secret.env@1.0.0|local|value∗, name∗|—|—|—|
|artifact.upload@1.0.0|local|path∗|—|—|—|
|artifact.download@1.0.0|local|name∗, destination∗|path|—|—|
|artifact.verify@1.0.0|local|path∗, checksum∗|—|—|—|
|notify.webhook@1.0.0|local, ssh|url∗, method, authorization, timeout, expect, max_bytes, body, body|status|—|—|
|notify.telegram@1.0.0|local, ssh|token∗, chat∗, text∗, api_url|status|—|—|
|notify.email@1.0.0|local, ssh|host∗, port, from∗, to∗, subject∗, text∗, username, password|—|—|—|
|tofu.init@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout|—|iac|acceptance-opentofu, approved-infrastructure-plan, managed-state|
|tofu.fmt@1.0.0|local, ssh|directory|—|iac|—|
|tofu.validate@1.0.0|local, ssh|directory|—|iac|acceptance-opentofu, approved-infrastructure-plan, managed-state|
|tofu.plan@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, out∗, detailed|changes, path, checksum|iac|acceptance-opentofu, approved-infrastructure-plan, managed-state|
|tofu.destroy_plan@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, out∗, detailed|changes, path, checksum|iac|—|
|tofu.output@1.0.0|local, ssh|name∗, directory, workspace|value|iac|—|
|tofu.show@1.0.0|local, ssh|plan∗, directory|changes|iac|—|
|tofu.apply@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, plan∗, plan_checksum∗, source_revision|—|iac|acceptance-opentofu, approved-infrastructure-plan, managed-state|
|terraform.init@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout|—|iac|approved-terraform-plan|
|terraform.fmt@1.0.0|local, ssh|directory|—|iac|—|
|terraform.validate@1.0.0|local, ssh|directory|—|iac|approved-terraform-plan|
|terraform.plan@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, out∗, detailed|changes, path, checksum|iac|approved-terraform-plan|
|terraform.destroy_plan@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, out∗, detailed|changes, path, checksum|iac|—|
|terraform.output@1.0.0|local, ssh|name∗, directory, workspace|value|iac|—|
|terraform.show@1.0.0|local, ssh|plan∗, directory|changes|iac|—|
|terraform.apply@1.0.0|local, ssh|directory, var_files, backend_config, workspace, lock_timeout, plan∗, plan_checksum∗, source_revision|—|iac|approved-terraform-plan|
