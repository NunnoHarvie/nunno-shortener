# Konfigurasi

Gunakan [.env.example](../.env.example) sebagai daftar lengkap. Proses membaca `.env` dari direktori aktif bila ada. Variabel lingkungan proses lebih diutamakan. Format parser lokal satu KEY=value per baris tanpa ekspansi shell. Di Coolify isikan variabel runtime langsung. Restart untuk menerapkan perubahan.

| Variabel | Penggunaan |
|---|---|
| APP_ENV, APP_NAME | production secara bawaan. HTTP hanya pada development. Nama tersimpan di branding dapat menimpa APP_NAME. |
| APP_PORT, APP_BASE_URL | Port 8080, URL utama HTTPS tanpa path. |
| APP_ALLOWED_HOSTS, ADMIN_HOST | Daftar host persis dipisahkan koma, termasuk port nonstandar. Admin default host utama. Jangan sertakan skema. |
| DATABASE_PATH | /data/nunno.db di Docker. Di luar Docker default data/nunno.db. Folder induk juga menyimpan uploads, geoip dan backups. |
| APP_TIMEZONE | Asia/Jakarta. Gunakan nama IANA. |
| ADMIN_USERNAME, ADMIN_INITIAL_PASSWORD | Khusus inisialisasi DB kosong, password 12–72 byte. Setelah itu gunakan Keamanan. |
| SESSION_SECRET, ENCRYPTION_KEY, ANALYTICS_HASH_SECRET | Tiga nilai acak berbeda minimal 32 byte. Gunakan tiga hasil terpisah dari `openssl rand -hex 32`. Simpan di pengelola rahasia. ENCRYPTION_KEY diperlukan untuk TOTP, webhook dan restore. |
| TRUSTED_PROXY_CIDRS | Default kosong. IPv4/IPv6 dipisah koma. Hindari rentang terlalu luas. |
| ANALYTICS_ENABLED, ANALYTICS_RETENTION_DAYS, AUDIT_RETENTION_DAYS | Default true, 90 hari, 180 hari. Retensi event tidak menghapus counter kumulatif. |
| GEOIP_CITY_DB_PATH, GEOIP_ASN_DB_PATH | Berkas MMDB opsional. Path default relatif ke folder database, geoip/City.mmdb dan geoip/ASN.mmdb. |
| HEALTH_ENABLED, HEALTH_INTERVAL_MIN | true, 60. Matikan pemeriksaan otomatis bila tujuan memiliki efek samping terhadap HEAD. Pemeriksaan manual tetap tersedia. |
| BACKUP_ENABLED, BACKUP_INTERVAL_HOURS, BACKUP_RETENTION_DAYS | true, 24, 7. Snapshot pertama dipicu saat pemeriksaan jadwal pertama jika belum ada. |
| ALIAS_LENGTH, CACHE_SIZE, QUEUE_SIZE | 7 (maksimum 64), 4096 (maksimum 100000), 4096 (maksimum 32768). |
| SESSION_HOURS, OUTBOUND_TIMEOUT_SEC | 12 jam (maksimum 720), 8 detik (maksimum 60). |
| ANOMALY_THRESHOLD, CLICK_MILESTONE | 100 event per menit, pemberitahuan setiap kelipatan 1000 klik. Sinyal tambahan untuk pengulangan, bot, kegagalan webhook dan antrean 75%. |
| READ_TIMEOUT_SEC, WRITE_TIMEOUT_SEC, IDLE_TIMEOUT_SEC | 15, 30, 60 detik. Header 5 detik. |
| BLOCKED_DOMAINS | Nama domain ASCII dipisahkan koma, tanpa wildcard. Subdomain juga diblokir. Untuk mengubah kebijakan, edit variabel dan restart. |
| LOG_LEVEL, MAINTENANCE | debug, info, warn atau error. Mode pemeliharaan default false. Jika true permintaan aplikasi mendapat 503. Proses latar tetap berjalan. |
| GOMEMLIMIT | Target lunak heap Go pada Docker 320MiB. Sesuaikan dengan batas cgroup dan kebutuhan GeoIP. |

## GeoIP

Aktifkan `GEOIP_DBIP_LITE=true` untuk memakai [DB-IP City Lite](https://db-ip.com/db/download/ip-to-city-lite) dan [ASN Lite](https://db-ip.com/db/download/ip-to-asn-lite) dengan lisensi [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Nunno mengunduh rilis bulanan melalui HTTPS ke folder `geoip` pada volume data. Mode ini memakai file terpisah dan mengabaikan kedua path MMDB manual. Aplikasi memeriksa file saat mulai dan setiap 12 jam, memvalidasi database baru sebelum mengganti yang lama, dan melakukan pencarian IP secara lokal. Jika unduhan pertama gagal, lokasi tetap Unknown sampai unduhan berhasil. Pertahankan atribusi DB-IP pada hasil yang dibagikan. Periksa tanggal data pada halaman Sistem.

## Proxy Coolify

Pada jaringan Docker IPv4 dengan [proxy bawaan Coolify](https://coolify.io/docs/core/networking/proxy/overview), aktifkan `TRUSTED_COOLIFY_PROXY=true` dan biarkan `TRUSTED_PROXY_CIDRS` kosong. Nunno memeriksa DNS internal `coolify-proxy.` saat mulai dan setiap menit. Hanya satu alamat IPv4 privat yang diterima. Jika DNS gagal atau ambigu, kepercayaan otomatis dicabut. CIDR manual tetap berlaku jika diisi. Pastikan hanya administrator tepercaya yang bisa mengatur alias Docker pada jaringan tersebut. Proxy harus menambahkan IP koneksi sebenarnya pada ujung kanan X-Forwarded-For. Periksa status proxy melalui halaman Sistem dari koneksi publik.

## GeoIP manual

Untuk instalasi manual, daftar di [portal resmi MaxMind](https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/), terima lisensi yang sesuai, buat kunci unduhan dan ambil GeoLite2 City dan ASN format MMDB. Jangan masukkan kunci atau file berlisensi ke Git atau image. Ekstrak, periksa integritas, tempatkan berkas baru pada volume dengan nama sementara, hak baca UID 10001, lalu ganti nama secara atomik dan restart. Lihat metadata di Pengaturan. Patuhi masa pembaruan dan penghapusan versi lama sesuai lisensi. Otomasi unduhan dapat dilakukan di host lewat [GeoIP Update](https://dev.maxmind.com/geoip/updating-databases/). Dalam mode manual, aplikasi tidak mengunduh database. Tanpa database, aplikasi tetap berfungsi dengan lokasi Unknown. ISP hanya muncul bila disediakan dataset.
