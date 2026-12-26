package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/raymond/bookingdp/backend/internal/booking"
	"github.com/raymond/bookingdp/backend/internal/config"
	"github.com/raymond/bookingdp/backend/internal/payment"
	"github.com/raymond/bookingdp/backend/internal/timewall"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// GET /api/settings — nama usaha, logo, warna, DP default, jam buka.
func settingsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `SELECT key, value FROM settings`)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		defer rows.Close()
		out := map[string]json.RawMessage{}
		for rows.Next() {
			var k string
			var v json.RawMessage
			if err := rows.Scan(&k, &v); err == nil {
				out[k] = v
			}
		}
		// Default bila settings kosong (belum disemai).
		if _, ok := out["default_dp_percent"]; !ok {
			out["default_dp_percent"] = json.RawMessage("30")
		}
		writeJSON(w, 200, out)
	}
}

// GET /api/fields — daftar lapangan + harga per jam.
func fieldsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	type rate struct {
		DayType   string `json:"day_type"`
		StartHour int    `json:"start_hour"`
		EndHour   int    `json:"end_hour"`
		Price     int64  `json:"price"`
	}
	type field struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Rates []rate `json:"rates"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT f.id::text, f.name,
			       COALESCE(json_agg(json_build_object(
			           'day_type', fr.day_type, 'start_hour', fr.start_hour,
			           'end_hour', fr.end_hour, 'price', fr.price) ORDER BY fr.start_hour)
			       FILTER (WHERE fr.id IS NOT NULL), '[]')
			FROM fields f LEFT JOIN field_rates fr ON fr.field_id = f.id
			WHERE f.is_active GROUP BY f.id, f.name ORDER BY f.name`)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		defer rows.Close()
		out := []field{}
		for rows.Next() {
			var f field
			var ratesJSON []byte
			if err := rows.Scan(&f.ID, &f.Name, &ratesJSON); err != nil {
				errJSON(w, 500, "kesalahan server")
				return
			}
			_ = json.Unmarshal(ratesJSON, &f.Rates)
			out = append(out, f)
		}
		writeJSON(w, 200, out)
	}
}

// GET /api/slots?field_id=&date= — slot sehari: tersedia/ditahan/terisi.
func slotsHandler(bs *booking.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fieldID, date := q.Get("field_id"), q.Get("date")
		if fieldID == "" || date == "" {
			errJSON(w, 400, "field_id dan date wajib diisi")
			return
		}
		slots, err := bs.Slots(r.Context(), fieldID, date)
		if errors.Is(err, booking.ErrSlotInvalid) {
			errJSON(w, 400, "tanggal atau lapangan tidak valid")
			return
		}
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		writeJSON(w, 200, map[string]any{
			"date": date, "slots": slots,
			"generated_at": timewall.NowWIB().Format(time.RFC3339),
		})
	}
}

// POST /api/bookings — buat booking: harga & DP dihitung server, slot
// ditahan 15 menit, kembalikan snap_token Midtrans.
func createBookingHandler(bs *booking.Service, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		req, err := booking.ParseSlotReqJSON(raw)
		if err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		// DP% default dari settings (fallback 30), dihitung server.
		dpPct := dpPercentFromSettings(r.Context(), bs.Pool())

		b, err := bs.Create(r.Context(), req, dpPct)
		switch {
		case errors.Is(err, booking.ErrSlotTaken):
			errJSON(w, 409, "slot sudah diambil, silakan pilih jam lain")
		case errors.Is(err, booking.ErrSlotGone):
			errJSON(w, 409, "lapangan tidak aktif")
		case errors.Is(err, booking.ErrSlotInvalid):
			errJSON(w, 400, "data booking tidak valid")
		case err != nil:
			// Tanpa log ini, error DB apa pun tampil sebagai "kesalahan server"
			// dan tidak bisa didiagnosis dari luar (lihat runtime logs Vercel).
			log.Printf("createBooking gagal: %v", err)
			errJSON(w, 500, "kesalahan server")
		default:
			// Minta Snap token (DP). Gagal request Midtrans tetap 201:
			// booking sudah ditahan, pelanggan bisa coba bayar lagi.
			token, orderID, mErr := midtransClient(cfg).CreateSnapTransaction(r.Context(), b)
			if mErr == nil {
				_ = bs.SetSnapPayment(r.Context(), b.Code, token, orderID)
			} else {
				// Booking tetap 201 (slot sudah ditahan), tapi tanpa log ini
				// tidak ada cara mengetahui apakah server key salah, mode
				// sandbox/production tertukar, atau payload ditolak Midtrans.
				log.Printf("snap token gagal untuk %s: %v", b.Code, mErr)
			}
			writeJSON(w, 201, map[string]any{
				"code":              b.Code,
				"status":            b.Status,
				"price_total":       b.PriceTotal,
				"dp_percent":        b.DpPercent,
				"dp_amount":         b.DpAmount,
				"sisa_tagihan":      b.SisaTagihan(),
				"hold_expires":      b.HoldExpiresAt,
				"snap_token":        token,
				"midtrans_order_id": orderID,
			})
		}
	}
}

func parseDpPercent(raw []byte) int {
	if len(raw) == 0 {
		return 30
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		if n >= 1 && n <= 100 {
			return n
		}
		return 30
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && v >= 1 && v <= 100 {
			return v
		}
	}
	return 30
}

func dpPercentFromSettings(ctx context.Context, pool *pgxpool.Pool) int {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT value FROM settings WHERE key='default_dp_percent'`).Scan(&raw); err != nil {
		return 30
	}
	return parseDpPercent(raw)
}

// GET /api/bookings/{code} — halaman invoice/detail pelanggan.
// snap_token ikut dikirim supaya pelanggan bisa membuka ulang popup bayar
// (tombol "Bayar DP ulang") tanpa membuat booking baru.
func statusHandler(bs *booking.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := chi.URLParam(r, "code")
		b, err := bs.GetByCode(r.Context(), code)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		if b == nil {
			errJSON(w, 404, "booking tidak ditemukan")
			return
		}
		fieldName := ""
		if rows, ferr := bs.Pool().Query(r.Context(), `SELECT name FROM fields WHERE id=$1`, b.FieldID); ferr == nil {
			if rows.Next() {
				_ = rows.Scan(&fieldName)
			}
			rows.Close()
		}
		writeJSON(w, 200, map[string]any{
			"code": b.Code, "status": b.Status,
			"field_id": b.FieldID, "field_name": fieldName,
			"date": b.BookingDate, "start_hour": b.StartHour,
			"customer_name": b.CustomerName,
			"price_total":   b.PriceTotal, "dp_percent": b.DpPercent,
			"dp_amount": b.DpAmount, "sisa_tagihan": b.SisaTagihan(),
			"hold_expires": b.HoldExpiresAt,
		})
	}
}

// POST /api/bookings/{code}/pay — buat/ambil token Snap untuk booking yang
// masih menunggu pembayaran. Token tidak lagi dikirim oleh GET status.
func payBookingHandler(mc *payment.Client, bs *booking.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
		b, err := bs.GetByCode(r.Context(), code)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		if b == nil {
			errJSON(w, 404, "booking tidak ditemukan")
			return
		}
		switch b.Status {
		case booking.StatusConfirmed, booking.StatusPaidFull:
			errJSON(w, 409, "pembayaran sudah dikonfirmasi")
			return
		case booking.StatusCancelled, booking.StatusExpired:
			errJSON(w, 409, "slot sudah tidak aktif")
			return
		case booking.StatusNeedsAdmin:
			errJSON(w, 409, "booking menunggu pengecekan admin")
			return
		}
		if b.HoldExpiresAt != nil && time.Now().After(*b.HoldExpiresAt) {
			errJSON(w, 409, "waktu pembayaran sudah habis")
			return
		}

		if token := strings.TrimSpace(b.SnapToken); token != "" {
			orderID, _ := bs.LatestOrderID(r.Context(), b.Code)
			writeJSON(w, 200, map[string]any{
				"code": b.Code, "snap_token": token, "midtrans_order_id": orderID,
			})
			return
		}

		token, orderID, mErr := mc.CreateSnapTransaction(r.Context(), b)
		if mErr != nil {
			log.Printf("snap token gagal untuk %s: %v", b.Code, mErr)
			errJSON(w, 502, "Gagal membuat transaksi pembayaran. Coba lagi beberapa saat.")
			return
		}
		if err := bs.SetSnapPayment(r.Context(), b.Code, token, orderID); err != nil {
			log.Printf("simpan snap token %s gagal: %v", b.Code, err)
			errJSON(w, 500, "Gagal menyimpan transaksi pembayaran")
			return
		}
		writeJSON(w, 200, map[string]any{
			"code": b.Code, "snap_token": token, "midtrans_order_id": orderID,
		})
	}
}

// POST /api/bookings/{code}/verify — sinkronisasi status pembayaran manual
// (tombol "Cek status" di invoice) dan fallback bila webhook Midtrans tidak
// sampai. Memakai Snap token (GET /snap/v1/transactions/{token}/status)
// karena token selalu tersimpan, sedangkan order_id dulu tidak pernah disimpan.
//
// Selalu mengembalikan hasil yang bisa ditampilkan: status booking terbaru,
// status mentah Midtrans, dan alasan bila belum bisa dikonfirmasi.
func verifyBookingHandler(mc *payment.Client, ph *payment.Handler, bs *booking.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
		b, err := bs.GetByCode(r.Context(), code)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		if b == nil {
			errJSON(w, 404, "booking tidak ditemukan")
			return
		}

		// Sudah final — tidak perlu tanya Midtrans lagi.
		if b.Status == booking.StatusConfirmed || b.Status == booking.StatusPaidFull {
			writeJSON(w, 200, map[string]any{
				"status": b.Status, "verified": true, "message": "Pembayaran sudah terkonfirmasi.",
			})
			return
		}

		// Booking sudah dilepas/dibatalkan: cek tetap dilakukan supaya
		// pembayaran telat bisa ditandai needs_admin_check.
		token := strings.TrimSpace(b.SnapToken)
		if token == "" {
			writeJSON(w, 200, map[string]any{
				"status": b.Status, "verified": false, "midtrans_status": "",
				"message": "Belum ada transaksi pembayaran untuk booking ini. Klik \"Bayar DP Sekarang\" dulu.",
			})
			return
		}

		st, err := mc.GetSnapStatus(r.Context(), token)
		if err != nil {
			if errors.Is(err, payment.ErrTxNotFound) {
				writeJSON(w, 200, map[string]any{
					"status": b.Status, "verified": false, "midtrans_status": "",
					"message": "Midtrans belum mencatat transaksi untuk booking ini. Buka popup pembayaran dan selesaikan pembayaran dulu.",
				})
				return
			}
			log.Printf("verify %s: snap status gagal: %v", code, err)
			errJSON(w, 502, "Gagal menghubungi Midtrans. Coba lagi beberapa saat.")
			return
		}
		rawb, _ := json.Marshal(st)

		// Terapkan lewat jalur yang sama dengan webhook. trusted=true karena
		// respons ini datang dari Midtrans via Basic auth server key dan tidak
		// membawa signature_key.
		if perr := ph.ProcessTransaction(r.Context(), st.OrderID, st.StatusCode, st.GrossAmount,
			st.TransactionStatus, st.PaymentType, st.FraudStatus, st.SignatureKey, rawb, true); perr != nil {
			log.Printf("verify %s: proses transaksi %s status %s gagal: %v",
				code, st.OrderID, st.TransactionStatus, perr)
			errJSON(w, 500, "Gagal memperbarui status booking")
			return
		}

		b2, err := bs.GetByCode(r.Context(), code)
		if err != nil || b2 == nil {
			errJSON(w, 500, "kesalahan server")
			return
		}

		msg := "Status pembayaran di Midtrans: " + st.TransactionStatus + "."
		if b2.Status == booking.StatusConfirmed || b2.Status == booking.StatusPaidFull {
			msg = "Pembayaran DP berhasil dikonfirmasi."
		} else if st.TransactionStatus == "pending" {
			msg = "Midtrans masih menunggu pembayaran diselesaikan. Kalau kamu sudah bayar, tunggu sebentar lalu cek lagi."
		} else if st.TransactionStatus == "expire" || st.TransactionStatus == "cancel" || st.TransactionStatus == "deny" {
			msg = "Transaksi di Midtrans berstatus " + st.TransactionStatus + " — booking tidak bisa dikonfirmasi."
		}
		writeJSON(w, 200, map[string]any{
			"status":          b2.Status,
			"verified":        b2.Status == booking.StatusConfirmed || b2.Status == booking.StatusPaidFull,
			"midtrans_status": st.TransactionStatus,
			"order_id":        st.OrderID,
			"payment_type":    st.PaymentType,
			"message":         msg,
		})
	}
}

// midtransClient dibangun per-request agar handler tetap mudah dites.
var mcSingleton *payment.Client

func midtransClient(cfg *config.Config) *payment.Client {
	if mcSingleton == nil {
		mcSingleton = payment.NewClient(cfg.MidtransServerKey, cfg.MidtransSnapURL)
	}
	return mcSingleton
}

var _ = os.Getenv
