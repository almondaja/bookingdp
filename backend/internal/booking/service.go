package booking

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSlotTaken slot sudah diambil/ditahan orang lain (409 dari handler).
var ErrSlotTaken = errors.New("slot sudah dipesan")

// ErrSlotInvalid lapangan/jam/tanggal tidak valid.
var ErrSlotInvalid = errors.New("slot tidak tersedia")

// ErrSlotGone field tidak aktif.
var ErrSlotGone = errors.New("lapangan tidak aktif")

const (
	// holdDuration lama slot ditahan saat menunggu pembayaran.
	holdDuration = 15 * time.Minute
)

// insertBookingSQL dipisah jadi konstanta agar kolomnya bisa diuji (lihat
// service_test.go). PENTING: tabel bookings TIDAK punya kolom end_hour —
// end_hour hanya ada di field_rates sebagai batas atas rentang. Nilai
// Booking.EndHour dihitung di Go (start_hour + 1). Meminta kolom yang tidak
// ada di RETURNING membuat SELURUH pembuatan booking gagal 500.
const insertBookingSQL = `
	INSERT INTO bookings
		(code, field_id, booking_date, start_hour, customer_name, customer_wa,
		 price_total, dp_percent, dp_amount, status, hold_expires_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	RETURNING id, created_at`

// Service logika booking. Anti booking ganda:
//  1. Transaksi + SELECT slot aktif, lalu INSERT.
//  2. Jaring pengaman: partial unique index uq_active_slot_per_field di DB.
type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Pool exposes the underlying connection pool (used by handlers for ad-hoc queries).
func (s *Service) Pool() *pgxpool.Pool { return s.pool }

// Create membuat booking publik: harga+DP dihitung server, slot ditahan.
// Jika ada race, unique index DB mengembalikan error 23505 yang diterjemahkan
// menjadi ErrSlotTaken.
func (s *Service) Create(ctx context.Context, req SlotReq, dpPercentDefault int) (*Booking, error) {
	return s.create(ctx, req, dpPercentDefault, false)
}

// CreateManual membuat booking dari dashboard admin (DP 0%, tanggal lampau boleh).
func (s *Service) CreateManual(ctx context.Context, req SlotReq) (*Booking, error) {
	return s.create(ctx, req, 0, true)
}

func (s *Service) create(ctx context.Context, req SlotReq, dpPct int, allowPast bool) (*Booking, error) {
	for percobaan := 0; percobaan < 5; percobaan++ {
		b, err := s.createOnce(ctx, req, dpPct, allowPast)
		if err == nil {
			return b, nil
		}
		if isCodeCollision(err) {
			continue
		}
		return nil, err
	}
	return nil, fmt.Errorf("gagal membuat kode booking unik")
}

func (s *Service) createOnce(ctx context.Context, req SlotReq, dpPct int, allowPast bool) (*Booking, error) {
	if req.FieldID == "" || req.CustomerName == "" || req.CustomerWA == "" {
		return nil, ErrSlotInvalid
	}
	if !validUUID(req.FieldID) {
		return nil, ErrSlotInvalid
	}
	if dpPct < 0 || dpPct > 100 {
		return nil, ErrSlotInvalid
	}

	// Lepaskan slot kedaluwarsa sebelum cek ketersediaan.
	if _, err := s.ExpireHeld(ctx); err != nil {
		return nil, err
	}

	// Tanggal valid & tidak di masa lalu (WIB).
	date, err := parseDate(req.Date)
	if err != nil {
		return nil, ErrSlotInvalid
	}
	if !allowPast && !validBookingDate(date, time.Now()) {
		return nil, ErrSlotInvalid
	}
	if req.StartHour < 0 || req.StartHour > 23 {
		return nil, ErrSlotInvalid
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Field aktif?
	var fieldActive bool
	err = tx.QueryRow(ctx, `SELECT is_active FROM fields WHERE id=$1`, req.FieldID).Scan(&fieldActive)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSlotInvalid
	}
	if err != nil {
		return nil, err
	}
	if !fieldActive {
		return nil, ErrSlotGone
	}

	// 2. Harga dari rate yang cocok (weekday/weekend, rentang jam). SERVER-SIDE.
	dayType := dayType(date)
	var price int64
	err = tx.QueryRow(ctx, `
		SELECT price FROM field_rates
		WHERE field_id=$1 AND day_type=$2 AND start_hour<=$3 AND end_hour>$3
		ORDER BY price ASC LIMIT 1`,
		req.FieldID, dayType, req.StartHour).Scan(&price)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSlotInvalid
	}
	if err != nil {
		return nil, err
	}

	// 3. DP persen dihitung server; 0% hanya untuk booking manual admin.
	dpAmount := int64(0)
	if dpPct > 0 {
		dpAmount, _ = HitungDP(price, dpPct)
	}

	// 4. Slot aktif sudah ada?
	var exists bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM bookings
			WHERE field_id=$1 AND booking_date=$2 AND start_hour=$3
			  AND status IN ('pending_payment','held','confirmed','paid_full')
		)`, req.FieldID, req.Date, req.StartHour).Scan(&exists)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrSlotTaken
	}

	// 5. INSERT — jika dua request bersamaan lolos cek di atas,
	// partial unique index di DB membuat salah satu gagal di sini.
	code, err := newCode()
	if err != nil {
		return nil, err
	}
	hold := time.Now().Add(holdDuration)
	b := &Booking{
		Code: code, FieldID: req.FieldID, BookingDate: req.Date, StartHour: req.StartHour,
		EndHour: req.StartHour + 1, CustomerName: req.CustomerName, CustomerWA: req.CustomerWA,
		PriceTotal: price, DpPercent: dpPct, DpAmount: dpAmount,
		Status: StatusHeld, HoldExpiresAt: &hold,
	}
	err = tx.QueryRow(ctx, insertBookingSQL,
		b.Code, b.FieldID, b.BookingDate, b.StartHour, b.CustomerName, b.CustomerWA,
		b.PriceTotal, b.DpPercent, b.DpAmount, b.Status, b.HoldExpiresAt,
	).Scan(&b.ID, &b.CreatedAt)
	if err != nil {
		if isCodeCollision(err) {
			return nil, err // biarkan create() mencoba kode baru
		}
		if isUniqueViolation(err) {
			return nil, ErrSlotTaken // anti booking ganda, level database
		}
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return b, nil
}

// GetByCode mengembalikan booking untuk halaman status pelanggan.
func (s *Service) GetByCode(ctx context.Context, code string) (*Booking, error) {
	b := &Booking{}
	var hold sql.NullTime
	var snap sql.NullString
	err := s.pool.QueryRow(ctx, `
		SELECT id, code, field_id::text, to_char(booking_date,'YYYY-MM-DD'), start_hour,
		       customer_name, customer_wa, price_total, dp_percent, dp_amount,
		       status, hold_expires_at, snap_token, created_at
		FROM bookings WHERE code=$1`, code).Scan(
		&b.ID, &b.Code, &b.FieldID, &b.BookingDate, &b.StartHour,
		&b.CustomerName, &b.CustomerWA, &b.PriceTotal, &b.DpPercent, &b.DpAmount,
		&b.Status, &hold, &snap, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if hold.Valid {
		t := hold.Time
		b.HoldExpiresAt = &t
	}
	b.SnapToken = snap.String
	return b, nil
}

// SetStatus mengubah status booking (dipakai webhook yang sudah diverifikasi,
// dan operasi admin).
func (s *Service) SetStatus(ctx context.Context, code, status string) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE bookings SET status=$2, updated_at=now() WHERE code=$1`, code, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrSlotInvalid
	}
	return nil
}

// LatestOrderID mengembalikan order_id Midtrans terakhir yang tercatat untuk
// sebuah booking (dipakai fallback verify status).
func (s *Service) LatestOrderID(ctx context.Context, code string) (string, error) {
	var oid sql.NullString
	err := s.pool.QueryRow(ctx, `
		SELECT p.order_id FROM payments p
		JOIN bookings b ON b.id = p.booking_id
		WHERE b.code = $1 ORDER BY p.received_at DESC LIMIT 1`, code).Scan(&oid)
	if errors.Is(err, sql.ErrNoRows) {
		// Belum ada payment tercatat — fallback ke midtrans_order_id di bookings.
		err = s.pool.QueryRow(ctx,
			`SELECT midtrans_order_id FROM bookings WHERE code=$1 AND midtrans_order_id IS NOT NULL`, code).Scan(&oid)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
	}
	if err != nil {
		return "", err
	}
	return oid.String, nil
}

// SetSnapPayment menyimpan token Snap dan order_id Midtrans.
func (s *Service) SetSnapPayment(ctx context.Context, code, token, orderID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE bookings
		SET snap_token=$2, midtrans_order_id=NULLIF($3,''), updated_at=now()
		WHERE code=$1`, code, token, orderID)
	return err
}

// newCode menghasilkan kode booking acak, mis. "BK-8F3K2A".
func newCode() (string, error) {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", err
		}
		b[i] = chars[n.Int64()]
	}
	return "BK-" + string(b), nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isCodeCollision(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "bookings_code_key"
}
