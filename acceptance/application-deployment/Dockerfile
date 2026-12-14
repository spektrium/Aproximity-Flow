FROM alpine:3.22
COPY index.html /srv/index.html
USER 65534:65534
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/srv"]
