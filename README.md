# Nunno Shortener

Pemendek tautan pribadi dengan satu akun administrator. Satu binary Go menyajikan redirect, dashboard bahasa Indonesia, API v1 dan aset lokal. SQLite memakai WAL. Alias unik per domain. Misalnya, kedua domain dapat memakai /brownies dengan tujuan dan statistik masing-masing. Tidak ada pendaftaran umum.

## Menjalankan secara lokal

Gunakan Go 1.27.5 atau Docker dengan Compose. Jalankan dari root proyek.

```sh
go build -o nunno .
./nunno init
./nunno
```

`init` membuat `.env` khusus pengembangan, dengan kata sandi awal dan tiga secret acak. Perintah ini menolak menimpa berkas yang sudah ada. Buka [localhost](http://localhost:8080/admin), lihat `ADMIN_USERNAME` dan `ADMIN_INITIAL_PASSWORD` di berkas lokal, lalu ubah kata sandi dan aktifkan 2FA di Keamanan. Hapus nilai kata sandi awal dari lingkungan sesudah akun berhasil dibuat. Jangan gunakan konfigurasi pengembangan untuk server publik.

Di workspace Windows yang sudah disiapkan, `.env` dan database lokal sudah ada. Jalankan di PowerShell.

```powershell
.\nunno.exe
```

Untuk membangun ulang pada komputer ini tanpa instalasi Go global, gunakan `.\.tools\go\bin\go.exe build -o nunno.exe .` setelah menetapkan `$env:GOPATH="$PWD\.tools\gopath"`. Alat, binary, data dan rahasia lokal tidak masuk Git.

Alternatif Docker tanpa Go lokal, untuk checkout baru dengan folder kerja yang dapat ditulis UID 10001.

```sh
docker build -t nunno .
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/work" -w /work nunno init
docker compose up -d --build
docker compose ps
```

Compose memakai volume terpisah dari `data/` lokal. Jalankan satu server pada port tersebut. Untuk produksi gunakan [panduan Coolify](docs/DEPLOYMENT.md) dan [.env.example](.env.example).

## Alur utama

1. Tempel URL di Ringkasan, pilih domain dan tekan Persingkat. Di editor, atur alias, folder, tag, masa aktif, batas klik dan aturan. Salin URL atau unduh QR.
2. Buka Tautan untuk mencari dan mengubah tujuan. Nonaktif berarti arsip. Sampah dapat dipulihkan. Penghapusan permanen memerlukan alias persis dan menghapus riwayat terkait.
3. Buka Analitik untuk membandingkan ID, sumber, kampanye dan varian. Gunakan Aktivitas langsung untuk melihat event baru. Laporan CSV dan PDF mengikuti filter yang sudah diterapkan.
4. UTM & CSV mengelola preset dan impor. Format CSV minimal `alias,dest`, dilanjutkan `title,folder,tags,domain`. Tanpa kolom `domain` impor memakai host APP_BASE_URL. Batas 499 baris data dengan header. Baris sebelum kesalahan tetap disimpan. Ekspor CSV adalah daftar tautan, bukan cadangan lengkap.
5. Integrasi mengelola kunci API dan webhook. Pengaturan menampilkan konfigurasi runtime. Admin juga dapat mengganti identitas merek dan menjalankan pembersihan retensi.

## Struktur dan bukti

| Lokasi | Isi |
|---|---|
| main.go, migrations/ | Startup, konfigurasi dan skema versi 2 |
| links.go, redirect.go | CRUD, cache, pemilihan tujuan dan batas atomik |
| auth.go, actions.go, api.go | Sesi, keamanan dan mutasi |
| events.go, reports.go | Analitik, GeoIP, CSV dan PDF |
| jobs.go, backup.go | Pemeriksaan, webhook, retensi, snapshot dan restore |
| media.go, public.go, ui.go, web/ | QR, unggahan, bio, statistik publik, template, CSS, JS, peta |
| app_test.go, load_test.go, tests/ | Integrasi, konkurensi, benchmark, browser dan container |
| Dockerfile, compose.yaml | Build Linux dan volume lokal |

- [Arsitektur](docs/ARCHITECTURE.md), [konfigurasi](docs/CONFIGURATION.md), [API](docs/API.md), [OpenAPI](docs/openapi.yaml)
- [Keamanan dan hasil audit](docs/SECURITY.md), [privasi](docs/PRIVACY.md), [cadangan](docs/BACKUP-RESTORE.md), [pemecahan masalah](docs/TROUBLESHOOTING.md)
- [Pengujian](docs/TESTING.md), [benchmark](docs/PERFORMANCE.md), [status dan batasan](docs/PROGRESS.md), [checklist](docs/CHECKLIST.md), [perubahan](CHANGELOG.md)

Tidak ada server produksi yang dikonfigurasi dari proyek ini. Lakukan uji staging terhadap proxy, DNS, HTTPS, GeoIP dan pengiriman webhook Anda sebelum memakai data penting.
