#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
 printf 'Pemakaian: sh scripts/restore.sh backups/nama.dump\n' >&2
 exit 1
fi
printf 'Restore akan MENGGANTI SELURUH DATA SEMUA UMKM pada database tujuan.\nKetik RESTORE untuk melanjutkan: '
read -r answer
[ "$answer" = RESTORE ] || exit 1
docker compose stop app
docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner --no-acl --single-transaction' < "$1"
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -c "DELETE FROM sessions;"'
docker compose start app
printf 'Restore selesai. Semua pengguna perlu login kembali.\n'
