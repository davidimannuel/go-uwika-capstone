#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
umask 077
mkdir -p backups
target="backups/ruang-usaha-$(date -u +%Y%m%dT%H%M%SZ).dump"
tmp="$target.partial"
trap 'rm -f "$tmp"' EXIT HUP INT TERM
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom --no-owner --no-acl' > "$tmp"
test -s "$tmp"
mv "$tmp" "$target"
printf 'Backup tersimpan: %s\nSalin backup ke lokasi terpisah dari VPS.\n' "$target"
