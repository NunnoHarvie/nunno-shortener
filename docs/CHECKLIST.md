# Cakupan master prompt

Nomor merujuk ke bagian permintaan. Tanda [x] berarti implementasi inti tersedia. Tanda [ ] berarti ada bagian yang masih terbatas atau memerlukan lingkungan lain. Hasil pengujian terpisah di [TESTING.md](TESTING.md). Pilihan opsional yang sengaja tidak dipasang disebutkan secara eksplisit.

- [x] 1. Aplikasi privat satu admin, tanpa registrasi atau billing.
- [x] 2. Go net/http, SQLite WAL, HTML SSR, CSS dan JS lokal, SVG, MMDB opsional, bcrypt, TOTP, goroutine dan Docker.
- [x] 3. Domain primer dan sekunder, host admin, pilihan pembuatan, penyalinan dan QR, statistik per host. Pengaturan domain hanya melalui environment.
- [x] 4. CRUD, sampah, restore, konfirmasi hapus permanen, aktif/arsip, duplikat, alias, judul, deskripsi, catatan, tag, folder, favorit, pencarian, filter, urutan, halaman, aksi massal, CSV, copy, edit cepat, timestamp dan statistik. Arsip menggunakan status nonaktif. Impor bertahap.
- [x] 5. 302 default, 301/307/308 dengan peringatan, cache bounded, prepared lookup, invalidasi, antrean, batch, shutdown, timeout dan metrik kehilangan.
- [x] 6. Password dan izin sementara, jadwal, batas SQL atomik, konfirmasi sekali pakai, preset menit, durasi khusus, fallback dan penerusan query.
- [x] 7. Aturan negara, wilayah, perangkat, OS, browser, bahasa, aplikasi, sumber, UTM, waktu, hari, tanggal, domain dan query. AND/OR, prioritas, editor urutan, simulasi, nonaktif dan statistik.
- [x] 8. Pembagian berbobot, sticky, varian nonaktif, periode dan perbandingan klik. Tanpa conversion tracking.
- [x] 9. Monitor HEAD, status, riwayat, manual, interval, tiga kegagalan, fallback dan validasi alamat. Rantai 3xx tidak diikuti.
- [x] 10. QR dinamis lokal PNG/SVG, ukuran, warna, level, overlay logo merek, preview dan domain. Verifikasi dekode dasar, bukan jaminan kamera fisik.
- [x] 11. Analitik global dan per tautan, estimasi unik, baru dan berulang, klasifikasi, waktu, periode, domain, tujuan per hostname, rule dan varian. Klik berarti redirect yang tercatat.
- [x] 12. City dan ASN MMDB, metadata, Unknown, pemasangan dan pembaruan manual. GeoIP produksi memerlukan database berlisensi. Pembaruan otomatis eksternal opsional.
- [x] 13. Perangkat, OS, browser, versi, bahasa, model, vendor dan arsitektur berdasarkan sinyal yang tersedia.
- [x] 14. Klasifikasi sumber dengan Referer, UTM dan UA. Deteksi aplikasi dan mesin pencari bersifat heuristik.
- [x] 15. Enam parameter UTM, preset, salin, persingkat, filter, perbandingan dan CSV.
- [x] 16. Aktivitas langsung 40 event, polling saat terlihat, tanpa klaim jumlah pengguna online.
- [x] 17. Grafik klik dan estimasi unik, batang distribusi, peta SVG interaktif, heatmap, perbandingan periode dan link.
- [x] 18. Sinyal lonjakan, pengulangan, bot, webhook dan backlog dengan ambang sederhana, audit dan notifikasi.
- [x] 19. Metadata OG/X untuk crawler yang dikenali, unggahan dan simulator dasar. Cache platform eksternal tidak dikendalikan.
- [x] 20. Banyak bio, profil, gambar, deskripsi, tombol sosial/tautan berurutan, warna latar, aksen, tema, publikasi dan statistik. Urutan mengikuti baris input.
- [x] 21. Statistik publik default nonaktif dengan token hash, revoke, tanggal, expiry, password, rate limit dan agregat terbatas.
- [x] 22. API v1 CRUD, status, aturan, analitik, QR, impor dan ekspor, scope, expiry, revoke, pagination, OpenAPI dan contoh.
- [x] 23. Event webhook, HMAC, timestamp, ID, log, tes manual, retry terbatas dan antrean. Pengiriman ke penerima eksternal belum diuji.
- [x] 24. Login, logout, sesi server, daftar dan revoke, ganti password, bootstrap, pemulihan CLI dan riwayat login.
- [x] 25. TOTP QR dan kunci manual, verifikasi, replay protection, recovery hash sekali pakai, regenerasi, disable dengan autentikasi ulang.
- [x] 26. Host, CSRF, CSP, HSTS, escaping, SQL parameter, cookies, rate limit, file dan body, SSRF, blocklist dan trusted proxy. Lihat batas audit.
- [x] 27. Pseudonim HMAC, retensi, pembersihan, halaman privasi, pilihan mematikan analitik.
- [x] 28. Audit aksi, waktu, aktor, hasil, pencarian, filter, halaman dan retensi.
- [x] 29. Migrasi v1–v2, transaksi, foreign keys, indeks, integritas, WAL, UTC dan zona tampilan.
- [x] 30. Backup manual dan terjadwal, validasi, riwayat, unduh, retensi, notifikasi, restore CLI offline dan snapshot pengaman.
- [x] 31. Metrik aplikasi, resource, worker, antrean, GeoIP, backup, readiness dan JSON log. Prometheus opsional tidak dipasang.
- [x] 32. Nama, warna, favicon, logo, judul dan gambar default. Tersimpan per volume.
- [x] 33. Halaman error bermerek, status link, verifikasi akses dan maintenance untuk rute aplikasi. Error protokol sebelum handler mengikuti net/http.
- [x] 34. Sidebar, navigasi ponsel, tema, label, feedback, konfirmasi, validasi dan inspeksi visual Chrome.
- [x] 35. Kelompok halaman ringkasan, tautan, analitik, alat, integrasi, sistem dan keamanan. Halaman terkait digabung dengan tab atau filter.
- [x] 36. CSV agregat dan PDF ringan bermerek dengan periode, waktu, ringkasan, grafik dan tabel. Font PDF bawaan memiliki keterbatasan Unicode.
- [x] 37. .env.example, validasi konfigurasi, secret wajib dan bootstrap lokal terpisah.
- [x] 38. Dockerfile multi-stage, Compose, volume, non-root, check, migrasi dan restart container lokal.
- [x] 39. Panduan Coolify dua domain memakai rujukan resmi. Tidak ada deployment, akses server produksi atau perubahan DNS.
- [x] 40. Optimasi cache, event, batas worker, aset, pemuatan data peta dan laporan. Kompresi HTTP dapat ditangani proxy.
- [x] 41. Tes Go, HTTP, database, autentikasi, race, browser, Docker, MMDB dan dekode QR. Batas verifikasi di TESTING.md.
- [x] 42. Delapan benchmark HTTP lokal berkuota, CPU, heap, distribusi latensi, error, pertumbuhan DB dan event hilang.
- [x] 43. README, panduan, OpenAPI, changelog, hasil audit, hasil pengujian dan benchmark.
- [x] 44. Fase fondasi hingga QA dicatat di PROGRESS.md.
- [x] 45. Status, keputusan, langkah lanjutan dan checkpoint Git lokal, tanpa push.
- [x] 46. Analitik produksi berasal dari event, fixture terpisah dan tindakan produksi dikecualikan.
- [x] 47. Source, executable lokal, dokumentasi, batasan, petunjuk lokal dan deployment tersedia.

## Verifikasi eksternal yang belum dilakukan

- [ ] Staging pada host Coolify pengguna, termasuk DNS, TLS, proxy, storage, restore lintas server dan kapasitas jangka panjang.
- [ ] Penerima webhook HTTPS milik pengguna, database GeoIP produksi, pemindai fisik, cache platform sosial serta pengujian browser lintas perangkat nyata.
- [ ] Audit independen, pengujian kegagalan disk dan penilaian aksesibilitas formal.
