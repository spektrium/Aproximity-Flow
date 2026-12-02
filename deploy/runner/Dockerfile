FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/aproximity-runner ./cmd/runner

FROM alpine:3.22
RUN apk add --no-cache ca-certificates docker-cli
COPY --from=build /out/aproximity-runner /usr/local/bin/aproximity-runner
ENTRYPOINT ["aproximity-runner"]
