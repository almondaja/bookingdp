// Format Rupiah (server selalu mengirim integer rupiah).
export function rupiah(n) {
  if (n == null) return '-'
  return 'Rp ' + Number(n).toLocaleString('id-ID')
}

// Tanggal hari ini dalam format YYYY-MM-DD (WIB).
export function todayISO() {
  const now = new Date(Date.now() + 7 * 3600 * 1000)
  return now.toISOString().slice(0, 10)
}

export function nextDays(n) {
  const base = new Date(Date.now() + 7 * 3600 * 1000)
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(base)
    d.setUTCDate(d.getUTCDate() + i)
    return { iso: d.toISOString().slice(0, 10), label: labelID(d) }
  })
}

const HARI = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']
const BULAN = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

function labelID(d) {
  return `${HARI[d.getUTCDay()]}, ${d.getUTCDate()} ${BULAN[d.getUTCMonth()]}`
}

export function jamLabel(h) {
  return `${String(h).padStart(2, '0')}:00 - ${String(h + 1).padStart(2, '0')}:00`
}

// Peta status slot & booking ke teks/warna Indonesia.
export const SLOT_LABEL = {
  tersedia: { teks: 'Tersedia', warna: 'bg-green-100 text-green-800 border-green-300' },
  ditahan: { teks: 'Ditahan', warna: 'bg-yellow-100 text-yellow-800 border-yellow-300' },
  terisi: { teks: 'Terisi', warna: 'bg-gray-200 text-gray-500 border-gray-300' },
}

export const BOOKING_LABEL = {
  pending_payment: 'Menunggu pembayaran DP',
  held: 'Menunggu pembayaran DP',
  confirmed: 'DP lunas — terkonfirmasi',
  paid_full: 'Lunas penuh',
  cancelled: 'Dibatalkan',
  expired: 'Kadaluarsa',
  needs_admin_check: 'Perlu dicek admin',
}
