import { useEffect, useState } from 'react'
import { rupiah, todayISO, nextDays, jamLabel, BOOKING_LABEL } from '../lib/format'

const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').trim().replace(/\/+$/, '')

async function req(path, token, options = {}) {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    ...options,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || 'Terjadi kesalahan')
  return data
}

// Dashboard admin (login): login -> kalender -> kelola -> ringkasan.
export default function Admin() {
  const [token, setToken] = useState(() => localStorage.getItem('admin_token') || '')
  if (!token) return <LoginPage onLogin={t => { localStorage.setItem('admin_token', t); setToken(t) }} />

  return (
    <main className="max-w-4xl mx-auto px-4 pb-16">
      <header className="py-5 flex justify-between items-center">
        <h1 className="text-xl font-bold">Dashboard Admin</h1>
        <button onClick={() => { localStorage.removeItem('admin_token'); setToken('') }}
          className="text-sm text-red-600">Keluar</button>
      </header>
      <Ringkasan token={token} />
      <Kalender token={token} />
      <Kelola token={token} />
    </main>
  )
}

function LoginPage({ onLogin }) {
  const [u, setU] = useState(''); const [p, setP] = useState(''); const [err, setErr] = useState('')
  return (
    <main className="max-w-sm mx-auto px-4 py-16">
      <h1 className="text-xl font-bold mb-4">Login Admin</h1>
      {err && <p className="mb-2 rounded-lg bg-red-50 border border-red-300 p-3 text-sm text-red-700">{err}</p>}
      <form onSubmit={async e => { e.preventDefault(); setErr('')
        try { onLogin(await req('/api/admin/login', '', { method: 'POST', body: JSON.stringify({ username: u, password: p }) }).token) }
        catch (ex) { setErr(ex.message) } }} className="space-y-3">
        <input value={u} onChange={e => setU(e.target.value)} required placeholder="Username" className="w-full rounded-lg border border-gray-300 p-3 text-ink placeholder:text-gray-400" />
        <input value={p} onChange={e => setP(e.target.value)} required type="password" placeholder="Password" className="w-full rounded-lg border border-gray-300 p-3 text-ink placeholder:text-gray-400" />
        <button className="w-full rounded-xl bg-brand text-white font-semibold p-3">Masuk</button>
      </form>
    </main>
  )
}

// Ringkasan: booking hari ini, DP masuk, sisa tagihan.
function Ringkasan({ token }) {
  const [s, setS] = useState(null)
  useEffect(() => { req('/api/admin/summary', token).then(setS).catch(() => {}) }, [token])
  if (!s) return null
  return (
    <section className="grid grid-cols-3 gap-2 mb-6">
      <Card label="Booking hari ini" value={s.booking_hari_ini} />
      <Card label="DP masuk" value={rupiah(s.dp_masuk)} />
      <Card label="Sisa tagihan" value={rupiah(s.sisa_tagihan)} strong />
    </section>
  )
}
function Card({ label, value, strong }) {
  return <div className={`rounded-xl border p-4 bg-white border-gray-200 text-ink ${strong ? 'ring-1 ring-brand' : ''}`}>
    <p className="text-xs text-gray-500">{label}</p>
    <p className="text-lg font-bold">{value}</p>
  </div>
}

// Kalender harian & mingguan.
function Kalender({ token }) {
  const [dates] = useState(() => nextDays(7))
  const [date, setDate] = useState(todayISO())
  const [week, setWeek] = useState('')
  const [items, setItems] = useState([])
  useEffect(() => {
    req(`/api/admin/calendar?date=${date}${week ? '&week=1' : ''}`, token)
      .then(d => setItems(d.bookings)).catch(() => {})
  }, [token, date, week])

  return (
    <section className="mb-6">
      <div className="flex justify-between items-center mb-2">
        <h2 className="font-semibold">Kalender booking</h2>
        <button onClick={() => setWeek(week ? '' : '1')}
          className="text-sm rounded-full border border-gray-300 px-3 py-1 bg-white">
          {week ? 'Mingguan' : 'Harian'}
        </button>
      </div>
      {!week && (
        <div className="flex gap-2 overflow-x-auto pb-1 mb-3">
          {dates.map(d => (
            <button key={d.iso} onClick={() => setDate(d.iso)}
              className={`shrink-0 rounded-full px-3 py-2 text-sm border ${d.iso === date ? 'bg-brand text-white border-brand' : 'bg-white border-gray-200'}`}>
              {d.label}
            </button>
          ))}
        </div>
      )}
      <div className="space-y-2">
        {items.map((b, i) => (
          <BookingRow key={b.id || i} b={b} token={token} onDone={() => setDate(d => d)} />
        ))}
        {!items.length && <p className="text-sm text-gray-500">Tidak ada booking.</p>}
      </div>
    </section>
  )
}

function BookingRow({ b, token }) {
  const [busy, setBusy] = useState(false)
  async function act(path) {
    setBusy(true)
    try { await req(path, token, { method: 'POST' }) } finally { setBusy(false); window.location.reload() }
  }
  return (
    <div className="rounded-xl border border-gray-200 bg-white p-3 text-sm text-ink">
      <div className="flex justify-between">
        <span className="font-medium">{b.field} · {jamLabel(b.start_hour)} · {b.date}</span>
        <span className="rounded-full bg-gray-100 px-2 py-0.5 text-xs">{BOOKING_LABEL[b.status] || b.status}</span>
      </div>
      <p className="text-gray-500">{b.customer_name} · {b.wa} · {rupiah(b.price_total)} (DP {rupiah(b.dp_amount)})</p>
      <div className="mt-2 flex gap-2">
        <button disabled={busy || !b.id} onClick={() => act(`/api/admin/bookings/${b.id}/mark-paid`)}
          className="rounded-lg bg-green-600 text-white px-3 py-1 text-xs">Tandai lunas</button>
        <button disabled={busy || !b.id} onClick={() => act(`/api/admin/bookings/${b.id}/cancel`)}
          className="rounded-lg bg-red-600 text-white px-3 py-1 text-xs">Batalkan</button>
      </div>
    </div>
  )
}

// Kelola lapangan, harga per jam, DP%, jam buka, booking manual.
function Kelola({ token }) {
  const [fields, setFields] = useState([])
  const [nama, setNama] = useState('')
  const [manual, setManual] = useState({ field_id: '', date: todayISO(), start_hour: 19, customer_name: '', customer_wa: '' })
  useEffect(() => { req('/api/fields', token).then(setFields).catch(() => {}) }, [token])

  return (
    <section>
      <h2 className="font-semibold mb-2">Kelola lapangan & harga</h2>
      <form onSubmit={async e => { e.preventDefault()
        try { await req('/api/admin/fields', token, { method: 'POST', body: JSON.stringify({ name: nama, rates: [] }) }); setNama('') } catch (ex) { alert(ex.message) } }}
        className="flex gap-2 mb-3">
        <input value={nama} onChange={e => setNama(e.target.value)} required placeholder="Nama lapangan baru"
          className="flex-1 rounded-lg border border-gray-300 p-2 text-ink placeholder:text-gray-400" />
        <button className="rounded-lg bg-brand text-white px-4">Tambah</button>
      </form>
      <ul className="space-y-1 mb-6">
        {fields.map(f => (
          <li key={f.id} className="flex justify-between rounded-lg border border-gray-200 bg-white p-3 text-sm text-ink">
            <span className="font-medium">{f.name}</span>
            <span className={f.is_active ? 'text-green-700' : 'text-gray-400'}>{f.is_active ? 'Aktif' : 'Nonaktif'}</span>
          </li>
        ))}
      </ul>

      <h2 className="font-semibold mb-2">Tambah booking manual</h2>
      <form onSubmit={async e => { e.preventDefault()
        try { await req('/api/admin/bookings', token, { method: 'POST', body: JSON.stringify(manual) }); alert('Booking manual dibuat (langsung terkonfirmasi)') } catch (ex) { alert(ex.message) } }}
        className="grid grid-cols-2 gap-2">
        <select value={manual.field_id} onChange={e => setManual({ ...manual, field_id: e.target.value })} required className="rounded-lg border border-gray-300 p-2 text-ink">
          <option value="">— Lapangan —</option>
          {fields.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
        </select>
        <input type="date" value={manual.date} onChange={e => setManual({ ...manual, date: e.target.value })} className="rounded-lg border border-gray-300 p-2 text-ink" />
        <input type="number" min="0" max="23" value={manual.start_hour} onChange={e => setManual({ ...manual, start_hour: +e.target.value })} className="rounded-lg border border-gray-300 p-2 text-ink placeholder:text-gray-400" placeholder="Jam" />
        <input value={manual.customer_name} onChange={e => setManual({ ...manual, customer_name: e.target.value })} required className="rounded-lg border border-gray-300 p-2 text-ink placeholder:text-gray-400" placeholder="Nama pelanggan" />
        <input value={manual.customer_wa} onChange={e => setManual({ ...manual, customer_wa: e.target.value })} required className="col-span-2 rounded-lg border border-gray-300 p-2 text-ink placeholder:text-gray-400" placeholder="Nomor WhatsApp" />
        <button className="col-span-2 rounded-xl bg-brand text-white font-semibold p-3">Buat booking manual</button>
      </form>
    </section>
  )
}
