# Production server image. It does not include a database client or a build toolchain.
# Credentials are process environment, not image layers.

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then export SSL_CERT_FILE=/run/secrets/build-ca; fi; \
    go mod download
COPY . .
ARG VERSION=dev
ARG REVISION=unknown
ARG CHANNEL=dev
ARG CREATED=
ARG SOURCE=https://github.com/spektrium/Aproximity-Flow
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w -X aproximity.dev/flow/internal/platform/buildinfo.Version=${VERSION} -X aproximity.dev/flow/internal/platform/buildinfo.Revision=${REVISION} -X aproximity.dev/flow/internal/platform/buildinfo.Channel=${CHANNEL} -X aproximity.dev/flow/internal/platform/buildinfo.Created=${CREATED} -X aproximity.dev/flow/internal/platform/buildinfo.Source=${SOURCE}" -o /out/aproximity-server ./cmd/server

FROM --platform=$BUILDPLATFORM node:24-bookworm AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/build-ca; fi; \
    npm ci
COPY web/ ./
ARG VITE_AFLOW_DOCS_URL
ARG VITE_AFLOW_SOURCE_URL
RUN VITE_AFLOW_DOCS_URL="$VITE_AFLOW_DOCS_URL" VITE_AFLOW_SOURCE_URL="$VITE_AFLOW_SOURCE_URL" npm run build

FROM alpine:3.25 AS runtime
ARG VERSION=dev
ARG REVISION=unknown
ARG CREATED=
ARG SOURCE=https://github.com/spektrium/Aproximity-Flow
ARG LICENSE=AGPL-3.0-only
LABEL org.opencontainers.image.title="Aproximity Flow Server" \
      org.opencontainers.image.description="Self-hosted CI/CD API, scheduler and web interface" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.source="${SOURCE}" \
      org.opencontainers.image.licenses="${LICENSE}" \
      org.opencontainers.image.created="${CREATED}" \
      org.opencontainers.image.vendor="Aproximity"
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then export SSL_CERT_FILE=/run/secrets/build-ca; fi; \
    apk add --no-cache ca-certificates tzdata \
 && apk upgrade --no-cache \
 && addgroup -g 65532 -S flow \
 && adduser -S -D -H -u 65532 -G flow flow \
 && mkdir -p /app/data/artifacts /usr/share/doc/aproximity-flow \
 && chown flow:flow /app/data/artifacts \
 && chmod 0700 /app/data/artifacts
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/aproximity-flow/
COPY THIRD_PARTY_LICENSES /usr/share/doc/aproximity-flow/THIRD_PARTY_LICENSES
RUN printf 'source: %s\nrevision: %s\nlicense: %s\n' "$SOURCE" "$REVISION" "$LICENSE" > /usr/share/doc/aproximity-flow/source.txt \
 && find /usr/share/doc/aproximity-flow -type d -exec chmod 0755 {} + \
 && find /usr/share/doc/aproximity-flow -type f -exec chmod 0644 {} +
COPY --from=build /out/aproximity-server /usr/local/bin/aproximity-server
COPY --from=web /src/web/dist /app/web
# Vite preserves checkout modes when copying public files. Keep the runtime read-only.
RUN find /app/web -type d -exec chmod 0755 {} + \
 && find /app/web -type f -exec chmod 0644 {} +
USER flow:flow
WORKDIR /app
EXPOSE 8080
ENTRYPOINT ["aproximity-server"]
