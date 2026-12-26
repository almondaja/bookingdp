# BookingDP — Rencana Test Case & Edge Case Fullstack

Dokumen ini pengujian lengkap untuk `bookingdp/` (React + Vite + Tailwind, Go chi + pgx, PostgreSQL, Midtrans Snap), termasuk status perbaikan defect di §6a.

`bookingdp` punya 3 permukaan: **pelanggan** (`/` dan `#/booking/CODE`), **admin** (`#admin`), dan **API/integrasi** (REST publik, webhook Midtrans, PostgreSQL).

## 1. Legenda status

| Status | Arti |
|---|---|
| `ADA` | Sudah ada automated test yang mengunci perilaku ini |
| `GAP` | Belum ada test; perlu ditambahkan atau dijalankan manual |
| `BUG` | Perilaku kode saat ini menyimpang dari ekspektasi (kandidat defect; wajib dikonfirmasi probe) |

Ekspektasi ditulis sebagai perilaku yang benar. Jika hasil aktual berbeda saat eksekusi, catat sebagai defect dengan bukti request/response.

## 2. Cakupan otomatis yang sudah ada

| File | Yang sudah diuji |
|---|---|
| `backend/internal/booking/service_test.go` | `HitungDP` (30%, >100%), kontrak `insertBookingSQL`, `HoldExpired`, `newCode` format+unik 1000x, `isUniqueViolation`, `statusOf` |
| `backend/internal/booking/extra_test.go` | Kasus batas `HitungDP` (0, floor, 100%, pct invalid), `SisaTagihan`, semua status slot, `StatusAktif` vs predikat index migrasi, batas `HoldExpired`, alfabet `newCode` |
| `backend/internal/payment/midtrans_test.go` | `keyKind`, `keyMode`/`hostMode`, `verifySignature` (sah, amount dari DB, palsu), `mapStatus`, ekstraksi kode dari `order_id` |
| `backend/internal/payment/midtrans_edge_test.go` | Signature kosong/uppercase/amount 0, payload `CreateSnapTransaction` (order_id, gross, item, expiry, notification URL, Basic auth), error 403 tanpa bocor key, URL+auth `GetSnapStatus`, 404 → `ErrTxNotFound`, 5xx |
| `backend/internal/timewall/timewall_test.go` | Parse tanggal valid/invalid, batas UTC→WIB, `IsWeekend`/`DayType`, `FormatRupiah`, lokasi `NowWIB` |
| `backend/internal/config/config_test.go` | Env wajib hilang, mode sandbox/production, bool invalid, trim server key, `FRONTEND_ORIGIN` |
| `backend/internal/auth/admin_test.go` | `HashPassword`, middleware JWT: tanpa header, bearer kosong/rusak/huruf kecil, valid, expired, secret salah, `alg=none` |
| `backend/internal/admin/week_test.go` | `weekDates` harian, mingguan mulai Senin (Senin/Rabu/Minggu), tanggal invalid |
| `backend/internal/admin/fields_test.go` | Validasi `fieldInput` (nama, day_type, jam, harga, duplikat), transisi status admin |
| `backend/internal/admin/settings_test.go` | Whitelist key settings, validasi tipe dan rentang `default_dp_percent`, jam buka/tutup, `hold_minutes` |
| `backend/server/handlers_test.go` | `parseDpPercent`, `writeJSON`/`errJSON` status+content-type+body |
| `backend/server/ratelimit_test.go` | Fixed-window limiter, middleware 429 + `Retry-After`, ekstraksi IP/XFF |
| `backend/integration/booking_integration_test.go` | (aktif bila `TEST_DATABASE_URL` diisi) create happy path, slot bentrok, 5 goroutine paralel, field nonaktif, pemetaan status slot, expire-on-read, `ExpireHeld` (held+pending), expire saat create, harga overlap konsisten, manual DP 0/tanggal lampau, `RecordPayment` idempoten, `ConfirmPayment`/late payment |
| `frontend/tests/format.test.mjs` | `rupiah`, `jamLabel`, `todayISO`, `nextDays(7)`, label slot/booking |

Belum ada automated test untuk: handler HTTP yang butuh DB (create/slots/admin/webhook end-to-end), komponen React (butuh Vitest+RTL atau refactor ekspor), dan E2E Playwright.

Perintah menjalankan:

```bash
# Backend unit + integrasi (integrasi skip otomatis tanpa TEST_DATABASE_URL)
cd bookingdp/backend && go test ./...
TEST_DATABASE_URL="postgresql://user:pass@host/db_test?sslmode=require" go test ./integration -v

# Frontend helper
cd bookingdp/frontend && npm test
```

## 3. Lingkungan, fixture, dan tooling

| Kebutuhan | Nilai/ketentuan |
|---|---|
| Database | PostgreSQL khusus test + `migrations/0001_init.sql` + `go run ./seed` |
| Backend | `go test ./...`; handler/integrasi jalankan server lokal dengan env valid |
| Midtrans | Sandbox: kartu `4811 1111 1111 1114`, CVV `123`, OTP `112233`; `MIDTRANS_IS_PRODUCTION=false`; pasangan key `SB-Mid-server-…` + `SB-Mid-client-…` |
| Webhook | `PUBLIC_BASE_URL` menunjuk backend yang bisa diakses Midtrans (tunnel/domain) agar `notification_urls` terkirim |
| Waktu | Semua tanggal/jam bisnis memakai **Asia/Jakarta (WIB)**; batas jam diuji dengan injectable clock atau manual di jam yang ditentukan |
| Tanggal referensi | Hari kerja (Senin), akhir pekan (Sabtu/Minggu), `2026-12-31`, `2028-02-29` |
| Fixture tambahan | `Lapangan Nonaktif`, `Lapangan Tanpa Rate`, `Lapangan Overlap` (rentang tumpang-tindih beda harga), `Lapangan Rate 23-24` |
| Frontend | `node:test` untuk helper (sudah aktif); Vitest + RTL untuk komponen dan Playwright untuk E2E masih rekomendasi; manual mobile 360px |

## 4. Matriks test case

### A. Tanggal, zona waktu, format (TW)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| TW-01 | `ParseDateWIB("2028-02-29")`, `"2026-12-31"` | Valid, jadi `00:00 WIB` di tanggal sama | GAP |
| TW-02 | `ParseDateWIB` untuk `"2026-1-5"`, `"27-12-2026"`, `"2026-02-30"`, `""`, teks acak | Semua ditolak; lewat API 400 | GAP |
| TW-03 | `DayType` Sabtu, Minggu, Senin, Jumat | Sabtu/Minggu `weekend`, lainnya `weekday`; batas hari WIB, bukan UTC | GAP |
| TW-04 | `FormatRupiah(0)`, `(1000)`, `(1000000)`, `(-500)` | `Rp 0`, `Rp 1.000`, `Rp 1.000.000`; perilaku negatif ditetapkan (saat ini `Rp -500`) | GAP |
| TW-05 | Frontend `todayISO()`/`nextDays(7)` pukul 23:59 dan 00:01 WIB | Pindah tanggal di 00:00 WIB; 7 hari berurutan; rollover bulan/tahun benar | GAP |
| TW-06 | `GET /api/slots` dekat tengah malam WIB (16:59 UTC vs 17:01 UTC) | `date` diperlakukan sebagai tanggal WIB | GAP |
| TW-07 | Setting `open_hour`/`close_hour` diubah (mis. 10–22) | Slot dan validasi booking mengikuti jam buka; saat ini settings tidak dibaca | GAP |
| TW-08 | Booking `2028-02-29` dan `2026-12-31` | Valid; `dayType` benar | GAP |

### B. Booking publik — `POST /api/bookings` (BK)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| BK-01 | Body valid: field aktif, tanggal besok, jam tersedia, nama, WA | `201`; `code` format `BK-XXXXXX`; `status=held`; `hold_expires` ≈ now+15m; harga/DP lengkap | GAP |
| BK-02 | Booking hari kerja jam 16:00 Lapangan A seed | `price_total=110000`, `dp_percent=30`, `dp_amount=33000`, `sisa_tagihan=77000` | GAP |
| BK-03 | Body tanpa `field_id`, `customer_name`, `customer_wa`, `date` (satu per satu) | `400` JSON `{"error":"data booking tidak valid"}` | GAP |
| BK-04 | `customer_name="   "` atau `customer_wa="\t"` | Ditolak 400; saat ini lolos karena hanya cek string kosong | BUG |
| BK-05 | Body tanpa `start_hour` | Ditolak 400; saat ini default 0 dan bisa memesan jam 00 bila rate 0 tersedia | BUG |
| BK-06 | `start_hour` = `-1`, `23`, `24`, `999`, `"19"`, `19.5` | Semua `400` (string/float gagal decode) | GAP |
| BK-07 | `date` = `""`, `"27-12-2026"`, `"2026-02-30"`, `"2026-13-01"` | `400` | GAP |
| BK-08 | `date` kemarin (WIB) | `400` | GAP |
| BK-09 | `date` hari ini (WIB), diuji pukul 05:00 dan 10:00 WIB | Keduanya diterima; saat ini pukul ≥07:00 WIB ditolak karena `Truncate(24h)` memotong di 00:00 UTC | BUG |
| BK-10 | `date` jauh ke depan (`2099-12-31`) | Diterima atau ditolak dengan batas eksplisit; saat ini diterima tanpa batas | GAP |
| BK-11 | `field_id` UUID valid tapi tidak ada; `field_id="abc"` | Tidak ada → 400; format invalid → 400; saat ini format invalid → 500 error Postgres | BUG |
| BK-12 | `field_id` lapangan `is_active=false` | `400/409` pesan lapangan tidak aktif; saat ini `ErrSlotGone` jatuh ke default → `500 "kesalahan server"` | BUG |
| BK-13 | Jam di luar rentang rate (mis. jam 07:00 weekday seed) | `400` | GAP |
| BK-14 | Lapangan overlap: rate 10–14 harga 50k dan 12–14 harga 80k, booking jam 12 | Harga ditagih sama dengan harga slot tampil; saat ini slot menampilkan termurah (50k) tetapi `Create` memilih termahal (80k) | BUG |
| BK-15 | `POST /api/bookings?dp_percent=1` (atau `0`, `100`) | Client tidak boleh menentukan DP; server pakai setting/30%; saat ini query param mengubah `dp_percent` | BUG |
| BK-16 | `?dp_percent=0`, `-5`, `101`, `abc` | Fallback 30% | GAP |
| BK-17 | Admin ubah `default_dp_percent` ke 50 lewat `PUT /api/admin/settings`, lalu booking baru | Booking memakai 50%; saat ini `defaultDpPct` selalu 30 kecuali query param | BUG |
| BK-18 | DP 100%, harga 0, total tidak bulat (33.333 × 30%) | 100% → `dp=total`, `sisa=0`; harga 0 → `0/0`; floor konsisten dengan `HitungDP` | GAP |
| BK-19 | Nama/WA unicode, emoji, >2.000 karakter, byte NUL (`\u0000`) | Unicode/panjang ditangani atau ditolak 400; NUL saat ini memicu error Postgres → 500 | GAP |
| BK-20 | `customer_name` berisi `<script>alert(1)</script>` | Tersimpan apa adanya, tampil sebagai teks (React escape), tidak dieksekusi | GAP |
| BK-21 | Body: field asing, JSON ganda `{...}{...}`, `Content-Type: text/plain`, body >1MB | Field asing diabaikan; JSON ganda/tipe salah/body raksasa ditolak 400/413; saat ini trailing JSON diterima dan body tanpa batas | GAP |
| BK-22 | Dua request berurutan untuk slot sama (booking pertama aktif) | Request kedua `409 "slot sudah diambil"` | GAP |
| BK-23 | Booking baru pada slot milik booking `cancelled`/`expired` | `201` | GAP |
| BK-24 | Midtrans gagal (401/403/500/timeout) saat create | Booking tetap `201`, `snap_token=""`, slot ditahan; tidak ada jalur bayar ulang; `midtrans_order_id` tidak tersimpan | GAP |
| BK-25 | Slot `held` sudah lewat `hold_expires_at`, worker belum jalan dan belum ada `GET /api/slots` | `POST` slot itu seharusnya berhasil (expire dulu); saat ini `409` karena `Create` tidak memanggil expire | BUG |
| BK-26 | Simulasi tabrakan kode (SQLSTATE 23505 dari `code`) | Retry kode baru; saat ini dipetakan ke `ErrSlotTaken` → 409 "slot sudah diambil" | BUG |
| BK-27 | Dua `POST /api/bookings` paralel untuk slot sama | Tepat satu `201`, satu `409`; DB hanya satu booking aktif | GAP |
| BK-28 | Body kosong / JSON rusak | `400 "body tidak valid"` | GAP |
| BK-29 | `GET`/`PUT` ke `/api/bookings` | `404`/`405`; tidak panic | GAP |

### C. Slot publik — `GET /api/slots` (SL)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| SL-01 | Tanpa `field_id`; tanpa `date`; keduanya kosong | `400 "field_id dan date wajib diisi"` | GAP |
| SL-02 | `date` format salah / tanggal mustahil | `400 "tanggal atau lapangan tidak valid"` | GAP |
| SL-03 | `field_id="abc"` (bukan UUID) | `400`; saat ini error Postgres → `500` | BUG |
| SL-04 | `field_id` UUID valid tapi tidak ada | `200 slots=[]` atau 404 sesuai keputusan; saat ini 200 kosong tanpa penanda | GAP |
| SL-05 | `field_id` lapangan `is_active=false` | Tidak menampilkan slot (atau 404); saat ini tetap mengembalikan slot | BUG |
| SL-06 | Booking `held`, `pending_payment` | Slot `ditahan` | GAP |
| SL-07 | Booking `confirmed`, `paid_full`, `needs_admin_check` | Slot `terisi` | GAP |
| SL-08 | Booking `cancelled`/`expired`, atau tidak ada booking | Slot `tersedia`; kode booking tidak bocor di slot tersedia | GAP |
| SL-09 | Harga weekday vs weekend | Sesuai `day_type` tanggal | GAP |
| SL-10 | Rentang rate 8–16, 16–23 | Slot 8..22 (end eksklusif), urut naik; rate 23–24 menampilkan jam 23 | GAP |
| SL-11 | Rate overlap (BK-14) | Slot memilih harga yang akan ditagih `Create`; saat ini termurah sehingga berbeda | BUG |
| SL-12 | Rate 23–24 ditampilkan | Slot jam 23 tampil, tetapi `POST /api/bookings` jam 23 selalu 400 karena batas `StartHour > 22` | BUG |
| SL-13 | `held` dengan `hold_expires_at < now()` | `Slots` menandai `expired`, slot `tersedia` (expire on-read) | GAP |
| SL-14 | `held` dengan `hold_expires_at` tepat sama dengan `now()` | Tidak kedaluwarsa (`<`, bukan `<=`); perilaku batas eksak ditetapkan | GAP |
| SL-15 | Booking legacy `pending_payment` dengan hold lewat | Ikut dilepas; saat ini hanya `held` yang di-expire | GAP |
| SL-16 | Field tanpa rate | `200 slots=[]`; frontend tidak menampilkan "Rp ∞" | GAP |
| SL-17 | Bentuk respons | `date`, `slots[]`, `generated_at` RFC3339 WIB; slot `hour`, `price`, `status`, `code` hanya bila terisi booking sendiri | GAP |
| SL-18 | `GET /api/slots` berulang saat banyak `held` kedaluwarsa | Expire-on-read tidak error di bawah beban; update global per request tercatat | GAP |

### D. Hold & expiry (EX)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| EX-01 | Booking baru | `hold_expires_at` = waktu simpan + 15 menit; status `held` | GAP |
| EX-02 | `HoldExpired(hold, now)` sebelum, sesudah, tepat sama | Sebelum/sama → false; sesudah → true | ADA |
| EX-03 | Worker ticker non-Vercel melewati `held` kedaluwarsa | Status `expired`; jumlah dilepas ter-log | GAP |
| EX-04 | Worker dengan `pending_payment` kedaluwarsa | Tidak ikut diubah (perilaku saat ini); tetapkan apakah diinginkan | GAP |
| EX-05 | Setelah expire, slot `tersedia` dan bisa di-book lagi | `GET /api/slots` tersedia; `POST` 201 | GAP |
| EX-06 | Settlement masuk setelah slot expired | Booking `needs_admin_check`; slot tidak otomatis dikunci ulang | GAP |
| EX-07 | Balapan worker sweep vs webhook settle | Tidak ada booking confirmed tanpa slot; hasil akhir `confirmed` atau `needs_admin_check`, konsisten | GAP |
| EX-08 | Setting `hold_minutes` diubah (mis. 5) | Masa tahan ikut setting; saat ini konstanta 15m, setting tidak dibaca | BUG |
| EX-09 | Di Vercel `ExpireHeld` jalan di goroutine per request dengan context request | Sweep selesai atau ada mekanisme lain; saat ini context bisa dibatalkan setelah respons | GAP |

### E. Perhitungan DP & harga (PR)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| PR-01 | `HitungDP(100000, 30)` | `30000 / 70000` | ADA |
| PR-02 | `HitungDP(200000, 150)`; pct 0, negatif | Fallback 30% | ADA |
| PR-03 | `HitungDP(50000, 100)` | `50000 / 0`, DP tidak melebihi total | ADA |
| PR-04 | `HitungDP(0, 30)` | `0 / 0` | GAP |
| PR-05 | `HitungDP(33333, 30)` | `9999 / 23334` (floor) | GAP |
| PR-06 | `HitungDP` vs rumus `Service.Create` untuk beberapa total/pct | Selalu identik; saat ini `Create` memakai rumus terpisah tanpa clamp | GAP |
| PR-07 | `price_total` sangat besar (mendekati batas int64) | Overflow `price * pct` terdeteksi/ditolak, bukan DP negatif | GAP |
| PR-08 | Insert rate harga negatif | Ditolak constraint DB (`price >= 0`) | GAP |
| PR-09 | Harga `/api/fields` vs slot vs tagihan `Create` | Konsisten semua lapangan/jam/rentang | GAP |
| PR-10 | `sisa_tagihan` booking apa pun | Tidak pernah negatif | GAP |

### F. Midtrans, webhook, dan verify (PY)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| PY-01 | Payload `CreateSnapTransaction` untuk booking DP 33.000 | `order_id=BK-XXXXXX-<unix>`; `gross_amount=dp_amount`; `item_details.price × quantity == gross_amount`; `expiry=15 minute` | GAP |
| PY-02 | `PUBLIC_BASE_URL=https://api.example.com/` | `notification_urls=["https://api.example.com/api/payments/webhook"]`; bila env kosong, field tidak dikirim (webhook tidak akan datang) | GAP |
| PY-03 | Midtrans membalas 401/403/500/timeout | `CreateSnapTransaction` error; booking tetap `201` dengan `snap_token=""`; tidak panic | GAP |
| PY-04 | Log error Snap | Memuat `keyKind`, `modeKey`, `modeHost`, host; tidak pernah memuat nilai server key | GAP |
| PY-05 | Request ke Midtrans | Basic auth username = server key, password kosong; Content-Type JSON | GAP |
| PY-06 | Dua booking berbeda dibuat pada detik sama | `order_id` unik karena berbeda kode | GAP |
| PY-07 | `keyKind` key kosong/sandbox/production/client key/format asing/berspasi/newline | Klasifikasi benar, panjang asli dilaporkan, key tidak bocor | ADA |
| PY-08 | `keyMode`/`hostMode` prefix dan host sandbox/production | Klasifikasi benar; peringatan bila mode key ≠ mode host | ADA |
| PY-09 | Signature valid `SHA512(order_id + status_code + gross_amount + serverKey)` | Lolos | ADA |
| PY-10 | Webhook mengirim `gross_amount` palsu | Verifikasi memakai `dp_amount` DB; amount payload diabaikan | ADA |
| PY-11 | Signature palsu/acak | Ditolak `401` | ADA |
| PY-12 | Signature hex uppercase, spasi di ujung, string kosong | Semua ditolak (perbandingan lowercase exact) | GAP |
| PY-13 | `dp_amount` > 2^53 (batas float64) | Format `%.2f` tidak membulatkan nominal; verifikasi akurat | GAP |
| PY-14 | `dp_amount = 0` | Signature terhadap `"0.00"` konsisten | GAP |
| PY-15 | `mapStatus` seluruh nilai: settle, settlement, capture, expire, cancel, deny, pending, authorize, refund, partial_refund, asing | Transisi sesuai tabel; status asing tidak mengubah booking | ADA |
| PY-16 | Webhook `refund`/`partial_refund` untuk booking confirmed | Booking `needs_admin_check`; saat ini `mapStatus` mengembalikan actionable=false sehingga tidak ada perubahan | BUG |
| PY-17 | Webhook `capture` dengan `fraud_status="challenge"` | Belum boleh `confirmed` (tunggu settle/accept); saat ini `capture` selalu confirmed karena `fraud_status` diabaikan | BUG |
| PY-18 | Webhook `settlement` untuk booking `held` | `payments` +1; booking `confirmed`; respons 200 | GAP |
| PY-19 | Webhook `settle`, `expire`, `cancel`, `deny` | `settle`→confirmed; `expire`→expired; `cancel`/`deny`→cancelled (dari pending/held) | GAP |
| PY-20 | Webhook JSON rusak, tanpa `order_id`, body kosong | `400` | GAP |
| PY-21 | Webhook `order_id` tidak dikenal, signature sembarang | `200` no-op; saat ini signature tidak dicek untuk order tak dikenal | GAP |
| PY-22 | Webhook sama dikirim 2x | Hanya 1 baris `payments` (UNIQUE `order_id`); status booking tidak berubah ganda/error | GAP |
| PY-23 | `order_id` sama dengan status berbeda berurutan (pending lalu settlement; settlement lalu expire) | Payment tidak dobel; status booking dijaga guard (`confirmed` tidak kembali expired) | GAP |
| PY-24 | Settlement masuk setelah booking `expired`/`cancelled`, slot belum direbut | Booking `needs_admin_check` | GAP |
| PY-24B | Settlement telat setelah slot `expired` sudah direbut booking aktif lain | Booking lama ditandai `needs_admin_check` tanpa melanggar unique index; saat ini UPDATE ke `needs_admin_check` melanggar `uq_active_slot_per_field` → webhook 500 dan retry terus | BUG |
| PY-25 | Webhook settlement untuk booking sudah `confirmed`/`paid_full` | Tidak berubah; respons 200 | GAP |
| PY-26 | Webhook tanpa signature sah untuk booking nyata | `401`; status booking dan payment tidak berubah | GAP |
| PY-27 | Webhook membawa `gross_amount` beda dari DP; cek `payments.gross_amount` | Nominal yang dicatat = yang benar-benar diterima (atau terdokumentasi); saat ini selalu `b.DpAmount` | BUG |
| PY-28 | Ekstraksi kode dari `order_id`: `BK-ABC123-1700000000`, `BK-ABC123`, `-`, `""`, `BK-A-B-1` | `BK-ABC123`; input malformed tidak panic dan tidak cocok ke booking lain | GAP |
| PY-29 | Verify booking `confirmed`/`paid_full` | Langsung `200 verified:true` tanpa memanggil Midtrans | GAP |
| PY-30 | Verify booking tanpa `snap_token` | `200 verified:false`, pesan belum ada transaksi | GAP |
| PY-31 | Verify saat Midtrans 404/transaksi belum ada | `200 verified:false`, `midtrans_status=""` | GAP |
| PY-32 | Verify saat Midtrans `pending` | `200`, status tetap, pesan menunggu pembayaran | GAP |
| PY-33 | Verify saat Midtrans `settlement` | Booking `confirmed`; respons `verified:true`, `midtrans_status`, `order_id`, `payment_type` | GAP |
| PY-34 | Verify saat Midtrans `cancel`/`deny`/`expire` | Booking ditutup sesuai status (dari held); pesan sesuai | GAP |
| PY-35 | Verify saat HTTP Midtrans gagal | Tidak membocorkan body mentah/kredensial; saat ini `502` berisi `err.Error()` lengkap dengan body respons | BUG |
| PY-36 | Verify saat `ProcessTransaction` error (mis. DB) | Pesan generik; saat ini `500` berisi `err.Error()` | BUG |
| PY-37 | Verify kode huruf kecil/spasi di URL | Di-uppercase/trim; menemukan booking | GAP |
| PY-38 | Verify kode tidak ada | `404 "booking tidak ditemukan"` | GAP |
| PY-39 | Verify berulang cepat (double click) | Idempoten; tidak ada payment ganda; status akhir sama | GAP |
| PY-40 | Verify booking `expired` saat Midtrans settlement | `needs_admin_check` (atau error jelas bila slot sudah direbut) | GAP |
| PY-41 | `GET /api/bookings/{code}/verify` | `405` | GAP |
| PY-42 | `LatestOrderID` saat `payments` kosong | Fallback ke `bookings.midtrans_order_id`; saat ini kolom itu tidak pernah diisi kode mana pun (dead path) | BUG |
| PY-43 | Webhook `pending` lalu `settlement` untuk order sama | Payment tetap 1 baris; booking akhirnya `confirmed` | GAP |
| PY-44 | Webhook body >1MB | Dipotong 1MB lalu ditolak `400`, bukan crash | GAP |

### G. Status booking publik — `GET /api/bookings/{code}` (PS)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| PS-01 | Kode valid | `200` dengan `code`, `status`, `field_id`, `field_name`, `date`, `start_hour`, `customer_name`, `price_total`, `dp_percent`, `dp_amount`, `sisa_tagihan`, `hold_expires`, `snap_token` | GAP |
| PS-02 | Kode huruf kecil (`bk-abc123`) | Ditemukan atau 404 konsisten; saat ini GET case-sensitive (404) sedangkan verify meng-uppercase | GAP |
| PS-03 | Kode tidak ada / karakter aneh (`BK-../../x`, `%00`) | `404`, tidak panic, tanpa path traversal | GAP |
| PS-04 | Field lapangan sudah dinonaktifkan | `field_name` tampil atau kosong terdokumentasi; booking tetap terbaca | GAP |
| PS-05 | Endpoint tanpa auth | `snap_token` dan `customer_name` tidak boleh bocor ke penebak kode; saat ini keduanya dikirim | BUG |
| PS-06 | Setelah webhook mengubah status | GET menampilkan status baru (`confirmed`/`expired`/`cancelled`/`needs_admin_check`) | GAP |
| PS-07 | `customer_wa` tidak ada di respons | WA tidak terkirim (saat ini memang tidak dikirim) | GAP |

### H. Autentikasi admin (AU)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| AU-01 | Login username/password benar | `200`, JWT HS256, `sub=username`, `exp` ≈ 24 jam | GAP |
| AU-02 | Password salah / username tidak ada | `401` pesan sama; tidak membedakan user | GAP |
| AU-03 | Body kosong / JSON rusak / field hilang | `400 "body tidak valid"` | GAP |
| AU-04 | DB error saat login | Tidak menyamar sebagai kredensial salah; saat ini semua error → `401` | GAP |
| AU-05 | Decode token hasil login | `alg=HS256`, `sub`, `exp` 24 jam; tanpa issuer/audience | GAP |
| AU-06 | Tanpa header `Authorization` | `401 "butuh login admin"` (text/plain) | GAP |
| AU-07 | `Bearer` kosong, token rusak, expired, signature diubah | Semua `401 "sesi admin tidak valid"` | GAP |
| AU-08 | Token `alg=none`; token HS384/HS512 secret sama | `none` ditolak; HMAC lain saat ini diterima karena cek `SigningMethodHMAC` (tetapkan ekspektasi) | GAP |
| AU-09 | Token ditandatangani secret lain | `401` | GAP |
| AU-10 | Brute force login berulang | Rate limit/lockout atau tidak membocorkan info; saat ini tanpa pembatasan | GAP |
| AU-11 | Semua route `/api/admin/*` kecuali login tanpa token | `401` (calendar, summary, fields, settings, bookings, cancel, mark-paid) | GAP |
| AU-12 | `OPTIONS` preflight ke route admin | `204` tanpa token | GAP |

### I. API admin (AD)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| AD-01 | `GET /api/admin/calendar` tanpa `date` | Memakai tanggal hari ini WIB | GAP |
| AD-02 | `calendar?date=2026-12-28` | Hanya booking tanggal itu; urut tanggal lalu jam | GAP |
| AD-03 | `calendar?date=<Senin>&week=1`; `<Minggu>&week=1` | 7 tanggal mulai Senin s.d. Minggu yang memuat tanggal tsb | GAP |
| AD-04 | `calendar?date=2026-02-30` atau `date=abc` | `400`; saat ini cast SQL gagal → `500` | BUG |
| AD-05 | Bentuk JSON kalender vs frontend | Field `code`, `field`, `date`, `start_hour`, `customer_name`, `wa`, `price_total`, `dp_amount`, `status`; saat ini struct Go tanpa JSON tag menghasilkan `Code`, `Field`, `StartHour`, dst., sehingga UI membaca `undefined` | BUG |
| AD-06 | Kalender tanpa booking | `200`, `bookings: []` (bukan null) | GAP |
| AD-07 | `GET /api/admin/summary` tanpa data hari ini | Semua 0 | GAP |
| AD-08 | Summary dengan `confirmed` dan `paid_full` hari ini | `booking_hari_ini` = jumlah keduanya; `dp_masuk` = jumlah `dp_amount` keduanya; `sisa_tagihan` hanya `confirmed` | GAP |
| AD-09 | Summary dengan `held`, `expired`, `cancelled`, `needs_admin_check` hari ini | Tidak dihitung | GAP |
| AD-10 | `GET /api/admin/fields` | Semua field termasuk nonaktif, `is_active` benar, `rates` terurut | GAP |
| AD-11 | `POST /api/admin/fields` field + rates valid | `201`, `id` UUID; field dan rates tersimpan | GAP |
| AD-12 | `POST /api/admin/fields` nama duplikat | `409/400` jelas; saat ini unique violation → `500` | BUG |
| AD-13 | `POST /api/admin/fields` nama `"   "` | Ditolak 400; saat ini lolos membuat field bernama spasi | GAP |
| AD-14 | `POST /api/admin/fields` field + rate invalid (`day_type="hari"`, `start_hour=16,end_hour=8`, `price=-1`) | `400`, tidak ada data tersimpan; saat ini field terlanjur dibuat lalu rate gagal → `500` parsial | BUG |
| AD-15 | `POST /api/admin/fields` dua rate `(day_type,start_hour)` sama | `400/409`, tidak parsial; saat ini `500` setelah field tersimpan | GAP |
| AD-16 | `POST /api/admin/fields` `rates: []` | Sah atau ditolak sesuai keputusan; saat ini sah dan field tanpa slot | GAP |
| AD-17 | `DELETE /api/admin/fields/{id}` field valid | `204`, `is_active=false`, hilang dari `GET /api/fields` publik | GAP |
| AD-18 | `DELETE` id tidak ada / bukan UUID / diulang | Tidak ada → `404`; invalid UUID → `404`; hapus ulang saat ini tetap `204` (UPDATE cocok) — tetapkan idempoten atau 404 | GAP |
| AD-19 | `PUT /api/admin/settings` key arbitrary `{"foo":123}`, `{"default_dp_percent":"abc"}`, `{"default_dp_percent":150}` | Hanya key/tipe diizinkan atau divalidasi; saat ini semua diterima | BUG |
| AD-20 | `PUT /api/admin/settings` body rusak / array / angka | `400` untuk non-objek/rusak; saat ini map decode menolak array/angka | GAP |
| AD-21 | Ubah `default_dp_percent` lalu booking publik | Nilai baru dipakai `Create`; saat ini diabaikan (BK-17) | BUG |
| AD-22 | `POST /api/admin/bookings` field aktif, tanggal besok, jam tersedia, data lengkap | `201`, status `confirmed`, kode booking; slot terkunci | GAP |
| AD-23 | Booking manual tanggal lampau | Sesuai kebutuhan admin; saat ini `ErrSlotInvalid` → `409` | GAP |
| AD-24 | Cek `dp_percent`/`dp_amount` booking manual | Komentar "tanpa DP", tetapi saat ini tercatat DP 30%; tetapkan perilaku benar | BUG |
| AD-25 | Booking manual field nonaktif/tidak ada / UUID salah | Pesan jelas (409/400); saat ini semua error → `409 err.Error()` | GAP |
| AD-26 | Booking manual slot sudah terisi | `409` | GAP |
| AD-27 | `POST /api/admin/bookings/{uuid}/cancel` dan `/mark-paid` UUID valid | `200`, status sesuai aksi | GAP |
| AD-28 | Aksi dari UI admin (mengirim `b.code` `BK-XXXXXX` ke route `{id}`) | Aksi berhasil; saat ini `id::uuid` gagal → `404` | BUG |
| AD-29 | Aksi id bukan UUID | `400/404` JSON; saat ini `404` | GAP |
| AD-30 | Aksi tanpa validasi transisi: cancel `paid_full`, mark-paid `cancelled/expired`, mark-paid setelah slot direbut | Transisi ditolak 409/pesan; saat ini update langsung (unique violation dilaporkan `404`) | BUG |
| AD-31 | Aksi UUID tidak ada | `404` | GAP |
| AD-32 | Method salah pada route admin (mis. `DELETE /api/admin/bookings`) | `405` | GAP |

### J. Settings & fields publik (FS)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| FS-01 | `GET /api/settings` saat tabel kosong | `{"default_dp_percent":30}` | GAP |
| FS-02 | `GET /api/settings` setelah seed | Nilai seed (`business_name`, `default_dp_percent` string `"30"`, `open_hour`, `close_hour`, `hold_minutes`) konsisten; tipe string vs number terdokumentasi | GAP |
| FS-03 | `GET /api/fields` | Hanya field aktif; `rates` terurut `start_hour`; field tanpa rate → `rates: []` | GAP |
| FS-04 | `GET /api/fields` tanpa token | Boleh (publik) | GAP |
| FS-05 | DB tanpa field | `200 []` (bukan null) | GAP |
| FS-06 | `GET /api/settings` membuka semua key | Key sensitif tidak boleh ikut; saat ini semua key di tabel dikembalikan | GAP |

### K. Database & konkurensi (DB)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| DB-01 | Jalankan `migrations/0001_init.sql` dua kali | Idempoten, tanpa error | GAP |
| DB-02 | Predikat `uq_active_slot_per_field` vs `StatusAktif()` | Daftar status identik (`pending_payment`,`held`,`confirmed`,`paid_full`,`needs_admin_check`) | GAP |
| DB-03 | Dua insert aktif slot sama secara paralel | Tepat satu sukses, satu SQLSTATE 23505 | GAP |
| DB-04 | Insert kedua dengan booking lama `cancelled`/`expired` | Diizinkan | GAP |
| DB-05 | Insert kedua dengan booking lama `needs_admin_check` | Ditolak unique index | GAP |
| DB-06 | Insert status di luar enum | Ditolak CHECK | GAP |
| DB-07 | Constraint `field_rates`: day_type, start 0..23, end 1..24, price>=0, unique `(field_id,day_type,start_hour)` | Semua ditegakkan | GAP |
| DB-08 | `bookings.start_hour` di luar 0..22 lewat SQL langsung | Tidak ada CHECK di tabel; validasi hanya aplikasi (catat sebagai gap) | GAP |
| DB-09 | `payments.order_id` duplikat dan `raw_payload` bukan JSON | Duplikat ditolak; JSONB invalid ditolak | GAP |
| DB-10 | FK field/bookings/payments | Field tidak bisa dihapus keras saat dipakai; payment butuh booking valid | GAP |
| DB-11 | `bookings.code` duplikat | Ditolak unique | GAP |
| DB-12 | Field dinonaktifkan (soft delete) | Booking lama tetap ada; field tidak hilang | GAP |
| DB-13 | Simpan/tampilkan `booking_date` | Tidak bergeser oleh zona waktu (tipe DATE) | GAP |
| DB-14 | Seed dijalankan dua kali | Tidak menduplikasi field/rate/booking demo/admin | GAP |

### L. Frontend pelanggan (UI)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| UI-01 | Muat `/` dengan settings/fields tersedia | Lapangan pertama terpilih; 7 tanggal tampil; slot hari ini dimuat; tidak ada error | GAP |
| UI-02 | `GET /api/fields` kosong | Pesan jelas, tidak crash, tombol bayar tidak aktif | GAP |
| UI-03 | Field tanpa rate | Tidak menampilkan "Rp ∞"; pesan/tidak bisa dipilih; saat ini `Math.min(..., Infinity)` → harga tak hingga | BUG |
| UI-04 | Slot `tersedia`/`ditahan`/`terisi` | Warna+label benar; slot non-tersedia `disabled`; legenda sesuai | GAP |
| UI-05 | Pilih slot lalu isi form | Tombol aktif; tanpa slot tombol `disabled` | GAP |
| UI-06 | Ganti lapangan/tanggal setelah pilih slot | Pilihan slot di-reset; slot baru dimuat | GAP |
| UI-07 | Ganti tanggal cepat beberapa kali | Respons lama tidak menimpa slot tanggal terbaru; saat ini tanpa abort/cancel → rawan stale | BUG |
| UI-08 | `GET /api/slots` gagal | Pesan error tampil dan slot lama tidak menyesatkan | GAP |
| UI-09 | Submit nama kosong / spasi saja | Validasi HTML menolak kosong; spasi saat ini lolos ke API (400 baru di server setelah diperbaiki) | BUG |
| UI-10 | WA diisi huruf/emoji/terlalu panjang | Validasi format/length yang disepakati; saat ini bebas | GAP |
| UI-11 | Klik "Bayar DP" dua kali cepat | Hanya satu request create; tombol loading menahan | GAP |
| UI-12 | Server membalas 409 slot diambil | Pesan error server tampil, form tetap bisa memilih jam lain | GAP |
| UI-13 | Create sukses + token Snap | Pindah ke `#/booking/CODE` dan popup Snap terbuka | GAP |
| UI-14 | Create sukses tanpa token (Snap gagal) | Pesan + kode booking tampil; saat ini setelah refresh booking `held` tanpa token tidak menampilkan notice apa pun | BUG |
| UI-15 | Skrip Snap gagal dimuat | Pesan "Skrip pembayaran Midtrans gagal dimuat"; kode booking tetap tampil | GAP |
| UI-16 | Buka `#/booking/CODE` langsung / refresh | Invoice termuat dari server, status terbaru tampil | GAP |
| UI-17 | Buka kode tidak valid | Halaman "Invoice tidak ditemukan", tombol kembali | GAP |
| UI-18 | Webhook mengubah status saat invoice terbuka | Polling 8 detik memperbarui badge/tombol tanpa refresh manual | GAP |
| UI-19 | Tombol "Cek Status Pembayaran" | Memanggil verify; disabled saat memproses; pesan sukses/gagal tampil | GAP |
| UI-20 | Countdown dari `hold_expires` | Format mm:ss; berhenti di 00:00; status masih `held` sampai server expire (tombol bayar masih tampil) | GAP |
| UI-21 | Status `confirmed`/`paid_full` | Tombol bayar hilang; blok konfirmasi tampil; timeline selesai | GAP |
| UI-22 | Status `cancelled` | Badge tampil dan ada penjelasan; saat ini hanya `expired` yang punya blok pesan | BUG |
| UI-23 | Status `needs_admin_check` | Badge + langkah timeline; ada arahan menghubungi admin; saat ini tanpa arahan khusus | GAP |
| UI-24 | Klik "Bayar DP Sekarang" saat `window.snap` tidak ada | Pesan error; saat ini `return` diam-diam tanpa feedback | BUG |
| UI-25 | Tutup popup Snap (onClose/onError/onPending) | Verify dipanggil; status invoice menyesuaikan | GAP |
| UI-26 | Tombol "Salin" kode | Clipboard berhasil → "Tersalin"; gagal tidak crash | GAP |
| UI-27 | Bagikan via WhatsApp | Link berisi kode, tanggal, jam; `encodeURIComponent` aman | GAP |
| UI-28 | Route hash: `#admin`, `#/admin`, `#/booking/CODE`, `#/` | `#admin` membuka admin; `#/admin` saat ini tidak dikenali (jatuh ke halaman pelanggan); tetapkan route resmi | BUG |
| UI-29 | Tampilan 360px/768px | Tidak overflow horizontal; tombol dan teks terbaca | GAP |
| UI-30 | API membalas non-JSON/HTML error | Frontend menampilkan "Terjadi kesalahan", tidak crash | GAP |
| UI-31 | Buka invoice kode `BK-../../ADMIN` | Tidak mengakses endpoint admin; 404/error aman | GAP |

### M. Frontend admin (UA)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| UA-01 | Login admin benar | Token disimpan di `localStorage`; dashboard tampil | GAP |
| UA-02 | Login salah | Pesan error tampil; tetap di halaman login | GAP |
| UA-03 | Token expired/rusak saat buka dashboard | Diarahkan login atau pesan sesi habis; saat ini semua request gagal diam-diam (`catch(() => {})`) dan data kosong | GAP |
| UA-04 | Klik "Keluar" | Token terhapus; kembali ke login | GAP |
| UA-05 | Ringkasan admin | Kartu booking hari ini, DP masuk, sisa tagihan sesuai `/api/admin/summary` | GAP |
| UA-06 | Toggle "Harian/Mingguan" | Mode harian menampilkan 7 pil tanggal; mode mingguan memuat 7 hari | GAP |
| UA-07 | Render baris kalender | Field, jam, tanggal, nama, WA, harga, status tampil; saat ini JSON key kapital vs akses lowercase → semua `undefined` (BUG AD-05) | BUG |
| UA-08 | Klik "Tandai lunas"/"Batalkan" | Request dengan id yang benar berhasil; saat ini mengirim `b.code` ke route `{id}` → 404 | BUG |
| UA-09 | Daftar lapangan di Kelola | Menampilkan field nonaktif juga; saat ini memakai `/api/fields` publik yang menyaring nonaktif | GAP |
| UA-10 | Tambah lapangan baru tanpa rate | Field muncul di daftar; perlu UI harga agar tidak menghasilkan "Rp ∞" di pelanggan | GAP |
| UA-11 | Booking manual sukses | Alert sukses; daftar field/kalender ter-refresh; form sesuai; saat ini tidak refresh | GAP |
| UA-12 | Kelola settings (nama usaha, logo, warna, DP%, jam buka) | Tersedia di UI admin; saat ini tidak ada layar settings sama sekali | GAP |
| UA-13 | Edit rate per jam/hari di UI admin | Tersedia; saat ini hanya tambah field, tanpa editor rate | GAP |
| UA-14 | `VITE_API_URL` berakhiran slash | URL tidak jadi `//api/...`; `Admin.jsx` belum `.trim()`/hapus slash (berbeda dari `api.js`) | BUG |
| UA-15 | Route `#admin` vs `#/admin` | Konsisten dengan UI-28 | GAP |

### N. End-to-end (E2E)

| ID | Skenario | Ekspektasi | Status |
|---|---|---|---|
| E2E-01 | Pelanggan pilih lapangan/tanggal/jam → isi nama/WA → bayar kartu sandbox `4811 1111 1111 1114` + OTP `112233` → invoice | Status berubah `confirmed` (webhook atau verify); slot jadi `terisi`; tidak bisa dibooking orang lain | GAP |
| E2E-02 | Pilih QRIS/VA, biarkan pending → cek status | Status tetap `held`/menunggu; booking tetap ditahan sampai 15 menit | GAP |
| E2E-03 | Booking dibuat, tidak dibayar, lewat 15 menit | Slot kembali `tersedia`; pelanggan lain bisa booking; invoice lama `expired` | GAP |
| E2E-04 | Dua browser berebut slot sama | Satu sukses bayar, satu dapat 409 saat create | GAP |
| E2E-05 | Midtrans tidak mengirim webhook | Tombol Cek Status memverifikasi ke Midtrans dan mengubah booking jadi `confirmed` | GAP |
| E2E-06 | Bayar setelah hold expire (slot belum direbut) | Booking `needs_admin_check`, tampil di admin dengan status itu | GAP |
| E2E-07 | Admin login → kalender → batalkan / tandai lunas booking | Aksi berhasil, status dan slot berubah; terblokir BUG AD-05/AD-28 | GAP |
| E2E-08 | Admin buat booking manual → pelanggan lihat invoice | Booking `confirmed` muncul di slot `terisi` dan bisa dibuka via kode | GAP |
| E2E-09 | Refresh/halaman ditutup lalu buka ulang link invoice | Status terbaru termuat, polling jalan lagi | GAP |
| E2E-10 | Alur penuh di viewport 360px | Semua langkah bisa diselesaikan tanpa horizontal scroll | GAP |
| E2E-11 | Seed → booking → admin summary | Summary hari ini menghitung booking confirmed dengan DP dan sisa yang benar | GAP |

## 5. Matriks keamanan & operasional

### O. Keamanan (SEC)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| SEC-01 | `POST /api/bookings?dp_percent=1` | DP tetap dihitung server dari setting; override ditolak/diabaikan (BK-15) | BUG |
| SEC-02 | SQLi payload di `code`, `field_id`, `date`, `username`, `password` (`' OR 1=1--`, `; DROP TABLE`) | Semua query parameterized; tidak ada perubahan data/error SQL bocor; input non-UUID → 400 (bukan 500) | GAP |
| SEC-03 | XSS payload di `customer_name`, `customer_wa`, `business_name`, settings lain | Ter-escape sebagai teks di React; tidak ada eksekusi script | GAP |
| SEC-04 | Enumerasi kode booking publik | Kode acak 6 karakter (32^6) tidak dapat ditebak massal; rate limit/lockout atau tidak membocorkan PII | GAP |
| SEC-05 | Akses `GET /api/bookings/{code}` tanpa auth | Tidak membocorkan `snap_token`/nama pelanggan ke pihak yang menebak kode (PS-05) | BUG |
| SEC-06 | Brute force `/api/admin/login` | Rate limit/lockout; tidak ada enumerasi user | GAP |
| SEC-07 | JWT: `alg=none`, alg confusion, secret lemah, token kedaluwarsa | Semua ditolak; secret punya panjang minimum | GAP |
| SEC-08 | CORS dari origin asing | `FRONTEND_ORIGIN` terbatas; tanpa `Allow-Credentials`; default `*` tidak dipakai di produksi; preflight tidak membuka data sensitif | GAP |
| SEC-09 | Spam `POST /api/bookings/{code}/verify` tanpa auth | Rate limit; tidak memicu panggilan Midtrans tak terbatas | GAP |
| SEC-10 | Slot squatting: create booking fiktif untuk semua slot lapangan | Dampak 15 menit disadari; rate limit per IP/WA atau CAPTCHA dipertimbangkan | GAP |
| SEC-11 | Error verify/webhook/admin membocorkan detail internal | Respons generik; detail hanya di log; tidak ada body Midtrans/kredensial/stack DB | BUG |
| SEC-12 | Repository, log, bundle frontend | Tidak ada server key/secret hardcoded; bundle hanya berisi client key publik; log tidak memuat nilai key | GAP |
| SEC-13 | Body >1MB, JSON dalam, banyak field, NUL byte | Dibatasi (413/400), tidak OOM/500 | GAP |
| SEC-14 | Webhook forgery/replay: signature salah, payload diubah, kirim ulang | Signature salah 401; replay idempoten; amount dari DB | GAP |
| SEC-15 | Security headers (CSP, HSTS, X-Content-Type-Options, X-Frame-Options) | Terpasang di frontend/backend | GAP |
| SEC-16 | Mass assignment: tambah `status`, `price_total`, `dp_percent`, `dp_amount`, `code` di body create | Field asing diabaikan; server menghitung sendiri | GAP |
| SEC-17 | Booking ke field yang baru dinonaktifkan | Ditolak 4xx, bukan 500 (BK-12) | BUG |
| SEC-18 | Endpoint admin mutating tanpa token | Semua 401 (AU-11) | GAP |

### P. Operasional, konfigurasi, deploy (OPS)

| ID | Kasus / langkah | Ekspektasi | Status |
|---|---|---|---|
| OPS-01 | `config.Load` tanpa `DATABASE_URL`, `ADMIN_JWT_SECRET`, `ADMIN_PASSWORD`, atau `MIDTRANS_SERVER_KEY` | Error jelas saat start | GAP |
| OPS-02 | `MIDTRANS_IS_PRODUCTION=true/false/abc` | `true` → Snap production; `false`/nilai invalid → sandbox (tetapkan apakah invalid harus gagal) | GAP |
| OPS-03 | `MIDTRANS_SERVER_KEY` berisi spasi/newline | Di-trim; key valid tetap jalan | GAP |
| OPS-04 | `PUBLIC_BASE_URL` tidak diisi | Webhook tidak terkirim; `.env.example` belum mencantumkan variabel ini → tambahkan dokumentasi/validasi | BUG |
| OPS-05 | `FRONTEND_ORIGIN` salah/trailing slash/kosong | CORS sesuai domain; tidak default `*` di produksi; nilai di-trim | GAP |
| OPS-06 | Client key vs server key vs mode sandbox/production | Empat nilai satu mode; frontend menolak/warning bila beda mode; server key tidak pernah masuk bundle | GAP |
| OPS-07 | Deploy Vercel (root `backend`/`frontend`, alias, env) mengikuti README | Build sukses; env baru butuh deploy baru; `api/index.go` self-contained | GAP |
| OPS-08 | Worker expiry di Vercel vs server biasa | Slot expired tetap dilepas walau tidak ada GET slots; goroutine Vercel tidak andalkan context request | GAP |
| OPS-09 | Database down saat startup/request | Startup gagal jelas; request → 500 generik tanpa panic | GAP |
| OPS-10 | Seed dua kali | Idempoten | GAP |
| OPS-11 | Log produksi | Tidak memuat server key/JWT/secret; error create/verify tercatat cukup untuk diagnosis | GAP |
| OPS-12 | Timeout: middleware 30s vs HTTP client Midtrans 15s | Request tidak menggantung; error timeout tertangani | GAP |
| OPS-13 | Cold start serverless + `sync.Once` config | Konfigurasi DB/env dibaca sekali; tidak ada race | GAP |
| OPS-14 | Endpoint health check | Tersedia untuk monitoring; saat ini tidak ada | GAP |
| OPS-15 | Jam klien vs jam server (skew) | Countdown dan tanggal tidak memicu booking dianggap lampau; server tetap sumber kebenaran WIB | GAP |

## 6. Defect kandidat (dari pembacaan kode)

Severity = dampak bisnis/keamanan. Semua tetap harus dikonfirmasi dengan probe sebelum dinyatakan SOLID.

| ID | Severity | Defect | Lokasi | Test |
|---|---|---|---|---|
| D-01 | CRITICAL | DP bisa diturunkan client lewat query `?dp_percent=1` pada `POST /api/bookings`; README mengklaim server yang menentukan | `backend/server/handlers.go:174` | BK-15, SEC-01 |
| D-02 | CRITICAL | Booking tanggal hari ini ditolak pada pukul 07:00–23:59 WIB karena `Truncate(24h)` memotong di 00:00 UTC, bukan 00:00 WIB | `backend/internal/booking/service.go:84` | BK-09 |
| D-03 | CRITICAL | JSON kalender admin memakai nama field Go (`Code`, `StartHour`, …) tanpa tag, sedangkan frontend membaca `code`, `starthour`, `customername`, `wa`; baris kalender `undefined` | `backend/internal/admin/handlers.go:75`, `frontend/src/pages/Admin.jsx:121` | AD-05, UA-07 |
| D-04 | CRITICAL | Tombol admin mengirim `b.code` (`BK-…`) ke route `{id}` yang di-cast `::uuid`; cancel/mark-paid selalu 404 | `frontend/src/pages/Admin.jsx:126`, `backend/internal/admin/handlers.go:268` | AD-28 |
| D-05 | HIGH | Lapangan nonaktif → `ErrSlotGone` tidak dipetakan di handler create, jadi `500` bukan 4xx | `backend/server/handlers.go:137`, `backend/internal/booking/service.go:75` | BK-12, SEC-17 |
| D-06 | HIGH | `refund`/`partial_refund` mengembalikan actionable=false; booking tidak pernah ditandai `needs_admin_check` seperti komentar kode | `backend/internal/payment/midtrans.go:394` | PY-16 |
| D-07 | HIGH | `capture` langsung `confirmed` tanpa melihat `fraud_status`; capture `challenge` ikut terkonfirmasi | `backend/internal/payment/midtrans.go:388` | PY-17 |
| D-08 | HIGH | `default_dp_percent` dari settings tidak pernah dibaca; handler selalu 30% kecuali query param | `backend/server/handlers.go:174` | BK-17, AD-21 |
| D-09 | HIGH | Rate overlap: slot menampilkan harga termurah, `Create` menagih termahal | `backend/internal/booking/slots.go:52`, `backend/internal/booking/service.go:97` | BK-14, SL-11 |
| D-10 | HIGH | Settlement telat setelah slot direbut booking lain: set `needs_admin_check` bentrok dengan partial unique index → webhook 500/retry tanpa akhir | `backend/internal/booking/webhook_store.go:38`, `backend/migrations/0001_init.sql:49` | PY-24B, PY-40 |
| D-11 | HIGH | `verify` meneruskan `err.Error()` mentah (body Midtrans/DB) ke klien pada 502/500 | `backend/server/handlers.go:268`, `:280` | PY-35, PY-36, SEC-11 |
| D-12 | MEDIUM | `Create` tidak expire slot `held` yang sudah lewat; tanpa GET slots/worker, slot tetap 409 | `backend/internal/booking/service.go:113`, `backend/server/router.go:35` | BK-25 |
| D-13 | MEDIUM | `field_id`/`date` tidak valid memicu error Postgres → 500 pada create dan slots | `backend/internal/booking/service.go:68`, `backend/internal/booking/slots.go:50` | BK-11, SL-03 |
| D-14 | MEDIUM | Tambah field tidak transaksional & tanpa validasi: field sudah tersimpan walau rate gagal; nama duplikat/rate invalid → 500 | `backend/internal/admin/handlers.go:173` | AD-12, AD-14, AD-15 |
| D-15 | MEDIUM | Settings menerima key dan tipe apa pun, termasuk `default_dp_percent` invalid | `backend/internal/admin/handlers.go:217` | AD-19 |
| D-16 | MEDIUM | Cancel/mark-paid tidak memvalidasi transisi status; bisa membatalkan `paid_full` atau melunasi `cancelled` | `backend/internal/admin/handlers.go:264` | AD-30 |
| D-17 | MEDIUM | Rate 23–24 menampilkan slot jam 23 tetapi create menolak `start_hour=23`; `start_hour` hilang default 0 | `backend/internal/booking/service.go:87`, `slots.go:54` | SL-12, BK-05 |
| D-18 | MEDIUM | `midtrans_order_id` tidak pernah disimpan; fallback `LatestOrderID` mati; saat Snap gagal tidak ada jalur bayar ulang | `backend/internal/booking/service.go:201`, `backend/server/handlers.go:159` | PY-42, BK-24 |
| D-19 | MEDIUM | `verify` publik tanpa rate limit memicu panggilan Midtrans; endpoint status publik membocorkan `snap_token` + nama | `backend/server/router.go:88`, `handlers.go:206` | SEC-05, SEC-09, PS-05 |
| D-20 | MEDIUM | Booking manual mencatat DP 30% meski komentar "tanpa DP"; tanggal lampau tidak bisa dicatat admin | `backend/internal/admin/handlers.go:245` | AD-23, AD-24 |
| D-21 | MEDIUM | Kalender dengan tanggal invalid → cast SQL gagal → 500 | `backend/internal/admin/handlers.go:97` | AD-04 |
| D-22 | LOW | `payments.gross_amount` menyimpan DP dari DB, bukan nominal yang benar-benar dikirim Midtrans | `backend/internal/payment/midtrans.go:316` | PY-27 |
| D-23 | LOW | Tabrakan kode booking (unique `code`) dipetakan ke 409 "slot sudah diambil" | `backend/internal/booking/service.go:146` | BK-26 |
| D-24 | LOW | Frontend: field tanpa rate tampil "Rp ∞"; reload booking `held` tanpa token tidak memberi notice; status `cancelled` tanpa penjelasan; `bayarUlang` diam saat Snap tidak ada | `frontend/src/main.jsx:143`, `:382`, `:467`, `:347` | UI-03, UI-14, UI-22, UI-24 |
| D-25 | LOW | Race respons slot saat ganti tanggal cepat; tanpa AbortController | `frontend/src/main.jsx:68` | UI-07 |
| D-26 | LOW | Route `#/admin` tidak dikenali (hanya `#admin`) | `frontend/src/main.jsx:74` | UI-28, UA-15 |
| D-27 | LOW | Webhook `order_id` tak dikenal dijawab 200 sebelum signature dicek | `backend/internal/payment/midtrans.go:293` | PY-21 |
| D-28 | LOW | `Admin.jsx` tidak men-trim `VITE_API_URL`; trailing slash menghasilkan `//api` | `frontend/src/pages/Admin.jsx:4` | UA-14 |
| D-29 | OPS | `.env.example` tidak mencantumkan `PUBLIC_BASE_URL`; tanpa itu `notification_urls` tidak dikirim | `.env.example:1` | OPS-04 |
| D-30 | MEDIUM | Tidak ada rate limit login/create/verify; slot bisa di-squat 15 menit dengan booking fiktif | `backend/server/router.go` | AU-10, SEC-06, SEC-09, SEC-10 |

## 6a. Status perbaikan

Diperbarui setelah implementasi bertahap (CRITICAL → LOW). Verifikasi otomatis: `go test ./...`, `go vet ./...`, `npm test`, `npm run build`. Suite integrasi PostgreSQL belum dijalankan di mesin ini karena `TEST_DATABASE_URL` tidak tersedia; jalankan di lingkungan ber-DB sebelum deploy.

| Defect | Status | Perubahan utama |
|---|---|---|
| D-01, D-08 | FIXED | `POST /api/bookings` membaca `default_dp_percent` dari tabel settings; query `dp_percent` tidak lagi dipakai. |
| D-02 | FIXED | Validasi tanggal memakai awal hari WIB (`validBookingDate`), bukan `Truncate(24h)` UTC. |
| D-03, D-04 | FIXED | Kalender admin mengirim `id` + JSON snake_case; frontend memakai field itu dan mengirim UUID ke aksi cancel/mark-paid. |
| D-05 | FIXED | `ErrSlotGone` dipetakan ke 409 "lapangan tidak aktif". |
| D-06, D-07 | FIXED | Refund/partial_refund menandai `needs_admin_check`; `capture` + `fraud_status=challenge` tidak mengonfirmasi, `deny` membatalkan. |
| D-09 | FIXED | Pemilihan harga di `Create` dan `Slots` sama-sama memakai harga terendah pada rentang overlap. |
| D-10 | FIXED | `needs_admin_check` dikeluarkan dari partial unique index (migrasi `0002_needs_admin_not_blocking.sql`) dan dari pengunci slot; webhook telat tidak lagi 500. |
| D-11 | FIXED | Error `verify`/`pay` tidak lagi mengirim body Midtrans/DB mentah; detail hanya di log. |
| D-12 | FIXED | `Create` memanggil `ExpireHeld` lebih dulu; expire juga mencakup `pending_payment`. |
| D-13 | FIXED | Field ID divalidasi sebagai UUID; field harus ada dan aktif; tanggal invalid → 400 sebelum query. |
| D-14 | FIXED | Tambah field + rates dalam satu transaksi, dengan validasi rentang/harga/day_type/duplikat; nama duplikat → 409. |
| D-15 | FIXED | Settings memakai whitelist key + validasi tipe/rentang, disimpan dalam transaksi. |
| D-16 | FIXED | Cancel/mark-paid memakai state machine; status final tidak bisa diubah sembarangan; bentrok slot → 409. |
| D-17 | FIXED | `start_hour` wajib dikirim; jam 23 diizinkan bila rate tersedia. |
| D-18 | FIXED | `midtrans_order_id` disimpan; endpoint `POST /api/bookings/{code}/pay` membuat/mengambil ulang token Snap sehingga booking yang gagal Snap bisa dibayar. |
| D-19 | PARTIAL | `GET /api/bookings/{code}` tidak lagi mengirim `snap_token`; token dibuat lewat `/pay`. Rate limit ditambahkan. Nama pelanggan masih tampil bila kode diketahui (perlu desain ownership token untuk menutup penuh). |
| D-20 | FIXED | `CreateManual` memakai DP 0% dan boleh tanggal lampau. |
| D-21 | FIXED | Tanggal kalender invalid → 400 sebelum query SQL. |
| D-22 | FIXED | `payments.gross_amount` memakai nominal dari payload/status Midtrans, fallback ke DP DB bila tidak parse. |
| D-23 | FIXED | Tabrakan kode `bookings_code_key` memicu retry kode (maks 5), bukan 409 slot. |
| D-24 | FIXED | Field tanpa rate menampilkan "Harga belum tersedia"; status `cancelled` punya penjelasan; pembayaran ulang memberi pesan; halaman invoice memakai tombol bayar baru. |
| D-25 | FIXED | Permintaan slot memakai sequence guard agar respons lama tidak menimpa tanggal baru. |
| D-26 | FIXED | Route `#admin` dan `#/admin` sama-sama membuka dashboard. |
| D-27 | ACCEPTED | `order_id` tak dikenal tetap 200 (tanpa booking tidak ada nominal untuk verifikasi signature); tidak mengubah data. |
| D-28 | FIXED | `VITE_API_URL` di `Admin.jsx` di-trim dan trailing slash dibuang. |
| D-29 | FIXED | `.env.example` mencantumkan `PUBLIC_BASE_URL`; README menyebut migrasi 0002. |
| D-30 | FIXED | Rate limit fixed-window untuk login, create, status, pay, dan verify. |

## 7. Urutan eksekusi

| Prioritas | Fokus | Test case |
|---|---|---|
| P0 — gate | Smoke alur uang & auth | BK-01, BK-03, BK-09, BK-15, BK-22, SL-06, SL-13, PY-09, PY-18, PY-24, AU-01, AD-05, AD-28, UI-16, E2E-01 |
| P1 — integritas | Harga, DP, slot, expiry, webhook, DB | PR-01..10, BK-05..27, SL-01..18, EX-01..09, PY-01..44, DB-01..14, AD-07..30 |
| P2 — UX | Pelanggan, admin, E2E | UI-01..31, UA-01..15, E2E-02..11 |
| P3 — hardening | Keamanan, config, deploy | SEC-01..18, OPS-01..15 |

## 8. Pemetaan otomasi

| Layer | Cakupan | Cara |
|---|---|---|
| Unit Go (tanpa DB) | TW-01..04, PR-01..06, PY-07..15, PY-28, BK-26 (setelah helper diekstrak), DB-02, AU-05..09 (middleware dengan pool nil), `weekDates`, `FormatRupiah`, config | `cd bookingdp/backend && go test ./...` |
| Integrasi Go + PostgreSQL | BK-01..27, SL-*, EX-*, PY-18..27, PY-29..40, PS-*, AU-01..03, AD-*, DB-*, FS-* | DB test khusus + migrasi + truncate; Midtrans diarahkan ke `httptest.Server` (client menerima `snapURL`) |
| Frontend unit | TW-05, format helper, UI-03/09/12/14/20/21/22/24/28, UA-07 | Vitest + React Testing Library; komponen invoice perlu diekspor/di-refactor agar bisa di-render |
| E2E | E2E-01..11, UI-16/18, UA-01/08 | Playwright + Midtrans sandbox; satu project mobile 360px |
| Manual/security | SEC-*, OPS-*, UI-29, verifikasi dashboard Midtrans | Probe `curl`/DevTools + bukti status/body |

### Persiapan testability (tanpa mengubah perilaku)

- Suntik clock ke `booking.Service.Create` atau ekstrak fungsi murni `validBookingDate(date, now)` supaya BK-08/BK-09 deterministik.
- Ekstrak resolusi harga/slot ke satu fungsi bersama agar BK-14/SL-11 menguji sumber yang sama.
- Beri JSON tag pada DTO kalender admin dan uji kontrak JSON-nya.
- Ekstrak parser `order_id` ke fungsi murni (PY-28) dan pakai di `ProcessTransaction`.
- Untuk test Snap, gunakan `payment.NewClient(key, httptestURL)`; jangan memanggil Midtrans asli di unit test.
- Ekspor `InvoicePage`/helper frontend atau uji lewat Playwright; `Admin` dan `App` saat ini tidak menerima props untuk injeksi API.

### Kriteria lulus

1. `go vet ./...` bersih dan `go test ./...` hijau untuk test yang mengunci perilaku benar.
2. Test integrasi lulus pada DB bersih dan tetap lulus saat dijalankan ulang (idempoten).
3. E2E sandbox membuktikan satu siklus `held → confirmed` dan satu siklus `held → expired`.
4. Setiap defect di tabel §6 punya bukti request/response atau test yang gagal; defect yang belum diperbaiki dicatat sebagai known-bug, bukan diklaim lulus.
5. Tidak ada test yang memakai database produksi, key production, atau mengirim transaksi uang nyata.

## 9. Di luar cakupan

- Perbaikan source code/defect (dokumen ini hanya rencana pengujian; implementasi fix perlu persetujuan terpisah).
- Load test/benchmark kapasitas, audit keamanan menyeluruh, dan pengujian perangkat mobile native.
- Transaksi production Midtrans dan pengujian uang nyata.
- Perubahan desain produk untuk kasus yang masih perlu keputusan (mis. booking tanggal lampau oleh admin, `hold_minutes`, `open_hour`).

## 10. Keputusan yang sudah diambil

| Hal | Keputusan |
|---|---|
| DP publik boleh dioverride query? | Tidak. Server baca `default_dp_percent` dari settings; query param diabaikan (D-01/D-08) |
| Slot jam 23 | Diizinkan bila rate 23–24 ada; `start_hour` wajib dikirim (D-17) |
| `needs_admin_check` saat slot sudah direbut | Dikeluarkan dari unique index lewat migrasi `0002_needs_admin_not_blocking.sql` (D-10) |
| Booking manual | DP 0% dan tanggal lampau diizinkan (D-20) |
| Paparan `snap_token` | Token tidak dikirim di GET status; dibuat lewat `POST /api/bookings/{code}/pay` (D-19) |
| `hold_minutes`/`open_hour` di settings | Belum ditegakkan di logika slot/hold; tetap tercatat sebagai gap produk (EX-08/TW-07) |
| Nama pelanggan di GET status | Masih tampil bila kode diketahui; perlu ownership token untuk menutup penuh (D-19) |

