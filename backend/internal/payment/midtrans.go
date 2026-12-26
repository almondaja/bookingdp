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
	"os"
	"strconv"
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
	// NotificationURLs WAJIB: tanpa ini Midtrans tidak pernah memberi tahu
	// backend bahwa pembayaran selesai, dan status booking stuck di
	// "menunggu pembayaran DP" selamanya.
	NotificationURLs []string `json:"notification_urls,omitempty"`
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
	sr := snapRequest{
		TransactionDetails: transactionDetails{OrderID: orderID, GrossAmt: b.DpAmount},
		ItemDetails: []itemDetail{{
			ID:       "DP-" + b.Code,
			Price:    b.DpAmount,
			Quantity: 1,
			Name:     fmt.Sprintf("DP %d%% Booking %s", b.DpPercent, b.Code),
		}},
		CustomerDetail: customerDetail{FirstName: b.CustomerName, Phone: b.CustomerWA},
		Expiry:         expiry{Unit: "minute", Duration: 15},
	}
	// Webhook URL: dari PUBLIC_BASE_URL env (mis. https://bookingdp-api.vercel.app).
	// Tanpa ini Midtrans tidak pernah memberi tahu backend bahwa DP sudah
	// dibayar, sehingga status booking stuck di pending_payment.
	if base := strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")); base != "" {
		sr.NotificationURLs = []string{strings.TrimRight(base, "/") + "/api/payments/webhook"}
	}
	body, _ := json.Marshal(sr)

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
	var sr2 snapResponse
	if err := json.Unmarshal(raw, &sr2); err != nil {
		return "", "", err
	}
	if sr2.Token == "" {
		return "", "", errors.New("midtrans snap tidak mengembalikan token")
	}
	return sr2.Token, orderID, nil
}

// txStatus sebagian respons GET /v2/{order_id}/status.
type txStatus struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	TransactionStatus string `json:"transaction_status"`
	PaymentType       string `json:"payment_type"`
	FraudStatus       string `json:"fraud_status"`
	SignatureKey      string `json:"signature_key"`
}

// ErrTxNotFound transaksi belum ada di Midtrans (pelanggan belum pernah
// membuka popup pembayaran, atau order_id/token tidak dikenal).
var ErrTxNotFound = errors.New("transaksi tidak ditemukan di Midtrans")

// GetTransactionStatus menanyakan status transaksi lewat Core API
// (GET /v2/{order_id}/status). Butuh order_id yang benar.
func (c *Client) GetTransactionStatus(ctx context.Context, orderID string) (*txStatus, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.statusURL()+"/"+orderID+"/status", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.serverKey, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("midtrans status HTTP %d: %s", resp.StatusCode, raw)
	}
	var st txStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// GetSnapStatus menanyakan status transaksi lewat Snap API memakai TOKEN yang
// kita simpan di bookings.snap_token (GET /snap/v1/transactions/{token}/status).
// Ini jalur yang paling andal: token selalu ada begitu popup bayar dibuat,
// sedangkan order_id hanya diketahui Midtrans setelah transaksi dibuat dan
// dulu tidak pernah kita simpan.
func (c *Client) GetSnapStatus(ctx context.Context, token string) (*txStatus, error) {
	base := strings.TrimRight(strings.TrimSuffix(c.snapURL, "/v1/transactions"), "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		base+"/v1/transactions/"+token+"/status", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.serverKey, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrTxNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("midtrans snap status HTTP %d: %s", resp.StatusCode, raw)
	}
	var st txStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	if st.OrderID == "" {
		return nil, ErrTxNotFound
	}
	return &st, nil
}

// statusURL mengembalikan base URL REST API sesuai mode (sandbox/production)
// — diturunkan dari snapURL yang sudah dikonfigurasi.
func (c *Client) statusURL() string {
	if strings.Contains(c.snapURL, "app.sandbox.midtrans.com") {
		return "https://api.sandbox.midtrans.com/v2"
	}
	return "https://api.midtrans.com/v2"
}

// ProcessTransaction memproses satu transaksi Midtrans (dari webhook ATAU
// hasil status-check): verifikasi signature, catat payment idempoten, dan
// perbarui status booking. Dipakai bersama agar webhook dan fallback verify
// punya jalur identik.
//
// trusted=true dipakai untuk hasil GET status yang kita minta sendiri dengan
// Basic auth server key — respons itu sudah terautentikasi dan TIDAK membawa
// signature_key, jadi verifikasi signature dilewati.
func (h *Handler) ProcessTransaction(ctx context.Context, orderID, statusCode, grossAmount, trxStatus, paymentType, fraudStatus, signature string, raw []byte, trusted bool) error {
	// order_id = "<code>-<ts>".
	code := orderID
	for i := len(code) - 1; i >= 0; i-- {
		if code[i] == '-' {
			code = code[:i]
			break
		}
	}
	b, err := h.bookings.GetByCode(ctx, code)
	if err != nil {
		return err
	}
	if b == nil {
		return nil // order tak dikenal: diam-diam selesai
	}

	if !trusted {
		p := webhookPayload{
			OrderID: orderID, StatusCode: statusCode, GrossAmount: grossAmount,
			TransactionStatus: trxStatus, PaymentType: paymentType, FraudStatus: fraudStatus,
			SignatureKey: signature,
		}
		if !h.client.verifySignature(p, b.DpAmount) {
			return errSignature
		}
	}

	// RecordPayment idempoten (order_id UNIQUE). Hasilnya TIDAK dipakai untuk
	// menghentikan proses: kalau payload pertama dulu tercatat saat mapping
	// statusnya masih salah, verify berikutnya harus tetap bisa memperbaiki
	// status booking. Pengaman duplikat ada di pengecekan status booking di
	// bawah (hanya booking pending/held yang boleh berubah).
	if _, err := h.bookings.RecordPayment(ctx, booking.Payment{
		BookingID: b.ID, OrderID: orderID, GrossAmount: grossAmountInt(grossAmount, b.DpAmount),
		PaymentType: paymentType, TransactionStatus: trxStatus,
		RawPayload: raw,
	}); err != nil {
		return err
	}

	newStatus, actionable := mapStatus(trxStatus, fraudStatus)
	if !actionable {
		return nil
	}
	if newStatus == booking.StatusNeedsAdmin {
		if b.Status == booking.StatusNeedsAdmin {
			return nil
		}
		return h.bookings.SetStatus(ctx, b.Code, newStatus)
	}
	// Sudah final: jangan sentuh lagi (ConfirmPayment hanya berlaku untuk
	// pending_payment/held, sisanya akan salah ditandai needs_admin_check).
	if b.Status == booking.StatusConfirmed || b.Status == booking.StatusPaidFull {
		return nil
	}
	if err := h.bookings.ConfirmPayment(ctx, b.Code, newStatus); err != nil {
		if errors.Is(err, booking.ErrSlotGone) {
			return h.bookings.SetStatus(ctx, b.Code, booking.StatusNeedsAdmin)
		}
		return err
	}
	return nil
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

// ErrSignature diekspos agar handler verify bisa membedakan kegagalan
// signature dari error lain.
var ErrSignature = errSignature

// Webhook menghasilkan pesan error HTTP bila signature salah, dan selalu
// 200 kecuali itu (Midtrans menganggap non-2xx perlu retry).
type Handler struct {
	client   *Client
	bookings *booking.Service
}

func NewHandler(c *Client, bs *booking.Service) *Handler { return &Handler{client: c, bookings: bs} }

// mapStatus menerjemahkan status transaksi Midtrans ke aksi booking.
//   - settle/capture           -> confirmed
//   - expire                   -> expired (slot dilepas)
//   - cancel/deny              -> cancelled
//   - refund/partial_refund    -> needs_admin_check (kasus telat bayar /
//     refund manual oleh admin)
//
// grossAmountInt membaca nominal Midtrans ("33000.00") menjadi integer rupiah.
func grossAmountInt(s string, fallback int64) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func mapStatus(ts, fraudStatus string) (string, bool) {
	switch ts {
	// Midtrans mengirim "settlement" untuk QRIS/GoPay/transfer, sedangkan
	// "settle" adalah nilai lama/legacy. Keduanya harus dikenali — inilah
	// sebab utama status booking tidak pernah berubah jadi confirmed.
	case "settlement", "settle":
		return booking.StatusConfirmed, true
	case "capture":
		switch fraudStatus {
		case "challenge":
			return "", false
		case "deny":
			return booking.StatusCancelled, true
		}
		return booking.StatusConfirmed, true
	case "expire":
		return booking.StatusExpired, true
	case "cancel", "deny":
		return booking.StatusCancelled, true
	case "refund", "partial_refund":
		return booking.StatusNeedsAdmin, true
	case "pending", "authorize":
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

	err = h.ProcessTransaction(r.Context(), p.OrderID, p.StatusCode, p.GrossAmount,
		p.TransactionStatus, p.PaymentType, p.FraudStatus, p.SignatureKey, raw, false)
	if err != nil {
		if errors.Is(err, errSignature) {
			http.Error(w, errSignature.Error(), http.StatusUnauthorized)
			return
		}
		http.Error(w, "kesalahan server", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
