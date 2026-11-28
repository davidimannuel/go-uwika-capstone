# Keputusan implementasi MVP

## Pengguna dan pemisahan UMKM

Super admin hanya mengelola daftar UMKM dan kredensial pengelola. Tidak ada akses operasional lewat akun super admin. Satu UMKM memiliki satu pengelola, dijamin oleh constraint unik `users.tenant_id`.

Identitas UMKM diambil dari session pengguna; tidak menerima `tenant_id` dari input pengguna. Seluruh query bisnis dibatasi tenant. Foreign key komposit memastikan produk, detail penjualan, dan riwayat stok tidak dapat merujuk data tenant lain. Ini adalah pemisahan logis aplikasi dalam satu database, bukan database fisik terpisah atau PostgreSQL RLS.

Jenis UMKM ditetapkan saat pendaftaran: `live` (operasional) atau `testing` (uji coba). Jenis bersifat tetap. Pengelola testing memiliki fitur data contoh dan reset dengan pengetikan nama UMKM; server memeriksa mode di dalam transaksi. Reset tidak tersedia untuk data operasional maupun super admin.

## Produk dan persediaan

- Setiap ukuran pack adalah varian tersendiri. Nama sama dapat memiliki isi pack berbeda.
- Jenis, satuan, dan isi pack tidak dapat diubah setelah produk dibuat. Buat varian baru untuk perubahan itu. Nama, harga, stok minimum dan status aktif dapat diubah.
- Produk baru memiliki stok 0. Stok awal dimasukkan melalui barang masuk; biaya dapat 0 bila tidak tersedia.
- Konversi memakai satu produk frozen dan menghasilkan satu produk matang. Pengelola memasukkan jumlah yang dipakai dan hasil aktual; tidak ada konversi otomatis berdasarkan isi pack.
- Pengeluaran stok: pemakaian pribadi, sampel/promosi, rusak/basi, hilang, lainnya. Alasan dan catatan wajib.
- Stok opname memakai jumlah fisik, termasuk 0. Selisih tercatat tanpa mengubah riwayat sebelumnya.
- Saldo negatif dilarang. Barang masuk, pengolahan, penjualan, pengeluaran, dan stok opname menyimpan perubahan serta saldo setelahnya.

## Penjualan

- Hanya penjualan lunas: tunai, QRIS, transfer. QRIS / transfer diverifikasi manual; tidak terhubung payment gateway.
- Harga akhir diambil dari database, lalu disimpan sebagai snapshot di detail penjualan.
- Transaksi yang gagal tidak menyimpan penjualan atau mengurangi sebagian stok.
- Setiap formulir perubahan stok menggunakan kunci unik. Submit ganda tidak membuat transaksi ganda.
- Pembatalan utuh hanya setelah seluruh barang benar-benar tersedia kembali; stok dibalik satu kali. Pengembalian uang dilakukan manual dan tidak dicatat sebagai kas tersendiri. Retur parsial belum tersedia.
- Omzet periode dihitung dari transaksi berstatus selesai saat laporan dibuka. Pembatalan mengeluarkan transaksi dari omzet tanggal penjualan awal, bukan membuat arus kas negatif di tanggal pembatalan.
- Tanggal penjualan mengikuti waktu pencatatan server. Filter dan pelaporan memakai Asia/Jakarta. Belum mendukung backdate.

## UI dan keterbatasan

Empat aktivitas stok diberi istilah sehari-hari. Saldo selalu menampilkan satuan. Tampilan responsif, formulir mempertahankan input saat kesalahan bisnis, dan harga / jumlah di frontend tetap divalidasi server.

MVP membutuhkan internet. Belum ada offline sync, multi-cabang, piutang, diskon, batch/kedaluwarsa, resep multi-bahan, biaya produksi, perhitungan HPP/laba, unggah foto, cetak struk, atau sinkronisasi dengan katalog nurasacorner.com. Rancangan data stok dan transaksi tetap dapat diperluas setelah alur usaha divalidasi.

Riwayat stok menampilkan 150 pergerakan terakhir. Daftar penjualan menampilkan 500 transaksi terakhir pada periode terpilih. Ekspor CSV memuat semua transaksi periode itu. Laporan harian dan total memakai seluruh transaksi, bukan hanya batas tampilan.

Satu deployment berarti versi aplikasi, downtime, database, dan backup dipakai bersama. Perubahan kode dan migrasi diuji lokal terlebih dahulu; UMKM testing tidak menggantikan database khusus integration test.
