#!/bin/sh
# Pack existing acceptance projects for a Forgejo import. No credentials are added.
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/../../.." && pwd)
out=$root/acceptance/0.3.2-rc.1/archives
mkdir -p "$out"
cd "$root"

pack_dir() {
    name=$1
    dir=$2
    zip -r -q "$out/$name.zip" "$dir"
}

pack_file() {
    name=$1
    file=$2
    zip -j -q "$out/$name.zip" "$file"
}

pack_dir 01-basic-ci acceptance/language-smoke
pack_dir 02-docker-build acceptance/application-deployment
pack_dir 03-matrix-build acceptance/matrix-demo
pack_dir 04-ansible acceptance/ansible-matrix
pack_dir 05-opentofu-proxmox acceptance/infrastructure
pack_file 06-private-job-data examples/v3/private-job-data.yaml
pack_file 07-project-storage examples/v3/project-storage.yaml
pack_dir 08-tag-release examples/release
pack_file 09-protected-deployment examples/v3/deploy-production.yaml

printf '%s\n' "$out"
