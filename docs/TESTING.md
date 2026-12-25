# Pengujian aktual

Dijalankan 25 Desember 2026 dengan database temporer, tanpa data produksi.

| Pengujian | Hasil |
|---|---|
| go test -count=1 -cover ./... pada Windows | Lulus, 65,8% pernyataan sebelum fixture MMDB opsional |
| Pengujian ulang dengan dua fixture MMDB resmi | Lulus, 66,4% pernyataan, 2,911 detik |
| go test -race -count=1 ./... | Lulus, Linux Docker Go 1.27.5, 31,865 detik. Tanpa fixture opsional dan benchmark |
| go vet ./... dan go mod verify | Lulus |
| govulncheck ./... v1.11.0 | Tidak menemukan kerentanan yang diketahui |
| Docker build multi-stage dan Compose config --quiet | Lulus. Image non-root diuji tanpa jaringan eksternal |
| tests/docker.sh | UID 10001, readyz, backup, restart, integritas dan volume lulus |
| Chrome 159, Playwright Core 1.66.1 | Lulus di 1440×960 dan 390×844. Login, buat/edit, klik, statistik, navigasi mobile, halaman admin, aturan, setup TOTP, bio, API key, mode gelap |
| Dekode QR dengan jsQR 1.4.0 | PNG dan SVG dirasterisasi 260×260 oleh Chrome, keduanya berisi URL pendek yang diharapkan |
| Delapan skenario localhost | Lulus, rincian di [PERFORMANCE.md](PERFORMANCE.md) |

Visual diperiksa manual pada tangkapan Ringkasan desktop dan ponsel, login, daftar tautan, filter analitik, editor serta mode gelap ponsel. Perbaikan mencakup kontrol domain dan tampilan aksi di layar kecil. Artefak QA browser disimpan lokal di test-results, diabaikan Git.

Tes Go mencakup CRUD, alias, validasi, cache, jadwal, kedaluwarsa, fallback, 48 permintaan konkurensi untuk masing-masing limit 1 dan 8, password, anti-replay TOTP, kode pemulihan, login, logout, CSRF, hak akses API, varian berbobot, query, GeoIP, antrean, retensi, agregasi, PDF/CSV, share, proxy, SSRF, retry webhook, backup, pemulihan, restart dan integritas. Lihat [app_test.go](../app_test.go).

## Menjalankan ulang

```sh
go test -count=1 -cover ./...
go vet ./...
go mod verify
go test -race -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
docker build -t nunno-qa .
sh tests/docker.sh nunno-qa
```

Untuk race gunakan Linux dengan cgo dan compiler C. Untuk tes GeoIP unduh [GeoIP2-City-Test.mmdb](https://github.com/maxmind/MaxMind-DB/blob/main/test-data/GeoIP2-City-Test.mmdb) dan [GeoLite2-ASN-Test.mmdb](https://github.com/maxmind/MaxMind-DB/blob/main/test-data/GeoLite2-ASN-Test.mmdb) hanya di folder QA dengan nama city-test.mmdb dan asn-test.mmdb. Tetapkan NUNNO_TEST_MMDB ke path folder tersebut sebelum go test. Jangan gunakan fixture sebagai database produksi.

Untuk browser gunakan Node 24, Chrome dan dependensi khusus pengujian di luar image.

```sh
npm install --no-save --package-lock=false playwright-core@1.66.1 jsqr@1.4.0
go build -o nunno .
CHROME=/path/to/chrome JSQR=jsqr node tests/browser.cjs ./nunno
```

Runner menggunakan port 18087 serta folder sementara baru. Untuk lokasi modul khusus, gunakan PLAYWRIGHT_CORE dan JSQR berupa path absolut. Tanpa JSQR, verifikasi dekode QR dilewati. Tidak ada tes terhadap penerima webhook eksternal, TLS/DNS atau proxy produksi, MMDB pelanggan, kamera fisik, ketahanan berhari-hari, kegagalan disk, pemulihan server aktual atau browser selain Chrome. Tidak ada audit aksesibilitas formal maupun pemindaian image OS secara menyeluruh.
