package booking

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHitungDP_Default30(t *testing.T) {
	dp, sisa := HitungDP(100_000, 30)
	if dp != 30_000 || sisa != 70_000 {
		t.Fatalf("dp=%d sisa=%d, harap 30000/70000", dp, sisa)
	}
}

// Regresi: insertBookingSQL pernah meminta kolom end_hour pada RETURNING,
// padahal tabel bookings tidak punya kolom itu (end_hour hanya ada di
// field_rates). Akibatnya SEMUA pembuatan booking gagal 500 dan tidak ada
// unit test yang menangkapnya. Test ini mengunci kontrak kolom tanpa DB.
func TestInsertBookingSQL_KolomSesuaiSkema(t *testing.T) {
	// Kolom yang benar-benar ada di tabel bookings (lihat migrations/0001_init.sql).
	adaDiBookings := map[string]bool{
		"id": true, "code": true, "field_id": true, "booking_date": true,
		"start_hour": true, "customer_name": true, "customer_wa": true,
		"price_total": true, "dp_percent": true, "dp_amount": true,
		"status": true, "hold_expires_at": true, "snap_token": true,
		"midtrans_order_id": true, "created_at": true, "updated_at": true,
	}

	idx := strings.Index(insertBookingSQL, "RETURNING")
	if idx < 0 {
		t.Fatal("insertBookingSQL harus punya klausa RETURNING")
	}
	returning := insertBookingSQL[idx+len("RETURNING"):]

	jumlah := 0
	for _, kolom := range strings.Split(returning, ",") {
		kolom = strings.TrimSpace(kolom)
		if kolom == "" {
			continue
		}
		jumlah++
		if !adaDiBookings[kolom] {
			t.Errorf("RETURNING meminta kolom %q yang tidak ada di tabel bookings", kolom)
		}
	}
	if jumlah == 0 {
		t.Fatal("RETURNING tidak mengembalikan kolom apa pun")
	}

	// Jumlah placeholder VALUES harus sama dengan jumlah argumen yang dikirim
	// pemanggil (11 kolom).
	if got := strings.Count(insertBookingSQL, "$11"); got != 1 {
		t.Errorf("harus menyisipkan tepat 11 kolom, placeholder $11 ditemukan %d kali", got)
	}
}

func TestHitungDP_PersenDiLuarRentang_PakaiDefault30(t *testing.T) {
	dp, _ := HitungDP(200_000, 150)
	if dp != 60_000 {
		t.Fatalf("dp=%d, harap 60000 (default 30%%)", dp)
	}
}

func TestHitungDP_DPBulat(t *testing.T) {
	dp, sisa := HitungDP(50_000, 80)
	// 50.000 * 80% = 40.000; DP tidak pernah melebihi total.
	if dp != 40_000 || sisa != 10_000 {
		t.Fatalf("dp=%d sisa=%d, harap 40000/10000", dp, sisa)
	}
}

func TestHoldExpired_BelumLewat(t *testing.T) {
	now := time.Now()
	if HoldExpired(now.Add(5*time.Minute), now) {
		t.Fatal("hold belum lewat tapi dianggap expired")
	}
	if !HoldExpired(now.Add(-16*time.Minute), now) {
		t.Fatal("hold lewat 15 menit harus expired")
	}
}

func TestNewCode_FormatDanUnik(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		c, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != len("BK-XXXXXX") {
			t.Fatalf("kode salah format: %s", c)
		}
		if seen[c] {
			t.Fatalf("kode duplikat: %s", c)
		}
		seen[c] = true
	}
}

func TestIsUniqueViolation(t *testing.T) {
	if isUniqueViolation(errors.New("biasa")) {
		t.Fatal("error biasa tidak boleh dianggap 23505")
	}
}

func TestStatusOf(t *testing.T) {
	kasus := map[string]SlotStatus{
		"":                SlotTersedia,
		"held":            SlotDitahan,
		"pending_payment": SlotDitahan,
		"confirmed":       SlotTerisi,
		"paid_full":       SlotTerisi,
		"cancelled":       SlotTersedia, // status mati => slot kembali tersedia
	}
	for in, want := range kasus {
		if got := statusOf(in); got != want {
			t.Fatalf("statusOf(%q)=%s, harap %s", in, got, want)
		}
	}
}
