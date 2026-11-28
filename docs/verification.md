# Verifikasi implementasi MVP

Tanggal: 28 November 2026 (WIB).

## Pemeriksaan yang berhasil

- Build native Go dan `go vet ./...`.
- Unit dan integration test dengan `go test -race -cover ./...`, memakai PostgreSQL 17.12 lokal pada database khusus berakhiran `_test`. Coverage package aplikasi: 62,3% statement; pengujian tidak memakai data operasional.
- Alur persediaan: 10 pack → olah 2 pack menjadi 50 pcs → jual 30 pcs → pemakaian pribadi 5 pcs menghasilkan 8 pack dan 15 pcs matang.
- Kegagalan stok tidak menyimpan transaksi parsial. Harga transaksi tetap mengikuti snapshot meskipun harga produk berubah.
- Sepuluh penjualan serentak terhadap stok 5 hanya menyelesaikan 5 penjualan. Pengiriman kunci transaksi yang sama berulang kali hanya mengurangi stok sekali.
- Pembatalan hanya membalik stok sekali dan mengecualikan transaksi dari omzet.
- Query, mutasi, dan foreign key lintas tenant ditolak. Super admin ditolak dari halaman bisnis; pengelola ditolak dari administrasi.
- Data contoh / reset dibatasi ke UMKM testing; data operasional tenant lain tetap utuh. Menonaktifkan UMKM mencabut sesi yang sudah masuk.
- Login, CSRF, kewajiban mengganti password awal, pencabutan session setelah password berubah, serta validasi stok opname kosong.
- Pemeriksaan syntax JavaScript dan shell backup / restore.
- `docker compose config --quiet` untuk development dan production, menggunakan CLI Compose 5.8.1 tanpa Engine. Konfigurasi production tidak mempublikasikan port database atau aplikasi; hanya Caddy membuka 80/443.

## Pemeriksaan browser

Preview menggunakan database lokal khusus dengan seluruh data ilustrasi berlabel **Mode uji coba**.

- Login akun pengelola dan render dashboard.
- Pencatatan penjualan dua pentol matang via QRIS: total Rp4.000, redirect ke detail transaksi, dan stok berkurang.
- Pengolahan satu pack pentol menjadi 25 pcs: ringkasan sesuai, tersimpan, dan kedua pergerakan muncul di riwayat stok.
- Navigasi HP serta ukuran 390 × 844 dan desktop 1440 × 900. Dashboard HP memiliki lebar dokumen sama dengan viewport setelah perbaikan tabel.
- Halaman penjualan HP juga diperiksa: lebar dokumen 390 px pada viewport 390 px.
- Tidak ditemukan error / warning console pada alur penjualan yang diperiksa.

![Dashboard desktop dengan data contoh](screenshots/dashboard-desktop.jpg)

![Dashboard HP dengan data contoh](screenshots/dashboard-mobile.jpg)

![Halaman penjualan HP](screenshots/sale-mobile.jpg)

## Belum diverifikasi pada infrastruktur deployment

Docker Engine tidak tersedia pada mesin pengerjaan. Build image, startup seluruh container, restore menggunakan script Compose, sertifikat HTTPS publik, dan pengiriman backup ke penyimpanan luar belum dijalankan. Validasi konfigurasi Compose tidak menggantikan pengujian runtime ini. Jalankan pemeriksaan deployment dan percobaan restore pada VPS / database terpisah sebelum memakai data usaha sebenarnya.
