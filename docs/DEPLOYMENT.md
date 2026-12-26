# Deployment Coolify dengan dua domain

Panduan ini menggunakan build Dockerfile dan satu volume. Rujukan resmi Coolify untuk [Dockerfile](https://coolify.io/docs/applications/builds/dockerfile), [domain dan TLS](https://coolify.io/docs/core/networking/domains) serta [penyimpanan persisten](https://coolify.io/docs/applications/configuration/persistent-storage). Nama kolom dapat berbeda antarversi. Belum ada perubahan server atau DNS dari workspace ini.

## Persiapan

1. Sediakan server Coolify dan akses Git. Buat project serta environment staging terlebih dahulu. Untuk produksi gunakan environment terpisah, rahasia terpisah dan volume terpisah. Jangan memasukkan `.env`, arsip, data SQLite atau MMDB ke repository.
2. Tambahkan resource Application dari Git. Hubungkan sumber privat melalui penyedia Git atau deploy key, pilih branch dan root proyek. Pilih build pack Dockerfile dan path `/Dockerfile`. Opsi Compose lokal memetakan port ke loopback dan membaca .env, sehingga panduan ini menggunakan Dockerfile untuk proxy Coolify.
3. Set Ports Exposes ke 8080. Aplikasi mendengarkan 0.0.0.0. Jangan publikasikan port 8080 di firewall. Gunakan satu replika dan strategi berhenti sebelum ganti container agar tidak ada dua penulis. Sediakan jeda shutdown minimal 45 detik. Build Go dapat memerlukan RAM lebih besar daripada runtime, gunakan build server bila perlu.
4. Tambahkan Persistent Storage berupa named volume misalnya `nunno-data` di `/data`. Pastikan UID/GID 10001 dapat menulis. Untuk bind mount, siapkan direktori khusus dengan pemilik tersebut. Gunakan disk lokal yang mendukung locking SQLite. Pertahankan identitas volume saat redeploy.
5. Isi variabel runtime dari [konfigurasi](CONFIGURATION.md). Jangan jadikan rahasia build argument. Minimal gunakan konfigurasi berikut, kemudian tambahkan nama admin, password awal yang kuat, SESSION_SECRET, ENCRYPTION_KEY dan ANALYTICS_HASH_SECRET masing-masing unik.

```dotenv
APP_ENV=production
APP_PORT=8080
APP_BASE_URL=https://s.nno.my.id
ADMIN_HOST=s.nno.my.id
APP_ALLOWED_HOSTS=s.nno.my.id,s.nunno.my.id
APP_TIMEZONE=Asia/Jakarta
DATABASE_PATH=/data/nunno.db
BACKUP_ENABLED=true
```

## DNS, proxy dan peluncuran

6. Di masing-masing zona DNS arahkan record A untuk `s` ke IP publik server. Alternatifnya gunakan CNAME menuju hostname server yang sudah memiliki A. Jangan gabungkan A dan CNAME pada nama yang sama. Gunakan AAAA hanya jika IPv6 benar-benar berfungsi. Periksa resolusi dari luar server.
7. Tambahkan `https://s.nno.my.id` dan `https://s.nunno.my.id` sebagai dua domain pada aplikasi yang sama. Targetkan port internal 8080. Hindari redirect antardomain supaya statistik domain tetap terpisah. Pastikan TCP 80 dan 443 mencapai proxy Coolify. Pilih HTTPS agar proxy mengurus sertifikat dan periksa kedua sertifikat setelah deploy.
8. Atur `TRUSTED_PROXY_CIDRS` hanya untuk IP proxy yang benar-benar terhubung ke container. Identifikasi dari jaringan resource dan konfigurasi proxy Anda. Utamakan alamat tetap /32 atau /128. Pastikan proxy mengendalikan Host dan menambahkan IP koneksi nyata ke X-Forwarded-For. Jika memakai CDN, validasi rantai pada proxy sebelum memberi kepercayaan tambahan. Tanpa pengaturan ini IP proxy dipakai untuk pembatasan dan analitik.
9. Deploy. Image memiliki HEALTHCHECK lokal GET `/readyz`. Jika memasang check di Coolify gunakan path yang sama, HTTP internal, port 8080. Periksa log JSON dan status. `/healthz` menyatakan proses hidup. `/readyz` memeriksa akses database dan maintenance. Tidak ada informasi internal pada responsnya.
10. Buka `https://s.nno.my.id/admin` dan masuk. Ganti password, hapus password awal dari environment setelah inisialisasi, aktifkan 2FA, simpan kode pemulihan offline. Akses admin dan API di domain sekunder harus memberi 403. Buat alias uji yang sama pada masing-masing domain dengan tujuan berbeda. Pastikan GET ke setiap domain menghasilkan Location yang sesuai.

```sh
curl -sS -D - -o /dev/null https://s.nno.my.id/alias-uji
curl -sS -D - -o /dev/null https://s.nunno.my.id/alias-uji
```

11. Pasang GeoIP bila tersedia. Periksa halaman Status sistem, aktivitas dan perbandingan domain. Uji webhook dengan endpoint milik sendiri, lalu uji backup manual, unduh ke luar server dan lakukan simulasi restore di lingkungan terpisah.
12. Untuk redeploy buat snapshot terlebih dahulu. Pertahankan secret, volume dan host. Hentikan replika lama, luncurkan versi baru, cek migrasi, redirect, login dan backup. Untuk rollback yang melibatkan perubahan skema, pulihkan snapshot pra-upgrade beserta image dan kunci yang cocok. Ikuti [restore](BACKUP-RESTORE.md) dan [diagnosis](TROUBLESHOOTING.md).
