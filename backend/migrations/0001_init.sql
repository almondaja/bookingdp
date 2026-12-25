-- BookingDP migrasi awal (jalankan dengan: psql -f 0001_init.sql)
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS fields (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL UNIQUE,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS field_rates (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    field_id   UUID NOT NULL REFERENCES fields(id) ON DELETE CASCADE,
    day_type   TEXT NOT NULL CHECK (day_type IN ('weekday','weekend')),
    start_hour INT  NOT NULL CHECK (start_hour BETWEEN 0 AND 23),
    end_hour   INT  NOT NULL CHECK (end_hour BETWEEN 1 AND 24),
    price      BIGINT NOT NULL CHECK (price >= 0),
    UNIQUE (field_id, day_type, start_hour)
);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS bookings (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code              TEXT NOT NULL UNIQUE,
    field_id          UUID NOT NULL REFERENCES fields(id),
    booking_date      DATE NOT NULL,
    start_hour        INT  NOT NULL,
    customer_name     TEXT NOT NULL,
    customer_wa       TEXT NOT NULL,
    price_total       BIGINT NOT NULL,
    dp_percent        INT  NOT NULL,
    dp_amount         BIGINT NOT NULL,
    status            TEXT NOT NULL DEFAULT 'pending_payment'
                      CHECK (status IN ('pending_payment','held','confirmed',
                                        'paid_full','cancelled','expired','needs_admin_check')),
    hold_expires_at   TIMESTAMPTZ,
    snap_token        TEXT,
    midtrans_order_id TEXT UNIQUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ANTI BOOKING GANDA (level database):
-- satu slot aktif per lapangan per tanggal per jam
CREATE UNIQUE INDEX IF NOT EXISTS uq_active_slot_per_field
    ON bookings (field_id, booking_date, start_hour)
    WHERE status IN ('pending_payment','held','confirmed','paid_full','needs_admin_check');

-- field_rates perlu cascade saat field dihapus ulang (idempoten)
ALTER TABLE fields DROP CONSTRAINT IF EXISTS fields_name_key;
ALTER TABLE fields ADD CONSTRAINT fields_name_key UNIQUE (name);

CREATE TABLE IF NOT EXISTS payments (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id         UUID NOT NULL REFERENCES bookings(id),
    order_id           TEXT NOT NULL UNIQUE,
    gross_amount       BIGINT NOT NULL,
    payment_type       TEXT,
    transaction_status TEXT NOT NULL,
    raw_payload        JSONB NOT NULL,
    received_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_payments_booking ON payments(booking_id);

CREATE TABLE IF NOT EXISTS admin_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
