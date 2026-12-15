# Приёмка на стенде

Комплект: `acceptance/0.3.2-rc.1/README.md`, `ACCEPTANCE.md`, `TEST-MATRIX.md`. Архивы для Forgejo собирает `sh acceptance/0.3.2-rc.1/scripts/pack.sh`. Каталог `archives/` в git не входит.

Сценарии 01–04 и 06–10 указывают на уже существующие каталоги `acceptance/` и `examples/`. Сценарий 05 использует `acceptance/infrastructure` и отдельный destroy. Успешное создание VM без Proxmox не записывалось.

Ни один сценарий стенда в этой среде не получил статус PASS. Локально PASS только репетиция схемы, дамп базы и пакет amd64. Это не приёмка домашней инфраструктуры.
