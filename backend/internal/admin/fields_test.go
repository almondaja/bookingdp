package admin

import (
	"testing"

	"github.com/raymond/bookingdp/backend/internal/booking"
)

func TestFieldInputValidate(t *testing.T) {
	valid := fieldInput{
		Name: "  Lapangan D  ",
		Rates: []rateInput{
			{DayType: "weekday", StartHour: 8, EndHour: 16, Price: 70000},
			{DayType: "weekday", StartHour: 16, EndHour: 23, Price: 110000},
			{DayType: "weekend", StartHour: 8, EndHour: 23, Price: 120000},
		},
	}
	nama, err := valid.validate()
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if nama != "Lapangan D" {
		t.Fatalf("nama = %q", nama)
	}

	kasus := []struct {
		nama string
		in   fieldInput
	}{
		{"nama kosong", fieldInput{Name: "   "}},
		{"day type", fieldInput{Name: "A", Rates: []rateInput{{DayType: "hari", StartHour: 8, EndHour: 9, Price: 1}}}},
		{"start negatif", fieldInput{Name: "A", Rates: []rateInput{{DayType: "weekday", StartHour: -1, EndHour: 9, Price: 1}}}},
		{"end terlalu besar", fieldInput{Name: "A", Rates: []rateInput{{DayType: "weekday", StartHour: 8, EndHour: 25, Price: 1}}}},
		{"end sama start", fieldInput{Name: "A", Rates: []rateInput{{DayType: "weekday", StartHour: 8, EndHour: 8, Price: 1}}}},
		{"harga negatif", fieldInput{Name: "A", Rates: []rateInput{{DayType: "weekday", StartHour: 8, EndHour: 9, Price: -1}}}},
		{"duplikat", fieldInput{Name: "A", Rates: []rateInput{
			{DayType: "weekday", StartHour: 8, EndHour: 9, Price: 1},
			{DayType: "weekday", StartHour: 8, EndHour: 10, Price: 2},
		}}},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			if _, err := k.in.validate(); err == nil {
				t.Fatal("harus error")
			}
		})
	}
}

func TestTransisiDiizinkan(t *testing.T) {
	if !transisiDiizinkan(booking.StatusHeld, booking.StatusCancelled) {
		t.Fatal("held -> cancelled harus boleh")
	}
	if !transisiDiizinkan(booking.StatusConfirmed, booking.StatusPaidFull) {
		t.Fatal("confirmed -> paid_full harus boleh")
	}
	if !transisiDiizinkan(booking.StatusNeedsAdmin, booking.StatusPaidFull) {
		t.Fatal("needs_admin_check -> paid_full harus boleh")
	}
	if transisiDiizinkan(booking.StatusCancelled, booking.StatusPaidFull) {
		t.Fatal("cancelled -> paid_full harus ditolak")
	}
	if transisiDiizinkan(booking.StatusPaidFull, booking.StatusCancelled) {
		t.Fatal("paid_full -> cancelled harus ditolak")
	}
	if transisiDiizinkan(booking.StatusExpired, booking.StatusConfirmed) {
		t.Fatal("expired -> confirmed bukan transisi admin")
	}
}
