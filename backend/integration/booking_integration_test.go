package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/raymond/bookingdp/backend/internal/booking"
	"github.com/raymond/bookingdp/backend/internal/timewall"
)

var (
	schemaSeq atomic.Int64
	kodeSeq   atomic.Int64
)

type testEnv struct {
	ctx   context.Context
	pool  *pgxpool.Pool
	admin *pgxpool.Pool
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak diisi; test integrasi dilewati")
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("buka admin pool: %v", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Fatalf("ping database test: %v", err)
	}

	schema := fmt.Sprintf("bookingdp_test_%d_%d", time.Now().UnixNano(), schemaSeq.Add(1))
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("buat schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("buka pool test: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, file := range []string{"../migrations/0001_init.sql", "../migrations/0002_needs_admin_not_blocking.sql"} {
		migrasi, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("baca migrasi %s: %v", file, err)
		}
		if _, err := pool.Exec(ctx, string(migrasi)); err != nil {
			t.Fatalf("jalankan migrasi %s: %v", file, err)
		}
	}

	return &testEnv{ctx: ctx, pool: pool, admin: admin}
}

func (e *testEnv) buatField(t *testing.T, nama string, hargaWeekday int64) string {
	t.Helper()
	var id string
	if err := e.pool.QueryRow(e.ctx,
		`INSERT INTO fields(name) VALUES($1) RETURNING id::text`, nama).Scan(&id); err != nil {
		t.Fatalf("insert field: %v", err)
	}
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO field_rates(field_id, day_type, start_hour, end_hour, price)
		VALUES ($1::uuid, 'weekday', 8, 16, $2)`, id, hargaWeekday); err != nil {
		t.Fatalf("insert rate: %v", err)
	}
	return id
}

func (e *testEnv) insertBooking(t *testing.T, fieldID, tanggal string, jam int, status string, hold *time.Time) string {
	t.Helper()
	kode := fmt.Sprintf("BK-T%06d", kodeSeq.Add(1))
	var holdParam any
	if hold != nil {
		holdParam = *hold
	}
	if _, err := e.pool.Exec(e.ctx, `
		INSERT INTO bookings
			(code, field_id, booking_date, start_hour, customer_name, customer_wa,
			 price_total, dp_percent, dp_amount, status, hold_expires_at)
		VALUES ($1,$2::uuid,$3,$4,'Pelanggan Tes','081200000000',50000,30,15000,$5,$6)`,
		kode, fieldID, tanggal, jam, status, holdParam); err != nil {
		t.Fatalf("insert booking %s: %v", status, err)
	}
	return kode
}

func tanggalHariKerjaDepan() string {
	d := timewall.NowWIB()
	for i := 0; i < 7; i++ {
		d = d.AddDate(0, 0, 1)
		if !timewall.IsWeekend(d) {
			return timewall.DateWIB(d)
		}
	}
	panic("tidak menemukan hari kerja")
}

func TestCreateBookingHappyPath(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	tanggal := tanggalHariKerjaDepan()

	b, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggal, StartHour: 9,
		CustomerName: "Budi", CustomerWA: "08123456789",
	}, 30)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !strings.HasPrefix(b.Code, "BK-") || len(b.Code) != len("BK-XXXXXX") {
		t.Fatalf("kode = %q", b.Code)
	}
	if b.Status != booking.StatusHeld {
		t.Fatalf("status = %q", b.Status)
	}
	if b.PriceTotal != 70000 || b.DpPercent != 30 || b.DpAmount != 21000 {
		t.Fatalf("harga/DP = %d/%d/%d", b.PriceTotal, b.DpPercent, b.DpAmount)
	}
	if b.SisaTagihan() != 49000 {
		t.Fatalf("sisa = %d", b.SisaTagihan())
	}
	if b.EndHour != 10 {
		t.Fatalf("end_hour = %d", b.EndHour)
	}
	if b.HoldExpiresAt == nil {
		t.Fatal("hold_expires_at nil")
	}
	sisa := time.Until(*b.HoldExpiresAt)
	if sisa < 14*time.Minute || sisa > 16*time.Minute {
		t.Fatalf("sisa hold = %v", sisa)
	}

	got, err := svc.GetByCode(env.ctx, b.Code)
	if err != nil || got == nil {
		t.Fatalf("GetByCode: %v %v", got, err)
	}
	if got.BookingDate != tanggal || got.StartHour != 9 || got.PriceTotal != 70000 {
		t.Fatalf("booking tersimpan = %+v", got)
	}
}

func TestCreateSlotTaken(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	tanggal := tanggalHariKerjaDepan()
	req := booking.SlotReq{FieldID: fieldID, Date: tanggal, StartHour: 9, CustomerName: "Budi", CustomerWA: "0812"}

	if _, err := svc.Create(env.ctx, req, 30); err != nil {
		t.Fatal(err)
	}
	req.CustomerName = "Ani"
	if _, err := svc.Create(env.ctx, req, 30); !errors.Is(err, booking.ErrSlotTaken) {
		t.Fatalf("error = %v, harap ErrSlotTaken", err)
	}
}

func TestCreateConcurrentSatuMenang(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	tanggal := tanggalHariKerjaDepan()

	const n = 5
	mulai := make(chan struct{})
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-mulai
			_, err := svc.Create(env.ctx, booking.SlotReq{
				FieldID: fieldID, Date: tanggal, StartHour: 9,
				CustomerName: fmt.Sprintf("Pelanggan %d", i), CustomerWA: "0812",
			}, 30)
			errs <- err
		}(i)
	}
	close(mulai)
	wg.Wait()
	close(errs)

	sukses, taken := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			sukses++
		case errors.Is(err, booking.ErrSlotTaken):
			taken++
		default:
			t.Fatalf("error tak terduga: %v", err)
		}
	}
	if sukses != 1 || taken != n-1 {
		t.Fatalf("sukses=%d taken=%d, harap 1/%d", sukses, taken, n-1)
	}

	var aktif int
	if err := env.pool.QueryRow(env.ctx, `
		SELECT COUNT(*) FROM bookings
		WHERE field_id=$1::uuid AND booking_date=$2 AND start_hour=9
		  AND status IN ('pending_payment','held','confirmed','paid_full')`,
		fieldID, tanggal).Scan(&aktif); err != nil {
		t.Fatal(err)
	}
	if aktif != 1 {
		t.Fatalf("booking aktif = %d, harap 1", aktif)
	}
}

func TestCreateFieldNonaktif(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	if _, err := env.pool.Exec(env.ctx, `UPDATE fields SET is_active=FALSE WHERE id=$1::uuid`, fieldID); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggalHariKerjaDepan(), StartHour: 9,
		CustomerName: "Budi", CustomerWA: "0812",
	}, 30)
	if !errors.Is(err, booking.ErrSlotGone) {
		t.Fatalf("error = %v, harap ErrSlotGone", err)
	}
}

func TestSlotsMemetakanStatus(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO field_rates(field_id, day_type, start_hour, end_hour, price)
		VALUES ($1::uuid, 'weekday', 12, 16, 80000)`, fieldID); err != nil {
		t.Fatal(err)
	}
	tanggal := tanggalHariKerjaDepan()
	hold := time.Now().Add(10 * time.Minute)
	env.insertBooking(t, fieldID, tanggal, 8, booking.StatusHeld, &hold)
	env.insertBooking(t, fieldID, tanggal, 9, booking.StatusConfirmed, nil)
	env.insertBooking(t, fieldID, tanggal, 10, booking.StatusNeedsAdmin, nil)
	env.insertBooking(t, fieldID, tanggal, 11, booking.StatusCancelled, nil)
	env.insertBooking(t, fieldID, tanggal, 12, booking.StatusExpired, nil)

	slots, err := svc.Slots(env.ctx, fieldID, tanggal)
	if err != nil {
		t.Fatalf("Slots: %v", err)
	}
	if len(slots) != 8 {
		t.Fatalf("jumlah slot = %d, harap 8 (jam 8..15)", len(slots))
	}
	want := map[int]booking.SlotStatus{
		8: booking.SlotDitahan, 9: booking.SlotTerisi, 10: booking.SlotTersedia,
		11: booking.SlotTersedia, 12: booking.SlotTersedia,
	}
	for _, sl := range slots {
		if w, ok := want[sl.Hour]; ok && sl.Status != w {
			t.Errorf("slot jam %d status = %s, harap %s", sl.Hour, sl.Status, w)
		}
	}
	if slots[0].Hour != 8 || slots[0].Price != 50000 {
		t.Errorf("slot pertama = %+v", slots[0])
	}
	for _, sl := range slots {
		if sl.Hour == 12 && sl.Price != 80000 {
			t.Errorf("harga jam 12 = %d, harap 80000", sl.Price)
		}
	}
}

func TestSlotsExpireOnRead(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	tanggal := tanggalHariKerjaDepan()
	lewat := time.Now().Add(-time.Minute)
	kode := env.insertBooking(t, fieldID, tanggal, 8, booking.StatusHeld, &lewat)

	slots, err := svc.Slots(env.ctx, fieldID, tanggal)
	if err != nil {
		t.Fatalf("Slots: %v", err)
	}
	if slots[0].Status != booking.SlotTersedia {
		t.Fatalf("slot jam 8 = %s, harap tersedia", slots[0].Status)
	}
	var status string
	if err := env.pool.QueryRow(env.ctx, `SELECT status FROM bookings WHERE code=$1`, kode).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != booking.StatusExpired {
		t.Fatalf("status DB = %q, harap expired", status)
	}
}

func TestExpireHeldMelepasHeldDanPending(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	tanggal := tanggalHariKerjaDepan()
	lewat := time.Now().Add(-time.Minute)
	nanti := time.Now().Add(10 * time.Minute)
	kodeLewat := env.insertBooking(t, fieldID, tanggal, 8, booking.StatusHeld, &lewat)
	kodeNanti := env.insertBooking(t, fieldID, tanggal, 9, booking.StatusHeld, &nanti)
	kodePending := env.insertBooking(t, fieldID, tanggal, 10, booking.StatusPendingPayment, &lewat)

	n, err := svc.ExpireHeld(env.ctx)
	if err != nil {
		t.Fatalf("ExpireHeld: %v", err)
	}
	if n != 2 {
		t.Fatalf("dilepas = %d, harap 2", n)
	}
	cek := map[string]string{kodeLewat: booking.StatusExpired, kodeNanti: booking.StatusHeld, kodePending: booking.StatusExpired}
	for kode, want := range cek {
		var got string
		if err := env.pool.QueryRow(env.ctx, `SELECT status FROM bookings WHERE code=$1`, kode).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("status %s = %q, harap %q", kode, got, want)
		}
	}
}

func TestCreateMelepasSlotKedaluwarsa(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	tanggal := tanggalHariKerjaDepan()
	lewat := time.Now().Add(-time.Minute)
	env.insertBooking(t, fieldID, tanggal, 9, booking.StatusHeld, &lewat)

	if _, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggal, StartHour: 9, CustomerName: "Budi", CustomerWA: "0812",
	}, 30); err != nil {
		t.Fatalf("Create harus melepas hold kedaluwarsa: %v", err)
	}
}

func TestHargaOverlapKonsisten(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO field_rates(field_id, day_type, start_hour, end_hour, price)
		VALUES ($1::uuid, 'weekday', 10, 16, 80000)`, fieldID); err != nil {
		t.Fatal(err)
	}
	tanggal := tanggalHariKerjaDepan()
	slots, err := svc.Slots(env.ctx, fieldID, tanggal)
	if err != nil {
		t.Fatal(err)
	}
	var hargaSlot int64
	for _, sl := range slots {
		if sl.Hour == 11 {
			hargaSlot = sl.Price
		}
	}
	if hargaSlot != 50000 {
		t.Fatalf("harga slot = %d, harap 50000", hargaSlot)
	}
	b, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggal, StartHour: 11, CustomerName: "Budi", CustomerWA: "0812",
	}, 30)
	if err != nil {
		t.Fatal(err)
	}
	if b.PriceTotal != hargaSlot {
		t.Fatalf("harga tagihan = %d, slot = %d", b.PriceTotal, hargaSlot)
	}
}

func tanggalHariKerjaLampau() string {
	d := timewall.NowWIB()
	for i := 0; i < 7; i++ {
		d = d.AddDate(0, 0, -1)
		if !timewall.IsWeekend(d) {
			return timewall.DateWIB(d)
		}
	}
	panic("tidak menemukan hari kerja lampau")
}

func TestCreateManualDPNolDanTanggalLampau(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 50000)
	lampau := tanggalHariKerjaLampau()
	b, err := svc.CreateManual(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: lampau, StartHour: 9, CustomerName: "Budi", CustomerWA: "0812",
	})
	if err != nil {
		t.Fatalf("CreateManual: %v", err)
	}
	if b.DpPercent != 0 || b.DpAmount != 0 {
		t.Fatalf("DP manual = %d/%d, harap 0/0", b.DpPercent, b.DpAmount)
	}
	if b.BookingDate != lampau {
		t.Fatalf("tanggal = %s, harap %s", b.BookingDate, lampau)
	}
}

func TestRecordPaymentIdempoten(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	b, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggalHariKerjaDepan(), StartHour: 9,
		CustomerName: "Budi", CustomerWA: "0812",
	}, 30)
	if err != nil {
		t.Fatal(err)
	}
	p := booking.Payment{
		BookingID: b.ID, OrderID: "BK-ORD-1", GrossAmount: b.DpAmount,
		PaymentType: "qris", TransactionStatus: "settlement", RawPayload: []byte(`{"ok":true}`),
	}
	baru, err := svc.RecordPayment(env.ctx, p)
	if err != nil || !baru {
		t.Fatalf("RecordPayment pertama = %v, %v", baru, err)
	}
	baru, err = svc.RecordPayment(env.ctx, p)
	if err != nil || baru {
		t.Fatalf("RecordPayment kedua = %v, %v; harap false,nil", baru, err)
	}
	var jumlah int
	if err := env.pool.QueryRow(env.ctx, `SELECT COUNT(*) FROM payments WHERE order_id=$1`, p.OrderID).Scan(&jumlah); err != nil {
		t.Fatal(err)
	}
	if jumlah != 1 {
		t.Fatalf("jumlah payment = %d, harap 1", jumlah)
	}
}

func TestConfirmPaymentDanLatePayment(t *testing.T) {
	env := newTestEnv(t)
	svc := booking.NewService(env.pool)
	fieldID := env.buatField(t, "Lapangan A", 70000)
	tanggal := tanggalHariKerjaDepan()

	b1, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggal, StartHour: 9, CustomerName: "Budi", CustomerWA: "0812",
	}, 30)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmPayment(env.ctx, b1.Code, booking.StatusConfirmed); err != nil {
		t.Fatalf("ConfirmPayment: %v", err)
	}
	if err := svc.ConfirmPayment(env.ctx, b1.Code, booking.StatusConfirmed); !errors.Is(err, booking.ErrSlotGone) {
		t.Fatalf("ConfirmPayment kedua = %v, harap ErrSlotGone", err)
	}

	b2, err := svc.Create(env.ctx, booking.SlotReq{
		FieldID: fieldID, Date: tanggal, StartHour: 10, CustomerName: "Ani", CustomerWA: "0813",
	}, 30)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetStatus(env.ctx, b2.Code, booking.StatusExpired); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmPayment(env.ctx, b2.Code, booking.StatusConfirmed); !errors.Is(err, booking.ErrSlotGone) {
		t.Fatalf("ConfirmPayment booking expired = %v, harap ErrSlotGone", err)
	}
	if err := svc.SetStatus(env.ctx, b2.Code, booking.StatusNeedsAdmin); err != nil {
		t.Fatalf("SetStatus needs_admin_check: %v", err)
	}
	got, err := svc.GetByCode(env.ctx, b2.Code)
	if err != nil || got == nil || got.Status != booking.StatusNeedsAdmin {
		t.Fatalf("status akhir = %+v, err=%v", got, err)
	}
}
