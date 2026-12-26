package booking

import (
	"errors"
	"time"

	"github.com/raymond/bookingdp/backend/internal/timewall"
)

// Alias lokal ke zona waktu Asia/Jakarta.
var jakarta = timewall.Jakarta

// parseDate membaca "YYYY-MM-DD" dalam zona WIB.
func parseDate(s string) (time.Time, error) { return timewall.ParseDateWIB(s) }

// dayType mengembalikan "weekend" bila Sabtu/Minggu (WIB), selain itu "weekday".
func dayType(t time.Time) string { return timewall.DayType(t) }

// validBookingDate membandingkan tanggal booking dengan hari ini menurut WIB.
func validBookingDate(date, now time.Time) bool {
	wib := now.In(jakarta)
	today := time.Date(wib.Year(), wib.Month(), wib.Day(), 0, 0, 0, 0, jakarta)
	return !date.Before(today)
}

// validUUID memeriksa format UUID kanonik 8-4-4-4-12.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
	}
	return true
}

var errDriver = errors.New("driver") // penanda agar package errors tetap dipakai di tempat lain
