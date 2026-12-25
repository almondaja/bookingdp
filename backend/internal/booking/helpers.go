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

var errDriver = errors.New("driver") // penanda agar package errors tetap dipakai di tempat lain
