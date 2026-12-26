import test from 'node:test'
import assert from 'node:assert/strict'
import { rupiah, todayISO, nextDays, jamLabel, SLOT_LABEL, BOOKING_LABEL } from '../src/lib/format.js'

test('rupiah memformat angka dan null', () => {
  assert.equal(rupiah(null), '-')
  assert.equal(rupiah(undefined), '-')
  assert.equal(rupiah(0), 'Rp 0')
  assert.equal(rupiah(1000), 'Rp 1.000')
  assert.equal(rupiah(110000), 'Rp 110.000')
  assert.equal(rupiah(1500000), 'Rp 1.500.000')
})

test('jamLabel memakai format 24 jam', () => {
  assert.equal(jamLabel(0), '00:00 - 01:00')
  assert.equal(jamLabel(8), '08:00 - 09:00')
  assert.equal(jamLabel(22), '22:00 - 23:00')
  assert.equal(jamLabel(23), '23:00 - 24:00')
})

test('todayISO menghasilkan tanggal YYYY-MM-DD WIB', () => {
  const got = todayISO()
  assert.match(got, /^\d{4}-\d{2}-\d{2}$/)
  const wib = new Date(Date.now() + 7 * 3600 * 1000).toISOString().slice(0, 10)
  assert.equal(got, wib)
})

test('nextDays mengembalikan 7 tanggal unik berurutan', () => {
  const days = nextDays(7)
  assert.equal(days.length, 7)
  const iso = days.map(d => d.iso)
  assert.equal(new Set(iso).size, 7)
  for (const d of iso) assert.match(d, /^\d{4}-\d{2}-\d{2}$/)
  const sorted = [...iso].sort()
  assert.deepEqual(iso, sorted)
  for (const d of days) assert.match(d.label, /^(Minggu|Senin|Selasa|Rabu|Kamis|Jumat|Sabtu), \d{1,2} (Jan|Feb|Mar|Apr|Mei|Jun|Jul|Agu|Sep|Okt|Nov|Des)$/)
})

test('label status slot dan booking lengkap', () => {
  assert.deepEqual(Object.keys(SLOT_LABEL).sort(), ['ditahan', 'terisi', 'tersedia'])
  assert.equal(SLOT_LABEL.tersedia.teks, 'Tersedia')
  const status = ['pending_payment', 'held', 'confirmed', 'paid_full', 'cancelled', 'expired', 'needs_admin_check']
  for (const s of status) assert.ok(BOOKING_LABEL[s], `label ${s} hilang`)
})
