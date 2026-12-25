package payment

import (
	"crypto/sha512"
	"encoding/hex"
	"testing"

	"github.com/raymond/bookingdp/backend/internal/booking"
)

func newTestClient() *Client {
	return NewClient("SB-Mid-server-testkey", "https://app.sandbox.midtrans.com/snap/v1/transactions")
}

// keyKind dipakai untuk mendiagnosis 403 "Access denied" dari Snap tanpa
// membocorkan isi key ke log.
func TestKeyKind(t *testing.T) {
	kasus := []struct {
		key      string
		harusnya string
	}{
		{"", "kosong"},
		{"SB-Mid-server-abc123", "sandbox"},
		{"Mid-server-abc123", "production"},
		{"SB-Mid-client-abc123", "SALAH: ini client key, harus server key"},
		{"Mid-client-abc123", "SALAH: ini client key, harus server key"},
		{"apa-saja", "format tidak dikenal"},
	}
	for _, k := range kasus {
		c := NewClient(k.key, "")
		if got := c.keyKind(); got != k.harusnya {
			t.Errorf("keyKind(%q) = %q, harap %q", k.key, got, k.harusnya)
		}
	}
}

func TestVerifySignature_Sah(t *testing.T) {
	c := newTestClient()
	// signature dihitung manual sesuai rumus SHA512(order_id+status_code+amount+key)
	mac := sha512.Sum512([]byte("BK-ABC123-1700000000" + "200" + "30000.00" + "SB-Mid-server-testkey"))
	p := webhookPayload{
		OrderID: "BK-ABC123-1700000000", StatusCode: "200",
		GrossAmount: "30000.00", TransactionStatus: "settle",
		SignatureKey: hex.EncodeToString(mac[:]),
	}
	if !c.verifySignature(p, 30_000) {
		t.Fatal("signature sah harus lolos")
	}
}

func TestVerifySignature_GrossAmountDisimpanServer(t *testing.T) {
	c := newTestClient()
	// Penyerang mengirim gross amount berbeda -> signature terhadap amount
	// yang KITA simpan tetap diverifikasi, jadi amount dari payload diabaikan.
	mac := sha512.Sum512([]byte("BK-X-1" + "200" + "30000.00" + "SB-Mid-server-testkey"))
	p := webhookPayload{
		OrderID: "BK-X-1", StatusCode: "200",
		GrossAmount: "999999.00", // dimanipulasi
		SignatureKey: hex.EncodeToString(mac[:]),
	}
	if !c.verifySignature(p, 30_000) {
		t.Fatal("verifikasi harus pakai amount dari DB (30000), bukan payload")
	}
}

func TestVerifySignature_Salah(t *testing.T) {
	c := newTestClient()
	p := webhookPayload{
		OrderID: "BK-X-1", StatusCode: "200", GrossAmount: "30000.00",
		SignatureKey: "deadbeef",
	}
	if c.verifySignature(p, 30_000) {
		t.Fatal("signature palsu harus ditolak")
	}
}

func TestMapStatus(t *testing.T) {
	kasus := map[string]struct {
		want    string
		actions bool
	}{
		"settle":          {booking.StatusConfirmed, true},
		"capture":         {booking.StatusConfirmed, true},
		"expire":          {booking.StatusExpired, true},
		"cancel":          {booking.StatusCancelled, true},
		"deny":            {booking.StatusCancelled, true},
		"refund":          {booking.StatusNeedsAdmin, false},
		"partial_refund":  {booking.StatusNeedsAdmin, false},
		"pending":         {booking.StatusNeedsAdmin, false},
		"status_aneh_xxx": {"", false},
	}
	for in, want := range kasus {
		got, actions := mapStatus(in)
		if got != want.want || actions != want.actions {
			t.Fatalf("mapStatus(%q)=(%s,%v), harap (%s,%v)", in, got, actions, want.want, want.actions)
		}
	}
}

func TestExtractCode_DariOrderID(t *testing.T) {
	// logika ekstraksi kode di handler; uji pola sederhana
	oid := "BK-8F3K2A-1700000000"
	code := oid
	for i := len(code) - 1; i >= 0; i-- {
		if code[i] == '-' {
			code = code[:i]
			break
		}
	}
	if code != "BK-8F3K2A" {
		t.Fatalf("kode=%s, harap BK-8F3K2A", code)
	}
}
