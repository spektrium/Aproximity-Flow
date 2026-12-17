#!/bin/sh
# Install the pinned Syft release after checking its published checksum.
set -eu
version=1.58.0
case "$(uname -m)" in
    x86_64) arch=amd64; sum=8bf6b1b9f1cd0b9eaca595f8f4b45f5d2815850a5b0f78d31fac0023772d24e8 ;;
    aarch64|arm64) arch=arm64; sum=3d9c44f7ce58599d3bd81461dfec1db79d0df5590485376831b079896448b1e2 ;;
    *) echo "Syft install supports linux amd64 and arm64" >&2; exit 2 ;;
esac
name=syft_${version}_linux_${arch}.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl --proto '=https' --fail --silent --show-error --location \
    "https://github.com/anchore/syft/releases/download/v${version}/${name}" -o "$tmp/$name"
printf '%s  %s\n' "$sum" "$tmp/$name" | sha256sum --strict -c -
tar -xzf "$tmp/$name" -C "$tmp" syft
install -m 0755 "$tmp/syft" /usr/local/bin/syft
syft version
