# Status Nunno Shortener

Fase 8, verifikasi lokal dan dokumentasi selesai untuk rilis 0.1.0. Lihat [checklist](CHECKLIST.md), [hasil uji](TESTING.md), [audit](SECURITY.md) dan [pengukuran](PERFORMANCE.md). Tidak ada perubahan pada DNS, server produksi, remote Git atau akun eksternal.

## Riwayat milestone

1. Workspace awal kosong. Inisialisasi Git lokal, Go 1.27.5 di .tools khusus workspace Windows, konfigurasi tervalidasi, template embed, sesi, CSRF, TOTP dan skema awal.
2. Model tautan, indeks alias, CRUD, folder/tag, QR dan cache dilengkapi invalidasi di bawah lock per kelompok alias.
3. Status, waktu, password, konfirmasi sekali pakai, counter atomik, aturan dan pembagian bobot. 303 dipilih untuk akses via POST.
4. Worker analitik, agregat harian, laporan, grafik, MMDB, deteksi sumber dan anomali. Migrasi 002 menambah indeks parsial untuk pengunjung baru. Perubahan skema berikutnya gunakan migrasi 003, perbarui versi startup dan verifikasi restore.
5. Bio, metadata pratinjau, share, REST, webhook dan monitor HEAD. Antarmuka admin, editor aturan dan pembuat kampanye.
6. Pembatasan, audit, 2FA, branding, backup dan pemulihan offline. Host dan retensi diatur lewat environment. Tidak ada layanan penyimpanan eksternal.
7. Docker multi-stage dan Compose satu volume. Build, UID, restart, readiness dan backup diverifikasi di WSL Debian.
8. Perbaikan startup template, Origin POST, layout ponsel, pembatasan laporan, pembaruan aturan blokir, parsing form, pencatatan kunjungan baru dan validasi QR. Pengujian Go, Chrome, race, dependency dan benchmark aktual dicatat. Checkpoint lokal awal 3fddeda dan commit lanjutan pada branch main.

## Catatan untuk melanjutkan

- Sumber utama di root Go, web/, migrations/, tests/ dan docs/. DB lokal development sudah dimigrasikan ke versi 2. .env, data/, .tools/, binary, hasil screenshot dan arsip di luar Git. Baca README sebelum memakai salinan baru.
- Tidak ada pekerjaan implementasi yang sengaja ditunda untuk tombol yang tampil. Batasan yang diketahui meliputi periode berbasis offset awal, heuristik perangkat, cakupan representasi peta, laporan agregat berbatas, PDF dengan font Latin dasar, pemeriksaan HEAD tujuan utama saja, bulk parsial, kehilangan event saat crash atau antrean penuh, dan p99 yang lebih tinggi ketika laporan aktif. Backup ZIP memerlukan enkripsi off-site tersendiri.
- Tes terakhir mencakup `go test -count=1 -cover ./...` dengan NUNNO_TEST_MMDB, `go vet ./...`, `govulncheck ./...`, `node tests/browser.cjs nunno.exe` dengan JSQR, Docker Linux race dan TestLoad. Bukti pengukuran ada di benchmark.txt.
- Tindakan lanjutan bila mendapat izin deployment terpisah adalah menyiapkan resource staging satu replika dengan volume kosong, secret produksi yang baru, proxy terverifikasi dan dua host. Pasang MMDB berlisensi, uji penerima webhook milik pengguna, uji pemulihan ke volume baru, lalu ukur beban lebih panjang. Ikuti DEPLOYMENT.md. Jangan memakai .env development di server.
- Saat melanjutkan di workspace ini, mulai dengan `git status --short --branch`, `git log -2 --oneline` dan `go test ./...`. Jangan inisialisasi ulang data atau menimpa secret.
