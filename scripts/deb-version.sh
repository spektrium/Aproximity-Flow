#!/bin/sh
# Debian sorts a prerelease with ~ before its eventual stable version.
deb_version() {
    case "$1" in
        dev) printf '%s\n' '0.0.0~dev' ;;
        *-*) printf '%s~%s\n' "${1%%-*}" "${1#*-}" ;;
        *) printf '%s\n' "$1" ;;
    esac
}
