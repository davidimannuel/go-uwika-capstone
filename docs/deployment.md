# Deployment VPS dengan Docker Compose

## Deploy pertama dengan utility script

Jalankan perintah berikut **di VPS**, setelah Git, Docker Engine, dan plugin Compose terpasang serta engine berjalan:

```sh
git clone https://github.com/davidimannuel/go-uwika-capstone.git
cd go-uwika-capstone
sh scripts/deploy.sh init
nano .env
```

Jika `.env` sudah ada, lewati `init`. Script tersebut membuat password database/admin acak dan menyimpan file dengan izin 600; tidak ada password yang dicetak. Isi `ADMIN_EMAIL`, `APP_DOMAIN`, dan `ACME_EMAIL`. Simpan password dari `.env` untuk login admin pertama. Perubahan `.env` tidak mereset password akun yang sudah ada.

Untuk mencoba tanpa membeli domain, pakai hostname berbasis IP dari [sslip.io](https://sslip.io/). Misalnya IP publik VPS Anda `203.0.113.10` (ini hanya contoh), isi:

```dotenv
APP_DOMAIN=app.203.0.113.10.sslip.io
ACME_EMAIL=email-anda@example.com
```

Ganti IP dan email dengan nilai Anda. Hostname otomatis mengarah ke IP tersebut. Server harus dapat menerima koneksi publik pada port TCP 80/443 agar Caddy dapat mengurus sertifikat HTTPS. Untuk VPS NAT/IP bersama, konfirmasikan forwarding 80/443 atau proxy domain dari provider sebelum memakai konfigurasi ini. Mode local tidak dipakai untuk membuka akses publik.

```sh
CONTAINER_ENGINE=docker sh scripts/deploy.sh production
```

Utility memvalidasi Compose, build image, dan memvalidasi konfigurasi Caddy sebelum menghentikan aplikasi. Database disiapkan, lalu aplikasi dihentikan agar backup mencakup keadaan terakhir sebelum migrasi. Jika ada tabel, backup format custom dibuat ke `backups/` dengan izin 600. Selanjutnya migrasi dan bootstrap dijalankan satu per satu; hanya setelah keduanya berhasil aplikasi dimulai. Script memeriksa `/healthz` internal dan HTTPS publik dari container Caddy. Alamat aplikasi dicetak setelah pemeriksaan berhasil.

Deployment pertama pada database kosong melewati backup. Deployment tidak menghapus named volume atau mengambil kode terbaru secara otomatis. Jika build gagal, aplikasi lama belum dihentikan. Jika backup, migrasi, atau bootstrap gagal, proses berhenti dan aplikasi tidak dimulai kembali secara otomatis. Jika pemeriksaan HTTPS gagal, aplikasi/Caddy mungkin sudah berjalan; periksa DNS, firewall, sertifikat, dan log Caddy. Tidak ada rollback otomatis.

Untuk Podman, ganti `CONTAINER_ENGINE=docker` menjadi `CONTAINER_ENGINE=podman`. Tanpa variabel tersebut, script memilih Docker yang siap dahulu, lalu Podman. Provider Compose perlu mendukung `!reset` pada konfigurasi production. Script tidak menyalakan engine/Podman machine sendiri.

```sh
sh scripts/deploy.sh status production
sh scripts/deploy.sh logs production
sh scripts/deploy.sh backup production
sh scripts/deploy.sh stop production
```

Untuk pemakaian lokal, gunakan `CONTAINER_ENGINE=podman sh scripts/deploy.sh local` dan akses localhost sesuai `APP_PORT`. Semua utility dapat dipanggil dari direktori mana saja menggunakan path script yang benar; file Compose dan `.env` tetap dicari di root repository.

## Persiapan dan perintah manual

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
2. Ambil kode versi yang sudah diperiksa dan jalankan utility:

```sh
git pull --ff-only origin main
CONTAINER_ENGINE=docker sh scripts/deploy.sh production
```

Utility membuat backup sebelum migrasi. Untuk mengganti versi secara terkontrol, checkout tag/commit yang diinginkan sebelum menjalankan script. Jangan menjalankan dua deployment sekaligus; lock `.local/deploy.lock` melindungi operasi deploy, stop, dan backup dari checkout yang sama. Bila lock tertinggal, periksa PID pada `.local/deploy.lock/pid` sebelum membersihkannya.

Aplikasi dihentikan sebelum migrasi agar binary lama tidak memakai kolom yang sudah dihapus. Migrasi `002_unify_umkm_flow.sql` menghapus klasifikasi UMKM; akun, produk, stok, dan transaksi tetap dipertahankan. Migrasi `003_optional_password_change.sql` menghapus kewajiban ganti password awal; password dan sesi akun yang sudah ada tetap berlaku.

Migrasi berjalan sebagai service sekali jalan dan harus berhasil sebelum aplikasi dijalankan. Migrasi bersifat forward-only; rollback versi aplikasi perlu kompatibel dengan schema terbaru. Untuk perubahan besar, siapkan maintenance dan rencana pemulihan. Update satu server dapat menimbulkan jeda singkat.

Untuk mencoba alur, admin dapat menyiapkan UMKM terpisah dengan data dummy. Semua UMKM memakai alur yang sama tanpa mode khusus. Gunakan database `_test` untuk integration test.

## Backup dan restore

```sh
CONTAINER_ENGINE=docker sh scripts/backup.sh production
```

`backup.sh` adalah shortcut ke `deploy.sh backup` dan menerima argumen `local` atau `production` (default local). Mendukung pemilihan Docker/Podman lewat `CONTAINER_ENGINE`.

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
