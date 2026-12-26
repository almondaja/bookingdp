package timewall

import (
	"testing"
	"time"
)

func TestParseDateWIBValid(t *testing.T) {
	kasus := []string{"2026-01-01", "2026-12-31", "2028-02-29"}
	for _, s := range kasus {
		got, err := ParseDateWIB(s)
		if err != nil {
			t.Fatalf("ParseDateWIB(%q) error: %v", s, err)
		}
		if got.Format("2006-01-02") != s {
			t.Fatalf("ParseDateWIB(%q) = %s", s, got.Format("2006-01-02"))
		}
		if got.Hour() != 0 || got.Minute() != 0 || got.Second() != 0 {
			t.Fatalf("ParseDateWIB(%q) bukan tengah malam: %v", s, got)
		}
		if got.Location() != Jakarta {
			t.Fatalf("ParseDateWIB(%q) lokasi = %v, harap %v", s, got.Location(), Jakarta)
		}
	}
}

func TestParseDateWIBInvalid(t *testing.T) {
	kasus := []string{
		"",
		"2026-1-5",
		"27-12-2026",
		"2026-02-30",
		"2026-13-01",
		"2026-00-10",
		"2026-12-32",
		"abc",
		"2026/12/31",
	}
	for _, s := range kasus {
		if _, err := ParseDateWIB(s); err == nil {
			t.Errorf("ParseDateWIB(%q) harus error", s)
		}
	}
}

func TestDateWIBMelewatiBatasUTC(t *testing.T) {
	// 17:00 UTC = 00:00 WIB hari berikutnya.
	utc := time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)
	if got := DateWIB(utc); got != "2027-01-01" {
		t.Fatalf("DateWIB(%v) = %s, harap 2027-01-01", utc, got)
	}
	// 16:59 UTC masih 23:59 WIB di tanggal yang sama.
	utc = time.Date(2026, 12, 31, 16, 59, 0, 0, time.UTC)
	if got := DateWIB(utc); got != "2026-12-31" {
		t.Fatalf("DateWIB(%v) = %s, harap 2026-12-31", utc, got)
	}
}

func TestIsWeekendDanDayType(t *testing.T) {
	kasus := []struct {
		tanggal string
		weekend bool
		dayType string
	}{
		{"2026-12-26", true, "weekend"},
		{"2026-12-27", true, "weekend"},
		{"2026-12-28", false, "weekday"},
		{"2027-01-01", false, "weekday"},
		{"2028-02-29", false, "weekday"},
	}
	for _, k := range kasus {
		d, err := ParseDateWIB(k.tanggal)
		if err != nil {
			t.Fatal(err)
		}
		if got := IsWeekend(d); got != k.weekend {
			t.Errorf("IsWeekend(%s) = %t, harap %t", k.tanggal, got, k.weekend)
		}
		if got := DayType(d); got != k.dayType {
			t.Errorf("DayType(%s) = %s, harap %s", k.tanggal, got, k.dayType)
		}
	}
}

func TestFormatRupiah(t *testing.T) {
	kasus := map[int64]string{
		0:         "Rp 0",
		7:         "Rp 7",
		999:       "Rp 999",
		1000:      "Rp 1.000",
		12345:     "Rp 12.345",
		100000:    "Rp 100.000",
		1000000:   "Rp 1.000.000",
		123456789: "Rp 123.456.789",
	}
	for n, want := range kasus {
		if got := FormatRupiah(n); got != want {
			t.Errorf("FormatRupiah(%d) = %q, harap %q", n, got, want)
		}
	}
}

func TestNowWIBMenggunakanZonaJakarta(t *testing.T) {
	now := NowWIB()
	if now.Location() != Jakarta {
		t.Fatalf("NowWIB lokasi = %v, harap %v", now.Location(), Jakarta)
	}
	if _, offset := now.Zone(); offset != 7*3600 {
		t.Fatalf("offset WIB = %d, harap %d", offset, 7*3600)
	}
}
