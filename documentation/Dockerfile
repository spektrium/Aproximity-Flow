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

FROM nginxinc/nginx-unprivileged:1.28.0-alpine@sha256:c97ff0bf7cbae369953c6da1232ec14ad9f971d66360c5698db0856a4cd657a0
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
COPY --chmod=0644 documentation/nginx-main.conf /etc/nginx/nginx.conf
COPY --chmod=0644 documentation/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build --chown=101:101 /out/ /usr/share/nginx/html/
USER 101:101
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s CMD wget -Y off -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["nginx", "-g", "daemon off;"]
