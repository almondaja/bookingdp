package payment

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/raymond/bookingdp/backend/internal/booking"
)

func TestGrossAmountInt(t *testing.T) {
	kasus := []struct {
		in   string
		fb   int64
		want int64
	}{
		{"33000.00", 1, 33000},
		{"33000", 1, 33000},
		{" 5000.50 ", 1, 5000},
		{"", 123, 123},
		{"abc", 123, 123},
		{"-10", 123, 123},
	}
	for _, k := range kasus {
		if got := grossAmountInt(k.in, k.fb); got != k.want {
			t.Errorf("grossAmountInt(%q,%d) = %d, harap %d", k.in, k.fb, got, k.want)
		}
	}
}

func TestVerifySignatureKosongDanUppercase(t *testing.T) {
	c := newTestClient()
	mac := sha512.Sum512([]byte("BK-X-1" + "200" + "30000.00" + "SB-Mid-server-testkey"))
	valid := hex.EncodeToString(mac[:])

	if c.verifySignature(webhookPayload{OrderID: "BK-X-1", StatusCode: "200", GrossAmount: "30000.00"}, 30_000) {
		t.Fatal("signature kosong harus ditolak")
	}
	if c.verifySignature(webhookPayload{OrderID: "BK-X-1", StatusCode: "200", GrossAmount: "30000.00", SignatureKey: valid}, 30_000) == false {
		t.Fatal("signature valid harus diterima")
	}
	if c.verifySignature(webhookPayload{OrderID: "BK-X-1", StatusCode: "200", GrossAmount: "30000.00", SignatureKey: strings.ToUpper(valid)}, 30_000) {
		t.Fatal("signature uppercase harus ditolak")
	}
}

func TestVerifySignatureAmountNol(t *testing.T) {
	c := newTestClient()
	mac := sha512.Sum512([]byte("BK-ZERO-1" + "200" + "0.00" + "SB-Mid-server-testkey"))
	p := webhookPayload{OrderID: "BK-ZERO-1", StatusCode: "200", GrossAmount: "0.00", SignatureKey: hex.EncodeToString(mac[:])}
	if !c.verifySignature(p, 0) {
		t.Fatal("signature amount 0 harus valid")
	}
}

func TestCreateSnapTransactionRequest(t *testing.T) {
	var body snapRequest
	var authUser, authPass, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		authUser, authPass, _ = r.BasicAuth()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"token": "snap-token-123"})
	}))
	defer srv.Close()

	t.Setenv("PUBLIC_BASE_URL", "https://api.example.com/")
	c := NewClient("SB-Mid-server-testkey", srv.URL+"/snap/v1/transactions")
	b := &booking.Booking{
		Code: "BK-ABC123", PriceTotal: 110000, DpPercent: 30, DpAmount: 33000,
		CustomerName: "Budi", CustomerWA: "08123456789",
	}

	token, orderID, err := c.CreateSnapTransaction(context.Background(), b)
	if err != nil {
		t.Fatalf("CreateSnapTransaction: %v", err)
	}
	if token != "snap-token-123" {
		t.Fatalf("token = %q", token)
	}
	if !strings.HasPrefix(orderID, "BK-ABC123-") {
		t.Fatalf("orderID = %q", orderID)
	}
	if path != "/snap/v1/transactions" {
		t.Fatalf("path = %q", path)
	}
	if authUser != "SB-Mid-server-testkey" || authPass != "" {
		t.Fatalf("basic auth = %q/%q", authUser, authPass)
	}
	if body.TransactionDetails.OrderID != orderID {
		t.Fatalf("order_id payload = %q, harap %q", body.TransactionDetails.OrderID, orderID)
	}
	if body.TransactionDetails.GrossAmt != 33000 {
		t.Fatalf("gross_amount = %d", body.TransactionDetails.GrossAmt)
	}
	if len(body.ItemDetails) != 1 || body.ItemDetails[0].Price*int64(body.ItemDetails[0].Quantity) != 33000 {
		t.Fatalf("item_details tidak cocok: %+v", body.ItemDetails)
	}
	if body.Expiry.Unit != "minute" || body.Expiry.Duration != 15 {
		t.Fatalf("expiry = %+v", body.Expiry)
	}
	if len(body.NotificationURLs) != 1 || body.NotificationURLs[0] != "https://api.example.com/api/payments/webhook" {
		t.Fatalf("notification_urls = %v", body.NotificationURLs)
	}
}

func TestCreateSnapTransactionHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"Access denied"}`))
	}))
	defer srv.Close()

	c := NewClient("SB-Mid-server-testkey", srv.URL+"/snap/v1/transactions")
	_, _, err := c.CreateSnapTransaction(context.Background(), &booking.Booking{
		Code: "BK-ERR123", DpAmount: 10000, DpPercent: 30, CustomerName: "X", CustomerWA: "08",
	})
	if err == nil {
		t.Fatal("harus error saat Midtrans 403")
	}
	pesan := err.Error()
	if !strings.Contains(pesan, "403") || !strings.Contains(pesan, "keyKind=sandbox") {
		t.Fatalf("error tidak informatif: %s", pesan)
	}
	if strings.Contains(pesan, "SB-Mid-server-testkey") {
		t.Fatalf("nilai server key bocor ke error: %s", pesan)
	}
}

func TestGetSnapStatusMembangunURLDanAuth(t *testing.T) {
	var path, user, pass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		user, pass, _ = r.BasicAuth()
		_ = json.NewEncoder(w).Encode(txStatus{
			OrderID: "BK-ABC123-1700000000", StatusCode: "200",
			GrossAmount: "33000.00", TransactionStatus: "settlement", PaymentType: "qris",
		})
	}))
	defer srv.Close()

	c := NewClient("SB-Mid-server-testkey", srv.URL+"/snap/v1/transactions")
	st, err := c.GetSnapStatus(context.Background(), "tok-1")
	if err != nil {
		t.Fatalf("GetSnapStatus: %v", err)
	}
	if path != "/snap/v1/transactions/tok-1/status" {
		t.Fatalf("path = %q", path)
	}
	if user != "SB-Mid-server-testkey" || pass != "" {
		t.Fatalf("basic auth = %q/%q", user, pass)
	}
	if st.TransactionStatus != "settlement" || st.OrderID != "BK-ABC123-1700000000" {
		t.Fatalf("status = %+v", st)
	}
}

func TestGetSnapStatusNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c := NewClient("SB-Mid-server-testkey", srv.URL+"/snap/v1/transactions")
	_, err := c.GetSnapStatus(context.Background(), "tok-tidak-ada")
	if !errors.Is(err, ErrTxNotFound) {
		t.Fatalf("error = %v, harap ErrTxNotFound", err)
	}
}

func TestGetSnapStatusServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()
	c := NewClient("SB-Mid-server-testkey", srv.URL+"/snap/v1/transactions")
	_, err := c.GetSnapStatus(context.Background(), "tok-1")
	if err == nil || errors.Is(err, ErrTxNotFound) {
		t.Fatalf("error = %v, harap error server biasa", err)
	}
}
