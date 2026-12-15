#!/bin/sh
# Compatibility wrapper. The release list lives in documentation/released-docs.
set -eu
root=$(git rev-parse --show-toplevel)
exec sh "$root/scripts/docs/backfill-released.sh"
