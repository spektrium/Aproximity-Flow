# syntax=docker/dockerfile:1
FROM python:3.12.12-slim-bookworm@sha256:593bd06efe90efa80dc4eee3948be7c0fde4134606dd40d8dd8dbcade98e669c AS build
WORKDIR /src
COPY documentation/requirements.txt /tmp/requirements.txt
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then export PIP_CERT=/run/secrets/build-ca; fi; \
    pip install --no-cache-dir --require-hashes -r /tmp/requirements.txt
ARG DOCS_SOURCE_REF=main
ARG DOCS_RELEASE=
RUN --mount=type=bind,source=.,target=/src \
    python scripts/docs/prepare.py --work /tmp/docs --source-ref "$DOCS_SOURCE_REF" --release "$DOCS_RELEASE" \
 && mkdocs build --strict -f /tmp/docs/mkdocs.yml \
 && python scripts/docs/assemble.py --site /tmp/docs/site --output /out --release "$DOCS_RELEASE" \
 && python scripts/docs/links.py /out \
 && python scripts/docs/review-scan.py /out

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS pipeline-check
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=build /tmp/docs/examples/ /tmp/examples/
RUN go run ./cmd/flow lint /tmp/examples/*.yaml

FROM nginxinc/nginx-unprivileged:1.30.6-alpine@sha256:f5116ed4606f3eb015dd4a8e28cb9b351476dc0ad4bc6e9f93b19cec130cdf03
ARG DOCS_SOURCE_REF=main
ARG DOCS_RELEASE=
ARG VERSION=dev
ARG REVISION=unknown
ARG CREATED=
ARG SOURCE=https://github.com/spektrium/Aproximity-Flow
ARG LICENSE=AGPL-3.0-only
LABEL org.opencontainers.image.title="Aproximity Flow Documentation" \
      org.opencontainers.image.description="Self-hosted documentation portal for Aproximity Flow" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${CREATED}" \
      org.opencontainers.image.source="${SOURCE}" \
      org.opencontainers.image.licenses="${LICENSE}" \
      dev.aproximity.docs.source-ref="$DOCS_SOURCE_REF" \
      dev.aproximity.docs.release="$DOCS_RELEASE"
USER root
# The base image pins nginx versions in /etc/apk/world. An unversioned add keeps that pin.
RUN alpine_branch="$(cut -d. -f1,2 /etc/alpine-release)" \
 && wget -q -O /etc/apk/keys/nginx_signing.rsa.pub https://nginx.org/keys/nginx_signing.rsa.pub \
 && nginx_repo="https://nginx.org/packages/alpine/v${alpine_branch}/main" \
 && attempt=0 \
 && while true; do \
      if cp /etc/apk/repositories /tmp/apk-repositories \
        && echo "$nginx_repo" >> /tmp/apk-repositories \
        && mv /tmp/apk-repositories /etc/apk/repositories; then \
        break; \
      fi; \
      attempt=$((attempt + 1)); \
      if [ "$attempt" -ge 5 ]; then echo "could not update apk repositories" >&2; exit 1; fi; \
      sleep 1; \
    done \
 && awk -F= '/^nginx(=|$)/ || /^nginx-module-/ { print $1; next } { print }' /etc/apk/world > /tmp/apk-world \
 && mv /tmp/apk-world /etc/apk/world \
 && apk upgrade --no-cache --available \
 && busybox_repo="https://dl-cdn.alpinelinux.org/alpine/v3.25/main" \
 && busybox_version="$(apk search -X "$busybox_repo" -e busybox | sed -n 's/^busybox-//p' | sort -V | tail -1)" \
 && test -n "$busybox_version" \
 && apk add --no-cache -X "$busybox_repo" \
      "busybox=${busybox_version}" \
      "busybox-binsh=${busybox_version}" \
      "ssl_client=${busybox_version}"
COPY --chmod=0644 documentation/nginx-main.conf /etc/nginx/nginx.conf
COPY --chmod=0644 documentation/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build --chown=101:101 /out/ /usr/share/nginx/html/
USER 101:101
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s CMD wget -Y off -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["nginx", "-g", "daemon off;"]
