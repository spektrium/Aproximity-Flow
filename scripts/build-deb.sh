#!/bin/sh
# Build one aproximity-runner .deb from a binary that was already compiled.
set -eu

root=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
version=${VERSION:?VERSION is required}
arch=${TARGET_ARCH:?TARGET_ARCH is required}
binary=${BINARY:?BINARY is required}

case "$version" in
    latest)
        echo "VERSION must be a release version" >&2
        exit 2
        ;;
esac
. "$root/scripts/deb-version.sh"
version=${version#v}
debver=$(deb_version "$version")
filename_version=$version
if [ "$version" = dev ]; then filename_version=$debver; fi

case "$arch" in
    amd64|arm64) ;;
    *)
        echo "TARGET_ARCH must be amd64 or arm64" >&2
        exit 2
        ;;
esac

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

install -d \
    "$stage/DEBIAN" \
    "$stage/usr/bin" \
    "$stage/lib/systemd/system" \
    "$stage/etc/aproximity-runner" \
    "$stage/usr/share/doc/aproximity-runner"

install -m 0755 "$binary" "$stage/usr/bin/aproximity-runner"
install -m 0644 "$root/packaging/debian/aproximity-runner.service" "$stage/lib/systemd/system/aproximity-runner.service"
install -m 0644 "$root/packaging/debian/runner.json.example" "$stage/etc/aproximity-runner/runner.json.example"
install -m 0644 "$root/packaging/debian/copyright" "$stage/usr/share/doc/aproximity-runner/copyright"
install -m 0644 "$root/LICENSE" "$stage/usr/share/doc/aproximity-runner/LICENSE"
install -m 0644 "$root/THIRD_PARTY_NOTICES.md" "$stage/usr/share/doc/aproximity-runner/THIRD_PARTY_NOTICES.md"
cp -a "$root/THIRD_PARTY_LICENSES" "$stage/usr/share/doc/aproximity-runner/THIRD_PARTY_LICENSES"
find "$stage/usr/share/doc/aproximity-runner/THIRD_PARTY_LICENSES" -type d -exec chmod 0755 {} +
find "$stage/usr/share/doc/aproximity-runner/THIRD_PARTY_LICENSES" -type f -exec chmod 0644 {} +
install -m 0644 "$root/packaging/debian/README.Debian" "$stage/usr/share/doc/aproximity-runner/README.Debian"
sed -e "s/@VERSION@/${debver}/" -e "s/@ARCH@/${arch}/" "$root/packaging/debian/control" > "$stage/DEBIAN/control"
install -m 0755 "$root/packaging/debian/postinst" "$stage/DEBIAN/postinst"
install -m 0755 "$root/packaging/debian/prerm" "$stage/DEBIAN/prerm"
install -m 0755 "$root/packaging/debian/postrm" "$stage/DEBIAN/postrm"

out="$root/dist/release/deb"
mkdir -p "$out"
package="$out/aproximity-runner_${filename_version}_${arch}.deb"
rm -f "$package"
dpkg-deb --root-owner-group --build "$stage" "$package" >/dev/null
echo "$package"
