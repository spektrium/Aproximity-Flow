# Production runner image.
# The process stays root so it can use a host Docker socket owned by root.
# A non-root account named runner exists for a site that can give that account
# access to its own socket. Rootless Docker was not verified for this image.
# Job containers are created separately and do not receive the socket unless
# the trusted Compose file and the server grant both allow it.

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
ARG VITE_AFLOW_SOURCE_URL
ARG TARGETARCH
RUN : "${VITE_AFLOW_SOURCE_URL:-}" \
 && CGO_ENABLED=0 GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w -X aproximity.dev/flow/internal/platform/buildinfo.Version=${VERSION} -X aproximity.dev/flow/internal/platform/buildinfo.Revision=${REVISION} -X aproximity.dev/flow/internal/platform/buildinfo.Channel=${CHANNEL} -X aproximity.dev/flow/internal/platform/buildinfo.Created=${CREATED} -X aproximity.dev/flow/internal/platform/buildinfo.Source=${SOURCE}" -o /out/aproximity-runner ./cmd/runner

FROM alpine:3.25
ARG VERSION=dev
ARG REVISION=unknown
ARG CREATED=
ARG SOURCE=https://github.com/spektrium/Aproximity-Flow
ARG LICENSE=AGPL-3.0-only
LABEL org.opencontainers.image.title="Aproximity Flow Runner" \
      org.opencontainers.image.description="Docker job executor for Aproximity Flow" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.source="${SOURCE}" \
      org.opencontainers.image.licenses="${LICENSE}" \
      org.opencontainers.image.created="${CREATED}" \
      org.opencontainers.image.vendor="Aproximity"
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then export SSL_CERT_FILE=/run/secrets/build-ca; fi; \
    apk add --no-cache ca-certificates docker-cli \
 && apk upgrade --no-cache \
 && addgroup -g 65532 -S runner \
 && adduser -S -D -H -u 65532 -G runner runner
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/aproximity-flow/
COPY THIRD_PARTY_LICENSES /usr/share/doc/aproximity-flow/THIRD_PARTY_LICENSES
RUN printf 'source: %s\nrevision: %s\nlicense: %s\n' "$SOURCE" "$REVISION" "$LICENSE" > /usr/share/doc/aproximity-flow/source.txt \
 && find /usr/share/doc/aproximity-flow -type d -exec chmod 0755 {} + \
 && find /usr/share/doc/aproximity-flow -type f -exec chmod 0644 {} +
COPY --from=build /out/aproximity-runner /usr/local/bin/aproximity-runner
COPY deploy/runner/entrypoint.sh /usr/local/bin/aproximity-runner-entrypoint
RUN chmod 0755 /usr/local/bin/aproximity-runner-entrypoint
ENV AFLOW_RUNNER_CONFIG=/etc/aflow/runner.json \
    AFLOW_RUNNER_DATA_DIR=/var/lib/aflow/state
VOLUME ["/etc/aflow", "/var/lib/aflow"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD ["aproximity-runner", "health", "--live", "--config", "/etc/aflow/runner.json", "--data-dir", "/var/lib/aflow/state"]
ENTRYPOINT ["aproximity-runner-entrypoint"]
