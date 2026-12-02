FROM alpine:3.22
RUN apk add --no-cache ca-certificates docker-cli
COPY aproximity-runner /usr/local/bin/aproximity-runner
ENTRYPOINT ["aproximity-runner"]
