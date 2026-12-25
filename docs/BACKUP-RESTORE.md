# Backup dan restore

Di Cadangan tekan Buat cadangan atau jalankan `nunno backup`. Aktifkan BACKUP_ENABLED untuk jadwal. Periksa riwayat dan unduh arsip. Notifikasi backup.completed dan backup.failed dapat dipilih di Integrasi. Kegagalan karena disk penuh dapat sekaligus mencegah penulisan log atau notifikasi, sehingga pemantauan disk dari luar tetap diperlukan.

Snapshot konsisten menggunakan VACUUM INTO diikuti integrity_check, lalu ZIP berisi nunno.db, uploads dan tanda tangan HMAC. Arsip dipublikasikan setelah selesai. Foto diunggah dengan nama acak dan tidak ditimpa ketika branding diganti. File yang tidak lagi dirujuk mungkin ikut tersimpan. Sediakan ruang untuk snapshot, arsip, WAL, serta salinan pengaman. `nunno check` memeriksa SQLite dan versi skema. Jangan menyalin hanya .db yang aktif.

**ZIP tidak dienkripsi.** Simpan terenkripsi di lokasi lain beserta konfigurasi dan secret terpisah. Backup di disk yang sama tidak melindungi dari kehilangan disk. GeoIP tidak disertakan, unduh ulang versi berlisensi terbaru. Retensi menghapus arsip lama yang terdaftar ketika backup baru berhasil. Event dalam antrean dan sesi aktif bukan jaminan bagian snapshot.

## Pemulihan terkontrol

1. Uji lebih dulu dengan salinan volume terpisah. Pastikan sumber ZIP tepercaya dan ENCRYPTION_KEY sama. Arsip dari sumber tak dikenal dapat menghabiskan ruang saat diekstrak.
2. Hentikan seluruh server aplikasi, worker dan mekanisme restart otomatis. Mode MAINTENANCE saja tidak menghentikan worker. Simpan salinan eksternal volume awal dan letakkan ZIP di volume. Bila memakai backup lama, simpan salinan di luar folder yang tunduk retensi.
3. Untuk Compose, dari direktori dengan konfigurasi dan image yang sesuai, ganti FILE.zip dengan nama yang tepat.

```sh
docker compose stop nunno
docker compose run --rm --no-deps nunno restore /data/backups/FILE.zip --offline-confirm
docker compose run --rm --no-deps nunno check
docker compose up -d nunno
```

4. Pada Coolify, hentikan resource dan gunakan container pemeliharaan satu kali dengan image, environment dan volume yang sama, tanpa memulai server HTTP. Entrypoint sudah `nunno`, berikan argumen `restore /data/backups/FILE.zip --offline-confirm`. Untuk binary langsung gunakan `./nunno restore /path/FILE.zip --offline-confirm`.
5. CLI memeriksa nama anggota, checksum bertanda tangan, integritas SQLite dan versi skema di direktori sementara. Bila DB aktif di disk masih dapat dibuka, CLI membuat snapshot pengaman, memeriksa sidecar WAL/SHM setelah koneksi ditutup, memulihkan gambar lalu mengganti DB. Jika DB lama rusak dan backup pengaman gagal, gunakan volume kosong dengan salinan ZIP dan konfigurasi asli. Jangan paksa penghapusan sidecar.
6. Setelah restore, sesi dan pengiriman tertunda dibatalkan. Periksa log audit, status kesehatan, login, 2FA, gambar dan alias. API key, kode pemulihan, share, serta batas sekali pakai kembali ke waktu snapshot. Cabut atau putar ulang akses yang tidak lagi sah. Verifikasi salinan pengaman sebelum menghapus sumber lama.

Jadwalkan latihan restore berkala. CLI mempercayai operator yang punya akses volume dan environment. Konfirmasi offline adalah kontrak operasional, bukan kunci eksklusif lintas host.
