# Ruang Usaha

Aplikasi operasional UMKM untuk capstone: satu deployment, banyak UMKM, satu akun pengelola per UMKM. Dibangun dengan Go, PostgreSQL, `html/template`, Bootstrap yang disimpan lokal, dan JavaScript biasa.

## Fitur MVP

- Super admin: pendaftaran UMKM operasional / uji coba, aktivasi akses, dan reset password pengelola. Tidak memiliki akses ke data bisnis UMKM.
- Pengelola: produk dan varian pack, stok awal / barang masuk, pengolahan frozen → matang dengan hasil aktual, penjualan lunas tunai / QRIS / transfer, pembatalan dengan pengembalian seluruh barang, pengeluaran stok, stok opname, serta riwayat stok.
- Laporan omzet, transaksi, produk dengan omzet terbesar, dan ekspor CSV berdasarkan tanggal WIB.
- UMKM testing: penanda mode, data contoh, serta reset yang hanya dapat menghapus data tenant tersebut.
- Session di PostgreSQL, password bcrypt, CSRF, pembatasan percobaan login, transaksi atomik dan pencegahan submit ganda.

## Menjalankan dengan Docker Compose

Prasyarat: Docker Engine / Docker Desktop dan Docker Compose v2.24.4+.

```sh
cp .env.example .env
# Edit .env: isi password database acak, email admin, dan password admin (12–72 byte).
docker compose up -d --build
docker compose logs -f app
```

Buka <http://localhost:8080>, masuk menggunakan akun super admin dari `.env`, dan daftarkan UMKM. Akun UMKM wajib mengganti password sementara saat pertama masuk. Tidak ada password default atau data usaha yang dimasukkan otomatis.

Port lokal dapat diganti melalui `APP_PORT` di `.env`, misalnya `APP_PORT=18080` lalu buka <http://localhost:18080>.

Gunakan UMKM **Uji coba** untuk mengisi data contoh dari menu **Ruang uji coba**. UMKM **Operasional** dimulai dengan data kosong. Jenis UMKM tidak dapat diubah setelah pendaftaran.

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

Untuk membangun ulang setelah perubahan source, gunakan `podman compose up -d --build`. Data database tersimpan pada named volume dan tetap tersedia saat container diperbarui. Script backup / restore saat ini memakai perintah `docker compose`; untuk Podman, ganti pemanggilannya menjadi `podman compose` sebelum digunakan.

### Jika build Podman mengalami error DNS Alpine

Pesan `Executing external compose provider` merupakan informasi tentang provider yang dipakai. Error `DNS: transient error` saat mengambil `APKINDEX.tar.gz` berarti indeks paket tidak dapat diakses; pesan lanjutan `no such package` tidak menunjukkan bahwa nama paketnya salah.

Runtime image proyek ini menyalin CA bundle dari image builder, sementara zona waktu ditanamkan melalui `time/tzdata` dalam binary Go. Tahap runtime tidak membutuhkan `apk add`. Setelah memperbarui source, jalankan kembali `podman compose up -d --build`. Build pertama tetap memerlukan koneksi untuk mengunduh image dan dependensi Go; perbaikan ini menghilangkan kebutuhan akses repository APK pada tahap runtime.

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

Integration test dilewati jika `TEST_DATABASE_URL` tidak diisi. Nama database wajib berakhiran `_test`; masing-masing test membuat schema acak yang dibersihkan setelah selesai. Pengujian meliputi isolasi tenant / role, alur stok, rollback, idempotensi, penjualan serentak, pembatalan, login, dan batas reset data testing.

## Deployment dan penggunaan

- [Panduan deployment VPS](docs/deployment.md)
- [Aturan bisnis dan batas MVP](docs/requirements.md)
- [Hasil verifikasi dan screenshot](docs/verification.md)

Nilai uang disimpan sebagai bilangan bulat rupiah. Stok memakai jumlah bulat dalam satuan produk (pack, pcs, porsi, gram, tusuk). Stok berbagai satuan tidak dijumlahkan. Laporan ini adalah **omzet**, belum laba / HPP.
