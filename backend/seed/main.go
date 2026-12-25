package main

// Seeder data demo BookingDP. Jalankan sekali:
//   go run ./seed
// Butuh DATABASE_URL & ADMIN_PASSWORD di environment / file .env.

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/raymond/bookingdp/backend/internal/auth"
	"github.com/raymond/bookingdp/backend/internal/timewall"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL wajib diisi")
	}
	ctx := context.Background()
	pool, err := pgx.Connect(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close(ctx)

	// ===== 3 lapangan demo =====
	fields := []struct {
		name  string
		rates [][4]any // day_type, start_hour, end_hour, price
	}{
		{"Lapangan A", [][4]any{
			{"weekday", 8, 16, 70_000}, {"weekday", 16, 23, 110_000},
			{"weekend", 8, 16, 100_000}, {"weekend", 16, 23, 150_000},
		}},
		{"Lapangan B", [][4]any{
			{"weekday", 8, 16, 70_000}, {"weekday", 16, 23, 110_000},
			{"weekend", 8, 16, 100_000}, {"weekend", 16, 23, 150_000},
		}},
		{"Lapangan C (Indoor)", [][4]any{
			{"weekday", 8, 16, 90_000}, {"weekday", 16, 23, 140_000},
			{"weekend", 8, 16, 120_000}, {"weekend", 16, 23, 180_000},
		}},
	}
	fieldIDs := map[string]string{}
	for _, f := range fields {
		var id string
		err := pool.QueryRow(ctx,
			`INSERT INTO fields(name) VALUES($1)
			 ON CONFLICT (name) DO UPDATE SET is_active=TRUE RETURNING id::text`,
			f.name).Scan(&id)
		if err != nil {
			log.Fatal(err)
		}
		fieldIDs[f.name] = id
		for _, r := range f.rates {
			if _, err := pool.Exec(ctx, `
				INSERT INTO field_rates(field_id, day_type, start_hour, end_hour, price)
				VALUES ($1::uuid,$2,$3,$4,$5)
				ON CONFLICT (field_id, day_type, start_hour) DO NOTHING`,
				id, r[0], r[1], r[2], r[3]); err != nil {
				log.Fatal(err)
			}
		}
	}

	// ===== Pengaturan bisnis (mudah diganti lewat admin) =====
	setting := map[string]string{
		"business_name":       "Futsal Bagja",
		"logo_url":            "",
		"theme_color":         "#16a34a",
		"default_dp_percent":  "30",
		"open_hour":           "8",
		"close_hour":          "23",
		"hold_minutes":        "15",
	}
	for k, v := range setting {
		if _, err := pool.Exec(ctx, `
			INSERT INTO settings(key,value) VALUES($1, to_jsonb($2::text))
			ON CONFLICT (key) DO NOTHING`, k, v); err != nil {
			log.Fatal(err)
		}
	}

	// ===== Booking contoh 7 hari ke depan (WIB) =====
	today := timewall.NowWIB()
	examples := []struct {
		day   int // offset hari
		hour  int
		field string
		name  string
		wa    string
	}{
		{0, 19, "Lapangan A", "Budi Santoso", "081234567001"},
		{0, 20, "Lapangan C (Indoor)", "Tim Garuda FC", "081234567002"},
		{1, 9, "Lapangan B", "Anisa Rahma", "081234567003"},
		{2, 16, "Lapangan A", "Tim Nusantara", "081234567004"},
		{3, 20, "Lapangan B", "Dedi Kurniawan", "081234567005"},
		{4, 18, "Lapangan C (Indoor)", "Elang FC", "081234567006"},
		{5, 10, "Lapangan A", "Fajar Nugroho", "081234567007"},
		{6, 19, "Lapangan B", "Tim Andalan", "081234567008"},
	}
	prices := map[string]int64{
		"Lapangan A": 110_000, "Lapangan B": 110_000, "Lapangan C (Indoor)": 140_000,
	}
	for i, ex := range examples {
		d := today.AddDate(0, 0, ex.day)
		date := timewall.DateWIB(d)
		price := prices[ex.field]
		dp, _ := intDiv(price, 30)
		status := "confirmed"
		hold := time.Now().Add(15 * time.Minute)
		code := fmt.Sprintf("BK-DEMO%02d", i+1)
		if _, err := pool.Exec(ctx, `
			INSERT INTO bookings
				(code, field_id, booking_date, start_hour, customer_name, customer_wa,
				 price_total, dp_percent, dp_amount, status, hold_expires_at)
			VALUES ($1,$2::uuid,$3,$4,$5,$6,$7,30,$8,$9,$10)
			ON CONFLICT (code) DO NOTHING`,
			code, fieldIDs[ex.field], date, ex.hour, ex.name, ex.wa,
			price, dp, status, hold); err != nil {
			log.Fatal(err)
		}
	}

	// ===== 1 akun admin demo =====
	pass := os.Getenv("ADMIN_PASSWORD")
	if pass == "" {
		log.Fatal("ADMIN_PASSWORD wajib diisi (untuk hash bcrypt admin demo)")
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO admin_users(username, password_hash) VALUES('admin',$1)
		ON CONFLICT (username) DO UPDATE SET password_hash=EXCLUDED.password_hash`, hash); err != nil {
		log.Fatal(err)
	}

	log.Println("Seed selesai: 3 lapangan, 8 booking 7 hari ke depan, admin demo (username: admin).")
}

func intDiv(a int64, b int) (int64, int64) {
	dp := a * int64(b) / 100
	return dp, a - dp
}
