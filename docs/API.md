# API v1 dan webhook

Gunakan domain admin, HTTPS dan header `Authorization: Bearer <key>`. Buat kunci di Integrasi, pilih izin dan waktu kedaluwarsa opsional. Salin kunci saat muncul. Server menyimpan hash. Cabut melalui halaman yang sama. Jangan masukkan kunci dalam query string. [Spesifikasi OpenAPI](openapi.yaml) juga tersedia setelah login di `/admin/openapi`.

| Metode dan path relatif ke /api/v1 | Izin | Hasil |
|---|---|---|
| POST /links | write | 201, tautan baru |
| GET /links | read | items, total, page. 25 baris per halaman |
| GET /links/{id} | read | Detail dengan jumlah klik kumulatif dan estimasi unik yang masih tersimpan |
| PATCH /links/{id} | write | Pembaruan parsial. Array mengganti seluruh daftar |
| DELETE /links/{id} | write | Pindah ke sampah |
| POST /links/{id}/enable, disable, restore | write | Aktifkan, nonaktifkan atau pulihkan |
| GET atau PUT /links/{id}/rules | read atau write | Array aturan berurutan |
| GET /links/{id}/qr | read | PNG atau SVG |
| GET /analytics, GET /links/{id}/analytics | analytics | Agregat, seri waktu, perbandingan dan akses terbaru |
| POST /import | write | Array 1–100 tautan aktif. Hasil sukses atau gagal tiap indeks. Tidak menerima password |
| GET /export | read | CSV semua tautan di luar sampah |

Kunci write adalah izin sensitif. Respons mutasi berisi data tautan termasuk URL, catatan dan konfigurasi. Password dan hash tidak dikirim. Error API berbentuk `{"error":"invalid key","status":401}`. Kode umum 400 JSON salah, 401 kunci tidak sah, 403 izin, 404 objek hilang, 405 metode, 409 konflik, 422 input, 429 batas per menit (120 per kunci dan 240 per IP). Batas body 3 MiB. Middleware tingkat server seperti penolakan Host atau maintenance dapat mengembalikan HTML.

## Contoh

Atur variabel `NUNNO_KEY` dari penyimpanan secret. Jangan aktifkan tracing shell.

```sh
base=https://s.nno.my.id/api/v1
curl -fsS "$base/links" -H "Authorization: Bearer $NUNNO_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Alias":"produk","Dest":"https://example.org/produk","Title":"Katalog","Cap":50,"Domain":"s.nunno.my.id"}'
curl -fsS "$base/links?page=1&sort=clicks" -H "Authorization: Bearer $NUNNO_KEY"
curl -fsS "$base/links/1" -X PATCH -H "Authorization: Bearer $NUNNO_KEY" \
  -H 'Content-Type: application/json' -d '{"Forward":"allow","Allow":"utm_source,utm_campaign"}'
curl -fsS "$base/links/1/qr?format=svg&domain=s.nunno.my.id" -H "Authorization: Bearer $NUNNO_KEY" -o produk.svg
```

Contoh Python tanpa dependensi.

```python
import json, os, urllib.request
req = urllib.request.Request(
    "https://s.nno.my.id/api/v1/analytics?days=30&human=1",
    headers={"Authorization": "Bearer " + os.environ["NUNNO_KEY"]})
with urllib.request.urlopen(req, timeout=30) as response:
    print(json.load(response)["Clicks"])
```

## Data dan filter

- Dest wajib HTTP(S). Alias opsional. Domain diambil dari daftar izin. Alias harus unik dalam satu domain. Tanpa Domain, tautan baru memakai host APP_BASE_URL. Field tambahan Title, Description, Notes, Tags (teks dipisahkan koma), Folder, Fav, Enabled, Redirect (302/301/307/308), Password (6–72 byte), ClearPassword, Starts, Ends, Cap, Fallback, AutoFallback, Forward (off/all/allow), Allow, Collision (preserve/replace/append), Sticky, ExperimentStart, ExperimentEnd, Rules, Variants, Preview, PreviewTitle, Image. Timestamp input berupa Unix detik, nol untuk tanpa batas. Cap=1 mengaktifkan konfirmasi sekali pakai. Unggah gambar lewat dashboard.
- Contoh Rules berupa `[{"Name":"Ponsel","Op":"AND","URL":"https://example.org/m","Conditions":[{"Field":"os","Value":"Android"},{"Field":"country","Value":"ID"}]}]`. Disabled opsional. Field mendukung country, region, device, os, browser, language, app, source, domain, day (Monday), time (08:00/17:00), date (2026-01-01/2026-12-31), query.nama dan utm_source atau kunci UTM lain. Pencocokan teks penuh, kapital diabaikan. Aturan pertama yang cocok menang. Waktu lokal aplikasi.
- Variants berupa `[{"Name":"A","URL":"https://example.org/a","Weight":60},{"Name":"B","URL":"https://example.org/b","Weight":40}]`. Jumlah Weight aktif harus 100. Ubah Disabled dan bobot dalam satu permintaan.
- List memakai q, folder, tag, view (fav, active, archive, deleted), sort (clicks, title, last, old, updated), page. Analytics memakai link (hingga 50 ID terpisah koma), from dan to (YYYY-MM-DD inklusif), days (default 7), human=1, step (hour/week/month atau harian), country, code, device, source, campaign, medium, domain, kind, browser, os, variant, rule. Filter string harus sama dengan nilai yang tercatat.
- QR hanya menerima domain milik tautan, format=png atau svg, size 160–2048, level L/M/Q/H, fg dan bg berupa warna heksadesimal dengan `#` di-encode sebagai `%23`. logo=1 menggunakan logo merek dengan koreksi H. QR selalu berisi URL pendek. Validasi kontras tidak menjamin semua kamera berhasil membaca.

## Webhook

Buat endpoint HTTPS di Integrasi dan pilih event. Salin signing secret yang ditampilkan sekali. URL dan secret disimpan terenkripsi. Payload JSON berbentuk `{"Event":"link.created","Resource":"produk","At":1800000000,"Hook":0}`. At adalah detik UTC pembuatan. Hook terisi pada pengujian manual. Daftar event tersedia di Integrasi dan konstanta topics dalam jobs.go.

Verifikasi sebelum memproses. Hitung HMAC-SHA256 dengan secret sebagai teks UTF-8 atas byte `timestamp + "." + deliveryID + "." + rawBody` tanpa serialisasi ulang. Bandingkan hex secara constant-time dengan X-Nunno-Signature. Timestamp pengiriman dan ID berada di X-Nunno-Timestamp dan X-Nunno-Id. Tolak selisih waktu lebih dari 300 detik dan deduplikasi ID untuk menghindari efek ganda. Contoh penerima Python dengan objek headers dan raw_body dari framework Anda.

```python
import hashlib, hmac, os, time
def verify(headers, raw_body):
    ts = headers["X-Nunno-Timestamp"]
    if not ts.isdecimal() or abs(time.time() - int(ts)) > 300:
        return False
    message = (ts + "." + headers["X-Nunno-Id"] + ".").encode() + raw_body
    sig = hmac.new(os.environ["NUNNO_HOOK_SECRET"].encode(), message, hashlib.sha256)
    return hmac.compare_digest(sig.hexdigest(), headers["X-Nunno-Signature"])
```

Balas 2xx sesudah menerima. Retry setelah 10, 20, 40, 80 detik, maksimal lima percobaan total. Batas 256 notifikasi memori dan 1.000 pengiriman tertunda di SQLite. Lihat log status pengiriman dan penghitung kehilangan. Webhook tidak dijamin tepat satu kali.
