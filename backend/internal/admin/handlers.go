package admin

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/raymond/bookingdp/backend/internal/auth"
	"github.com/raymond/bookingdp/backend/internal/booking"
	"github.com/raymond/bookingdp/backend/internal/timewall"
)

// Handlers dashboard admin. Semua endpoint berada di belakang
// auth.Service.Middleware (JWT), dipasang di cmd/server.
type Handlers struct {
	pool    *pgxpool.Pool
	bs      *booking.Service
	authSvc *auth.Service
}

func NewHandlers(pool *pgxpool.Pool, bs *booking.Service, authSvc *auth.Service) *Handlers {
	return &Handlers{pool: pool, bs: bs, authSvc: authSvc}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// POST /api/admin/login — kembalikan JWT 24 jam.
func (h *Handlers) Login() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		token, err := h.authSvc.Login(r.Context(), req.Username, req.Password)
		if err != nil {
			errJSON(w, 401, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"token": token})
	}
}

// GET /api/admin/calendar?date=&week= — kalender harian & mingguan.
func (h *Handlers) Calendar() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		date := r.URL.Query().Get("date")
		if date == "" {
			date = timewall.DateWIB(timewall.NowWIB())
		}
		rows, err := h.pool.Query(r.Context(), `
			SELECT b.code, f.name, to_char(b.booking_date,'YYYY-MM-DD'), b.start_hour,
			       b.customer_name, b.customer_wa, b.price_total, b.dp_amount, b.status
			FROM bookings b JOIN fields f ON f.id=b.field_id
			WHERE b.booking_date = ANY($1::date[])
			ORDER BY b.booking_date, b.start_hour`, weekDates(date, r.URL.Query().Get("week")))
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		defer rows.Close()
		type item struct {
			Code, Field, Date     string
			StartHour             int
			CustomerName, WA      string
			PriceTotal, DpAmount  int64
			Status                string
		}
		out := []item{}
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.Code, &it.Field, &it.Date, &it.StartHour,
				&it.CustomerName, &it.WA, &it.PriceTotal, &it.DpAmount, &it.Status); err != nil {
				errJSON(w, 500, "kesalahan server")
				return
			}
			out = append(out, it)
		}
		writeJSON(w, 200, map[string]any{"date": date, "bookings": out})
	}
}

// weekDates: satu tanggal untuk harian, 7 tanggal untuk tampilan mingguan.
func weekDates(date, week string) []string {
	d, err := timewall.ParseDateWIB(date)
	if err != nil {
		return []string{date}
	}
	if week == "" {
		return []string{date}
	}
	offset := int(d.Weekday())
	if offset == 0 {
		offset = 7
	}
	start := d.AddDate(0, 0, -(offset - 1)) // mulai Senin
	out := make([]string, 7)
	for i := range out {
		out[i] = timewall.DateWIB(start.AddDate(0, 0, i))
	}
	return out
}

// GET /api/admin/summary — booking hari ini, DP masuk, sisa tagihan.
func (h *Handlers) Summary() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		today := timewall.DateWIB(timewall.NowWIB())
		var out struct {
			BookingHariIni int64 `json:"booking_hari_ini"`
			DpMasuk        int64 `json:"dp_masuk"`
			SisaTagihan    int64 `json:"sisa_tagihan"`
		}
		err := h.pool.QueryRow(r.Context(), `
			SELECT
			  COUNT(*) FILTER (WHERE status IN ('confirmed','paid_full')),
			  COALESCE(SUM(dp_amount) FILTER (WHERE status IN ('confirmed','paid_full')),0),
			  COALESCE(SUM(price_total - dp_amount) FILTER (WHERE status='confirmed'),0)
			FROM bookings WHERE booking_date=$1`, today).Scan(
			&out.BookingHariIni, &out.DpMasuk, &out.SisaTagihan)
		if err != nil {
			errJSON(w, 500, "kesalahan server")
			return
		}
		writeJSON(w, 200, out)
	}
}

// GET/POST/DELETE /api/admin/fields — kelola lapangan & harga per jam.
func (h *Handlers) Fields() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := h.pool.Query(r.Context(), `
				SELECT f.id::text, f.name, f.is_active,
				       COALESCE((SELECT json_agg(json_build_object('day_type',fr.day_type,
				         'start_hour',fr.start_hour,'end_hour',fr.end_hour,'price',fr.price)
				         ORDER BY fr.start_hour) FROM field_rates fr WHERE fr.field_id=f.id), '[]')
				FROM fields f ORDER BY f.name`)
			if err != nil {
				errJSON(w, 500, "kesalahan server")
				return
			}
			defer rows.Close()
			type fld struct {
				ID       string          `json:"id"`
				Name     string          `json:"name"`
				IsActive bool            `json:"is_active"`
				Rates    json.RawMessage `json:"rates"`
			}
			out := []fld{}
			for rows.Next() {
				var it fld
				if err := rows.Scan(&it.ID, &it.Name, &it.IsActive, &it.Rates); err != nil {
					errJSON(w, 500, "kesalahan server")
					return
				}
				out = append(out, it)
			}
			writeJSON(w, 200, out)
		case http.MethodPost:
			var req struct {
				Name  string `json:"name"`
				Rates []struct {
					DayType   string `json:"day_type"`
					StartHour int    `json:"start_hour"`
					EndHour   int    `json:"end_hour"`
					Price     int64  `json:"price"`
				} `json:"rates"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
				errJSON(w, 400, "data lapangan tidak valid")
				return
			}
			var id string
			err := h.pool.QueryRow(r.Context(),
				`INSERT INTO fields(name) VALUES($1) RETURNING id::text`, req.Name).Scan(&id)
			if err != nil {
				errJSON(w, 500, "kesalahan server")
				return
			}
			for _, rt := range req.Rates {
				if _, err := h.pool.Exec(r.Context(), `
					INSERT INTO field_rates(field_id, day_type, start_hour, end_hour, price)
					VALUES ($1::uuid,$2,$3,$4,$5)`, id, rt.DayType, rt.StartHour, rt.EndHour, rt.Price); err != nil {
					errJSON(w, 500, "gagal menyimpan harga")
					return
				}
			}
			writeJSON(w, 201, map[string]string{"id": id})
		case http.MethodDelete:
			id := chi.URLParam(r, "id")
			ct, err := h.pool.Exec(r.Context(), `UPDATE fields SET is_active=FALSE WHERE id=$1`, id)
			if err != nil || ct.RowsAffected() == 0 {
				errJSON(w, 404, "lapangan tidak ditemukan")
				return
			}
			w.WriteHeader(204)
		default:
			errJSON(w, 405, "metode tidak diizinkan")
		}
	}
}

// PUT /api/admin/settings — ubah nama usaha, logo, warna, DP%, jam buka.
func (h *Handlers) Settings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		for k, v := range req {
			if _, err := h.pool.Exec(r.Context(),
				`INSERT INTO settings(key,value) VALUES($1,$2)
				 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, k, v); err != nil {
				errJSON(w, 500, "kesalahan server")
				return
			}
		}
		writeJSON(w, 200, map[string]string{"ok": "true"})
	}
}

// POST /api/admin/bookings — booking manual (langsung confirmed, tanpa DP).
func (h *Handlers) CreateManual() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req booking.SlotReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errJSON(w, 400, "body tidak valid")
			return
		}
		b, err := h.bs.Create(r.Context(), req, 0)
		if err != nil {
			errJSON(w, 409, err.Error())
			return
		}
		if err := h.bs.SetStatus(r.Context(), b.Code, booking.StatusConfirmed); err != nil {
			errJSON(w, 500, "gagal konfirmasi booking manual")
			return
		}
		writeJSON(w, 201, map[string]any{"code": b.Code, "status": booking.StatusConfirmed})
	}
}

// POST /api/admin/bookings/{id}/cancel — batalkan (slot langsung lepas).
func (h *Handlers) Cancel() http.HandlerFunc { return h.action(booking.StatusCancelled) }

// POST /api/admin/bookings/{id}/mark-paid — tandai lunas.
func (h *Handlers) MarkPaid() http.HandlerFunc { return h.action(booking.StatusPaidFull) }

func (h *Handlers) action(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		ct, err := h.pool.Exec(r.Context(), `
			UPDATE bookings SET status=$2, updated_at=now() WHERE id=$1::uuid`, id, status)
		if err != nil || ct.RowsAffected() == 0 {
			errJSON(w, 404, "booking tidak ditemukan")
			return
		}
		writeJSON(w, 200, map[string]string{"status": status})
	}
}
