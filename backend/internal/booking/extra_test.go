package booking

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestHitungDPKasusBatas(t *testing.T) {
	kasus := []struct {
		total int64
		pct   int
		dp    int64
		sisa  int64
	}{
		{0, 30, 0, 0},
		{33333, 30, 9999, 23334},
		{50000, 100, 50000, 0},
		{100000, 1, 1000, 99000},
		{100000, 0, 30000, 70000},
		{100000, -5, 30000, 70000},
		{100000, 101, 30000, 70000},
		{1, 100, 1, 0},
	}
	for _, k := range kasus {
		dp, sisa := HitungDP(k.total, k.pct)
		if dp != k.dp || sisa != k.sisa {
			t.Errorf("HitungDP(%d, %d) = (%d, %d), harap (%d, %d)",
				k.total, k.pct, dp, sisa, k.dp, k.sisa)
		}
	}
}

func TestSisaTagihan(t *testing.T) {
	b := &Booking{PriceTotal: 110000, DpAmount: 33000}
	if got := b.SisaTagihan(); got != 77000 {
		t.Fatalf("SisaTagihan() = %d, harap 77000", got)
	}
}

func TestStatusOfSemuaStatus(t *testing.T) {
	kasus := map[string]SlotStatus{
		"":                   SlotTersedia,
		StatusHeld:           SlotDitahan,
		StatusPendingPayment: SlotDitahan,
		StatusConfirmed:      SlotTerisi,
		StatusPaidFull:       SlotTerisi,
		StatusNeedsAdmin:     SlotTersedia,
		StatusCancelled:      SlotTersedia,
		StatusExpired:        SlotTersedia,
		"status_asing":       SlotTerisi,
	}
	for in, want := range kasus {
		if got := statusOf(in); got != want {
			t.Errorf("statusOf(%q) = %s, harap %s", in, got, want)
		}
	}
}

func TestStatusAktifSesuaiDaftar(t *testing.T) {
	want := []string{
		"pending_payment", "held", "confirmed", "paid_full",
	}
	if got := StatusAktif(); !reflect.DeepEqual(got, want) {
		t.Fatalf("StatusAktif() = %v, harap %v", got, want)
	}
}

func TestStatusAktifSesuaiPredikatIndexMigrasi(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/0001_init.sql")
	if err != nil {
		t.Fatalf("baca migrasi: %v", err)
	}
	sql := string(raw)
	idx := strings.Index(sql, "uq_active_slot_per_field")
	if idx < 0 {
		t.Fatal("index uq_active_slot_per_field tidak ditemukan di migrasi")
	}
	akhir := strings.Index(sql[idx:], ";")
	if akhir < 0 {
		t.Fatal("definisi index tidak diakhiri ;")
	}
	definisi := sql[idx : idx+akhir]
	for _, s := range StatusAktif() {
		if !strings.Contains(definisi, "'"+s+"'") {
			t.Errorf("status %q tidak ada di predikat index migrasi", s)
		}
	}
	if !strings.Contains(definisi, "WHERE status IN") {
		t.Error("index harus partial dengan WHERE status IN")
	}
}

func TestValidBookingDateWIB(t *testing.T) {
	// 10:00 WIB = 03:00 UTC; tanggal hari ini harus tetap valid.
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, jakarta)
	hariIni := time.Date(2026, 12, 27, 0, 0, 0, 0, jakarta)
	kemarin := time.Date(2026, 12, 26, 0, 0, 0, 0, jakarta)
	besok := time.Date(2026, 12, 28, 0, 0, 0, 0, jakarta)

	if !validBookingDate(hariIni, now) {
		t.Fatal("booking hari ini pukul 10:00 WIB harus valid")
	}
	if validBookingDate(kemarin, now) {
		t.Fatal("booking kemarin harus ditolak")
	}
	if !validBookingDate(besok, now) {
		t.Fatal("booking besok harus valid")
	}
	if !validBookingDate(hariIni, now.Add(-5*time.Hour)) {
		t.Fatal("booking hari ini pukul 05:00 WIB harus valid")
	}
}

func TestValidUUID(t *testing.T) {
	if !validUUID("3f2504e0-4f89-11d3-9a0c-0305e82c3301") {
		t.Fatal("UUID valid ditolak")
	}
	for _, s := range []string{"", "abc", "3f2504e0-4f89-11d3-9a0c-0305e82c330", "3f2504e04f8911d39a0c0305e82c3301", "zzzzzzzz-4f89-11d3-9a0c-0305e82c3301"} {
		if validUUID(s) {
			t.Errorf("UUID invalid diterima: %q", s)
		}
	}
}

func TestParseSlotReqJSON(t *testing.T) {
	valid := []byte(`{"field_id":"3f2504e0-4f89-11d3-9a0c-0305e82c3301","date":"2026-12-28","start_hour":19,"customer_name":"Budi","customer_wa":"0812"}`)
	req, err := ParseSlotReqJSON(valid)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if req.StartHour != 19 || req.CustomerName != "Budi" {
		t.Fatalf("req = %+v", req)
	}

	for _, body := range [][]byte{
		[]byte(`{"field_id":"x"}`),
		[]byte(`{"start_hour":"19"}`),
		[]byte(`{"start_hour":19} {}`),
		[]byte(`bukan-json`),
	} {
		if _, err := ParseSlotReqJSON(body); err == nil {
			t.Errorf("body harus ditolak: %s", body)
		}
	}
}

func TestHoldExpiredTepatDiBatas(t *testing.T) {
	now := time.Now()
	if HoldExpired(now, now) {
		t.Fatal("hold tepat sama dengan now tidak boleh dianggap expired")
	}
	if !HoldExpired(now, now.Add(time.Nanosecond)) {
		t.Fatal("hold yang sudah lewat harus expired")
	}
}

func TestIsCodeCollision(t *testing.T) {
	if isCodeCollision(errors.New("biasa")) {
		t.Fatal("error biasa bukan code collision")
	}
	if isCodeCollision(&pgconn.PgError{Code: "23505", ConstraintName: "uq_active_slot_per_field"}) {
		t.Fatal("slot conflict bukan code collision")
	}
	if !isCodeCollision(&pgconn.PgError{Code: "23505", ConstraintName: "bookings_code_key"}) {
		t.Fatal("code collision harus dikenali")
	}
}

func TestNewCodeAlfabet(t *testing.T) {
	const allowed = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for i := 0; i < 200; i++ {
		c, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != len("BK-XXXXXX") || !strings.HasPrefix(c, "BK-") {
			t.Fatalf("format kode salah: %q", c)
		}
		for _, r := range c[3:] {
			if !strings.ContainsRune(allowed, r) {
				t.Fatalf("kode %q memuat karakter terlarang %q", c, r)
			}
		}
	}
}
