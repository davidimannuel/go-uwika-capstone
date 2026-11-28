# Ruang Usaha

Aplikasi operasional UMKM untuk capstone: satu deployment, banyak UMKM, satu akun pengelola per UMKM. Dibangun dengan Go, PostgreSQL, `html/template`, Bootstrap yang disimpan lokal, dan JavaScript biasa.

## Fitur MVP

- Super admin: pendaftaran UMKM, aktivasi akses, dan reset password pengelola. Tidak memiliki akses ke data bisnis UMKM.
- Pengelola: produk dan varian pack, stok awal / barang masuk, pengolahan frozen → matang dengan hasil aktual, penjualan lunas tunai / QRIS / transfer, pembatalan dengan pengembalian seluruh barang, pengeluaran stok, stok opname, serta riwayat stok.
- Panduan penggunaan di menu aplikasi (`/guide`), mencakup produk/satuan/harga, stok, pengolahan, penjualan, pembatalan, laporan, dan pertanyaan umum.
- Laporan omzet, transaksi, produk dengan omzet terbesar, dan ekspor CSV berdasarkan tanggal WIB.
- Session di PostgreSQL, password bcrypt, CSRF, pembatasan percobaan login, transaksi atomik dan pencegahan submit ganda.

## Panduan untuk pengelola UMKM

Setelah masuk sebagai pengelola, buka **Panduan penggunaan** di menu aplikasi atau kunjungi `/guide`. Panduan tersedia di dalam aplikasi dengan navigasi topik dan pertanyaan umum. Tautan bantuan di bagian bawah halaman produk, stok, penjualan, akun, dan laporan langsung menuju topik yang sesuai.

Materi panduan disimpan di `internal/app/templates/guide.html`, mencakup contoh harga per satuan, stok awal, pengolahan frozen menjadi matang, penjualan lunas, pemakaian pribadi, stok opname, pembatalan, laporan, dan pertanyaan umum. Mengubah isi panduan memerlukan build ulang aplikasi karena template ditanamkan ke binary Go.

## Utility deployment (Docker / Podman)

Gunakan `scripts/deploy.sh` untuk deploy pertama atau update. Script memakai kode checkout saat ini, otomatis memilih Docker yang siap atau Podman, dan tidak memasang/menyalakan engine sendiri. Prasyarat: engine sudah berjalan, provider Compose modern, serta `openssl` untuk perintah `init`.

Jika `.env` belum ada:

```sh
sh scripts/deploy.sh init
nano .env
```

`init` membuat password database dan admin acak, menyimpan `.env` dengan izin 600, dan tidak mencetak password. File `.env` yang sudah ada tidak ditimpa; lewati `init` jika Anda sudah memilikinya. Isi `ADMIN_EMAIL`; kredensial login admin tersedia di file `.env` tersebut.

Untuk lokal menggunakan Podman:

```sh
CONTAINER_ENGINE=podman sh scripts/deploy.sh local
```

Buka `http://localhost:APP_PORT`, mengikuti nilai `.env` (default 8080; jika `APP_PORT=18080`, buka <http://localhost:18080>). Mode local hanya membuka port di localhost.

Untuk VPS dengan Docker dan HTTPS:

```sh
CONTAINER_ENGINE=docker sh scripts/deploy.sh production
```

Isi `APP_DOMAIN` dan `ACME_EMAIL` lebih dahulu; arahkan hostname ke IP VPS dan buka port 80/443. Tidak perlu membeli domain untuk percobaan: hostname gratis seperti `app.IP-PUBLIK-VPS.sslip.io` dapat digunakan. Contoh penulisan: `app.203.0.113.10.sslip.io`; ganti `203.0.113.10` dengan IP publik VPS Anda yang sebenarnya. VPS NAT memerlukan pengaturan akses 80/443 atau proxy provider; konfigurasi production ini mengasumsikan kedua port tersebut dapat mencapai Caddy. Panduan lengkap ada di [deployment VPS](docs/deployment.md).

Urutan script: validasi Compose → build image → validasi Caddy (production) → siapkan database → hentikan aplikasi → backup jika sudah ada tabel → migrasi → bootstrap admin → jalankan aplikasi → periksa `/healthz` → jalankan Caddy dan periksa HTTPS (production). Backup dibuat di `backups/`; volume database tetap dipakai. Jika build gagal, aplikasi lama belum dihentikan. Jika backup/migrasi gagal, aplikasi tetap berhenti untuk diperiksa. Tidak ada rollback otomatis atau penghapusan volume. Salin backup ke lokasi terpisah dari server.

Untuk update berikutnya:

```sh
git pull --ff-only origin main
CONTAINER_ENGINE=docker sh scripts/deploy.sh production
# Lokal: CONTAINER_ENGINE=podman sh scripts/deploy.sh local
```

Perintah pendukung (ganti `production` dengan `local` untuk localhost):

```sh
sh scripts/deploy.sh status production
sh scripts/deploy.sh logs production
sh scripts/deploy.sh backup production
sh scripts/deploy.sh stop production
sh scripts/deploy.sh --help
```

Gunakan `CONTAINER_ENGINE=podman` atau `CONTAINER_ENGINE=docker` di depan setiap perintah bila ingin memilih engine secara eksplisit. `logs` mengikuti log sampai Ctrl+C; container tetap berjalan. `stop` menghentikan service tanpa menghapus data. Batas retry readiness default sekitar 120 detik per tahap; naikkan dengan `DEPLOY_TIMEOUT=300` bila perlu. Deployment yang bersamaan dari checkout yang sama ditolak lewat `.local/deploy.lock`; bila lock tertinggal setelah proses mati, pastikan PID di `.local/deploy.lock/pid` sudah tidak berjalan sebelum menghapus direktori lock tersebut.

## Menjalankan dengan Docker Compose

Prasyarat: Docker Engine / Docker Desktop dan Docker Compose v2.24.4+.

```sh
cp .env.example .env
# Edit .env: isi password database acak, email admin, dan password admin (12–72 byte).
docker compose up -d --build
docker compose logs -f app
```

Buka <http://localhost:8080>, masuk menggunakan akun super admin dari `.env`, dan daftarkan UMKM. Akun UMKM bisa langsung digunakan setelah masuk. Pengelola dapat mengganti password kapan saja melalui Keamanan akun; perubahan ini opsional. Tidak ada password default atau data usaha yang dimasukkan otomatis.

Port lokal dapat diganti melalui `APP_PORT` di `.env`, misalnya `APP_PORT=18080` lalu buka <http://localhost:18080>.

Semua UMKM memakai alur yang sama. Admin menentukan sendiri UMKM yang dipakai untuk percobaan atau kegiatan usaha; aplikasi tidak menampilkan jenis atau mode testing. Data tiap UMKM tetap terpisah.

Compose menjalankan database → migrasi → bootstrap admin → aplikasi. Bootstrap hanya membuat super admin pertama; mengganti `.env` tidak mereset password akun yang sudah ada.

## Menjalankan dengan Podman (macOS)

Gunakan `podman compose` dengan provider Docker Compose modern. Provider `docker-compose` digunakan secara default jika tersedia; Docker Engine tidak diperlukan. Image dasar sudah memakai nama registry lengkap untuk menghindari prompt short-name Podman.

```sh
podman machine list
# Jalankan hanya jika machine yang sudah ada berstatus stopped:
podman machine start
# Jika belum punya machine sama sekali: podman machine init --now
podman compose version
cp -n .env.example .env
```

Edit `.env` dan isi:

- `POSTGRES_PASSWORD`: password database acak alfanumerik, misalnya hasil `openssl rand -hex 24`.
- `ADMIN_EMAIL`: email untuk login super admin.
- `ADMIN_PASSWORD`: password admin tersendiri (12–72 byte).
- `APP_PORT=18080` jika port 8080 sudah terpakai.

```sh
podman compose config --quiet
podman compose up -d --build
podman compose ps -a
podman compose logs -f app
```

Buka URL sesuai `APP_PORT`. `migrate` dan `bootstrap` berstatus `Exited (0)` adalah normal karena keduanya hanya berjalan sekali. `app` dan `db` seharusnya berjalan. Hentikan tampilan log dengan Ctrl+C; container tetap berjalan.

Jika memilih provider secara eksplisit diperlukan, set `PODMAN_COMPOSE_PROVIDER` ke path hasil `command -v docker-compose` sebelum menjalankan `podman compose`. Provider harus mendukung `depends_on.condition`; konfigurasi production juga membutuhkan dukungan tag Compose `!reset`.

Untuk menghentikan atau menjalankan kembali:

```sh
podman compose stop
podman compose start
```

Untuk membangun ulang setelah perubahan source, jalankan `podman compose build`, `podman compose stop app`, lalu `podman compose up -d --force-recreate migrate bootstrap app`. Menghentikan aplikasi lebih dahulu diperlukan bila migrasi menghapus kolom yang masih dipakai versi lama. Data database tersimpan pada named volume dan tetap tersedia saat container diperbarui. Backup melalui `sh scripts/deploy.sh backup local` atau `sh scripts/backup.sh local` mendukung Docker dan Podman. Script restore masih memakai Docker Compose; jika memakai Podman, sesuaikan pemanggilan engine pada script restore sebelum digunakan.

### Jika build Podman mengalami error DNS Alpine

Pesan `Executing external compose provider` merupakan informasi tentang provider yang dipakai. Error `DNS: transient error` saat mengambil `APKINDEX.tar.gz` berarti indeks paket tidak dapat diakses; pesan lanjutan `no such package` tidak menunjukkan bahwa nama paketnya salah.

Runtime image proyek ini menyalin CA bundle dari image builder, sementara zona waktu ditanamkan melalui `time/tzdata` dalam binary Go. Tahap runtime tidak membutuhkan `apk add`. Setelah memperbarui source, jalankan kembali `podman compose up -d --build`. Build pertama tetap memerlukan koneksi untuk mengunduh image dan dependensi Go; perbaikan ini menghilangkan kebutuhan akses repository APK pada tahap runtime.

## Menyiapkan data awal (opsional, melalui deployment)

Super admin mendaftarkan UMKM dan akun pengelola seperti biasa. Untuk mengisi data dummy sebelum akun digunakan, pengelola deployment dapat menjalankan perintah berikut dengan ID yang tampil pada daftar UMKM dan nama yang persis sama:

```sh
podman compose run --rm --no-deps app seed-demo --tenant-id=1 --confirm-name='Nama UMKM'
# Docker: ganti podman compose dengan docker compose.
```

Perintah ini menambahkan enam produk beserta stok awal hanya jika UMKM tujuan belum memiliki produk. Harga dan jumlah adalah ilustrasi yang perlu disesuaikan. Tidak ada menu seed/reset pada akun pengelola ataupun panel super admin; akses perintah membutuhkan akses server/database. Data awal tampil sebagai produk dan persediaan biasa. Tidak ada data yang dibuat otomatis saat pendaftaran.

## Development tanpa Docker

Prasyarat: Go sesuai `go.mod` dan PostgreSQL 17+. Buat database development terpisah.

```sh
export DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/ruang_usaha_dev?sslmode=disable'
go run ./cmd/server migrate
ADMIN_EMAIL='admin@example.com' ADMIN_PASSWORD='ISI_PASSWORD_ACAK_ANDA' go run ./cmd/server bootstrap
HTTP_ADDR=127.0.0.1:8080 go run ./cmd/server
```

Konfigurasi dibaca dari environment proses. Server Go tidak memuat file `.env` secara otomatis; Compose yang membacanya. Template dan aset di-embed ke binary, sehingga perubahan frontend membutuhkan restart / build ulang. Tidak memerlukan Node.js atau bundler frontend.

## Verifikasi

```sh
go test ./...
go vet ./...
# Tambahkan database test khusus; jangan gunakan database operasional.
TEST_DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/ruang_usaha_test?sslmode=disable' go test -race ./...
```

Integration test dilewati jika `TEST_DATABASE_URL` tidak diisi. Nama database wajib berakhiran `_test`; masing-masing test membuat schema acak yang dibersihkan setelah selesai. Pengujian meliputi isolasi tenant / role, alur stok, rollback, idempotensi, penjualan serentak, pembatalan, login, preservasi data saat migrasi, serta tidak adanya endpoint seed/reset untuk pengguna.

## Deployment dan penggunaan

- [Panduan deployment VPS](docs/deployment.md)
- [Aturan bisnis dan batas MVP](docs/requirements.md)
- [Hasil verifikasi dan screenshot](docs/verification.md)

Nilai uang disimpan sebagai bilangan bulat rupiah. Stok memakai jumlah bulat dalam satuan produk (pack, pcs, porsi, gram, tusuk). Stok berbagai satuan tidak dijumlahkan. Laporan ini adalah **omzet**, belum laba / HPP.
