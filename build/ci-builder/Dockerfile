FROM golang:1.27.5-bookworm AS go-toolchain
FROM docker:29.10.1-cli AS docker-toolchain

FROM debian:bookworm-slim
RUN --mount=type=secret,id=build-ca \
    if [ -f /run/secrets/build-ca ]; then apt_ca='-o Acquire::https::CaInfo=/run/secrets/build-ca'; fi; \
    apt-get ${apt_ca:-} update \
 && apt-get ${apt_ca:-} install -y --no-install-recommends \
    bash ca-certificates curl dpkg-dev git jq make openssl skopeo \
 && rm -rf /var/lib/apt/lists/*
COPY --from=go-toolchain /usr/local/go /usr/local/go
COPY --from=docker-toolchain /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker-toolchain /usr/local/libexec/docker/cli-plugins/ /usr/local/libexec/docker/cli-plugins/
ENV PATH="/usr/local/go/bin:${PATH}" GOTOOLCHAIN=local
WORKDIR /src
