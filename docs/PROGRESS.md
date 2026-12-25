# Pelaksanaan Nunno Shortener
Fase 1 berjalan. Workspace awal kosong, Git lokal baru. Desain satu proses net/http, SQLite WAL, templates embed, cache immutable dengan kunci per alias, penulis analitik batch terpisah dan pekerja jaringan terbatas. Migrasi awal di migrations/. Uji belum berjalan. Berikutnya skema, autentikasi dan alur redirect. Lihat CHECKLIST.md untuk cakupan seluruh permintaan.
Fase 1 • Migrasi v1, konfigurasi, sesi server, TOTP, audit dan CSRF ditulis. Integrasi halaman menunggu fase UI. Fase 2 • model dan cache sedang dikerjakan.
Fase 2–3 • Model link, validasi, lookup prepared, invalidasi, aturan, varian, waktu, limit SQL dan konfirmasi POST tersedia. Menunggu integrasi API/UI, QR dan tes konkurensi. Berikutnya pengolahan analitik.
Fase 4–6 • Event batch dan laporan SQL, geolokasi opsional, monitor HEAD, pengiriman webhook, retensi, backup VACUUM INTO dan restore offline ditulis. Belum diuji. Berikutnya QR, API dan antarmuka.
Fase 7 • Dockerfile non-root dan Compose satu volume ditulis. Fase 8 • startup, SQLite check dan browser QA awal 1440/390 berhasil setelah perbaikan Referrer-Policy. Berikutnya tes integrasi, race, benchmark dan audit.
