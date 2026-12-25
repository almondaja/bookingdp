# BookingDP 🏸

Aplikasi web **jadwal online + bayar DP** untuk penyewaan lapangan futsal.
Demo siap tawarkan ke pemilik usaha — nama usaha, logo, warna, harga, dan
persentase DP mudah diganti lewat konfigurasi/admin.

- **Pelanggan** (tanpa login): pilih lapangan → tanggal → jam (slot: tersedia /
  ditahan / terisi) → isi nama & WhatsApp → bayar DP via Midtrans Snap →
  halaman status berisi kode booking & sisa tagihan.
- **Admin** (login): kalender harian/mingguan, kelola lapangan & harga per jam
  (jam ramai), jam buka, % DP, booking manual, batalkan, tandai lunas,
  ringkasan (booking hari ini, DP masuk, sisa tagihan).

## Stack

| Bagian | Teknologi | Deploy |
|---|---|---|
| Frontend | React + Vite + Tailwind, mobile-first | Vercel |
| Backend | Go (chi + pgx), REST API | Render / Railway |
| Database | PostgreSQL | Neon / Supabase |
| Pembayaran | Midtrans Snap, mode **SANDBOX** | — |

## Struktur

```
bookingdp/
├── backend/                 # Go API
│   ├── cmd/server/          # main + handler + worker pelepasan slot
│   ├── internal/
│   │   ├── booking/         # logika booking + anti booking ganda
│   │   ├── payment/         # Midtrans Snap + webhook idempotent
│   │   ├── auth/            # login admin (bcrypt + JWT)
│   │   ├── admin/           # handler dashboard admin
│   │   ├── timewall/        # zona waktu Asia/Jakarta + format Rupiah
│   │   ├── config/ db/      # env + pool pgx
│   │   └── seed/main.go     # seed demo
│   └── migrations/0001_init.sql
└── frontend/                # React + Vite + Tailwind
    └── src/ (lib/, pages/)
```

## Jalan cepat (lokal)

```bash
# 1. Database — buat DB PostgreSQL, jalankan migrasi:
psql "$DATABASE_URL" -f backend/migrations/0001_init.sql

# 2. Seed data demo (3 lapangan, booking 7 hari, admin demo):
export DATABASE_URL=... ADMIN_PASSWORD=admin123
cd backend && go run ./seed

# 3. Backend:
cd backend && ADMIN_JWT_SECRET=devsecret ADMIN_PASSWORD=admin123 \
  MIDTRANS_SERVER_KEY=SB-Mid-server-xxx go run ./cmd/server   # :8080

# 4. Frontend:
cd frontend && npm install && npm run dev                     # :5173
```

Login admin demo: username `admin`, password = `ADMIN_PASSWORD` yang disemai.

## Deploy

### Database — Neon / Supabase
1. Buat proyek → salin connection string (`...?sslmode=require`).
2. Jalankan `backend/migrations/0001_init.sql` (SQL editor Neon/Supabase bisa
   langsung tempel isinya), lalu `go run ./seed` dari laptop Anda dengan
   `DATABASE_URL` produksi.

### Backend — Render (atau Railway)
- **New Web Service** → hubungkan repo → root `backend/`.
- **Build:** `go build -o app ./cmd/server` — **Start:** `./app`.
- Environment variable: isi semua dari [`.env.example`](.env.example)
  (`DATABASE_URL`, `ADMIN_USERNAME`, `ADMIN_PASSWORD`, `ADMIN_JWT_SECRET`,
  `MIDTRANS_SERVER_KEY`, `MIDTRANS_IS_PRODUCTION=false` untuk sandbox,
  `FRONTEND_ORIGIN` = domain Vercel Anda).
- Catat URL, mis. `https://bookingdp-api.onrender.com`.

### Frontend — Vercel
- **New Project** → root `frontend/` (Vercel otomatis deteksi Vite).
- Environment variable:
  - `VITE_API_URL` = URL backend di atas
  - `VITE_MIDTRANS_CLIENT_KEY` = client key sandbox Midtrans
  - (opsional) `VITE_MIDTRANS_SNAP_URL` = default sandbox sudah benar
- Domain frontend ke `FRONTEND_ORIGIN` di backend agar CORS lolos.

### Midtrans Sandbox
1. Daftar/akun dashboard sandbox: https://dashboard.sandbox.midtrans.com
2. Settings → Access Keys: salin **Server Key** (→ `MIDTRANS_SERVER_KEY`) dan
   **Client Key** (→ `VITE_MIDTRANS_CLIENT_KEY`).
3. Payment → Snap: aktifkan notifikasi, arahkan **Payment Notification URL**
   ke `https://<backend-anda>/api/payments/webhook` (HTTP POST).
4. Kartu uji sandbox: `4811 1111 1111 1114`, CVV `123`, expiry bebas,
   OTP `112233`.

> Penting: status booking **hanya** berubah lewat webhook Midtrans yang sudah
> diverifikasi `signature_key` — redirect browser tidak pernah mengubah status.

## Aturan penting yang sudah diterapkan

- ✅ **Anti booking ganda di level database** — partial unique index
  `uq_active_slot_per_field`; dua transaksi bersamaan yang merebut slot yang
  sama pasti gagal salah satu (respons 409).
- ✅ **Slot ditahan 15 menit** (`status='held'` + `hold_expires_at`) — dilepas
  otomatis oleh worker tiap 30 detik + expire on-read saat GET slots.
- ✅ **Status hanya berubah lewat webhook Midtrans** yang diverifikasi
  `signature_key` (SHA512 terhadap gross amount **dari DB**).
- ✅ **Webhook idempotent** — `payments.order_id UNIQUE` +
  `INSERT ... ON CONFLICT DO NOTHING`.
- ✅ **Pembayaran telat** (setelah slot dilepas) → booking ditandai
  `needs_admin_check` untuk dicek admin.
- ✅ **Harga & DP dihitung di server** — frontend tidak pernah menentukan nilai.
- ✅ Zona waktu **Asia/Jakarta**, uang integer **Rupiah**, seluruh teks
  **Bahasa Indonesia**.
- ✅ Semua key/password **environment variable** — lihat [`.env.example`](.env.example).

## Endpoint API

Publik: `GET /api/settings` · `GET /api/fields` · `GET /api/slots?field_id=&date=`
· `POST /api/bookings` · `GET /api/bookings/{code}`

Midtrans: `POST /api/payments/webhook`

Admin (JWT `POST /api/admin/login`):
`GET /api/admin/calendar?date=&week=` · `GET /api/admin/summary`
· `GET|POST /api/admin/fields` · `DELETE /api/admin/fields/{id}`
· `PUT /api/admin/settings` · `POST /api/admin/bookings`
· `POST /api/admin/bookings/{id}/cancel` · `POST /api/admin/bookings/{id}/mark-paid`
