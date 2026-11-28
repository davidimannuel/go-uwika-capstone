#!/bin/sh
set -eu
[ "$#" -le 1 ] || { printf 'Pemakaian: sh scripts/backup.sh [local|production]\n' >&2; exit 1; }
exec sh "$(dirname "$0")/deploy.sh" backup "${1:-local}"
