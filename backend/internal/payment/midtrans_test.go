package payment

import (
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/raymond/bookingdp/backend/internal/booking"
)

func newTestClient() *Client {
	return NewClient("SB-Mid-server-testkey", "https://app.sandbox.midtrans.com/snap/v1/transactions")
}

// keyKind dipakai untuk mendiagnosis 403 "Access denied" dari Snap tanpa
// membocorkan isi key ke log. Outputnya selalu berbentuk
// "<jenis> len=<n> spasiDiUjung=<bool>", jadi assertion memeriksa prefiks
// sekaligus bukti bentuk key (panjang & spasi) yang jadi penyebab 403.
func TestKeyKind(t *testing.T) {
	kasus := []struct {
		key        string
		jenis      string
		panjang    int
		spasiUjung bool
	}{
		{"", "kosong", 0, false},
		{"SB-Mid-server-abc123", "sandbox", 20, false},
		{"Mid-server-abc123", "production", 17, false},
		{"SB-Mid-client-abc123", "SALAH: ini client key, harus server key", 20, false},
		{"Mid-client-abc123", "SALAH: ini client key, harus server key", 17, false},
		{"apa-saja", "format tidak dikenal", 8, false},
		// Kasus nyata: key ter-paste dengan newline di ujung -> 403 Access denied.
		{"SB-Mid-server-abc123\n", "sandbox", 21, true},
		{" SB-Mid-server-abc123 ", "sandbox", 22, true},
	}
	for _, k := range kasus {
		c := NewClient(k.key, "")
		harap := fmt.Sprintf("%s len=%d spasiDiUjung=%t", k.jenis, k.panjang, k.spasiUjung)
		if got := c.keyKind(); got != harap {
			t.Errorf("keyKind(%q) = %q, harap %q", k.key, got, harap)
		}
		// Nilai key tidak boleh bocor ke log.
		if strings.Contains(c.keyKind(), "abc123") {
			t.Errorf("keyKind membocorkan isi key: %q", c.keyKind())
		}
	}
}

// keyMode/hostMode dipakai untuk mendeteksi salah-pasang mode lebih awal.
// Kasus nyata: key production (Mid-server-…) dipakai dengan host sandbox ->
// Snap membalas 401 dan snap_token kosong tanpa pesan apa pun di UI.
func TestKeyModeHostMode(t *testing.T) {
	key := []struct{ in, harap string }{
		{"SB-Mid-server-abc123", "sandbox"},
		{" SB-Mid-server-abc123\n", "sandbox"},
		{"SB-Mid-client-abc123", "sandbox"},
		{"Mid-server-abc123", "production"},
		{"Mid-client-abc123", "production"},
		{"", ""},
		{"apa-saja", ""},
	}
	for _, k := range key {
		if got := keyMode(k.in); got != k.harap {
			t.Errorf("keyMode(%q) = %q, harap %q", k.in, got, k.harap)
		}
	}
	host := []struct{ in, harap string }{
		{"https://app.sandbox.midtrans.com/snap/v1/transactions", "sandbox"},
		{"https://app.midtrans.com/snap/v1/transactions", "production"},
		{"http://localhost:8080/snap", ""},
	}
	for _, h := range host {
		if got := hostMode(h.in); got != h.harap {
			t.Errorf("hostMode(%q) = %q, harap %q", h.in, got, h.harap)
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
		GrossAmount:  "999999.00", // dimanipulasi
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
		"settle": {booking.StatusConfirmed, true},
		// "settlement" adalah nilai yang benar-benar dikirim Midtrans untuk
		// QRIS/GoPay. Dulu tidak dikenali sehingga booking stuck di held.
		"settlement":      {booking.StatusConfirmed, true},
		"capture":         {booking.StatusConfirmed, true},
		"expire":          {booking.StatusExpired, true},
		"cancel":          {booking.StatusCancelled, true},
		"deny":            {booking.StatusCancelled, true},
		"refund":          {booking.StatusNeedsAdmin, true},
		"partial_refund":  {booking.StatusNeedsAdmin, true},
		"pending":         {booking.StatusNeedsAdmin, false},
		"status_aneh_xxx": {"", false},
	}
	for in, want := range kasus {
		got, actions := mapStatus(in, "")
		if got != want.want || actions != want.actions {
			t.Fatalf("mapStatus(%q)=(%s,%v), harap (%s,%v)", in, got, actions, want.want, want.actions)
		}
	}
}

func TestMapStatusFraudChallenge(t *testing.T) {
	if status, actionable := mapStatus("capture", "challenge"); actionable || status != "" {
		t.Fatalf("capture challenge tidak boleh mengubah status: (%q,%v)", status, actionable)
	}
	if status, actionable := mapStatus("capture", "deny"); !actionable || status != booking.StatusCancelled {
		t.Fatalf("capture deny harus cancelled: (%q,%v)", status, actionable)
	}
	if status, actionable := mapStatus("capture", "accept"); !actionable || status != booking.StatusConfirmed {
		t.Fatalf("capture accept harus confirmed: (%q,%v)", status, actionable)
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
