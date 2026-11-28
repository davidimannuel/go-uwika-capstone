# Verifikasi implementasi MVP

Tanggal: 28 November 2026 (WIB).

## Pemeriksaan yang berhasil

- Build native Go dan `go vet ./...`.
- Unit dan integration test dengan `go test -race -cover ./...`, memakai PostgreSQL 17.12 lokal pada database khusus berakhiran `_test`. Pengujian tidak memakai data operasional.
- Alur persediaan: 10 pack → olah 2 pack menjadi 50 pcs → jual 30 pcs → pemakaian pribadi 5 pcs menghasilkan 8 pack dan 15 pcs matang.
- Kegagalan stok tidak menyimpan transaksi parsial. Harga transaksi tetap mengikuti snapshot meskipun harga produk berubah.
- Sepuluh penjualan serentak terhadap stok 5 hanya menyelesaikan 5 penjualan. Pengiriman kunci transaksi yang sama berulang kali hanya mengurangi stok sekali.
- Pembatalan hanya membalik stok sekali dan mengecualikan transaksi dari omzet.
- Query, mutasi, dan foreign key lintas tenant ditolak. Super admin ditolak dari halaman bisnis; pengelola ditolak dari administrasi.
- Migrasi dari klasifikasi lama dan penanda wajib ganti password mempertahankan dua UMKM, hash password akun, stok, penjualan, dan sesi login. Pendaftaran baru berhasil tanpa field jenis UMKM.
- Data awal hanya disiapkan melalui CLI untuk UMKM kosong dengan konfirmasi nama yang benar. Endpoint seed/reset pengguna tidak tersedia. Menonaktifkan UMKM mencabut sesi yang sudah masuk.
- Login, CSRF, akses langsung akun baru tanpa kewajiban ganti password, perubahan password opsional, pencabutan session setelah password berubah atau direset admin, serta validasi stok opname kosong.
- Pemeriksaan syntax JavaScript dan shell backup / restore.
- `docker compose config --quiet` untuk development dan production, menggunakan CLI Compose 5.8.1 tanpa Engine. Konfigurasi production tidak mempublikasikan port database atau aplikasi; hanya Caddy membuka 80/443.

## Pemeriksaan browser

Preview menggunakan database lokal khusus dengan seluruh data ilustrasi. Semua UMKM memakai tampilan dan alur yang sama, tanpa label atau menu testing.

- Formulir admin hanya meminta nama UMKM dan akun pengelola, tanpa pilihan jenis. Dashboard pengelola tidak memuat banner atau menu testing.
- Login akun pengelola dan render dashboard.
- Pencatatan penjualan dua pentol matang via QRIS: total Rp4.000, redirect ke detail transaksi, dan stok berkurang.
- Pengolahan satu pack pentol menjadi 25 pcs: ringkasan sesuai, tersimpan, dan kedua pergerakan muncul di riwayat stok.
- Navigasi HP serta ukuran 390 × 844 dan desktop 1440 × 900. Dashboard HP memiliki lebar dokumen sama dengan viewport setelah perbaikan tabel.
- Halaman penjualan HP juga diperiksa: lebar dokumen 390 px pada viewport 390 px.
- Tidak ditemukan error / warning console pada alur penjualan yang diperiksa.

![Pendaftaran UMKM tanpa klasifikasi](screenshots/admin-desktop.jpg)

![Dashboard desktop dengan data contoh](screenshots/dashboard-desktop.jpg)

![Dashboard HP dengan data contoh](screenshots/dashboard-mobile.jpg)

![Halaman penjualan HP](screenshots/sale-mobile.jpg)

## Verifikasi runtime Podman

Pengujian lanjutan menggunakan Podman 6.1.4 dan provider Docker Compose 5.6.0 pada macOS:

- Build image berhasil setelah menghilangkan unduhan APK pada tahap runtime. CA bundle disalin dari image builder; data zona waktu sudah ditanamkan pada binary Go.
- Image runtime memiliki CA bundle dan menggunakan pengguna non-root, tanpa paket zona waktu sistem.
- Startup diuji memakai project Compose dan volume sementara yang terpisah dari data pengguna, dengan kredensial acak khusus pengujian.
- PostgreSQL sehat, migrasi serta bootstrap selesai dengan exit code 0, dan aplikasi berjalan.
- Endpoint `/healthz` mengembalikan HTTP 200 dengan isi `ok`; halaman `/login` juga mengembalikan HTTP 200.
- Update alur UMKM tunggal diterapkan pada stack lokal setelah backup. Jumlah baris UMKM, akun, produk, penjualan, item penjualan, pergerakan stok, operasi, dan sesi identik sebelum/sesudah migrasi; kolom `mode` tidak lagi tersedia.
- Preview dan container PostgreSQL sementara sudah dihentikan setelah verifikasi.

## Belum diverifikasi pada infrastruktur deployment

Restore menggunakan script Compose, sertifikat HTTPS publik, dan pengiriman backup ke penyimpanan luar belum dijalankan. Jalankan pemeriksaan deployment dan percobaan restore pada VPS / database terpisah sebelum memakai data usaha sebenarnya.

## Perubahan password opsional

Alur akun baru, perubahan password mandiri, reset oleh admin, dan migrasi penanda lama diuji ulang dengan `go test -count=1 ./...` pada container Go Linux memakai database khusus `_test` di PostgreSQL yang sudah berjalan. Seluruh test lulus; `go vet ./...` dan render template juga lulus. Password lama dan sesi dipertahankan oleh migrasi. Database serta proses test dibersihkan tanpa menyalakan atau me-restart service pengguna.

## Utility deployment

- Syntax seluruh script diperiksa dengan `sh -n`; konfigurasi Compose local dan production diperiksa dengan `config --quiet` memakai `.env.example`.
- `go test ./scripts` memakai engine Docker/Podman tiruan, tanpa daemon, port jaringan, atau database pengguna. Pengujian mencakup urutan backup sebelum migrasi, deployment baru, auto-detection Podman ketika Docker belum siap, backup shortcut, serta penghentian proses saat konfigurasi/build/database/backup/migrasi/bootstrap/readiness/HTTPS gagal.
- `.env` yang sudah ada tidak ditimpa. Password hasil init tidak dicetak; `.env` dan backup memakai izin 600. Lock deployment dan backup parsial dibersihkan setelah kegagalan; lock milik operasi lain tidak dihapus.
- `go test ./...` dan `go vet ./...` lulus. Integration test aplikasi yang membutuhkan `TEST_DATABASE_URL` dilewati pada verifikasi utility ini.
- Script deployment tidak dijalankan terhadap service pengguna. Deployment pertama dan sertifikat HTTPS publik masih perlu diverifikasi pada VPS tujuan.
