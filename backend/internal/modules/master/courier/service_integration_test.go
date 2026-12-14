package courier

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func courierTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL / DATABASE_URL wajib di-set untuk integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("gagal konek database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database tidak tersedia: %v", err)
	}
	return pool
}

func strPtr(value string) *string { return &value }

// TestCourierInternalValidation memastikan armada internal wajib memiliki nama
// pengemudi dan nomor polisi, sedangkan ekspedisi eksternal tidak boleh
// menyimpan atribut armada.
func TestCourierInternalValidation(t *testing.T) {
	pool := courierTestPool(t)
	svc := NewService(NewRepository(pool))
	ctx := context.Background()
	stamp := time.Now().Format("20060102150405")

	invalid := CreateCourierRequest{
		Code:        "CR-VAL-" + stamp,
		Name:        "Armada Validasi",
		CourierType: "INTERNAL",
		IsActive:    true,
	}
	if _, err := svc.Create(ctx, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("armada internal tanpa pengemudi harus ditolak, dapat: %v", err)
	}

	externalPayload := CreateCourierRequest{
		Code:               "CR-EXT-" + stamp,
		Name:               "Ekspedisi Uji",
		CourierType:        "EXTERNAL",
		DriverName:         strPtr("Tidak Boleh"),
		VehiclePlateNumber: strPtr("B 0000 XX"),
		IsActive:           true,
	}
	created, err := svc.Create(ctx, externalPayload)
	if err != nil {
		t.Fatalf("buat ekspedisi eksternal: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM master.couriers WHERE id = $1`, created.ID) })
	if created.DriverName != nil || created.VehiclePlateNumber != nil {
		t.Fatalf("ekspedisi eksternal tidak boleh menyimpan armada: %+v", created)
	}
	if created.OutletName != nil {
		t.Fatalf("outlet tidak diisi tetapi nama outlet terisi: %v", created.OutletName)
	}
}
