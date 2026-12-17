#!/usr/bin/env bash
# Scan each platform of the release images.
# Buildx writes an OCI layout tar. Trivy --input reads a Docker archive, which has manifest.json.
set -euo pipefail
command -v trivy >/dev/null
command -v skopeo >/dev/null
mkdir -p dist/trivy
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for part in server runner docs; do
    for arch in amd64 arm64; do
        archive="$work/${part}-${arch}.docker.tar"
        skopeo --override-os linux --override-arch "$arch" copy \
            "oci-archive:dist/ci/${part}.oci.tar" \
            "docker-archive:${archive}:scan/${part}:${arch}"
        if ! trivy image --input "$archive" \
            --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed \
            --exit-code 1 --ignorefile dist/trivy.ignore \
            --format json --output "dist/trivy/${part}-${arch}-fixed.json"; then
            echo "fixed high or critical findings in ${part} linux/${arch}:" >&2
            trivy image --input "$archive" \
                --scanners vuln --severity HIGH,CRITICAL --ignore-unfixed \
                --exit-code 0 --ignorefile dist/trivy.ignore --format table >&2 || true
            exit 1
        fi
        trivy image --input "$archive" \
            --scanners vuln --severity HIGH,CRITICAL \
            --exit-code 0 --ignorefile dist/trivy.ignore \
            --format json --output "dist/trivy/${part}-${arch}-unfixed.json"
    done
done
echo "recorded vulnerability reports for server, runner and docs on amd64 and arm64"
