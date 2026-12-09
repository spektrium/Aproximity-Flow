FROM alpine:3.22
RUN --mount=type=secret,id=session_ca,target=/etc/ssl/certs/ca-certificates.crt apk add --no-cache ansible-core openssh-server openssh-client
