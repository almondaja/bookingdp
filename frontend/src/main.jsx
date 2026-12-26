import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import { api } from './lib/api'
import { rupiah, todayISO, nextDays, jamLabel, SLOT_LABEL, BOOKING_LABEL } from './lib/format'

// Muat Midtrans Snap (sandbox by default) sebelum render.
const snapURL = import.meta.env.VITE_MIDTRANS_SNAP_URL || 'https://app.sandbox.midtrans.com/snap/snap.js'
const clientKey = (import.meta.env.VITE_MIDTRANS_CLIENT_KEY || '').trim()
// Mode client key harus sama dengan mode Snap URL, kalau tidak popup bayar
// pasti gagal walau token dari backend valid.
//   sandbox    -> SB-Mid-client-…  + app.sandbox.midtrans.com
//   production -> Mid-client-…     + app.midtrans.com
const clientKeyMode = clientKey.startsWith('SB-Mid-client-') ? 'sandbox'
  : clientKey.startsWith('Mid-client-') ? 'production'
  : clientKey ? 'tidak dikenal' : 'kosong'
const snapMode = snapURL.includes('app.sandbox.midtrans.com') ? 'sandbox' : 'production'
const snapModeCocok = clientKeyMode === snapMode

function loadSnap() {
  return new Promise(resolve => {
    if (window.snap) return resolve(true)
    if (!clientKey) {
      console.warn('[snap] VITE_MIDTRANS_CLIENT_KEY kosong — popup pembayaran tidak akan bisa dibuka')
      return resolve(false)
    }
    if (!snapModeCocok) {
      console.warn(`[snap] client key mode=${clientKeyMode} tapi Snap URL mode=${snapMode} — keduanya harus sama`)
    }
    const s = document.createElement('script')
    s.src = snapURL
    s.dataset.clientKey = clientKey
    s.onload = () => resolve(true)
    s.onerror = () => resolve(false) // tanpa snap, pelanggan tetap melihat kode booking
    document.head.appendChild(s)
  })
}

import Admin from './pages/Admin'

// Halaman pelanggan (tanpa login): pilih lapangan -> tanggal -> slot ->
// isi nama & WA -> bayar DP (Midtrans Snap) -> halaman status.
// Rute hash #admin memuat dashboard admin.
export default function App() {
  const [route, setRoute] = useState(() => window.location.hash)
  useEffect(() => {
    const onHash = () => setRoute(window.location.hash)
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])
  useEffect(() => { loadSnap() }, [])
  const [settings, setSettings] = useState(null)
  const [fields, setFields] = useState([])
  const [fieldId, setFieldId] = useState(null)
  const [dates] = useState(() => nextDays(7))
  const [date, setDate] = useState(todayISO())
  const [slots, setSlots] = useState([])
  const [slot, setSlot] = useState(null)
  const [nama, setNama] = useState('')
  const [wa, setWa] = useState('')
  const [error, setError] = useState('')
  const [payError, setPayError] = useState('')
  const [loading, setLoading] = useState(false)
  const slotReq = useRef(0)

  useEffect(() => { api.settings().then(setSettings).catch(() => {}) }, [])
  useEffect(() => { api.fields().then(fs => { setFields(fs); if (fs[0]) setFieldId(fs[0].id) }).catch(() => setError('Gagal memuat lapangan')) }, [])

  useEffect(() => {
    if (!fieldId || !date) return
    const seq = ++slotReq.current
    setSlot(null)
    setSlots([])
    api.slots(fieldId, date)
      .then(d => { if (seq === slotReq.current) { setSlots(d.slots); setError('') } })
      .catch(() => { if (seq === slotReq.current) { setSlots([]); setError('Gagal memuat slot') } })
  }, [fieldId, date])

  if (route.startsWith('#admin') || route.startsWith('#/admin')) return <Admin />

  async function bayar(e) {
    e.preventDefault()
    setError('')
    setPayError('')
    setLoading(true)
    try {
      const b = await api.createBooking({ field_id: fieldId, date, start_hour: slot.hour, customer_name: nama, customer_wa: wa })
      // Pindah ke halaman invoice; popup pembayaran dibuka dari sana
      // lewat snap.pay callback supaya status langsung ter-update.
      window.location.hash = `#/booking/${b.code}`
      if (b.snap_token && window.snap) {
        window.snap.pay(b.snap_token, {
          onSuccess: () => { window.location.hash = `#/booking/${b.code}` },
          onPending: () => { window.location.hash = `#/booking/${b.code}` },
          onError: () => { window.location.hash = `#/booking/${b.code}` },
        })
      } else if (!b.snap_token) {
        // Token kosong = server gagal membuat transaksi Snap (penyebabnya
        // ditulis di log backend: "snap token gagal untuk <kode>: ...").
        setPayError('Kode booking tersimpan, tapi pembayaran online belum bisa dibuka. Simpan kode di bawah dan hubungi admin.')
      } else {
        setPayError('Skrip pembayaran Midtrans gagal dimuat. Muat ulang halaman lalu coba lagi, atau hubungi admin dengan kode booking kamu.')
      }
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  // Rute invoice pelanggan: #/booking/<KODE> — bisa dibuka ulang kapan saja
  // lewat link, refresh, atau dari riwayat chat WhatsApp.
  if (route.startsWith('#/booking/')) {
    const code = decodeURIComponent(route.replace('#/booking/', '').trim().toUpperCase())
    return <InvoicePage code={code} payError={payError} />
  }

  const namaUsaha = settings?.business_name || 'BOOKING FUTSAL'
  return (
    <main className="max-w-lg mx-auto px-4 pb-24">
      {/* Masthead ala papan skor: garis lapangan + judul display tebal */}
      <header className="py-8 court-line">
        <div className="flex items-center gap-3">
          {settings?.logo_url && <img src={settings.logo_url} alt="logo" className="h-11 w-11 border-2 border-ink shadow-hard-sm" />}
          <div>
            <p className="text-[11px] tracking-[0.35em] text-chalk/50 uppercase">Futsal · DP Online</p>
            <h1 className="font-display text-4xl uppercase leading-none text-chalk">{namaUsaha}</h1>
          </div>
        </div>
      </header>

      {/* 1. Pilih lapangan — kartu tiket dengan bayangan offset keras */}
      <section className="mb-8">
        <SectionTitle num="01" title="Pilih Lapangan" />
        <div className="grid grid-cols-1 gap-3">
          {fields.map(f => {
            const aktif = f.id === fieldId
            return (
              <button key={f.id} onClick={() => setFieldId(f.id)}
                className={`text-left border-2 p-4 transition-transform ${aktif ? 'bg-amber-board text-ink border-ink shadow-hard -translate-y-0.5' : 'bg-court-800 text-chalk border-chalk/20 hover:border-chalk/50'}`}>
                <div className="flex items-center justify-between">
                  <span className="font-display text-xl uppercase tracking-wide">{f.name}</span>
                  <span className={`score-cell text-xs border px-2 py-0.5 ${aktif ? 'border-ink' : 'border-chalk/30 text-chalk/60'}`}>
                    {aktif ? 'DIPILIH' : 'PILIH'}
                  </span>
                </div>
                <span className="block text-sm mt-1 opacity-70">
                  {f.rates.length
                    ? `Mulai ${rupiah(Math.min(...f.rates.map(r => r.price)))} / jam`
                    : 'Harga belum tersedia'}
                </span>
              </button>
            )
          })}
        </div>
      </section>

      {/* 2. Pilih tanggal — pil venue ala jadwal pertandingan */}
      <section className="mb-8">
        <SectionTitle num="02" title="Pilih Tanggal" />
        <div className="flex gap-2 overflow-x-auto pb-2 -mx-4 px-4">
          {dates.map(d => {
            const aktif = d.iso === date
            return (
              <button key={d.iso} onClick={() => setDate(d.iso)}
                className={`shrink-0 score-cell border-2 px-3 py-2 text-sm transition-transform ${aktif ? 'bg-brand text-court-900 border-ink shadow-hard-sm -translate-y-0.5 font-bold' : 'bg-court-800 text-chalk/70 border-chalk/20 hover:border-chalk/50'}`}>
                {d.label}
              </button>
            )
          })}
        </div>
      </section>

      {/* 3. Pilih jam — grid sel papan skor */}
      <section className="mb-8">
        <SectionTitle num="03" title="Pilih Jam" />
        <div className="grid grid-cols-3 gap-2.5">
          {slots.map(s => {
            const L = SLOT_LABEL[s.status]
            const dipilih = slot?.hour === s.hour
            return (
              <button key={s.hour} disabled={s.status !== 'tersedia'} onClick={() => setSlot(s)}
                className={`score-cell border-2 p-2 text-left ${dipilih ? 'bg-coral text-chalk border-ink shadow-hard-sm -translate-y-0.5' : L.warna} ${s.status !== 'tersedia' && !dipilih ? 'line-through' : ''}`}>
                <span className="block font-bold text-sm">{jamLabel(s.hour)}</span>
                <span className="block text-[11px] opacity-80">{L.teks} · {rupiah(s.price)}</span>
              </button>
            )
          })}
          {!slots.length && <p className="text-sm text-chalk/50 col-span-3">Tidak ada slot pada tanggal ini.</p>}
        </div>
        <div className="mt-3 flex gap-4 text-[11px] text-chalk/60">
          <span><i className="inline-block w-3 h-3 bg-chalk border border-ink mr-1 align-middle" />Tersedia</span>
          <span><i className="inline-block w-3 h-3 bg-amber-board border border-ink mr-1 align-middle" />Ditahan</span>
          <span><i className="inline-block w-3 h-3 bg-court-700 border border-chalk/20 mr-1 align-middle" />Terisi</span>
        </div>
      </section>

      {/* 4. Data + bayar DP — formulir di atas kertas tiket chalk */}
      <section>
        <SectionTitle num="04" title="Data Pemesan & Bayar DP" />
        {error && <p className="mb-3 border-2 border-coral bg-coral/20 text-chalk p-3 text-sm font-medium">{error}</p>}
        <form onSubmit={bayar} className="space-y-3 ticket border-2 border-ink p-5 shadow-hard">
          <label className="block">
            <span className="block text-[11px] uppercase tracking-widest text-ink/60 mb-1">Nama lengkap</span>
            <input value={nama} onChange={e => setNama(e.target.value)} required
              placeholder="Nama kamu" className="w-full bg-white border-2 border-ink p-3 focus:outline-none focus:bg-amber-board/20" />
          </label>
          <label className="block">
            <span className="block text-[11px] uppercase tracking-widest text-ink/60 mb-1">Nomor WhatsApp</span>
            <input value={wa} onChange={e => setWa(e.target.value)} required inputMode="tel"
              placeholder="08xx xxxx xxxx" className="w-full bg-white border-2 border-ink p-3 focus:outline-none focus:bg-amber-board/20" />
          </label>
          <div className="bg-ink text-chalk p-3 text-sm leading-relaxed">
            Slot ditahan <b className="text-amber-board">15 menit</b> sampai pembayaran DP selesai.
            {settings?.default_dp_percent && <> DP default <b className="text-amber-board">{settings.default_dp_percent}%</b> (dihitung server saat booking dibuat).</>}
          </div>
          <button disabled={!slot || loading}
            className="w-full bg-brand text-court-900 font-display uppercase text-xl tracking-wide border-2 border-ink p-3 shadow-hard-sm active:translate-x-[3px] active:translate-y-[3px] active:shadow-none disabled:opacity-40 disabled:cursor-not-allowed">
            {loading ? 'Memproses…' : 'Bayar DP Sekarang'}
          </button>
          {!slot && <p className="text-center text-xs text-ink/50">Pilih lapangan, tanggal, dan jam dulu ya.</p>}
        </form>
      </section>

      <footer className="mt-12 text-center text-[11px] tracking-[0.3em] uppercase text-chalk/40 court-line pt-6">
        BookingDP — DP aman via Midtrans
      </footer>
    </main>
  )
}

function SectionTitle({ num, title }) {
  return (
    <h2 className="flex items-baseline gap-2 mb-3">
      <span className="score-cell font-display text-coral text-lg">{num}</span>
      <span className="font-display uppercase text-2xl text-chalk tracking-wide">{title}</span>
      <span className="flex-1 border-b-2 border-dashed border-chalk/20 mb-1" />
    </h2>
  )
}

// Urutan langkah invoice, dipetakan dari status booking.
const STEPS = [
  { key: 'dibuat',   label: 'Booking dibuat' },
  { key: 'bayar',    label: 'DP dibayar' },
  { key: 'main',     label: 'Main & lunas di tempat' },
]
function stepIndex(status) {
  switch (status) {
    case 'pending_payment': return 0
    case 'held':            return 1 // ditahan, menunggu pembayaran
    case 'confirmed':
    case 'paid_full':       return 1
    case 'needs_admin_check': return 1
    case 'expired':
    case 'cancelled':       return -1
    default:                return 0
  }
}
function StatusBadge({ status }) {
  const label = BOOKING_LABEL[status] || status
  const warna =
    status === 'confirmed' || status === 'paid_full'
      ? 'bg-brand text-court-900'
      : status === 'expired' || status === 'cancelled'
        ? 'bg-court-700 text-chalk/70'
        : 'bg-amber-board text-ink'
  return <span className={`score-cell inline-block border-2 border-ink px-4 py-1.5 text-sm font-bold uppercase ${warna}`}>{label}</span>
}

// Halaman invoice/detail pesanan pelanggan. Rute #/booking/<KODE>.
// Polling tiap 5 detik supaya status berubah sendiri setelah webhook Midtrans masuk.
function InvoicePage({ code, payError }) {
  const [b, setB] = useState(null)
  const [err, setErr] = useState('')
  const [copied, setCopied] = useState(false)
  const [now, setNow] = useState(() => Date.now())
  const [paying, setPaying] = useState(false)
  const [cek, setCek] = useState(null)   // { ok, message, midtrans_status }
  const [ceking, setCeking] = useState(false)

  // Sinkronisasi status ke Midtrans (tombol "Cek Status" & otomatis
  // setelah popup pembayaran ditutup).
  const cekStatus = async ({ diam = false } = {}) => {
    if (!diam) setCeking(true)
    try {
      const r = await api.verify(code)
      setCek({ ok: !!r.verified, message: r.message || '', midtrans_status: r.midtrans_status || '' })
      if (r.status) setB(prev => (prev ? { ...prev, status: r.status } : prev))
      if (r.verified || r.status) {
        try { setB(await api.booking(code)) } catch { /* biarkan status sementara */ }
      }
    } catch (e) {
      setCek({ ok: false, message: e.message, midtrans_status: '' })
    } finally {
      if (!diam) setCeking(false)
    }
  }

  useEffect(() => {
    let hidup = true
    const muat = async () => {
      try {
        const d = await api.booking(code)
        if (hidup) { setB(d); setErr('') }
      } catch (e) { if (hidup) setErr(e.message) }
    }
    muat()
    // Coba sekali otomatis; sisanya manual lewat tombol agar error kelihatan.
    api.verify(code).then(r => {
      if (!hidup) return
      if (r.message) setCek({ ok: !!r.verified, message: r.message, midtrans_status: r.midtrans_status || '' })
      if (r.verified) muat()
    }).catch(() => { /* diamkan, tombol manual tersedia */ })
    const poll = setInterval(muat, 8000)
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => { hidup = false; clearInterval(poll); clearInterval(t) }
  }, [code])

  if (err && !b) {
    return (
      <main className="max-w-lg mx-auto px-4 py-16 text-center">
        <p className="font-display uppercase text-3xl text-chalk mb-3">Invoice tidak ditemukan</p>
        <p className="text-chalk/60 text-sm mb-6">Kode <span className="score-cell text-chalk">{code}</span> tidak ada atau sudah dihapus.</p>
        <a href="#/" className="inline-block bg-brand text-court-900 font-display uppercase border-2 border-ink px-6 py-2 shadow-hard-sm">Kembali ke form booking</a>
      </main>
    )
  }
  if (!b) {
    return (
      <main className="max-w-lg mx-auto px-4 py-16 text-center">
        <p className="text-chalk/60 animate-pulse font-display uppercase tracking-widest">Memuat invoice…</p>
      </main>
    )
  }

  const selesai = b.status === 'confirmed' || b.status === 'paid_full'
  const bermasalah = b.status === 'expired' || b.status === 'cancelled'
  // held & pending_payment dua-duanya berarti "belum bayar" — tombol bayar
  // harus muncul di keduanya (booking baru selalu dibuat berstatus held).
  const belumBayar = b.status === 'held' || b.status === 'pending_payment'
  const bisaBayar = belumBayar
  const langkah = stepIndex(b.status)

  // Countdown 15 menit dari hold_expires (diterima dari backend).
  let countdown = null
  if (b.hold_expires && !selesai && !bermasalah) {
    const sisa = Math.max(0, Math.floor((new Date(b.hold_expires).getTime() - now) / 1000))
    const m = String(Math.floor(sisa / 60)).padStart(2, '0')
    const s = String(sisa % 60).padStart(2, '0')
    countdown = `${m}:${s}`
  }

  async function bayarUlang() {
    if (!window.snap) {
      setCek({ ok: false, message: 'Skrip pembayaran Midtrans belum termuat. Muat ulang halaman lalu coba lagi.', midtrans_status: '' })
      return
    }
    setPaying(true)
    setCek(null)
    try {
      const p = await api.pay(code)
      window.snap.pay(p.snap_token, {
        // Setelah popup ditutup, langsung tanya Midtrans — jangan bergantung
        // pada webhook yang bisa tidak sampai ke Vercel.
        onSuccess: () => { setPaying(false); cekStatus() },
        onPending: () => { setPaying(false); cekStatus() },
        onError: () => { setPaying(false); cekStatus() },
        onClose: () => { setPaying(false); cekStatus() },
      })
    } catch (e) {
      setCek({ ok: false, message: e.message, midtrans_status: '' })
    } finally {
      setPaying(false)
    }
  }

  function salin() {
    navigator.clipboard?.writeText(b.code).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    }).catch(() => {})
  }

  const tanggalLabel = b.date ? new Date(b.date + 'T00:00:00').toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }) : '-'
  const linkWA = b.customer_name ? `https://wa.me/?text=${encodeURIComponent(`Booking futsal ${b.code} — ${tanggalLabel} ${jamLabel(b.start_hour)}`)}` : null

  return (
    <main className="max-w-lg mx-auto px-4 pb-24">
      <header className="py-8 court-line flex items-center justify-between">
        <div>
          <p className="text-[11px] tracking-[0.35em] text-chalk/50 uppercase">Futsal · DP Online</p>
          <h1 className="font-display text-3xl uppercase leading-none text-chalk">Invoice Booking</h1>
        </div>
        <a href="#/" className="score-cell text-xs text-chalk/70 border border-chalk/30 px-2 py-1 hover:border-chalk/70">+ BOOKING BARU</a>
      </header>

      {payError && <p className="mb-4 border-2 border-coral bg-coral/20 text-chalk p-3 text-sm font-medium">{payError}</p>}

      {/* Kepala tiket: kode + status */}
      <div className="ticket border-2 border-ink shadow-hard p-6 text-center">
        <p className="text-[11px] uppercase tracking-[0.35em] text-ink/50 mb-2">Kode Booking</p>
        <p className="score-cell font-display text-4xl sm:text-5xl tracking-widest text-ink">{b.code}</p>
        <div className="mt-4 flex items-center justify-center gap-2">
          <StatusBadge status={b.status} />
          <button onClick={salin}
            className="score-cell text-xs border-2 border-ink px-2 py-1.5 uppercase font-bold hover:bg-ink hover:text-chalk transition-colors">
            {copied ? '✓ Tersalin' : 'Salin'}
          </button>
        </div>
        {countdown && !selesai && !bermasalah && (
          <p className="mt-4 text-sm text-ink/70">
            Slot ditahan <b className="score-cell">{countdown}</b> — selesaikan pembayaran sebelum waktu habis.
          </p>
        )}
      </div>

      {/* Timeline status */}
      {!bermasalah && (
        <ol className="mt-6 bg-court-800 border-2 border-chalk/20 p-5 space-y-0">
          {STEPS.map((s, i) => {
            const aktif = i <= langkah
            return (
              <li key={s.key} className="flex items-center gap-3 py-2">
                <span className={`score-cell w-6 h-6 flex items-center justify-center border-2 text-xs font-bold ${aktif ? 'bg-brand text-court-900 border-ink' : 'border-chalk/30 text-chalk/40'}`}>
                  {aktif ? '✓' : i + 1}
                </span>
                <span className={`text-sm ${aktif ? 'text-chalk font-bold' : 'text-chalk/40'}`}>{s.label}</span>
                {i < STEPS.length - 1 && <span className="flex-1 border-b border-dashed border-chalk/20" />}
              </li>
            )
          })}
        </ol>
      )}

      {/* Detail pesanan */}
      <dl className="mt-6 bg-court-800 border-2 border-chalk/20 p-5">
        <Row label="Lapangan" value={b.field_name || '-'} />
        <Row label="Tanggal" value={tanggalLabel} />
        <Row label="Jam main" value={jamLabel(b.start_hour)} />
        <Row label="Nama pemesan" value={b.customer_name} />
        <Row label="Total sewa" value={rupiah(b.price_total)} />
        <Row label={`DP dibayar (${b.dp_percent}%)`} value={rupiah(b.dp_amount)} />
        <Row label="Sisa tagihan (bayar di tempat)" value={rupiah(b.sisa_tagihan)} strong />
      </dl>

      {/* Aksi */}
      <div className="mt-6 space-y-3">
        {bisaBayar && (
          <button onClick={bayarUlang} disabled={paying}
            className="w-full bg-brand text-court-900 font-display uppercase text-xl tracking-wide border-2 border-ink p-3 shadow-hard-sm active:translate-x-[3px] active:translate-y-[3px] active:shadow-none disabled:opacity-40">
            {paying ? 'Membuka pembayaran…' : 'Bayar DP Sekarang'}
          </button>
        )}

        {/* Cek status manual: tidak bergantung webhook Midtrans. */}
        {!selesai && (
          <button onClick={() => cekStatus()} disabled={ceking}
            className="w-full border-2 border-chalk text-chalk font-display uppercase text-base tracking-wide p-3 hover:bg-chalk hover:text-court-900 transition-colors disabled:opacity-40">
            {ceking ? 'Memeriksa ke Midtrans…' : 'Cek Status Pembayaran'}
          </button>
        )}
        {cek && cek.message && (
          <div className={`border-2 p-3 text-sm ${cek.ok ? 'border-brand bg-brand/15 text-chalk' : 'border-amber-board bg-amber-board/10 text-chalk'}`}>
            <p className="font-bold">{cek.ok ? '✓ ' : '• '}{cek.message}</p>
            {cek.midtrans_status && (
              <p className="mt-1 text-xs text-chalk/60 score-cell">
                Status Midtrans: {cek.midtrans_status}
              </p>
            )}
          </div>
        )}
        {selesai && (
          <div className="border-2 border-ink bg-amber-board/15 p-4 text-center text-chalk text-sm">
            <b className="font-display uppercase text-amber-board block mb-1">DP terkonfirmasi ✓</b>
            Tunjukkan kode booking ini saat tiba di venue. Sisa tagihan dibayar di tempat.
          </div>
        )}
      {b.status === 'expired' && (
        <p className="border-2 border-coral bg-coral/20 p-4 text-center text-chalk text-sm">
          Waktu pembayaran habis dan slot dilepas. Silakan buat booking baru.
        </p>
      )}
      {b.status === 'cancelled' && (
        <p className="border-2 border-coral bg-coral/20 p-4 text-center text-chalk text-sm">
          Booking ini sudah dibatalkan. Silakan buat booking baru atau hubungi admin.
        </p>
      )}
        <p className="text-center text-sm text-chalk/50">Simpan atau bagikan halaman ini — link bisa dibuka kapan saja untuk cek status.</p>
        {linkWA && (
          <a href={linkWA} target="_blank" rel="noreferrer"
            className="block text-center text-xs uppercase tracking-widest text-chalk/60 underline underline-offset-4 hover:text-chalk">
            Bagikan via WhatsApp
          </a>
        )}
      </div>

      <footer className="mt-12 text-center text-[11px] tracking-[0.3em] uppercase text-chalk/40 court-line pt-6">
        BookingDP — DP aman via Midtrans
      </footer>
    </main>
  )
}

function Row({ label, value, strong }) {
  return (
    <div className="flex justify-between py-1.5 border-b border-dashed border-chalk/15 last:border-0">
      <dt className="text-chalk/60 text-sm">{label}</dt>
      <dd className={`score-cell text-chalk ${strong ? 'font-bold text-amber-board' : ''}`}>{value}</dd>
    </div>
  )
}

createRoot(document.getElementById('root')).render(<App />)
