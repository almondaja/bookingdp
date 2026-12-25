package booking

import (
	"context"
	"encoding/json"
)

// Payment catatan satu notifikasi pembayaran Midtrans (idempoten via order_id).
type Payment struct {
	BookingID         string
	OrderID           string
	GrossAmount       int64
	PaymentType       string
	TransactionStatus string
	RawPayload        []byte
}

// RecordPayment mencatat payment sekali per order_id (UNIQUE di DB).
// Mengembalikan true bila baris BARU (payload pertama), false bila payload
// ulang untuk order yang sama (idempoten, tidak mengubah apa pun).
func (s *Service) RecordPayment(ctx context.Context, p Payment) (baru bool, err error) {
	ct, err := s.pool.Exec(ctx, `
		INSERT INTO payments
			(booking_id, order_id, gross_amount, payment_type, transaction_status, raw_payload)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (order_id) DO NOTHING`,
		p.BookingID, p.OrderID, p.GrossAmount, p.PaymentType, p.TransactionStatus, p.RawPayload)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

// ConfirmPayment mengubah booking yang masih menunggu pembayaran menjadi
// confirmed / expired sesuai webhook yang telah diverifikasi. Bila booking
// sudah keluar dari status menunggu (slot dilepas / dibatalkan), mengembalikan
// ErrSlotGone agar webhook menandai needs_admin_check — JANGAN mengubah slot.
func (s *Service) ConfirmPayment(ctx context.Context, code, newStatus string) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE bookings SET status=$2, updated_at=now()
		WHERE code=$1 AND status IN ('pending_payment','held')`, code, newStatus)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrSlotGone // pembayaran telat: slot sudah dilepas
	}
	return nil
}

// _ memakai json agar import tetap valid untuk payload audit.
var _ = json.Marshal
