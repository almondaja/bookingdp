package admin

import (
	"reflect"
	"testing"
)

func TestWeekDatesHarian(t *testing.T) {
	got := weekDates("2026-12-28", "")
	want := []string{"2026-12-28"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("weekDates harian = %v, harap %v", got, want)
	}
}

func TestWeekDatesMingguanMulaiSenin(t *testing.T) {
	kasus := []struct {
		nama string
		date string
		want []string
	}{
		{
			nama: "Senin",
			date: "2026-12-28",
			want: []string{"2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02", "2027-01-03"},
		},
		{
			nama: "Rabu",
			date: "2026-12-30",
			want: []string{"2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02", "2027-01-03"},
		},
		{
			nama: "Minggu",
			date: "2026-12-27",
			want: []string{"2026-12-21", "2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25", "2026-12-26", "2026-12-27"},
		},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			got := weekDates(k.date, "1")
			if !reflect.DeepEqual(got, k.want) {
				t.Fatalf("weekDates(%s) = %v, harap %v", k.date, got, k.want)
			}
		})
	}
}

func TestWeekDatesTanggalInvalid(t *testing.T) {
	got := weekDates("2026-02-30", "1")
	want := []string{"2026-02-30"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("weekDates invalid = %v, harap %v", got, want)
	}
}
