package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiterWindow(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := newRateLimiter(2, time.Minute)
	l.now = func() time.Time { return now }

	if ok, _ := l.allow("ip"); !ok {
		t.Fatal("hit pertama harus lolos")
	}
	if ok, _ := l.allow("ip"); !ok {
		t.Fatal("hit kedua harus lolos")
	}
	if ok, retry := l.allow("ip"); ok || retry <= 0 {
		t.Fatalf("hit ketiga harus ditolak dengan retry > 0, got %v %v", ok, retry)
	}
	now = now.Add(61 * time.Second)
	if ok, _ := l.allow("ip"); !ok {
		t.Fatal("setelah window habis harus lolos lagi")
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := newRateLimiter(1, time.Minute)
	l.now = func() time.Time { return now }
	h := rateLimitMiddleware(l)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/bookings", nil)
	req.RemoteAddr = "1.2.3.4:5678"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("pertama = %d", rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("kedua = %d, harap 429", rr.Code)
	}
	if rr.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After harus diisi")
	}

	reqLain := httptest.NewRequest(http.MethodPost, "/api/bookings", nil)
	reqLain.RemoteAddr = "5.6.7.8:1234"
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, reqLain)
	if rr.Code != http.StatusOK {
		t.Fatalf("IP lain = %d", rr.Code)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	if got := clientIP(req); got != "10.0.0.1" {
		t.Fatalf("clientIP = %q", got)
	}
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.1")
	if got := clientIP(req); got != "203.0.113.5" {
		t.Fatalf("clientIP XFF = %q", got)
	}
}
