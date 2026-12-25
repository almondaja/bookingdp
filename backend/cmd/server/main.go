package main

import (
	"log"
	"net/http"
	"os"

	"github.com/raymond/bookingdp/backend/internal/server"
)

func main() {
	port := getenv("PORT", "8080")
	log.Printf("BookingDP backend berjalan di :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, server.NewHandler()))
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
