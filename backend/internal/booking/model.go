package booking

import "time"

// Status booking.
const (
	StatusPendingPayment = "pending_payment"
	StatusHeld           = "held"
	StatusConfirmed      = "confirmed"
	StatusPaidFull       = "paid_full"
	StatusCancelled      = "cancelled"
	StatusExpired        = "expired"
	StatusNeedsAdmin     = "needs_admin_check"
)

// statusAktif adalah status yang "mengunci" slot (dipakai partial index di DB).
func StatusAktif() []string {
	return []string{StatusPendingPayment, StatusHeld, StatusConfirmed, StatusPaidFull, StatusNeedsAdmin}
}

// Booking merepresentasikan satu sewa lapangan.
type Booking struct {
	ID              string        `json:"id"`
	Code            string        `json:"code"`
	FieldID         string        `json:"field_id"`
	BookingDate     string        `json:"booking_date"` // YYYY-MM-DD (Asia/Jakarta)
	StartHour       int           `json:"start_hour"`
	EndHour         int           `json:"end_hour"`
	CustomerName    string        `json:"customer_name"`
	CustomerWA      string        `json:"customer_wa"`
	PriceTotal      int64         `json:"price_total"` // Rupiah integer, dihitung server
	DpPercent       int           `json:"dp_percent"`
	DpAmount        int64         `json:"dp_amount"`
	Status          string        `json:"status"`
	HoldExpiresAt   *time.Time    `json:"hold_expires_at,omitempty"`
	SnapToken       string        `json:"-"`
	CreatedAt       time.Time     `json:"created_at"`
}

// SisaTagihan = total - DP yang ditagih.
func (b *Booking) SisaTagihan() int64 { return b.PriceTotal - b.DpAmount }

// SlotReq permintaan pembuatan booking dari pelanggan.
type SlotReq struct {
	FieldID      string `json:"field_id"`
	Date         string `json:"date"`         // YYYY-MM-DD
	StartHour    int    `json:"start_hour"`   // 0-23
	CustomerName string `json:"customer_name"`
	CustomerWA   string `json:"customer_wa"`
}
