# Pengukuran kinerja lokal

Pengujian 25 Desember 2026, Intel Core i5-13420H, Windows dengan WSL2 Debian kernel 6.6.87.2, Docker Engine 29.9.3, Linux amd64, Go 1.27.5. Binary uji CGO_ENABLED=0. Batas container 1 CPU, 512 MiB, GOMEMLIMIT=320MiB. Server net/http nyata via httptest.NewServer dan client keep-alive di proses yang sama. Tidak ada internet, TLS, Coolify, browser, resolusi domain tujuan atau MMDB dalam benchmark. Setiap percobaan mengakses satu alias. Handler diperiksa mengembalikan 302 tanpa mengikuti Location.

[Hasil mentah](benchmark.txt). C adalah koneksi pekerja bersamaan. Waktu latensi dalam milidetik. Durasi sekitar tiga detik tiap skenario. Semua menghasilkan **0 error HTTP dan 0 event yang tercatat terbuang**. Empat skenario memang mematikan analitik untuk mengisolasi biaya. Tes terpisah TestWorkerReportingPrivacyAndSaturation memaksa antrean penuh dan mengonfirmasi kehilangan dua dari tiga event tanpa memblokir redirect.

| Skenario | C | Request | RPS | Rata-rata | p50 | p95 | p99 | Maks |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Lookup SQLite tanpa cache | 1 | 29.787 | 9.928,9 | 0,099 | 0,069 | 0,219 | 0,336 | 20,551 |
| Cache | 1 | 56.306 | 18.768,6 | 0,052 | 0,030 | 0,104 | 0,203 | 23,471 |
| Cache dan analitik | 1 | 47.872 | 15.956,5 | 0,061 | 0,022 | 0,105 | 0,232 | 46,485 |
| Cache paralel | 16 | 96.118 | 32.038,1 | 0,498 | 0,202 | 0,679 | 1,391 | 55,825 |
| Aturan perangkat | 1 | 46.854 | 15.618,0 | 0,063 | 0,041 | 0,114 | 0,209 | 22,721 |
| Analitik dan laporan Ringkasan | 16 | 40.559 | 13.518,9 | 1,182 | 0,333 | 2,172 | 48,846 | 75,862 |
| Semua worker aktif | 16 | 55.595 | 18.408,3 | 0,867 | 0,258 | 1,968 | 8,491 | 63,832 |
| Database terisi dan analitik | 16 | 57.699 | 19.226,1 | 0,831 | 0,264 | 1,975 | 5,690 | 67,702 |

| Skenario | CPU cgroup % | Puncak sampel heap Go MiB | Pertambahan DB + WAL + SHM KiB |
|---|---:|---:|---:|
| Tanpa cache | 100,6 | 6,6 | 0 |
| Cache | 100,4 | 6,9 | 0 |
| Analitik | 99,6 | 8,3 | 19.751 |
| Paralel | 100,4 | 8,2 | 0 |
| Aturan | 100,6 | 7,0 | 0 |
| Dashboard | 101,5 | 8,8 | 13.236 |
| Worker | 99,7 | 9,0 | 22.191 |
| DB terisi | 101,3 | 8,3 | 18.528 |

CPU mencakup pembangkit beban. Kuota cgroup dan sampling singkat dapat menghasilkan angka sedikit di atas 100%. Heap disampel setiap 50 ms, tidak mencakup seluruh RSS, page cache atau mmap. Pertumbuhan disk diukur sesudah antrean dikuras. WAL dapat dipakai kembali. Angka ini bukan biaya tetap per klik. Uji restart image terpisah dengan docker stats melaporkan sekitar 3,9 MiB memori container sesaat setelah startup tanpa trafik. Sediakan 512 MiB sebagai anggaran awal dan monitor RSS, disk, latensi serta dropped events. Cadangan penuh membutuhkan ruang tambahan seukuran data aktif beserta arsip dan salinan pengaman.

Dua skenario terakhir yang memakai dataset besar adalah dashboard dan DB terisi. Masing-masing memulai dengan 10.001 tautan dan 100.000 event sintetis di DB sementara. Dashboard menghitung laporan Ringkasan berulang, jeda 100 ms antarperhitungan. Ini menguji kontensi kueri, tanpa rendering browser. Skenario worker mengaktifkan semua goroutine tetapi tidak menjadwalkan backup, panggilan jaringan atau webhook eksternal dalam tiga detik. Cache panas menghindari baca DB meski database besar. Beban cache miss acak, QR besar, password dan limit atomik akan berbeda.

**Interpretasi.** Cache memberi kenaikan nyata pada tes satu koneksi. Titik lemah yang terlihat ialah latensi p99 ketika kueri laporan berat aktif. Batasi rentang, hindari beberapa ekspor saat puncak, dan uji ulang dengan pola trafik serta penyimpanan VPS sendiri. Pengukuran singkat ini tidak menjamin throughput berkelanjutan.

## Reproduksi

Dari checkout bersih dengan Docker Linux, gunakan perintah berikut. Kompilasi tidak dibatasi oleh kuota pengujian. Tidak ada volume data produksi yang dipakai.

```sh
docker run --rm -v "$PWD:/src:ro" -v nunno-qa-bin:/out -w /src \
  golang:1.27.5-bookworm sh -c 'CGO_ENABLED=0 go test -c -o /out/qa'
docker run --rm --cpus=1 -m 512m -e GOMEMLIMIT=320MiB -e NUNNO_LOAD=1 \
  -v nunno-qa-bin:/out:ro golang:1.27.5-bookworm /out/qa -test.run TestLoad -test.v
```

Untuk tes lokal tanpa kuota jalankan `NUNNO_LOAD=1 go test -run TestLoad -count=1 -v`. Metrik CPU memerlukan Linux cgroup v2. Tidak ada benchmark internet atau server produksi.
