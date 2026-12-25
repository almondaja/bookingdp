package booking

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/raymond/bookingdp/backend/internal/timewall"
)

// SlotStatus kondisi satu slot untuk ditampilkan ke pelanggan.
type SlotStatus string

const (
	SlotTersedia SlotStatus = "tersedia"
	SlotDitahan  SlotStatus = "ditahan"
	SlotTerisi   SlotStatus = "terisi"
)

// Slot tampilan satu jam lapangan pada satu tanggal.
type Slot struct {
	Hour   int        `json:"hour"`
	Price  int64      `json:"price"`
	Status SlotStatus `json:"status"`
	Code   string     `json:"code,omitempty"` // terisi oleh booking sendiri
}

// Slots mengembalikan daftar slot sehari untuk satu lapangan.
// Slot kadaluarsa (hold lewat 15 menit) dilepas di tempat (expire on-read)
// agar tampilan dan pembuatan booking selalu konsisten.
func (s *Service) Slots(ctx context.Context, fieldID, date string) ([]Slot, error) {
	// Lepaskan dulu slot "held" yang sudah lewat batas waktu.
	if _, err := s.pool.Exec(ctx, `
		UPDATE bookings SET status='expired', updated_at=now()
		WHERE status='held' AND hold_expires_at < now()`); err != nil {
		return nil, err
	}

	dateT, err := parseDate(date)
	if err != nil {
		return nil, ErrSlotInvalid
	}
	dayType := dayType(dateT)

	rows, err := s.pool.Query(ctx, `
		WITH rates AS (
			SELECT start_hour, end_hour, price FROM field_rates
			WHERE field_id=$1 AND day_type=$2
		)
		SELECT r.start_hour, r.price,
		       COALESCE(b.status,''),
		       COALESCE(b.code,'')
		FROM rates r
		LEFT JOIN bookings b
		       ON b.field_id=$1 AND b.booking_date=$3 AND b.start_hour=r.start_hour
		      AND b.status IN ('pending_payment','held','confirmed','paid_full','needs_admin_check')
		ORDER BY r.start_hour`,
		fieldID, dayType, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byHour := map[int]Slot{}
	var hours []int
	for rows.Next() {
		var h int
		var price int64
		var st, code string
		if err := rows.Scan(&h, &price, &st, &code); err != nil {
			return nil, err
		}
		byHour[h] = Slot{Hour: h, Price: price, Status: statusOf(st), Code: code}
		hours = append(hours, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Slot dengan rate tapi tanpa baris hasil (kosong penuh jam buka).
	for h := 0; h <= 23; h++ {
		if sl, ok := byHour[h]; ok {
			_ = sl
			hours = append([]int{}, hours...)
		}
	}

	out := make([]Slot, 0, len(byHour))
	for h := 0; h <= 23; h++ {
		if sl, ok := byHour[h]; ok {
			out = append(out, sl)
		}
	}
	return out, nil
}

func statusOf(st string) SlotStatus {
	switch st {
	case "held", "pending_payment":
		return SlotDitahan
	case "":
		return SlotTersedia
	case "cancelled", "expired":
		return SlotTersedia // status mati -> slot kembali tersedia
	default:
		return SlotTerisi
	}
}

// ExpireHeld melepas semua slot kadaluarsa; dipanggil worker berkala.
func (s *Service) ExpireHeld(ctx context.Context) (int64, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE bookings SET status='expired', updated_at=now()
		WHERE status='held' AND hold_expires_at < now()`)
	return ct.RowsAffected(), err
}

// HitungDP fungsi murni: total harga + persen DP -> (dp, sisa). Dites unit.
func HitungDP(total int64, pct int) (dp, sisa int64) {
	if pct <= 0 || pct > 100 {
		pct = 30
	}
	dp = total * int64(pct) / 100
	if dp >= total {
		dp = total
	}
	return dp, total - dp
}

// HoldExpired mengecek apakah masa tahan slot sudah lewat. Dites unit.
func HoldExpired(hold time.Time, now time.Time) bool {
	return now.After(hold)
}

var _ = timewall.NowWIB // dipakai lintas package
var _ = pgxpool.Config{}
