# Deployment VPS dengan Docker Compose

## Persiapan

Titik awal pengujian: Linux VPS 1 vCPU, RAM 2 GB, SSD 20 GB+. Sesuaikan setelah mengukur penggunaan. Gunakan Docker Engine dan Compose v2.24.4+ (`!reset` dipakai untuk meniadakan port development pada konfigurasi production).

1. Salin repository ke VPS. Buat `.env` dari `.env.example`, simpan hanya di server, dan batasi izin dengan `chmod 600 .env`.
2. Isi password berbeda untuk database dan super admin. Untuk password database gunakan hex / alfanumerik agar valid dalam connection URL, misalnya output `openssl rand -hex 24`.
3. Arahkan A/AAAA subdomain yang akan dipakai ke alamat VPS. Isi `APP_DOMAIN` dengan hostname tanpa `https://` dan `ACME_EMAIL` dengan email yang dapat dihubungi.
4. Izinkan port web 80/443 dan akses SSH yang diperlukan. PostgreSQL dan port aplikasi tidak dipublikasikan oleh konfigurasi production.

```sh
docker compose -f compose.yaml -f compose.production.yaml config --quiet
docker compose -f compose.yaml -f compose.production.yaml up -d --build
docker compose -f compose.yaml -f compose.production.yaml ps
docker compose -f compose.yaml -f compose.production.yaml logs --tail=100 app caddy
```

Caddy mengurus sertifikat dan redirect HTTPS. Aplikasi production menggunakan cookie `Secure`, sehingga harus diakses lewat HTTPS. Volume `postgres_data`, `caddy_data`, dan `caddy_config` mempertahankan data saat container diperbarui.

## Update

1. Jalankan test pada database khusus pengujian.
2. Ambil backup sebelum update / migrasi.
3. Ambil kode versi yang sudah diperiksa (gunakan tag / commit yang pasti).
4. Jalankan:

```sh
docker compose -f compose.yaml -f compose.production.yaml build
docker compose -f compose.yaml -f compose.production.yaml stop app
docker compose -f compose.yaml -f compose.production.yaml up -d --force-recreate migrate bootstrap app
docker compose -f compose.yaml -f compose.production.yaml up -d caddy
docker compose -f compose.yaml -f compose.production.yaml ps
```

Aplikasi dihentikan sebelum migrasi agar binary lama tidak memakai kolom yang sudah dihapus. Migrasi `002_unify_umkm_flow.sql` menghapus klasifikasi UMKM; akun, produk, stok, dan transaksi tetap dipertahankan. Migrasi `003_optional_password_change.sql` menghapus kewajiban ganti password awal; password dan sesi akun yang sudah ada tetap berlaku.

Migrasi berjalan sebagai service sekali jalan dan harus berhasil sebelum aplikasi dijalankan. Migrasi bersifat forward-only; rollback versi aplikasi perlu kompatibel dengan schema terbaru. Untuk perubahan besar, siapkan maintenance dan rencana pemulihan. Update satu server dapat menimbulkan jeda singkat.

Untuk mencoba alur, admin dapat menyiapkan UMKM terpisah dengan data dummy. Semua UMKM memakai alur yang sama tanpa mode khusus. Gunakan database `_test` untuk integration test.

## Backup dan restore

```sh
sh scripts/backup.sh
```

Backup format custom PostgreSQL dibuat ke `backups/`, mencakup **seluruh UMKM, akun, dan data transaksi**. Jadwalkan harian melalui scheduler server. Salin hasilnya ke penyimpanan terpisah dari VPS, batasi akses, dan terapkan retensi sesuai kebutuhan (misalnya 14 backup harian). Backup lokal tetap bergantung pada disk VPS dan belum memenuhi kebutuhan pemulihan jika server hilang.

Untuk restore, lebih aman mencoba pada VPS / database pemulihan terlebih dahulu:

```sh
sh scripts/restore.sh backups/NAMA_FILE.dump
```

Script meminta konfirmasi eksplisit karena mengganti database tujuan secara menyeluruh, menghentikan aplikasi, menjalankan restore dalam satu transaksi, dan menghapus session agar semua pengguna perlu masuk kembali. Jika restore gagal, aplikasi tetap berhenti; periksa error sebelum menyalakannya kembali. Aplikasi tidak menyediakan fitur reset data tenant.

Jangan menghapus volume database sebagai bagian update. Backup dan session bukan bagian image aplikasi. File `.env` perlu dicadangkan secara aman terpisah karena tidak termasuk dump database.

## Pengelolaan rutin

- Periksa penggunaan disk, hasil backup, status container, dan log error secara berkala.
- Perbarui image patch dengan `docker compose pull db` setelah backup; major PostgreSQL tidak dinaikkan otomatis. Jalankan update terencana dan verifikasi kesehatan aplikasi.
- Rotasi password akun dari menu Keamanan akun. Super admin dapat mengatur ulang password pengelola; seluruh sesi akun tersebut akan dicabut.
- Satu VPS menampung aplikasi dan database. Kegagalan server memengaruhi semua UMKM; pemulihan memakai backup di luar server.
