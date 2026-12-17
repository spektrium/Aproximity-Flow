#!/bin/sh
# Inspect a built package without installing it. This is not systemd acceptance.
set -eu
. ./scripts/deb-version.sh
for package in dist/release/deb/*.deb; do
    name=$(basename "$package")
    arch=${name##*_}
    arch=${arch%.deb}
    version=${name#aproximity-runner_}
    version=${version%%_*}
    control=$(dpkg-deb -f "$package" Package Version Architecture Depends Maintainer)
    printf '%s\n' "$control" | grep -qx "Package: aproximity-runner"
    printf '%s\n' "$control" | grep -qx "Version: $(deb_version "$version")"
    printf '%s\n' "$control" | grep -qx "Architecture: $arch"
    printf '%s\n' "$control" | grep -qx "Depends: adduser, ca-certificates"
    info=$(dpkg-deb -I "$package")
    listing=$(dpkg-deb -c "$package")
    printf '%s\n' "$info" | grep -q 'postinst\|prerm\|postrm'
    printf '%s\n' "$listing" | grep -q './usr/bin/aproximity-runner'
    printf '%s\n' "$listing" | grep -q './lib/systemd/system/aproximity-runner.service'
    printf '%s\n' "$listing" | grep -q './usr/share/doc/aproximity-runner/LICENSE'
    if printf '%s\n' "$listing" | grep -Ei 'id_rsa|\.env$|credentials|token' >/dev/null; then
        echo "package contains an unexpected secret-like path: $package" >&2
        exit 1
    fi
done
echo "Debian metadata checks passed"
