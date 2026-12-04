"""Minimal loopback HTTPS fixture for the Generic and Debian publisher."""

import gzip
import hashlib
import pathlib
import ssl
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

base = pathlib.Path(sys.argv[1])
version = sys.argv[2]
objects = base / "objects"


class Repository(BaseHTTPRequestHandler):
    def respond(self, status, data=b""):
        self.send_response(status)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        if data:
            self.wfile.write(data)

    def authorized_path(self):
        if self.headers.get("Authorization") != "Bearer fixture-token":
            self.respond(403)
            return None
        path = self.path.partition(";")[0].removeprefix("/artifactory/")
        if not (objects / path).resolve().is_relative_to(objects):
            self.respond(400)
            return None
        return path

    def do_GET(self):
        path = self.authorized_path()
        if path is None:
            return
        if path.endswith("/InRelease"):
            self.respond(200, b"-----BEGIN PGP SIGNED MESSAGE-----\nfixture\n")
        elif path.endswith("/Packages.gz"):
            arch = path.rsplit("/binary-", 1)[-1].split("/")[0]
            filename = f"aproximity-runner_{version}_{arch}.deb"
            package = objects / "flow-debian-local" / "pool" / filename
            if not package.exists():
                self.respond(404)
                return
            digest = hashlib.sha256(package.read_bytes()).hexdigest()
            index = (
                f"Package: aproximity-runner\nVersion: {version}\n"
                f"Architecture: {arch}\nSHA256: {digest}\n"
            )
            self.respond(200, gzip.compress(index.encode()))
        elif (objects / path).is_file():
            self.respond(200, (objects / path).read_bytes())
        else:
            self.respond(404)

    def do_PUT(self):
        path = self.authorized_path()
        if path is None:
            return
        if path.startswith("flow-debian-local/"):
            if (base / "fail-debian").exists():
                self.respond(403)
                return
            arch = path.rsplit("_", 1)[-1].removesuffix(".deb")
            if f";deb.distribution=noble;deb.component=main;deb.architecture={arch}" not in self.path:
                self.respond(400)
                return
        data = self.rfile.read(int(self.headers["Content-Length"]))
        if hashlib.sha256(data).hexdigest() != self.headers.get("X-Checksum-Sha256"):
            self.respond(400)
            return
        destination = objects / path
        if destination.exists() and path != "flow-generic/testing/manifest.json":
            self.respond(409)
            return
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(data)
        with (base / "puts").open("a") as out:
            print(path, file=out)
        self.respond(201)


with ThreadingHTTPServer(("127.0.0.1", 0), Repository) as server:
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(base / "tls.crt", base / "tls.key")
    server.socket = context.wrap_socket(server.socket, server_side=True)
    (base / "port").write_text(str(server.server_port))
    server.serve_forever()
