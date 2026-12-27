# BookingDP

Aplikasi web **booking lapangan futsal + pembayaran DP online** untuk pemilik
lapangan dan venue olahraga. Pelanggan memesan jadwal sendiri tanpa perlu
login, membayar DP lewat Midtrans, dan langsung mendapat kode booking. Pemilik
mendapat dashboard untuk memantau jadwal, pembayaran, dan booking manual.

- **Demo langsung:** https://frontend-omega-rouge-44.vercel.app
- **Halaman admin demo:** https://frontend-omega-rouge-44.vercel.app/#admin

## Kenapa BookingDP

- **Pelanggan bisa booking sendiri 24 jam** — tanpa daftar akun, tanpa chat
  balas-balasan untuk cek jadwal kosong.
- **DP masuk di muka** — pembayaran DP via Midtrans Snap (kartu, VA, QRIS,
  dan metode lain yang aktif di akun Midtrans Anda), sehingga slot yang
  dipesan tidak gampang hangus.
- **Tidak ada booking ganda** — satu slot hanya bisa dimiliki satu pelanggan,
  dijaga langsung di level database, bukan sekadar tampilan.
- **Pemilik tetap pegang kendali** — lihat jadwal harian/mingguan, catat
  booking manual, tandai lunas, atau batalkan dari dashboard admin.

## Cara kerja untuk pelanggan

1. **Pilih lapangan** — semua lapangan aktif tampil beserta harga mulai per jam.
2. **Pilih tanggal dan jam** — jadwal 7 hari ke depan; tiap jam berstatus
   **tersedia**, **ditahan**, atau **terisi**.
3. **Isi nama dan nomor WhatsApp** — tanpa membuat akun.
4. **Bayar DP** — popup Midtrans Snap terbuka; setelah pembayaran selesai
   pelanggan menerima **kode booking** (contoh `BK-AB12CD`).

Halaman invoice menampilkan total sewa, DP yang sudah dibayar, **sisa tagihan
yang dibayar di tempat**, hitungan mundur masa tahan slot, dan status booking
yang ikut terbarui otomatis. Link invoice bisa dibuka ulang kapan saja,
disalin, atau dibagikan lewat WhatsApp.

## Fitur untuk pemilik

**Di dashboard admin** (buka `#admin`, login dengan username dan password):

- Ringkasan hari ini: jumlah booking, DP masuk, dan sisa tagihan.
- Kalender booking harian dan mingguan.
- Tambah lapangan baru.
- Buat booking manual (misalnya pesanan via telepon atau datang langsung).
- Tandai lunas dan batalkan booking.

**Yang bisa disesuaikan untuk usaha Anda:**

- Nama usaha dan logo yang tampil di halaman pelanggan.
- Jumlah lapangan dan harga per jam, terpisah untuk hari kerja dan akhir pekan
  (jam ramai bisa dibedakan).
- Persentase DP default (contoh 30%).

Pengaturan di atas saat ini diatur lewat konfigurasi/API dan bisa dibantu saat
pemasangan.

## Kenapa aman dan andal

- **Anti booking ganda di level database** — dua orang yang berebut slot sama
  pada saat bersamaan tidak mungkin sama-sama berhasil.
- **Slot ditahan 15 menit** selama menunggu pembayaran, lalu dilepas otomatis
  jika tidak dibayar, sehingga jadwal tidak terkunci selamanya.
- **Status pembayaran hanya berubah lewat notifikasi resmi Midtrans** yang
  sudah diverifikasi tanda tangannya — bukan dari redirect browser.
- **Harga dan nominal DP dihitung di server**, jadi tidak bisa dimanipulasi
  dari sisi pelanggan.
- **Notifikasi pembayaran tidak dobel** walau Midtrans mengirim ulang pesan
  yang sama.
- **Pembayaran telat** setelah slot dilepas ditandai untuk dicek admin.
- Zona waktu **Asia/Jakarta (WIB)**, semua nominal dalam **Rupiah**, seluruh
  tampilan berbahasa Indonesia.

## Coba demo

1. Buka https://frontend-omega-rouge-44.vercel.app dan coba alur pelanggan:
   pilih lapangan, tanggal, jam, isi nama dan WhatsApp, lalu lanjut ke
   pembayaran.
2. Demo memakai **Midtrans mode sandbox** — tidak ada uang sungguhan yang
   ditagih. Contoh kartu uji: `4811 1111 1111 1114`, CVV `123`, OTP `112233`.
3. Untuk melihat dashboard admin, buka
   https://frontend-omega-rouge-44.vercel.app/#admin lalu login dengan
   username `admin` dan password `admin123`.

## Spesifikasi singkat

| Aspek | Keterangan |
|---|---|
| Jenis | Aplikasi web, mobile-first (nyaman dipakai dari HP) |
| Akses pelanggan | Tanpa login — cukup nama dan nomor WhatsApp |
| Akses admin | Login username dan password |
| Pembayaran | Midtrans Snap (mode sandbox untuk demo, production untuk usaha nyata) |
| Database | PostgreSQL |
| Teknologi | Backend Go, frontend React + Vite + Tailwind |
| Hosting | Vercel (frontend & backend), database Neon/Supabase, atau Render/Railway |

## Cara membeli

Harga dan paket pemasangan dapat ditanyakan lewat email
**audreyraymond14@gmail.com** dengan subjek "Beli BookingDP". Produk ini juga
tercantum di halaman produk portofolio:
https://website-audrey-raymond.vercel.app/produk

## Untuk developer

Panduan teknis (menjalankan lokal, migrasi database, deploy, konfigurasi
Midtrans, troubleshooting, dan daftar endpoint API) ada di
[DEPLOY.md](DEPLOY.md). Daftar skenario pengujian ada di
[TEST-CASES.md](TEST-CASES.md), dan daftar environment variable ada di
[.env.example](.env.example).
