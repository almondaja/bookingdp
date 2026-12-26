package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "rahasia123" {
		t.Fatal("hash tidak boleh sama dengan password")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("rahasia123")); err != nil {
		t.Fatal("password benar harus cocok")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("salah")); err == nil {
		t.Fatal("password salah harus ditolak")
	}
}

func tokenUntuk(t *testing.T, method jwt.SigningMethod, secret string, claims jwt.MapClaims, key any) string {
	t.Helper()
	if key == nil {
		key = []byte(secret)
	}
	tok, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return tok
}

func TestMiddleware(t *testing.T) {
	svc := NewService(nil, "secret-test")
	okHandler := svc.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	kedaluwarsa := jwt.MapClaims{"sub": "admin", "exp": time.Now().Add(-time.Hour).Unix()}
	berlaku := jwt.MapClaims{"sub": "admin", "exp": time.Now().Add(time.Hour).Unix()}

	kasus := []struct {
		nama   string
		header string
		want   int
	}{
		{"tanpa header", "", http.StatusUnauthorized},
		{"bukan bearer", "Basic abc", http.StatusUnauthorized},
		{"bearer kosong", "Bearer ", http.StatusUnauthorized},
		{"token rusak", "Bearer abc.def.ghi", http.StatusUnauthorized},
		{"huruf kecil", "bearer " + tokenUntuk(t, jwt.SigningMethodHS256, "secret-test", berlaku, nil), http.StatusUnauthorized},
		{"valid", "Bearer " + tokenUntuk(t, jwt.SigningMethodHS256, "secret-test", berlaku, nil), http.StatusNoContent},
		{"kedaluwarsa", "Bearer " + tokenUntuk(t, jwt.SigningMethodHS256, "secret-test", kedaluwarsa, nil), http.StatusUnauthorized},
		{"secret salah", "Bearer " + tokenUntuk(t, jwt.SigningMethodHS256, "secret-lain", berlaku, nil), http.StatusUnauthorized},
		{"alg none", "Bearer " + tokenUntuk(t, jwt.SigningMethodNone, "", berlaku, jwt.UnsafeAllowNoneSignatureType), http.StatusUnauthorized},
	}

	for _, k := range kasus {
		t.Run(k.nama, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/admin/summary", nil)
			if k.header != "" {
				req.Header.Set("Authorization", k.header)
			}
			rr := httptest.NewRecorder()
			okHandler.ServeHTTP(rr, req)
			if rr.Code != k.want {
				t.Fatalf("status = %d, harap %d (body=%q)", rr.Code, k.want, rr.Body.String())
			}
		})
	}
}
