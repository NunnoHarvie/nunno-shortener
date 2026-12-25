# Keamanan dan hasil peninjauan

Peninjauan kode serta tes lokal, bukan sertifikasi atau pentest independen. Lingkup meliputi jalur HTTP, otorisasi, privasi, penyimpanan, operasi dan dependensi Go. Pengerasan jaringan, sertifikat, DNS dan kredensial server pengguna berada di luar pengujian.

| Area | Kontrol dan bukti |
|---|---|
| Akun | Tanpa pendaftaran. bcrypt cost 11. Rotasi session setelah autentikasi dan perubahan kredensial. Hash token di DB, cookie HttpOnly, SameSite=Lax, Secure dan awalan __Host- pada HTTPS. Login dibatasi 8/IP/menit dan 60 total per menit. |
| 2FA | TOTP enam digit per 30 detik dengan toleransi satu langkah. Langkah yang sudah dipakai ditolak secara atomik. Setup dan disable meminta password. AES-GCM untuk secret. Delapan kode pemulihan acak di-hash dan dihapus saat digunakan. |
| Browser | Validasi host persis, admin di satu host, CSRF bertanda tangan terikat sesi, pengecekan Origin bila ada, html/template, CSP, HSTS saat HTTPS, nosniff, penolakan frame dan Referrer-Policy same-origin. Form admin dibatasi ke origin yang sama. |
| API dan data | Bearer acak hashed, scope, batas per IP/kunci, expiry, revoke. Query SQL memakai parameter dan whitelist untuk kolom dinamis. Ekspor mengawali nilai berisiko formula dengan apostrof. |
| Redirect | HTTP(S), tanpa userinfo, penolakan host milik shortener dan domain diblokir. Validasi ulang tujuan pada cache miss. Tidak ada pemindaian malware eksternal. |
| Upload | Body 3 MiB, gambar 2 MiB / 4 megapiksel, hanya PNG dan JPEG yang berhasil didekode. Dikode ulang PNG dengan nama acak. URL gambar bersifat publik. |
| Jaringan keluar | Pemeriksaan seluruh jawaban DNS, IP publik saja, dial langsung ke IP terpilih, tanpa proxy environment dan tanpa mengikuti redirect. Port 80/443, webhook wajib HTTPS. Blok alamat privat, loopback, link-local, CGNAT, IPv4 mapped dan rentang khusus. Terapkan juga egress firewall untuk jaringan internal yang memakai IP publik atau rute NAT kustom. |
| Operasi | Non-root, satu replika, cap_drop pada Compose, signed backup, queue terbatas, audit aksi dan pembatasan percobaan. |
| Dependensi | go mod verify, go vet dan govulncheck dijalankan. Hasil pada [laporan tes](TESTING.md). |

## Temuan dan tindak lanjut

- Saat QA, no-referrer membuat Origin formulir login bernilai null pada Chrome. Beralih ke same-origin dan mempertahankan verifikasi token CSRF menyelesaikan kasus 403.
- Penggantian aturan blokir harus berlaku pada tautan lama. Lookup memeriksa ulang seluruh tujuan saat cache dimuat setelah restart. Setelah perubahan alias, status atau password, cache dihapus. Tidak ada koherensi lintas replika.
- Pembatasan body diperiksa sebelum mutasi form. Uji aktivasi TOTP, pencabutan sesi, penggunaan ulang kode, IP proxy tidak tepercaya, kelas alamat terlarang, posting bersamaan dan penolakan backup dengan kunci berbeda tersedia di app_test.go.
- Pengamanan SSRF mengikuti prinsip [OWASP SSRF Prevention](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html). Perlindungan aplikasi tidak menggantikan segmentasi jaringan. Tes lokal tidak mensimulasikan seluruh topologi DNS atau cloud.
- Tidak ada log permintaan mentah di aplikasi. Nonaktifkan pencatatan query sensitif dan URL /share pada proxy. Password, URL tujuan privat, API key, arsip, webhook, secret dan berkas .env perlu kontrol akses. SQLite dan file backup tidak dienkripsi penuh. Opsi webhook dan parameter UTM harus dikonfigurasi dengan sadar.
- Pembatasan percobaan bersifat lokal dan reset saat restart. Batasi akses admin pada proxy jika memungkinkan. Hindari menjalankan server dev HTTP di jaringan tak tepercaya. Lakukan backup sebelum rotasi kunci. Memutar ENCRYPTION_KEY langsung membuat TOTP, webhook dan arsip lama tak terbaca. Migrasi material terenkripsi antar-kunci belum disediakan.

## Pemulihan admin

Masukkan kode pemulihan di kolom autentikator lalu buat ulang kode di Keamanan. Jika tidak dapat masuk, hentikan server dan jalankan perintah `nunno recover` dengan variabel proses satu kali `NEW_ADMIN_PASSWORD` dari pengelola rahasia (12–72 byte). Perintah mereset password, menghapus TOTP, kode pemulihan dan sesi serta mencatat audit. Hapus variabel pemulihan, mulai ulang dan aktifkan lagi 2FA. Cabut kunci API serta webhook bila akses dicurigai bocor. Kata sandi tautan dapat dihapus atau diganti di editor oleh admin.
