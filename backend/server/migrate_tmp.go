package server

import (
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// migrateIndexHandler adalah endpoint sementara untuk menerapkan migrasi 0002
// di lingkungan yang DATABASE_URL-nya tidak dapat ditarik dari Vercel.
// Lindungi dengan header X-Migration-Secret; hapus setelah migrasi dijalankan.
func migrateIndexHandler(pool *pgxpool.Pool) http.HandlerFunc {
	const dropIndex = `DROP INDEX IF EXISTS uq_active_slot_per_field`
	const createIndex = `
		CREATE UNIQUE INDEX IF NOT EXISTS uq_active_slot_per_field
		    ON bookings (field_id, booking_date, start_hour)
		    WHERE status IN ('pending_payment','held','confirmed','paid_full')`
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		secret := os.Getenv("MIGRATION_SECRET")
		if secret == "" || r.Header.Get("X-Migration-Secret") != secret {
			http.NotFound(w, r)
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			errJSON(w, 500, "migrasi gagal")
			return
		}
		defer tx.Rollback(r.Context())
		if _, err := tx.Exec(r.Context(), dropIndex); err != nil {
			errJSON(w, 500, "drop index gagal")
			return
		}
		if _, err := tx.Exec(r.Context(), createIndex); err != nil {
			errJSON(w, 500, "create index gagal")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			errJSON(w, 500, "commit migrasi gagal")
			return
		}
		var def string
		_ = pool.QueryRow(r.Context(),
			`SELECT indexdef FROM pg_indexes WHERE indexname='uq_active_slot_per_field'`).Scan(&def)
		writeJSON(w, 200, map[string]string{"ok": "true", "index": def})
	}
}
