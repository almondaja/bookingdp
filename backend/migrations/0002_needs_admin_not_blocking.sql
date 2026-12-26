-- needs_admin_check adalah penanda untuk admin, bukan pengunci slot.
-- Pembayaran telat tidak boleh bentrok dengan slot yang sudah direbut ulang.
DROP INDEX IF EXISTS uq_active_slot_per_field;
CREATE UNIQUE INDEX IF NOT EXISTS uq_active_slot_per_field
    ON bookings (field_id, booking_date, start_hour)
    WHERE status IN ('pending_payment','held','confirmed','paid_full');
