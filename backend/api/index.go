package handler

import (
	"net/http"

	"github.com/raymond/bookingdp/backend/internal/server"
)

// Handler adalah entry point Vercel serverless (@vercel/go).
// File ini HARUS self-contained: runtime hanya menyalin file ini,
// jadi semua logika ada di internal/server.
func Handler(w http.ResponseWriter, r *http.Request) {
	server.VercelHandler(w, r)
}
