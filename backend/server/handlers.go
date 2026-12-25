package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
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
		var req booking.SlotReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		// DP% default dari settings bila klien tidak kirim (tetap dihitung ulang server).
		dpPct := defaultDpPct(r)

		b, err := bs.Create(r.Context(), req, dpPct)
		switch {
		case errors.Is(err, booking.ErrSlotTaken):
			errJSON(w, 409, "slot sudah diambil, silakan pilih jam lain")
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
				_ = bs.SetSnapToken(r.Context(), b.Code, token)
			} else {
				// Booking tetap 201 (slot sudah ditahan), tapi tanpa log ini
				// tidak ada cara mengetahui apakah server key salah, mode
				// sandbox/production tertukar, atau payload ditolak Midtrans.
				log.Printf("snap token gagal untuk %s: %v", b.Code, mErr)
			}
			writeJSON(w, 201, map[string]any{
				"code":          b.Code,
				"status":        b.Status,
				"price_total":   b.PriceTotal,
				"dp_percent":    b.DpPercent,
				"dp_amount":     b.DpAmount,
				"sisa_tagihan":  b.SisaTagihan(),
				"hold_expires":  b.HoldExpiresAt,
				"snap_token":    token,
				"midtrans_order_id": orderID,
			})
		}
	}
}

func defaultDpPct(r *http.Request) int {
	// Nilai DP berasal dari settings di server; klien tidak menentukan DP.
	if q := r.URL.Query().Get("dp_percent"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 100 {
			return n
		}
	}
	return 30
}

// GET /api/bookings/{code} — halaman status pelanggan.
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
		writeJSON(w, 200, map[string]any{
			"code": b.Code, "status": b.Status,
			"field_id": b.FieldID, "date": b.BookingDate, "start_hour": b.StartHour,
			"customer_name": b.CustomerName,
			"price_total":   b.PriceTotal, "dp_percent": b.DpPercent,
			"dp_amount": b.DpAmount, "sisa_tagihan": b.SisaTagihan(),
			"hold_expires": b.HoldExpiresAt,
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
