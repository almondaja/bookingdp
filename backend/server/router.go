package server

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/raymond/bookingdp/backend/internal/admin"
	"github.com/raymond/bookingdp/backend/internal/auth"
	"github.com/raymond/bookingdp/backend/internal/booking"
	"github.com/raymond/bookingdp/backend/internal/config"
	"github.com/raymond/bookingdp/backend/internal/db"
	"github.com/raymond/bookingdp/backend/internal/payment"
)

// NewHandler membangun seluruh router aplikasi. Dipakai baik oleh
// server biasa (main) maupun serverless Vercel (@vercel/go).
var (
	once     sync.Once
	sharedR  http.Handler
	sharedBS *booking.Service
)

// VercelHandler: entry point @vercel/go (serverless) di api/index.go
// memanggil ini lewat expor Handler.
func VercelHandler(w http.ResponseWriter, r *http.Request) {
	ensureRouter()
	// Serverless: jalankan expire on-demand tiap request (pengganti ticker).
	go func() {
		_, _ = sharedBS.ExpireHeld(r.Context())
	}()
	sharedR.ServeHTTP(w, r)
}

func NewHandler() http.Handler {
	ensureRouter()
	return sharedR
}

func ensureRouter() {
	once.Do(func() {
		cfg, err := config.Load()
		if err != nil {
			log.Fatal(err)
		}
		ctx := context.Background()
		pool, err := db.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}

		bs := booking.NewService(pool)
		sharedBS = bs
		mc := payment.NewClient(cfg.MidtransServerKey, cfg.MidtransSnapURL)
		wh := payment.NewHandler(mc, bs)

		r := chi.NewRouter()
		r.Use(middleware.Logger)
		r.Use(middleware.Timeout(30 * time.Second))
		// CORS sederhana untuk frontend Vercel.
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Access-Control-Allow-Origin", getenv("FRONTEND_ORIGIN", "*"))
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				if req.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				next.ServeHTTP(w, req)
			})
		})

		// Publik
		loginLimit := newRateLimiter(10, time.Minute)
		createLimit := newRateLimiter(20, time.Minute)
		statusLimit := newRateLimiter(120, time.Minute)
		payLimit := newRateLimiter(30, time.Minute)
		verifyLimit := newRateLimiter(30, time.Minute)

		r.Get("/api/settings", settingsHandler(pool))
		r.Get("/api/fields", fieldsHandler(pool))
		r.Get("/api/slots", slotsHandler(bs))
		r.With(rateLimitMiddleware(createLimit)).Post("/api/bookings", createBookingHandler(bs, cfg))
		r.With(rateLimitMiddleware(statusLimit)).Get("/api/bookings/{code}", statusHandler(bs))
		r.With(rateLimitMiddleware(payLimit)).Post("/api/bookings/{code}/pay", payBookingHandler(mc, bs))
		// Fallback bila webhook Midtrans tidak sampai: tanya status langsung
		// ke Midtrans dan perbarui booking lewat jalur yang sama.
		r.With(rateLimitMiddleware(verifyLimit)).Post("/api/bookings/{code}/verify", verifyBookingHandler(mc, wh, bs))

		// Webhook Midtrans (status booking HANYA berubah di sini).
		r.Post("/api/payments/webhook", wh.ServeHTTP)
		r.Post("/api/internal/migrate-index", migrateIndexHandler(pool))

		// Admin (JWT): login + seluruh endpoint dashboard.
		authSvc := auth.NewService(pool, cfg.JWTSecret)
		ah := admin.NewHandlers(pool, bs, authSvc)
		r.With(rateLimitMiddleware(loginLimit)).Post("/api/admin/login", ah.Login())
		r.Route("/api/admin", func(ar chi.Router) {
			ar.Use(authSvc.Middleware)
			ar.Get("/calendar", ah.Calendar())
			ar.Get("/summary", ah.Summary())
			ar.Get("/fields", ah.Fields())
			ar.Post("/fields", ah.Fields())
			ar.Delete("/fields/{id}", ah.Fields())
			ar.Put("/settings", ah.Settings())
			ar.Post("/bookings", ah.CreateManual())
			ar.Post("/bookings/{id}/cancel", ah.Cancel())
			ar.Post("/bookings/{id}/mark-paid", ah.MarkPaid())
		})

		// Server biasa: worker pelepasan slot otomatis tiap 30 detik.
		if os.Getenv("VERCEL") == "" {
			go func() {
				t := time.NewTicker(30 * time.Second)
				defer t.Stop()
				for range t.C {
					if n, err := bs.ExpireHeld(ctx); err == nil && n > 0 {
						log.Printf("pelepasan slot otomatis: %d slot kadaluarsa", n)
					}
				}
			}()
		}
		sharedR = r
	})
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
