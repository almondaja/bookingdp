package payment

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/raymond/bookingdp/backend/internal/booking"
)

// Klien Midtrans Snap (mode sandbox via konfigurasi).
type Client struct {
	serverKey string
	snapURL   string
	http      *http.Client
}

func NewClient(serverKey, snapURL string) *Client {
	// Deteksi dini salah-pasang mode: key production dikirim ke host sandbox
	// (atau sebaliknya) selalu ditolak Midtrans, tapi gejalanya cuma
	// snap_token kosong. Peringatkan sekali saat klien dibuat.
	if mk, mh := keyMode(serverKey), hostMode(snapURL); mk != "" && mh != "" && mk != mh {
		log.Printf("PERINGATAN midtrans: key bermode %s tapi Snap URL bermode %s — "+
			"pasang MIDTRANS_IS_PRODUCTION sesuai mode key", mk, mh)
	}
	return &Client{
		serverKey: serverKey,
		snapURL:   snapURL,
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

// keyMode membaca mode dari prefix key: "sandbox" (SB-Mid-…), "production"
// (Mid-…), atau "" kalau bentuknya tidak dikenal.
func keyMode(k string) string {
	k = strings.TrimSpace(k)
	switch {
	case strings.HasPrefix(k, "SB-Mid-"):
		return "sandbox"
	case strings.HasPrefix(k, "Mid-"):
		return "production"
	}
	return ""
}

// hostMode membaca mode dari URL Snap yang dipakai.
func hostMode(u string) string {
	if strings.Contains(u, "app.sandbox.midtrans.com") {
		return "sandbox"
	}
	if strings.Contains(u, "app.midtrans.com") {
		return "production"
	}
	return ""
}

// snapRequest body untuk POST /snap/v1/transactions.
type snapRequest struct {
	TransactionDetails transactionDetails `json:"transaction_details"`
	ItemDetails        []itemDetail       `json:"item_details"`
	CustomerDetail     customerDetail     `json:"customer_details"`
	Expiry             expiry             `json:"expiry"`
}

// itemDetail rincian item untuk Snap. Menurut dokumentasi Midtrans parameter
// item_details bersifat OPSIONAL (wajib hanya untuk Akulaku), jadi ini bukan
// syarat mutlak — tapi dikirim agar rincian DP tampil rapi di halaman Snap.
// Jumlah price*quantity tetap harus sama dengan gross_amount.
type itemDetail struct {
	ID       string `json:"id"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
	Name     string `json:"name"`
}

type transactionDetails struct {
	OrderID  string `json:"order_id"`
	GrossAmt int64  `json:"gross_amount"`
}

type customerDetail struct {
	FirstName string `json:"first_name"`
	Phone     string `json:"phone"`
}

type expiry struct {
	Unit     string `json:"unit"`
	Duration int    `json:"duration"`
}

// snapResponse sebagian dari respons Snap API.
type snapResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
}

// keyKind mengklasifikasikan server key TANPA membocorkan nilainya, supaya
// log produksi bisa menunjukkan salah-konfigurasi sandbox/production.
// Klasifikasi memakai nilai yang sudah di-trim agar key yang benar tapi
// ter-paste dengan spasi/newline tidak dilaporkan sebagai "format tidak
// dikenal" — justru bentuk itulah penyebab 403 "Access denied", jadi
// panjang asli dan flag spasi ikut dicatat sebagai bukti.
func (c *Client) keyKind() string {
	asli := c.serverKey
	k := strings.TrimSpace(asli)
	var jenis string
	switch {
	case k == "":
		jenis = "kosong"
	case strings.HasPrefix(k, "SB-Mid-server-"):
		jenis = "sandbox"
	case strings.HasPrefix(k, "Mid-server-"):
		jenis = "production"
	case strings.HasPrefix(k, "SB-Mid-client-"), strings.HasPrefix(k, "Mid-client-"):
		jenis = "SALAH: ini client key, harus server key"
	default:
		jenis = "format tidak dikenal"
	}
	return fmt.Sprintf("%s len=%d spasiDiUjung=%t", jenis, len(asli), k != asli)
}

// CreateSnapTransaction meminta Snap token untuk DP booking.
// Order ID = kode booking + timestamp agar unik & bisa direkonstruksi.
// Durasi bayar mengikuti masa tahan slot (15 menit) -> transaction_expiry.
func (c *Client) CreateSnapTransaction(ctx context.Context, b *booking.Booking) (token, orderID string, err error) {
	orderID = fmt.Sprintf("%s-%d", b.Code, time.Now().Unix())
	// Jumlah item_details * harga harus sama dengan gross_amount (DP), kalau
	// tidak Midtrans menolak transaksi.
	body, _ := json.Marshal(snapRequest{
		TransactionDetails: transactionDetails{OrderID: orderID, GrossAmt: b.DpAmount},
		ItemDetails: []itemDetail{{
			ID:       "DP-" + b.Code,
			Price:    b.DpAmount,
			Quantity: 1,
			Name:     fmt.Sprintf("DP %d%% Booking %s", b.DpPercent, b.Code),
		}},
		CustomerDetail: customerDetail{FirstName: b.CustomerName, Phone: b.CustomerWA},
		Expiry:         expiry{Unit: "minute", Duration: 15},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.snapURL, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(c.serverKey, "")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		// Sertakan JENIS key (bukan nilainya) + host tujuan. 403 "Access denied"
		// hampir selalu berarti key sandbox dipakai ke host production atau
		// sebaliknya, jadi info ini langsung menunjuk penyebabnya.
		return "", "", fmt.Errorf("midtrans snap HTTP %d: %s (keyKind=%s host=%s modeKey=%s modeHost=%s)",
			resp.StatusCode, raw, c.keyKind(), c.snapURL, keyMode(c.serverKey), hostMode(c.snapURL))
	}
	var sr snapResponse
	if err := json.Unmarshal(raw, &sr); err != nil {
		return "", "", err
	}
	if sr.Token == "" {
		return "", "", errors.New("midtrans snap tidak mengembalikan token")
	}
	return sr.Token, orderID, nil
}

// webhookPayload bentuk notifikasi Midtrans.
type webhookPayload struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	TransactionStatus string `json:"transaction_status"`
	PaymentType       string `json:"payment_type"`
	SignatureKey      string `json:"signature_key"`
	FraudStatus       string `json:"fraud_status"`
}

// verifySignature memverifikasi signature_key:
// SHA512(order_id + status_code + gross_amount + serverKey), hex lowercase.
// Verifikasi dilakukan terhadap GROSS AMOUNT yang kita simpan sendiri di DB,
// bukan yang dikirim webhook, agar tidak bisa dimanipulasi pihak luar.
func (c *Client) verifySignature(p webhookPayload, expectedAmount int64) bool {
	expected := sha512.Sum512([]byte(p.OrderID + p.StatusCode + fmt.Sprintf("%.2f", float64(expectedAmount)) + c.serverKey))
	return p.SignatureKey == hex.EncodeToString(expected[:])
}

var errSignature = errors.New("signature_key tidak valid")

// Webhook menghasilkan pesan error HTTP bila signature salah, dan selalu
// 200 kecuali itu (Midtrans menganggap non-2xx perlu retry).
type Handler struct {
	client  *Client
	bookings *booking.Service
}

func NewHandler(c *Client, bs *booking.Service) *Handler { return &Handler{client: c, bookings: bs} }

// mapStatus menerjemahkan status transaksi Midtrans ke aksi booking.
//   - settle/capture           -> confirmed
//   - expire                   -> expired (slot dilepas)
//   - cancel/deny              -> cancelled
//   - refund/partial_refund    -> needs_admin_check (kasus telat bayar /
//     refund manual oleh admin)
func mapStatus(ts string) (string, bool) {
	switch ts {
	case "settle", "capture":
		return booking.StatusConfirmed, true
	case "expire":
		return booking.StatusExpired, true
	case "cancel", "deny":
		return booking.StatusCancelled, true
	case "refund", "partial_refund", "pending", "authorize":
		return booking.StatusNeedsAdmin, false
	default:
		return "", false
	}
}

// ServeHTTP POST /api/payments/webhook — idempotent:
//   - verifikasi signature_key (SHA512) terhadap gross amount dari DB;
//   - payments.order_id UNIQUE -> INSERT ON CONFLICT DO NOTHING; payload
//     yang dikirim ulang tercatat sekali dan tidak mengubah status lagi;
//   - pembayaran masuk setelah slot dilepas -> status needs_admin_check.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "metode tidak diizinkan", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "body tidak terbaca", http.StatusBadRequest)
		return
	}
	var p webhookPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.OrderID == "" {
		http.Error(w, "payload tidak valid", http.StatusBadRequest)
		return
	}

	// Ambil booking berdasar kode (order_id = "<code>-<ts>").
	code := p.OrderID
	for i := len(code) - 1; i >= 0; i-- {
		if code[i] == '-' {
			code = code[:i]
			break
		}
	}
	b, err := h.bookings.GetByCode(r.Context(), code)
	if err != nil || b == nil {
		// 200 agar Midtrans berhenti retry untuk order tak dikenal.
		w.WriteHeader(http.StatusOK)
		return
	}

	// Verifikasi signature dengan amount yang KITA simpan.
	if !h.client.verifySignature(p, b.DpAmount) {
		http.Error(w, errSignature.Error(), http.StatusUnauthorized)
		return
	}

	// Catat payment sekali (idempoten). Payload kedua untuk order sama
	// terdeteksi via order_id UNIQUE.
	idempoten, err := h.bookings.RecordPayment(r.Context(), booking.Payment{
		BookingID: b.ID, OrderID: p.OrderID, GrossAmount: b.DpAmount,
		PaymentType: p.PaymentType, TransactionStatus: p.TransactionStatus,
		RawPayload: raw,
	})
	if err != nil {
		http.Error(w, "kesalahan server", http.StatusInternalServerError)
		return
	}
	if idempoten {
		w.WriteHeader(http.StatusOK) // sudah pernah diproses
		return
	}

	// Terjemahkan status. Slot bisa saja sudah dilepas (expired) — bila
	// booking tidak lagi dalam status menunggu, tandai perlu cek admin.
	newStatus, actionable := mapStatus(p.TransactionStatus)
	if !actionable {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := h.bookings.ConfirmPayment(r.Context(), b.Code, newStatus); err != nil {
		// Booking sudah expired/cancelled saat pembayaran masuk:
		// tandai needs_admin_check, JANGAN ubah slot.
		if errors.Is(err, booking.ErrSlotGone) {
			_ = h.bookings.SetStatus(r.Context(), b.Code, booking.StatusNeedsAdmin)
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Error(w, "kesalahan server", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
