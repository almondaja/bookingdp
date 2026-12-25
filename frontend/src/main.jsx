import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api } from './lib/api'
import { rupiah, todayISO, nextDays, jamLabel, SLOT_LABEL, BOOKING_LABEL } from './lib/format'

// Muat Midtrans Snap (sandbox by default) sebelum render.
const snapURL = import.meta.env.VITE_MIDTRANS_SNAP_URL || 'https://app.sandbox.midtrans.com/snap/snap.js'
function loadSnap() {
  return new Promise(resolve => {
    if (window.snap) return resolve()
    const s = document.createElement('script')
    s.src = snapURL
    s.dataset.clientKey = import.meta.env.VITE_MIDTRANS_CLIENT_KEY || ''
    s.onload = resolve
    s.onerror = resolve // tanpa snap, pelanggan tetap melihat kode booking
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
    setLoading(true)
    try {
      const b = await api.createBooking({ field_id: fieldId, date, start_hour: slot.hour, customer_name: nama, customer_wa: wa })
      setBooking(b)
      // Buka Midtrans Snap (sandbox) di tab yang sama.
      if (b.snap_token && window.snap) {
        window.snap.pay(b.snap_token)
      }
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  if (booking) return <StatusPage code={booking.code} booking={booking} />

  const namaUsaha = settings?.business_name || 'Booking Futsal'
  return (
    <main className="max-w-lg mx-auto px-4 pb-24">
      <header className="py-6 flex items-center gap-3">
        {settings?.logo_url && <img src={settings.logo_url} alt="logo" className="h-10 w-10 rounded" />}
        <h1 className="text-2xl font-bold">{namaUsaha}</h1>
      </header>

      {/* 1. Pilih lapangan */}
      <section className="mb-5">
        <h2 className="font-semibold mb-2">1. Pilih lapangan</h2>
        <div className="grid grid-cols-1 gap-2">
          {fields.map(f => (
            <button key={f.id} onClick={() => setFieldId(f.id)}
              className={`text-left rounded-xl border p-3 transition ${f.id === fieldId ? 'border-brand bg-green-50' : 'border-gray-200 bg-white'}`}>
              <span className="font-medium">{f.name}</span>
              <span className="block text-sm text-gray-500">
                Mulai {rupiah(Math.min(...f.rates.map(r => r.price), Infinity))}
              </span>
            </button>
          ))}
        </div>
      </section>

      {/* 2. Pilih tanggal */}
      <section className="mb-5">
        <h2 className="font-semibold mb-2">2. Pilih tanggal</h2>
        <div className="flex gap-2 overflow-x-auto pb-1">
          {dates.map(d => (
            <button key={d.iso} onClick={() => setDate(d.iso)}
              className={`shrink-0 rounded-full px-3 py-2 text-sm border ${d.iso === date ? 'bg-brand text-white border-brand' : 'bg-white border-gray-200'}`}>
              {d.label}
            </button>
          ))}
        </div>
      </section>

      {/* 3. Pilih jam */}
      <section className="mb-5">
        <h2 className="font-semibold mb-2">3. Pilih jam</h2>
        <div className="grid grid-cols-3 gap-2">
          {slots.map(s => {
            const L = SLOT_LABEL[s.status]
            return (
              <button key={s.hour} disabled={s.status !== 'tersedia'} onClick={() => setSlot(s)}
                className={`rounded-lg border p-2 text-sm ${slot?.hour === s.hour ? 'ring-2 ring-brand' : ''} ${L.warna} ${s.status !== 'tersedia' ? 'opacity-60' : ''}`}>
                <span className="block">{jamLabel(s.hour)}</span>
                <span className="block text-xs">{L.teks} · {rupiah(s.price)}</span>
              </button>
            )
          })}
          {!slots.length && <p className="text-sm text-gray-500 col-span-3">Tidak ada slot pada tanggal ini.</p>}
        </div>
      </section>

      {/* 4. Data + bayar DP */}
      <section>
        <h2 className="font-semibold mb-2">4. Data pemesan & bayar DP</h2>
        {error && <p className="mb-2 rounded-lg bg-red-50 border border-red-300 p-3 text-sm text-red-700">{error}</p>}
        <form onSubmit={bayar} className="space-y-3">
          <input value={nama} onChange={e => setNama(e.target.value)} required
            placeholder="Nama lengkap" className="w-full rounded-lg border border-gray-300 p-3" />
          <input value={wa} onChange={e => setWa(e.target.value)} required inputMode="tel"
            placeholder="Nomor WhatsApp (08xx)" className="w-full rounded-lg border border-gray-300 p-3" />
          <div className="rounded-lg bg-gray-100 p-3 text-sm">
            Slot ditahan <b>15 menit</b> sampai pembayaran DP selesai.
            {settings?.default_dp_percent && <> DP default <b>{settings.default_dp_percent}%</b> (dihitung server saat booking dibuat).</>}
          </div>
          <button disabled={!slot || loading}
            className="w-full rounded-xl bg-brand text-white font-semibold p-3 disabled:opacity-50">
            {loading ? 'Memproses…' : 'Bayar DP sekarang'}
          </button>
        </form>
      </section>
    </main>
  )
}

// Halaman status: kode booking + sisa tagihan, polling tiap 5 detik.
function StatusPage({ code, booking: initial }) {
  const [b, setB] = useState(initial)
  useEffect(() => {
    const t = setInterval(() => api.booking(code).then(setB).catch(() => {}), 5000)
    return () => clearInterval(t)
  }, [code])
  const label = BOOKING_LABEL[b.status] || b.status
  return (
    <main className="max-w-lg mx-auto px-4 py-10 text-center">
      <h1 className="text-xl font-bold mb-1">Status Booking</h1>
      <p className="text-4xl font-mono font-bold tracking-widest mb-4">{b.code}</p>
      <span className="inline-block rounded-full px-4 py-2 bg-yellow-100 text-yellow-900">{label}</span>
      <dl className="mt-6 text-left space-y-2 bg-white rounded-xl border border-gray-200 p-4">
        <Row label="Total" value={rupiah(b.price_total)} />
        <Row label={`DP (${b.dp_percent}%)`} value={rupiah(b.dp_amount)} />
        <Row label="Sisa tagihan (bayar di tempat)" value={rupiah(b.sisa_tagihan)} strong />
      </dl>
      <p className="mt-4 text-sm text-gray-500">Simpan kode booking ini untuk cek status kembali.</p>
    </main>
  )
}

function Row({ label, value, strong }) {
  return (
    <div className="flex justify-between">
      <dt className="text-gray-500">{label}</dt>
      <dd className={strong ? 'font-bold' : ''}>{value}</dd>
    </div>
  )
}

createRoot(document.getElementById('root')).render(<App />)
