import { useEffect, useState } from 'react'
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
  const [booking, setBooking] = useState(null)
  const [error, setError] = useState('')
  const [payError, setPayError] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => { api.settings().then(setSettings).catch(() => {}) }, [])
  useEffect(() => { api.fields().then(fs => { setFields(fs); if (fs[0]) setFieldId(fs[0].id) }).catch(() => setError('Gagal memuat lapangan')) }, [])

  useEffect(() => {
    if (!fieldId || !date) return
    setSlot(null)
    api.slots(fieldId, date).then(d => setSlots(d.slots)).catch(() => setError('Gagal memuat slot'))
  }, [fieldId, date])

  if (route.startsWith('#admin')) return <Admin />

  async function bayar(e) {
    e.preventDefault()
    setError('')
    setPayError('')
    setLoading(true)
    try {
      const b = await api.createBooking({ field_id: fieldId, date, start_hour: slot.hour, customer_name: nama, customer_wa: wa })
      setBooking(b)
      // Buka Midtrans Snap di tab yang sama.
      if (b.snap_token && window.snap) {
        window.snap.pay(b.snap_token)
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

  if (booking) return <StatusPage code={booking.code} booking={booking} payError={payError} />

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
                  Mulai {rupiah(Math.min(...f.rates.map(r => r.price), Infinity))} / jam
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

// Halaman status: kode booking + sisa tagihan, polling tiap 5 detik.
function StatusPage({ code, booking: initial, payError }) {
  const [b, setB] = useState(initial)
  useEffect(() => {
    const t = setInterval(() => api.booking(code).then(setB).catch(() => {}), 5000)
    return () => clearInterval(t)
  }, [code])
  const label = BOOKING_LABEL[b.status] || b.status
  return (
    <main className="max-w-lg mx-auto px-4 py-12">
      <h1 className="font-display uppercase text-3xl text-chalk text-center mb-6">Status Booking</h1>

      {payError && (
        <p className="mb-4 border-2 border-coral bg-coral/20 text-chalk p-3 text-sm font-medium">{payError}</p>
      )}

      {/* Kode booking sebagai tiket sobek dengan lubang perforasi */}
      <div className="ticket border-2 border-ink shadow-hard py-8 text-center">
        <p className="text-[11px] uppercase tracking-[0.35em] text-ink/50 mb-2">Kode Booking</p>
        <p className="score-cell font-display text-5xl tracking-widest text-ink">{b.code}</p>
        <div className="mt-4 flex justify-center">
          <span className="score-cell inline-block bg-amber-board text-ink border-2 border-ink px-4 py-1.5 text-sm font-bold uppercase">{label}</span>
        </div>
      </div>

      <dl className="mt-6 space-y-0 bg-court-800 border-2 border-chalk/20 p-5">
        <Row label="Total" value={rupiah(b.price_total)} />
        <Row label={`DP (${b.dp_percent}%)`} value={rupiah(b.dp_amount)} />
        <Row label="Sisa tagihan (bayar di tempat)" value={rupiah(b.sisa_tagihan)} strong />
      </dl>
      <p className="mt-4 text-center text-sm text-chalk/50">Simpan kode booking ini untuk cek status kembali.</p>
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
