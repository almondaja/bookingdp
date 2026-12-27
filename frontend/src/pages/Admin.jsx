import { useCallback, useEffect, useState } from 'react'
import { rupiah, todayISO, nextDays, jamLabel, BOOKING_LABEL } from '../lib/format'

const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').trim().replace(/\/+$/, '')

async function req(path, token, options = {}) {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    ...options,
  })
  const text = await res.text().catch(() => '')
  let data = {}
  try { data = text ? JSON.parse(text) : {} } catch { data = {} }
  if (!res.ok) {
    // Token admin kedaluwarsa/dicabut: backend membalas 401 teks biasa.
    // Bersihkan token dan kembalikan ke halaman login.
    if (res.status === 401 && token) {
      localStorage.removeItem('admin_token')
      window.dispatchEvent(new Event('admin-unauthorized'))
      throw new Error('Sesi admin berakhir. Silakan login ulang.')
    }
    throw new Error(data.error || (res.status === 401 ? 'Sesi admin tidak valid. Silakan login ulang.' : `Terjadi kesalahan (HTTP ${res.status})`))
  }
  return data
}

const inputCls = 'w-full border-2 border-ink bg-chalk p-2.5 text-sm text-ink placeholder:text-ink/40 focus:outline-none focus:bg-amber-board/20'
const labelCls = 'block text-[11px] uppercase tracking-widest text-chalk/60 mb-1'
const btnPrimary = 'font-display uppercase tracking-wide border-2 border-ink bg-brand text-court-900 shadow-hard-sm transition-transform active:translate-x-[3px] active:translate-y-[3px] active:shadow-none disabled:opacity-40 disabled:cursor-not-allowed'

function tanggalPendek(iso) {
  if (!iso) return '-'
  return new Date(iso + 'T00:00:00').toLocaleDateString('id-ID', { weekday: 'short', day: 'numeric', month: 'short' })
}

function tanggalPanjang(iso) {
  if (!iso) return '-'
  return new Date(iso + 'T00:00:00').toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
}

// Rentang Senin–Minggu untuk tampilan kalender mingguan.
function weekRange(iso) {
  const d = new Date(iso + 'T00:00:00')
  const offset = d.getDay() === 0 ? 7 : d.getDay()
  const start = new Date(d)
  start.setDate(d.getDate() - (offset - 1))
  const end = new Date(start)
  end.setDate(start.getDate() + 6)
  const fmt = x => x.toLocaleDateString('id-ID', { day: 'numeric', month: 'short' })
  return `${fmt(start)} – ${fmt(end)}`
}

function waLink(wa) {
  const digits = String(wa || '').replace(/\D/g, '')
  if (digits.length < 8) return null
  return `https://wa.me/${digits.startsWith('0') ? '62' + digits.slice(1) : digits}`
}

// Dashboard admin (login): ringkasan -> kalender -> kelola lapangan -> booking manual.
export default function Admin() {
  const [token, setToken] = useState(() => localStorage.getItem('admin_token') || '')
  const [expired, setExpired] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const bump = useCallback(() => setRefresh(n => n + 1), [])

  useEffect(() => {
    const onUnauthorized = () => { setExpired(true); setToken('') }
    window.addEventListener('admin-unauthorized', onUnauthorized)
    return () => window.removeEventListener('admin-unauthorized', onUnauthorized)
  }, [])

  if (!token) {
    return <LoginPage
      notice={expired ? 'Sesi admin berakhir. Silakan login ulang.' : ''}
      onLogin={t => { localStorage.setItem('admin_token', t); setExpired(false); setToken(t) }} />
  }

  return (
    <main className="max-w-4xl mx-auto px-4 pb-16">
      <header className="py-8 court-line">
        <div className="flex items-start justify-between gap-4">
          <div>
            <p className="text-[11px] tracking-[0.35em] text-chalk/50 uppercase">Panel Pemilik</p>
            <h1 className="font-display text-4xl uppercase leading-none text-chalk mt-1">Dashboard Admin</h1>
          </div>
          <button type="button" onClick={() => { localStorage.removeItem('admin_token'); setToken('') }}
            className="score-cell shrink-0 border-2 border-chalk/30 text-chalk text-[11px] font-bold uppercase tracking-widest px-3 py-2 hover:bg-amber-board hover:text-ink hover:border-ink transition-colors">
            Keluar
          </button>
        </div>
      </header>
      <Ringkasan token={token} refresh={refresh} />
      <Kalender token={token} refresh={refresh} onChanged={bump} />
      <Kelola token={token} refresh={refresh} onChanged={bump} />
      <footer className="mt-14 text-center text-[11px] tracking-[0.3em] uppercase text-chalk/40 court-line pt-6">
        BookingDP — Panel Admin
      </footer>
    </main>
  )
}

function LoginPage({ onLogin, notice }) {
  const [u, setU] = useState(''); const [p, setP] = useState(''); const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  async function masuk(e) {
    e.preventDefault()
    if (busy) return
    setErr(''); setBusy(true)
    try {
      const data = await req('/api/admin/login', '', { method: 'POST', body: JSON.stringify({ username: u, password: p }) })
      if (!data.token || typeof data.token !== 'string') throw new Error('Token login tidak diterima dari server')
      onLogin(data.token)
    } catch (ex) {
      setErr(ex.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="max-w-sm mx-auto px-4 py-16">
      <div className="court-line pt-6 mb-6">
        <p className="text-[11px] tracking-[0.35em] text-chalk/50 uppercase">Panel Pemilik</p>
        <h1 className="font-display text-4xl uppercase leading-none text-chalk">Login Admin</h1>
      </div>
      {notice && !err && <p role="status" className="mb-3 border-2 border-amber-board bg-court-800 p-3 text-sm font-medium text-chalk">{notice}</p>}
      {err && <p role="alert" className="mb-3 border-2 border-coral bg-court-800 p-3 text-sm font-medium text-chalk">{err}</p>}
      <form onSubmit={masuk} className="ticket border-2 border-ink p-5 shadow-hard space-y-4">
        <label className="block">
          <span className="block text-[11px] uppercase tracking-widest text-ink/60 mb-1">Username</span>
          <input value={u} onChange={e => setU(e.target.value)} required autoComplete="username" placeholder="Username"
            className="w-full bg-white border-2 border-ink p-3 text-ink placeholder:text-ink/40 focus:outline-none focus:bg-amber-board/20" />
        </label>
        <label className="block">
          <span className="block text-[11px] uppercase tracking-widest text-ink/60 mb-1">Password</span>
          <input value={p} onChange={e => setP(e.target.value)} required type="password" autoComplete="current-password" placeholder="Password"
            className="w-full bg-white border-2 border-ink p-3 text-ink placeholder:text-ink/40 focus:outline-none focus:bg-amber-board/20" />
        </label>
        <button disabled={busy} className={`${btnPrimary} w-full p-3 text-xl`}>{busy ? 'Memeriksa…' : 'Masuk'}</button>
      </form>
      <p className="mt-5 text-center text-xs text-chalk/60">
        <a href="#/" className="underline underline-offset-4 hover:text-chalk">← Halaman booking pelanggan</a>
      </p>
    </main>
  )
}

// Ringkasan: booking hari ini, DP masuk, sisa tagihan.
function Ringkasan({ token, refresh }) {
  const [s, setS] = useState(null)
  const [err, setErr] = useState(false)
  useEffect(() => {
    let hidup = true
    req('/api/admin/summary', token)
      .then(d => { if (hidup) { setS(d); setErr(false) } })
      .catch(() => { if (hidup) setErr(true) })
    return () => { hidup = false }
  }, [token, refresh])

  if (err) {
    return <p role="alert" className="mb-10 border-2 border-coral bg-court-800 p-3 text-sm text-chalk">Gagal memuat ringkasan hari ini.</p>
  }
  return (
    <section aria-label="Ringkasan hari ini" className="grid grid-cols-1 sm:grid-cols-3 gap-2 sm:gap-3 mb-10">
      <StatTile label="Booking hari ini" value={s ? s.booking_hari_ini : '—'} />
      <StatTile label="DP masuk" value={s ? rupiah(s.dp_masuk) : '—'} />
      <StatTile label="Sisa tagihan" value={s ? rupiah(s.sisa_tagihan) : '—'} strong />
    </section>
  )
}

function StatTile({ label, value, strong }) {
  return (
    <div className={`border-2 p-4 ${strong ? 'bg-amber-board text-ink border-ink shadow-hard-sm' : 'bg-court-800 text-chalk border-chalk/20'}`}>
      <p className={`text-[10px] uppercase tracking-widest ${strong ? 'text-ink/70' : 'text-chalk/60'}`}>{label}</p>
      <p className="score-cell font-display text-2xl sm:text-3xl leading-tight mt-1">{value}</p>
    </div>
  )
}

function SectionHead({ id, num, title, right }) {
  return (
    <div className="flex flex-wrap items-baseline gap-x-2 gap-y-2 mb-3">
      <h2 id={id} className="flex items-baseline gap-2 shrink-0">
        <span className="score-cell font-display text-coral text-lg">{num}</span>
        <span className="font-display uppercase text-xl sm:text-2xl text-chalk tracking-wide">{title}</span>
      </h2>
      {right ?? <span className="flex-1 border-b-2 border-dashed border-chalk/20 mb-1" />}
    </div>
  )
}

// Kalender harian & mingguan.
function Kalender({ token, refresh, onChanged }) {
  const [dates] = useState(() => nextDays(7))
  const [date, setDate] = useState(todayISO())
  const [week, setWeek] = useState(false)
  const [items, setItems] = useState([])
  const [loading, setLoading] = useState(true)
  const [err, setErr] = useState('')
  const [nonce, setNonce] = useState(0)

  useEffect(() => {
    let hidup = true
    setLoading(true); setErr('')
    req(`/api/admin/calendar?date=${date}${week ? '&week=1' : ''}`, token)
      .then(d => { if (hidup) setItems(d.bookings || []) })
      .catch(ex => { if (hidup) { setItems([]); setErr(ex.message || 'Gagal memuat kalender') } })
      .finally(() => { if (hidup) setLoading(false) })
    return () => { hidup = false }
  }, [token, date, week, refresh, nonce])

  return (
    <section className="mb-10" aria-labelledby="kalender-title">
      <SectionHead id="kalender-title" num="01" title="Kalender Booking"
        right={
          <div role="group" aria-label="Mode tampilan kalender"
            className="flex shrink-0 border-2 border-chalk/20 bg-court-800 p-0.5 score-cell text-[11px] uppercase font-bold tracking-wider">
            <button type="button" onClick={() => setWeek(false)} aria-pressed={!week}
              className={`px-3 py-1.5 transition-colors ${!week ? 'bg-amber-board text-ink' : 'text-chalk/60 hover:text-chalk'}`}>Harian</button>
            <button type="button" onClick={() => setWeek(true)} aria-pressed={week}
              className={`px-3 py-1.5 transition-colors ${week ? 'bg-amber-board text-ink' : 'text-chalk/60 hover:text-chalk'}`}>Mingguan</button>
          </div>
        } />
      <div className="flex gap-2 overflow-x-auto pb-2 -mx-4 px-4 mb-3">
        {dates.map(d => {
          const [hari, tgl] = d.label.split(', ')
          const aktif = d.iso === date
          return (
            <button key={d.iso} type="button" onClick={() => setDate(d.iso)} aria-pressed={aktif}
              className={`shrink-0 border-2 px-3.5 py-2 text-left leading-tight transition-transform ${
                aktif ? 'bg-brand text-court-900 border-ink shadow-hard-sm -translate-y-0.5'
                  : 'bg-court-800 text-chalk border-chalk/20 hover:border-chalk/50'}`}>
              <span className={`block text-[10px] uppercase tracking-wider ${aktif ? 'text-court-900 font-semibold' : 'text-chalk/60'}`}>{hari}</span>
              <span className={`block score-cell text-sm ${aktif ? 'font-bold' : 'font-medium'}`}>{tgl}</span>
            </button>
          )
        })}
      </div>
      <p className="text-xs text-chalk/60 mb-3">
        {week ? `Tampilan mingguan — jadwal Senin s.d. Minggu (${weekRange(date)}).` : `Jadwal ${tanggalPanjang(date)}.`}
      </p>
      {loading && <p className="text-sm text-chalk/60 animate-pulse">Memuat jadwal…</p>}
      {err && (
        <div role="alert" className="border-2 border-coral bg-court-800 p-4 text-sm text-chalk">
          <p>{err}</p>
          <button type="button" onClick={() => setNonce(n => n + 1)}
            className="mt-2 score-cell text-[11px] font-bold uppercase border-2 border-chalk/30 px-3 py-1.5 hover:bg-amber-board hover:text-ink hover:border-ink">
            Coba lagi
          </button>
        </div>
      )}
      {!loading && !err && (
        <div className="space-y-2">
          {items.map((b, i) => (
            <BookingRow key={b.id || i} b={b} token={token} onChanged={() => onChanged?.()} />
          ))}
          {!items.length && (
            <div className="border-2 border-dashed border-chalk/20 p-6 text-center">
              <p className="font-display uppercase text-lg tracking-wide text-chalk/70">Tidak ada booking</p>
              <p className="text-xs text-chalk/60 mt-1">{week ? 'Belum ada jadwal pada minggu ini.' : 'Belum ada jadwal pada tanggal ini.'}</p>
            </div>
          )}
        </div>
      )}
    </section>
  )
}

function BookingRow({ b, token, onChanged }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const bisaAksi = ['held', 'pending_payment', 'confirmed', 'needs_admin_check'].includes(b.status)
  const statusWarna =
    b.status === 'confirmed' || b.status === 'paid_full' ? 'bg-brand text-court-900 border-ink'
      : b.status === 'expired' || b.status === 'cancelled' ? 'bg-court-700 text-chalk/70 border-chalk/20'
        : 'bg-amber-board text-ink border-ink'
  const wa = waLink(b.wa)

  async function act(path) {
    if (busy) return
    setBusy(true); setErr('')
    try {
      await req(path, token, { method: 'POST' })
      onChanged?.()
    } catch (ex) {
      setErr(ex.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <article className="border-2 border-chalk/20 bg-court-800 p-4 text-sm text-chalk">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="font-display text-lg uppercase tracking-wide leading-tight text-chalk">{b.field}</p>
          <p className="score-cell text-xs text-chalk/60 mt-0.5">
            {tanggalPendek(b.date)} · {jamLabel(b.start_hour)}
            {b.code && <> · <span className="text-amber-board">{b.code}</span></>}
          </p>
        </div>
        <span className={`score-cell shrink-0 border-2 px-2.5 py-1 text-[10px] font-bold uppercase ${statusWarna}`}>
          {BOOKING_LABEL[b.status] || b.status}
        </span>
      </div>
      <div className="mt-3 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <p className="text-chalk">
          <span className="font-medium">{b.customer_name || '-'}</span>
          <span className="text-chalk/40"> · </span>
          {wa
            ? <a href={wa} target="_blank" rel="noreferrer" className="score-cell underline underline-offset-2 decoration-chalk/30 hover:text-amber-board">{b.wa}</a>
            : <span className="text-chalk/60">-</span>}
        </p>
        <p className="score-cell text-xs text-chalk/70">
          {rupiah(b.price_total)} · DP {rupiah(b.dp_amount)} · sisa <b className="text-amber-board">{rupiah((b.price_total ?? 0) - (b.dp_amount ?? 0))}</b>
        </p>
      </div>
      {err && <p role="alert" className="mt-2 border-l-4 border-coral bg-coral/20 px-2 py-1 text-xs text-chalk">{err}</p>}
      {bisaAksi && (
        <div className="mt-3 flex flex-wrap gap-2">
          <button type="button" disabled={busy || !b.id} onClick={() => act(`/api/admin/bookings/${b.id}/mark-paid`)}
            className="score-cell border-2 border-ink bg-brand text-court-900 px-3 py-1.5 text-[11px] font-bold uppercase tracking-wide hover:brightness-110 disabled:opacity-40 disabled:cursor-not-allowed">
            Tandai lunas
          </button>
          <button type="button" disabled={busy || !b.id} onClick={() => act(`/api/admin/bookings/${b.id}/cancel`)}
            className="score-cell border-2 border-coral text-chalk px-3 py-1.5 text-[11px] font-bold uppercase tracking-wide hover:bg-coral hover:text-ink hover:border-ink disabled:opacity-40 disabled:cursor-not-allowed">
            Batalkan
          </button>
        </div>
      )}
    </article>
  )
}

// Kelola lapangan, harga per jam, booking manual.
function Kelola({ token, refresh, onChanged }) {
  const [fields, setFields] = useState([])
  const [fieldsErr, setFieldsErr] = useState('')
  const [nama, setNama] = useState('')
  const [adding, setAdding] = useState(false)
  const [addMsg, setAddMsg] = useState(null)
  const [manual, setManual] = useState({ field_id: '', date: todayISO(), start_hour: 19, customer_name: '', customer_wa: '' })
  const [sending, setSending] = useState(false)
  const [manualMsg, setManualMsg] = useState(null)

  const muatFields = useCallback(() => {
    return req('/api/admin/fields', token)
      .then(fs => { setFields(Array.isArray(fs) ? fs : []); setFieldsErr('') })
      .catch(ex => setFieldsErr(ex.message || 'Gagal memuat lapangan'))
  }, [token])

  useEffect(() => { muatFields() }, [muatFields, refresh])

  useEffect(() => {
    const aktifIds = fields.filter(f => f.is_active).map(f => f.id)
    setManual(m => (m.field_id && aktifIds.includes(m.field_id)) ? m : { ...m, field_id: aktifIds[0] || '' })
  }, [fields])

  const aktif = fields.filter(f => f.is_active)

  async function tambahLapangan(e) {
    e.preventDefault()
    if (adding) return
    setAdding(true); setAddMsg(null)
    const namaBaru = nama.trim()
    try {
      await req('/api/admin/fields', token, { method: 'POST', body: JSON.stringify({ name: namaBaru, rates: [] }) })
      setNama('')
      setAddMsg({ ok: true, text: `Lapangan "${namaBaru}" ditambahkan.` })
      await muatFields()
    } catch (ex) {
      setAddMsg({ ok: false, text: ex.message })
    } finally {
      setAdding(false)
    }
  }

  async function buatManual(e) {
    e.preventDefault()
    if (sending) return
    setSending(true); setManualMsg(null)
    try {
      const res = await req('/api/admin/bookings', token, { method: 'POST', body: JSON.stringify(manual) })
      const pelanggan = manual.customer_name.trim()
      setManual(m => ({ ...m, customer_name: '', customer_wa: '' }))
      setManualMsg({ ok: true, text: `Booking manual${res.code ? ' ' + res.code : ''} untuk ${pelanggan} dibuat dan langsung terkonfirmasi.` })
      onChanged?.()
    } catch (ex) {
      setManualMsg({ ok: false, text: ex.message })
    } finally {
      setSending(false)
    }
  }

  return (
    <>
      <section className="mb-10" aria-labelledby="lapangan-title">
        <SectionHead id="lapangan-title" num="02" title="Kelola Lapangan & Harga" />
        <form onSubmit={tambahLapangan} className="flex flex-col sm:flex-row gap-2 mb-3">
          <label htmlFor="nama-lapangan" className="sr-only">Nama lapangan baru</label>
          <input id="nama-lapangan" value={nama} onChange={e => setNama(e.target.value)} required placeholder="Nama lapangan baru" className={inputCls} />
          <button disabled={adding} className={`${btnPrimary} shrink-0 px-5 py-2.5 text-base`}>
            {adding ? 'Menambah…' : 'Tambah'}
          </button>
        </form>
        {addMsg && (
          <p role="status" className={`mb-3 border-2 bg-court-800 p-3 text-sm text-chalk ${addMsg.ok ? 'border-brand' : 'border-coral'}`}>{addMsg.text}</p>
        )}
        {fieldsErr && <p role="alert" className="mb-3 border-2 border-coral bg-court-800 p-3 text-sm text-chalk">{fieldsErr}</p>}
        <ul className="space-y-2">
          {fields.map(f => (
            <li key={f.id} className="flex flex-wrap items-center justify-between gap-2 border-2 border-chalk/20 bg-court-800 p-3 text-sm">
              <div className="min-w-0">
                <p className="font-medium text-chalk">{f.name}</p>
                <p className="text-[11px] text-chalk/60">
                  {f.rates?.length ? `Mulai ${rupiah(Math.min(...f.rates.map(r => r.price)))} / jam` : 'Harga belum diatur'}
                </p>
              </div>
              <span className={`score-cell shrink-0 border-2 px-2 py-0.5 text-[10px] font-bold uppercase ${f.is_active ? 'bg-brand text-court-900 border-ink' : 'bg-court-700 text-chalk/60 border-chalk/20'}`}>
                {f.is_active ? 'Aktif' : 'Nonaktif'}
              </span>
            </li>
          ))}
          {!fields.length && !fieldsErr && (
            <li className="border-2 border-dashed border-chalk/20 p-4 text-center text-sm text-chalk/60">Belum ada lapangan.</li>
          )}
        </ul>
      </section>

      <section aria-labelledby="manual-title">
        <SectionHead id="manual-title" num="03" title="Tambah Booking Manual"
          right={<span className="text-[11px] uppercase tracking-widest text-chalk/50 mb-1">Langsung terkonfirmasi</span>} />
        <form onSubmit={buatManual} className="border-2 border-chalk/20 bg-court-800 p-4 sm:p-5 grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="block">
            <span className={labelCls}>Lapangan</span>
            <select value={manual.field_id} onChange={e => setManual({ ...manual, field_id: e.target.value })} required disabled={!aktif.length} className={inputCls}>
              {!aktif.length && <option value="">Belum ada lapangan aktif</option>}
              {aktif.map(f => <option key={f.id} value={f.id}>{f.name}</option>)}
            </select>
          </label>
          <label className="block">
            <span className={labelCls}>Tanggal</span>
            <input type="date" value={manual.date} onChange={e => setManual({ ...manual, date: e.target.value })} required className={inputCls} />
          </label>
          <label className="block">
            <span className={labelCls}>Jam mulai</span>
            <select value={manual.start_hour} onChange={e => setManual({ ...manual, start_hour: +e.target.value })} className={inputCls}>
              {Array.from({ length: 24 }, (_, h) => <option key={h} value={h}>{jamLabel(h)}</option>)}
            </select>
          </label>
          <label className="block">
            <span className={labelCls}>Nama pelanggan</span>
            <input value={manual.customer_name} onChange={e => setManual({ ...manual, customer_name: e.target.value })} required placeholder="Nama pelanggan" className={inputCls} />
          </label>
          <label className="block sm:col-span-2">
            <span className={labelCls}>Nomor WhatsApp</span>
            <input value={manual.customer_wa} onChange={e => setManual({ ...manual, customer_wa: e.target.value })} required inputMode="tel" placeholder="08xx xxxx xxxx" className={inputCls} />
          </label>
          {manualMsg && (
            <p role="status" className={`sm:col-span-2 border-2 bg-court-900 p-3 text-sm text-chalk ${manualMsg.ok ? 'border-brand' : 'border-coral'}`}>{manualMsg.text}</p>
          )}
          <button disabled={sending || !aktif.length} className={`${btnPrimary} sm:col-span-2 p-3 text-lg sm:text-xl`}>
            {sending ? 'Menyimpan…' : 'Buat Booking Manual'}
          </button>
        </form>
      </section>
    </>
  )
}
