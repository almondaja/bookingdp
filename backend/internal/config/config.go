package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// Config berisi semua kredensial/pengaturan dari environment variable.
type Config struct {
	DatabaseURL      string // DATABASE_URL
	JWTSecret        string // ADMIN_JWT_SECRET
	AdminUser        string // ADMIN_USERNAME
	AdminPass        string // ADMIN_PASSWORD
	MidtransServerKey string
	MidtransIsProd   bool
	MidtransSnapURL  string // diisi dari IsProd
	SettingUpstream  string // BASE_URL_FRONTEND untuk CORS
}

func Load() (*Config, error) {
	c := &Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("ADMIN_JWT_SECRET"),
		AdminUser:   getenv("ADMIN_USERNAME", "admin"),
		AdminPass:   os.Getenv("ADMIN_PASSWORD"),
		// Trim penting: nilai env yang di-paste ke dashboard Vercel sering
		// membawa newline/spasi di ujung. Midtrans merespons 403 "Access denied"
		// (bukan 401) bila key yang dikirim tidak persis sama, jadi bug ini
		// sulit dilacak tanpa sanitasi eksplisit.
		MidtransServerKey: strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY")),
		SettingUpstream:   os.Getenv("FRONTEND_ORIGIN"),
	}
	prod, _ := strconv.ParseBool(getenv("MIDTRANS_IS_PRODUCTION", "false"))
	c.MidtransIsProd = prod
	if prod {
		c.MidtransSnapURL = "https://app.midtrans.com/snap/v1/transactions"
	} else {
		c.MidtransSnapURL = "https://app.sandbox.midtrans.com/snap/v1/transactions"
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL wajib diisi")
	}
	if c.JWTSecret == "" || c.AdminPass == "" {
		return nil, errors.New("ADMIN_JWT_SECRET dan ADMIN_PASSWORD wajib diisi")
	}
	if c.MidtransServerKey == "" {
		return nil, errors.New("MIDTRANS_SERVER_KEY wajib diisi")
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
