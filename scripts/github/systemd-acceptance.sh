#!/bin/sh
# Install the matching native package on a host that is running systemd.
# Native arm64 systemd acceptance needs an arm64 machine. This script does not claim that result.
set -eu
package=${1:?Pass the native runner .deb}
previous=${AFLOW_PREVIOUS_DEB:-}
result=${AFLOW_SYSTEMD_RESULT:-dist/systemd-acceptance.txt}
: > "$result"
record() { printf '%s\n' "$1" | tee -a "$result"; }
arch=$(dpkg --print-architecture)
case "$(uname -m):$arch" in
    x86_64:amd64|aarch64:arm64) ;;
    *) record "install=BLOCKED unsupported host $arch"; exit 78 ;;
esac
if [ "$(dpkg-deb -f "$package" Architecture)" != "$arch" ]; then
    record "install=BLOCKED host architecture is $(dpkg --print-architecture)"
    exit 78
fi
if [ ! -d /run/systemd/system ]; then
    record "install=BLOCKED /run/systemd/system is absent"
    exit 78
fi
if [ "$(id -u)" != 0 ]; then
    record "install=BLOCKED root is required"
    exit 78
fi
if id aflow >/dev/null 2>&1 || [ -e /etc/aflow ] || [ -e /var/lib/aflow ] || dpkg-query -W aproximity-runner >/dev/null 2>&1; then
    record "install=BLOCKED use a disposable clean VM"
    exit 78
fi
cleanup() {
    dpkg --purge aproximity-runner >/dev/null 2>&1 || true
}
trap cleanup EXIT
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y adduser ca-certificates
dpkg -i "$package" || DEBIAN_FRONTEND=noninteractive apt-get install -f -y
dpkg -s aproximity-runner | grep -q '^Status: install ok installed'
id aflow >/dev/null
test -d /etc/aflow
test -d /var/lib/aflow
test ! -f /etc/aflow/runner.json
systemctl cat aproximity-runner >/dev/null
systemctl enable aproximity-runner
systemctl disable aproximity-runner
if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    record "docker=present"
else
    record "docker=absent-expected"
fi
if [ -n "$previous" ]; then
    dpkg -i "$previous"
    dpkg -i "$package"
    test -d /var/lib/aflow
    record "upgrade=PASS origin=$previous"
else
    record "upgrade=NOT_AVAILABLE no previous public package was supplied and no historical package was published"
fi
if [ -n "${AFLOW_NATIVE_IMAGES:-}" ]; then
    # Disposable CI VM only. Give just this service access to its local Docker daemon.
    test ! -e /run/systemd/system/aproximity-runner.service.d
    mkdir /run/systemd/system/aproximity-runner.service.d
    printf '[Service]\nSupplementaryGroups=docker\n' > /run/systemd/system/aproximity-runner.service.d/ci.conf
    systemctl daemon-reload
    sh ./smoke-test.sh installed "$AFLOW_NATIVE_IMAGES"
    rm /run/systemd/system/aproximity-runner.service.d/ci.conf
    rmdir /run/systemd/system/aproximity-runner.service.d
    systemctl daemon-reload
    record "registered-service=PASS"
else
    record "registered-service=NOT_RUN package checks only"
fi
printf '%s\n' 'pending' > /var/lib/aflow/attempt.log
printf '%s\n' '{}' > /var/lib/aflow/execution.json
chown -R aflow:aflow /etc/aflow /var/lib/aflow
dpkg --remove aproximity-runner
test -f /var/lib/aflow/attempt.log
dpkg --purge aproximity-runner
test -f /var/lib/aflow/execution.json
test -f /var/lib/aflow/attempt.log
record "purge=PASS execution state kept"
record "install=PASS"
trap - EXIT
rm -rf /var/lib/aflow /etc/aflow
record "cleanup=PASS"
