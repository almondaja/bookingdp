package booking

import (
	"errors"
	"testing"
	"time"
)

func TestHitungDP_Default30(t *testing.T) {
	dp, sisa := HitungDP(100_000, 30)
	if dp != 30_000 || sisa != 70_000 {
		t.Fatalf("dp=%d sisa=%d, harap 30000/70000", dp, sisa)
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
