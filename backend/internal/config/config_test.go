package config

import (
	"strings"
	"testing"
)

func setEnvLengkap(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgresql://user:pass@localhost:5432/bookingdp")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASSWORD", "rahasia")
	t.Setenv("ADMIN_JWT_SECRET", "jwt-rahasia-panjang")
	t.Setenv("MIDTRANS_SERVER_KEY", "SB-Mid-server-abc123")
	t.Setenv("MIDTRANS_IS_PRODUCTION", "false")
	t.Setenv("FRONTEND_ORIGIN", "https://bookingdp.example.com")
}

func TestLoadValidSandbox(t *testing.T) {
	setEnvLengkap(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if c.DatabaseURL == "" || c.JWTSecret == "" || c.AdminPass == "" {
		t.Fatal("field wajib kosong")
	}
	if c.AdminUser != "admin" {
		t.Fatalf("AdminUser = %q", c.AdminUser)
	}
	if c.MidtransIsProd {
		t.Fatal("MIDTRANS_IS_PRODUCTION=false harus menghasilkan IsProd=false")
	}
	if !strings.Contains(c.MidtransSnapURL, "app.sandbox.midtrans.com") {
		t.Fatalf("Snap URL sandbox = %q", c.MidtransSnapURL)
	}
	if c.SettingUpstream != "https://bookingdp.example.com" {
		t.Fatalf("SettingUpstream = %q", c.SettingUpstream)
	}
}

func TestLoadProduction(t *testing.T) {
	setEnvLengkap(t)
	t.Setenv("MIDTRANS_SERVER_KEY", "Mid-server-prod123")
	t.Setenv("MIDTRANS_IS_PRODUCTION", "true")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.MidtransIsProd {
		t.Fatal("IsProd harus true")
	}
	if strings.Contains(c.MidtransSnapURL, "sandbox") {
		t.Fatalf("Snap URL produksi = %q", c.MidtransSnapURL)
	}
	if !strings.Contains(c.MidtransSnapURL, "app.midtrans.com") {
		t.Fatalf("Snap URL produksi = %q", c.MidtransSnapURL)
	}
}

func TestLoadBoolTidakValidJadiSandbox(t *testing.T) {
	setEnvLengkap(t)
	t.Setenv("MIDTRANS_IS_PRODUCTION", "bukan-bool")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MidtransIsProd {
		t.Fatal("nilai bool tidak valid harus fallback false")
	}
}

func TestLoadTrimServerKey(t *testing.T) {
	setEnvLengkap(t)
	t.Setenv("MIDTRANS_SERVER_KEY", "  SB-Mid-server-abc123\n")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MidtransServerKey != "SB-Mid-server-abc123" {
		t.Fatalf("server key tidak di-trim: %q", c.MidtransServerKey)
	}
}

func TestLoadEnvWajibHilang(t *testing.T) {
	kasus := []struct {
		nama  string
		key   string
		pesan string
	}{
		{"database", "DATABASE_URL", "DATABASE_URL"},
		{"jwt", "ADMIN_JWT_SECRET", "ADMIN_JWT_SECRET"},
		{"password", "ADMIN_PASSWORD", "ADMIN_PASSWORD"},
		{"midtrans", "MIDTRANS_SERVER_KEY", "MIDTRANS_SERVER_KEY"},
	}
	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			setEnvLengkap(t)
			t.Setenv(k.key, "")
			_, err := Load()
			if err == nil {
				t.Fatalf("%s kosong harus error", k.key)
			}
			if !strings.Contains(err.Error(), k.pesan) {
				t.Fatalf("error %q tidak menyebut %s", err, k.pesan)
			}
		})
	}
}
