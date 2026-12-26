package booking

import (
	"context"
	"database/sql"
	"errors"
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
	if !validUUID(fieldID) {
		return nil, ErrSlotInvalid
	}
	dateT, err := parseDate(date)
	if err != nil {
		return nil, ErrSlotInvalid
	}

	// Field harus ada dan aktif.
	var active bool
	err = s.pool.QueryRow(ctx, `SELECT is_active FROM fields WHERE id=$1`, fieldID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return nil, ErrSlotInvalid
	}
	if err != nil {
		return nil, err
	}

	// Lepaskan dulu slot "held"/"pending_payment" yang sudah lewat batas waktu.
	if _, err := s.pool.Exec(ctx, `
		UPDATE bookings SET status='expired', updated_at=now()
		WHERE status IN ('held','pending_payment') AND hold_expires_at < now()`); err != nil {
		return nil, err
	}

	dayType := dayType(dateT)

	// field_rates menyimpan RENTANG jam (mis. 8..16 = jam 8,9,...,15).
	// generate_series dipakai untuk meng-expand tiap rentang jadi slot per jam.
	// DISTINCT ON (h) + ORDER BY price memilih harga termurah bila ada rentang
	// yang tumpang-tindih.
	rows, err := s.pool.Query(ctx, `
		WITH hours AS (
			SELECT DISTINCT ON (h) h, price
			FROM field_rates fr
			CROSS JOIN LATERAL generate_series(fr.start_hour, fr.end_hour - 1) AS h
			WHERE fr.field_id = $1 AND fr.day_type = $2
			ORDER BY h, price
		)
		SELECT hours.h, hours.price,
		       COALESCE(b.status,''),
		       COALESCE(b.code,'')
		FROM hours
		LEFT JOIN bookings b
		       ON b.field_id=$1 AND b.booking_date=$3 AND b.start_hour=hours.h
		      AND b.status IN ('pending_payment','held','confirmed','paid_full')
		ORDER BY hours.h`,
		fieldID, dayType, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byHour := map[int]Slot{}
	for rows.Next() {
		var h int
		var price int64
		var st, code string
		if err := rows.Scan(&h, &price, &st, &code); err != nil {
			return nil, err
		}
		byHour[h] = Slot{Hour: h, Price: price, Status: statusOf(st), Code: code}
	}
	if err := rows.Err(); err != nil {
		return nil, err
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
	case "cancelled", "expired", "needs_admin_check":
		return SlotTersedia // status mati / perlu dicek admin tidak mengunci slot
	default:
		return SlotTerisi
	}
}

// ExpireHeld melepas semua slot kadaluarsa; dipanggil worker berkala.
func (s *Service) ExpireHeld(ctx context.Context) (int64, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE bookings SET status='expired', updated_at=now()
		WHERE status IN ('held','pending_payment') AND hold_expires_at < now()`)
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
