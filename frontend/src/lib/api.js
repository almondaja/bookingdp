// API client — BASE URL dari env (VITE_API_URL) untuk produksi,
// default localhost:8080 untuk development.
// .trim() penting: nilai env di Vercel sering ikut trailing whitespace/newline.
const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').trim().replace(/\/+$/, '')

async function req(path, options = {}) {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || 'Terjadi kesalahan')
  return data
}

export const api = {
  settings: () => req('/api/settings'),
  fields: () => req('/api/fields'),
  slots: (fieldId, date) => req(`/api/slots?field_id=${fieldId}&date=${date}`),
  createBooking: (body) => req('/api/bookings', { method: 'POST', body: JSON.stringify(body) }),
  booking: (code) => req(`/api/bookings/${code}`),
  pay: (code) => req(`/api/bookings/${code}/pay`, { method: 'POST' }),
  // Fallback bila webhook Midtrans tidak sampai: tanya status langsung ke
  // Midtrans (server-to-server) dan perbarui booking.
  verify: (code) => req(`/api/bookings/${code}/verify`, { method: 'POST' }),
}
