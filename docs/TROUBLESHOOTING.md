# Diagnosis

| Gejala | Tindakan |
|---|---|
| Startup menolak konfigurasi | Pastikan URL produksi HTTPS, kedua host persis tanpa skema, port valid, secret berbeda dan DB kosong memiliki admin awal. Periksa hak tulis /data untuk 10001. |
| 400 atau 403 | Cocokkan Host dengan APP_ALLOWED_HOSTS, akses /admin dan /api/v1 pada ADMIN_HOST. Proxy harus mempertahankan Host dan skema eksternal. Muat ulang setelah perubahan sesi. |
| 429 untuk semua pengguna | Periksa CIDR proxy dan X-Forwarded-For. Tanpa proxy tepercaya semua pengguna terlihat berasal dari IP proxy. Tunggu satu menit. |
| Login berulang | Periksa cookie Secure, HTTPS dan waktu TOTP. Kode yang sudah dipakai tidak berlaku lagi. Gunakan kode pemulihan bila perlu. |
| 502 atau sertifikat tidak terbit | Periksa port aplikasi dan proxy, status readyz, DNS A/AAAA serta akses inbound 80/443. Gunakan panduan resmi di DEPLOYMENT.md. |
| SQLite terkunci atau data kosong | Periksa nama volume, siapa yang menulis, ruang disk dan versi migrasi. Hentikan replika ganda. Jangan hapus WAL saat database terbuka. |
| Klik belum muncul | Tunggu batch dan muat ulang. Periksa filter waktu, ANALYTICS_ENABLED, worker dan dropped events. HEAD dan konfirmasi awal tidak menambah klik. |
| Lokasi Unknown | Pastikan file MMDB valid, dapat dibaca dan direstart setelah pembaruan. IP lokal biasanya tidak tersedia dalam GeoIP. |
| Tujuan terlihat Broken | HEAD bisa ditolak walaupun GET bekerja. Periksa riwayat, jeda, timeout, DNS dan kebijakan egress. Status 3xx hanya menyatakan redirect pertama. |
| Redirect lama | 301/308 mungkin tersimpan di klien atau CDN. Periksa URL dengan request baru tanpa mengikuti redirect. Pastikan tidak ada proses lama. |
| QR sukar dibaca | Gunakan warna gelap di atas latar terang, tingkatkan ukuran, simpan quiet zone dan uji tanpa logo. |
| Webhook gagal | Periksa scope event, status aktif, port, TLS dan jam server. Hitung HMAC dari byte asli. Setelah lima percobaan pengiriman berhenti. |
| Ekspor lambat | Batasi tanggal atau tautan. Periksa uptime, heap, RSS, CPU dan panjang antrean. Filter per jam maksimal 2.000 titik. |
| Backup gagal | Pastikan ruang untuk snapshot dan ZIP, cek hak tulis, jalankan check. Pulihkan ke volume bersih bila DB sumber rusak. |

Log aplikasi berupa JSON. Jangan menyalin isi .env, query sensitif, QR setup, signing secret atau token ke tiket dukungan.
