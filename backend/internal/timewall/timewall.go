package timewall

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// Lokasi Asia/Jakarta (WIB, UTC+7). Dipakai di semua konversi tanggal/jam.
var Jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}()

// NowWIB mengembalikan waktu sekarang dalam zona Asia/Jakarta.
func NowWIB() time.Time { return time.Now().In(Jakarta) }

// ParseDateWIB mengubah "YYYY-MM-DD" menjadi time.Time di WIB (jam 00:00).
func ParseDateWIB(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", s, Jakarta)
	if err != nil {
		return time.Time{}, fmt.Errorf("format tanggal harus YYYY-MM-DD: %w", err)
	}
	return t, nil
}

// DateWIB mengubah time.Time menjadi string "YYYY-MM-DD" menurut WIB.
func DateWIB(t time.Time) string { return t.In(Jakarta).Format("2006-01-02") }

// IsWeekend mengembalikan true bila tanggal adalah Sabtu/Minggu menurut WIB.
func IsWeekend(t time.Time) bool {
	d := t.In(Jakarta).Weekday()
	return d == time.Saturday || d == time.Sunday
}

// DayType mengembalikan "weekend" atau "weekday" untuk pencarian harga.
func DayType(t time.Time) string {
	if IsWeekend(t) {
		return "weekend"
	}
	return "weekday"
}

// FormatRupiah mengubah integer menjadi teks Rupiah Indonesia.
func FormatRupiah(n int64) string {
	s := fmt.Sprintf("%d", n)
	out := []byte{}
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, c)
	}
	return "Rp " + string(out)
}

// Nilai untuk pgx: WIB offset konstan supaya aman diserialisasi.
var _ = driver.Valuer(nil)
