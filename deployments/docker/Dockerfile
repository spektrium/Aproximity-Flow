# Local development image. The database password and sslmode=disable are for
# the compose network only. Production must set sslmode=verify-full and must
# not reuse this password.

FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG SOURCE=https://github.com/spektrium/Aproximity-Flow
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X aproximity.dev/flow/internal/platform/buildinfo.Version=${VERSION} -X aproximity.dev/flow/internal/platform/buildinfo.Source=${SOURCE}" -o /out/aproximity-server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X aproximity.dev/flow/internal/platform/buildinfo.Version=${VERSION} -X aproximity.dev/flow/internal/platform/buildinfo.Source=${SOURCE}" -o /out/aproximity-runner ./cmd/runner

FROM node:24-bookworm AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM debian:bookworm-slim AS runtime
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid 65532 flow \
 && useradd --system --uid 65532 --gid 65532 --home-dir /nonexistent --shell /usr/sbin/nologin flow \
 && install -d -m 0755 /usr/share/doc/aproximity-flow
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/aproximity-flow/
COPY THIRD_PARTY_LICENSES /usr/share/doc/aproximity-flow/THIRD_PARTY_LICENSES
RUN find /usr/share/doc/aproximity-flow -type d -exec chmod 0755 {} + \
 && find /usr/share/doc/aproximity-flow -type f -exec chmod 0644 {} +
USER flow:flow

FROM runtime AS server
USER root
RUN install -d -m 0700 -o flow -g flow /app/data/artifacts
USER flow:flow
COPY --from=build /out/aproximity-server /usr/local/bin/aproximity-server
COPY --from=web /src/web/dist /app/web
WORKDIR /app
EXPOSE 8080
ENTRYPOINT ["aproximity-server"]

FROM runtime AS runner
COPY --from=build /out/aproximity-runner /usr/local/bin/aproximity-runner
ENTRYPOINT ["aproximity-runner"]
