# Reverse proxy и HTTPS

Опубликуйте UI и `/runner/v1/` на корневом HTTPS origin. Префикс пути для раннера отклоняется. DNS, IPv4, IPv6 и нестандартные порты используют стандартный Go HTTP transport. В исходящем процессе доступны `HTTP_PROXY`, `HTTPS_PROXY` и `NO_PROXY`. Для нестандартной CA задайте `--ca-file`. Раннер проверяет SAN и цепочку доверия и отклоняет redirects. При ротации leaf-сертификата с сохранением доверенной цепочки повторная регистрация не требуется.

Задайте `AFLOW_PUBLIC_URL` для подсказки мастера. Для TLS termination добавьте CIDR непосредственного прокси в `AFLOW_TRUSTED_PROXIES`. Прокси должен перезаписать `X-Forwarded-Proto` одним значением `https`. Для long polling задайте таймаут ответа от 35 секунд. Для пользовательского SSE отключите буферизацию и согласуйте таймаут с `AFLOW_WRITE_TIMEOUT`. HTTP разрешайте только на контролируемых сетях настройкой `AFLOW_RUNNER_ALLOW_HTTP=true` и флагом `--allow-insecure-http` на раннере.
