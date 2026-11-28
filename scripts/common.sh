#!/bin/sh
# Shared by the deployment utilities. Callers change to the repository root first.

die() {
 printf 'Error: %s\n' "$*" >&2
 exit 1
}

select_engine() {
 case "${CONTAINER_ENGINE:-auto}" in
  auto)
   if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    engine=docker
   elif command -v podman >/dev/null 2>&1 && podman info >/dev/null 2>&1; then
    engine=podman
   else
    die 'Docker/Podman belum siap. Jalankan engine atau Podman machine terlebih dahulu.'
   fi
   ;;
  docker|podman)
   engine=$CONTAINER_ENGINE
   command -v "$engine" >/dev/null 2>&1 || die "$engine tidak ditemukan."
   "$engine" info >/dev/null 2>&1 || die "$engine belum siap. Jalankan engine terlebih dahulu."
   ;;
  *) die 'CONTAINER_ENGINE harus auto, docker, atau podman.' ;;
 esac
 "$engine" compose version >/dev/null 2>&1 || die "Provider Compose untuk $engine tidak tersedia."
}

compose() {
 if [ "$mode" = production ]; then
  "$engine" compose -f compose.yaml -f compose.production.yaml "$@"
 else
  "$engine" compose -f compose.yaml "$@"
 fi
}

validate_config() {
 [ -f .env ] || die 'File .env belum ada. Jalankan: sh scripts/deploy.sh init'
 compose config --quiet
}

backup_database() {
 mkdir -p backups
 backup_target="backups/ruang-usaha-$(date -u +%Y%m%dT%H%M%SZ)-$$.dump"
 partial_backup="$backup_target.partial"
 compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom --no-owner --no-acl' > "$partial_backup"
 [ -s "$partial_backup" ] || die 'Backup kosong; proses dihentikan.'
 mv "$partial_backup" "$backup_target"
 partial_backup=
 printf 'Backup tersimpan: %s\nSalin backup ke lokasi terpisah dari server.\n' "$backup_target"
}
