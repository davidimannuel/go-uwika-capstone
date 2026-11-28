#!/bin/sh
set -eu
umask 077
cd "$(dirname "$0")/.."
. ./scripts/common.sh

usage() {
 cat <<'USAGE'
Pemakaian:
  sh scripts/deploy.sh init                  Buat .env dengan password acak
  sh scripts/deploy.sh local                 Deploy/update untuk localhost
  sh scripts/deploy.sh production            Deploy/update VPS dengan HTTPS
  sh scripts/deploy.sh status [local|production]
  sh scripts/deploy.sh logs   [local|production]
  sh scripts/deploy.sh stop   [local|production]
  sh scripts/deploy.sh backup [local|production]

CONTAINER_ENGINE=auto|docker|podman (default: auto; Docker siap dipilih dahulu)
DEPLOY_TIMEOUT=120                 (batas retry readiness dalam detik)

Script memakai kode checkout saat ini. Jalankan git pull sendiri untuk update.
Docker/Podman dan provider Compose harus sudah tersedia dan berjalan.
USAGE
}

initialize() {
 [ ! -e .env ] && [ ! -L .env ] || die '.env sudah ada dan tidak ditimpa. Edit file tersebut bila perlu.'
 command -v openssl >/dev/null 2>&1 || die 'openssl diperlukan untuk membuat password acak.'
 db_password=$(openssl rand -hex 24)
 admin_password=$(openssl rand -hex 16)
 # Noclobber also protects against another init creating .env in the meantime.
 (
  set -C
  while IFS= read -r line || [ -n "$line" ]; do
   case "$line" in
    POSTGRES_PASSWORD=*) printf 'POSTGRES_PASSWORD=%s\n' "$db_password" ;;
    ADMIN_PASSWORD=*) printf 'ADMIN_PASSWORD=%s\n' "$admin_password" ;;
    *) printf '%s\n' "$line" ;;
   esac
  done < .env.example > .env
 )
 printf '.env dibuat dengan izin 600 dan password acak. Password tidak dicetak.\nEdit ADMIN_EMAIL. Untuk production, isi APP_DOMAIN dan ACME_EMAIL juga.\n'
}

command=${1:-help}
case "$command" in
 help|-h|--help) usage; exit 0 ;;
 init) [ "$#" -eq 1 ] || die 'init tidak menerima argumen tambahan.'; initialize; exit 0 ;;
 local|production)
  [ "$#" -eq 1 ] || die 'Gunakan local atau production tanpa argumen tambahan.'
  mode=$command
  ;;
 status|logs|stop|backup)
  [ "$#" -le 2 ] || die 'Terlalu banyak argumen.'
  mode=${2:-local}
  ;;
 *) usage >&2; die 'Perintah tidak dikenal.' ;;
esac
case "$mode" in local|production) ;; *) die 'Mode harus local atau production.' ;; esac
case "${DEPLOY_TIMEOUT:-120}" in ''|*[!0-9]*) die 'DEPLOY_TIMEOUT harus angka bulat positif.' ;; esac
timeout=${DEPLOY_TIMEOUT:-120}
[ "$timeout" -gt 0 ] || die 'DEPLOY_TIMEOUT harus lebih dari 0.'

partial_backup=
locked=false
phase=persiapan
cleanup() {
 result=$?
 trap - 0
 if [ "$command" = logs ]; then
  case "$result" in 130|143) result=0 ;; esac
 fi
 if [ -n "$partial_backup" ]; then rm -f "$partial_backup"; fi
 if [ "$locked" = true ]; then
  rm -f .local/deploy.lock/pid
  rmdir .local/deploy.lock
 fi
 if [ "$result" -ne 0 ]; then
  printf 'Proses gagal pada tahap: %s. Tidak ada rollback otomatis.\n' "$phase" >&2
  printf 'Periksa: sh scripts/deploy.sh logs %s\n' "$mode" >&2
 fi
 exit "$result"
}
trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

select_engine
validate_config
printf 'Engine: %s | mode: %s\n' "$engine" "$mode"

case "$command" in
 status) phase='membaca status'; compose ps -a; exit 0 ;;
 logs)
  phase='membaca log'
  if [ "$mode" = production ]; then compose logs --tail=100 -f app caddy
  else compose logs --tail=100 -f app; fi
  exit 0
  ;;
esac

# Serialize deploy, stop, and backup operations within this checkout.
mkdir -p .local
mkdir .local/deploy.lock 2>/dev/null || die 'Operasi lain masih berjalan atau lock lama tertinggal: .local/deploy.lock. Periksa PID di dalamnya sebelum membersihkan lock.'
locked=true
printf '%s\n' "$$" > .local/deploy.lock/pid

case "$command" in
 stop) phase='menghentikan service'; compose stop; exit 0 ;;
 backup) phase=backup; backup_database; exit 0 ;;
esac

wait_ready() {
 readiness=$1
 deadline=$(($(date +%s) + timeout))
 while [ "$(date +%s)" -lt "$deadline" ]; do
  case "$readiness" in
   database)
    if compose exec -T db sh -c 'pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"' >/dev/null 2>&1; then return 0; fi
    ;;
   aplikasi)
    if compose exec -T app wget -q -T 5 -O /dev/null http://127.0.0.1:8080/healthz >/dev/null 2>&1; then return 0; fi
    ;;
   HTTPS)
    if compose exec -T caddy sh -c 'wget -q -T 5 -O /dev/null "https://${APP_DOMAIN}/healthz"' >/dev/null 2>&1; then return 0; fi
    ;;
  esac
  sleep 2
 done
 die "$readiness belum siap. Periksa status dan log service."
}

phase=build
printf '\nMembangun image dari kode checkout saat ini...\n'
compose build app
if [ "$mode" = production ]; then
 phase='validasi Caddy'
 compose run --rm --no-deps caddy caddy validate --config /etc/caddy/Caddyfile
fi

phase='menyiapkan database'
compose up -d db
wait_ready database

phase='menghentikan aplikasi sebelum backup dan migrasi'
compose stop app
phase=backup
has_data=$(compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -At -c "SELECT EXISTS (SELECT FROM pg_catalog.pg_tables WHERE schemaname = '\''public'\'');"')
case "$has_data" in
 t) backup_database ;;
 f) printf 'Database baru: belum ada tabel untuk dicadangkan.\n' ;;
 *) die 'Tidak dapat memastikan kondisi database sebelum migrasi.' ;;
esac

phase=migrasi
compose run --rm --no-deps migrate
phase='bootstrap admin'
compose run --rm --no-deps bootstrap
phase='menjalankan aplikasi'
compose up -d --no-deps --force-recreate app
wait_ready aplikasi

if [ "$mode" = production ]; then
 phase='menjalankan Caddy dan memeriksa HTTPS'
 compose up -d --no-deps --force-recreate caddy
 wait_ready HTTPS
 compose exec -T caddy sh -c 'printf "Alamat aplikasi: https://%s\n" "$APP_DOMAIN"'
else
 printf 'Akses localhost melalui APP_PORT di .env (default 8080).\n'
fi
compose ps -a
printf '\nDeployment selesai. Volume database tetap digunakan.\n'
