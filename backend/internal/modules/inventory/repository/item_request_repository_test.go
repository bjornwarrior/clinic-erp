package repository

import (
	"testing"

	"github.com/shopspring/decimal"
)

// TestFillTriageDerivedFieldsRealShortage protects the Triage Item Request
// math for 10 requested, 5 processed via transfer, 4 delivered good, and 1
// damaged in transit: 5 not processed and 6 real remaining need (5 pending + 1
// transit deficit).
func TestFillTriageDerivedFieldsRealShortage(t *testing.T) {
	row := TriageLineRow{
		QuantityRequested:   decimal.NewFromInt(10),
		QuantityTransferred: decimal.NewFromInt(5),
		QuantityDelivered:   decimal.NewFromInt(4),
		QuantityDamaged:     decimal.NewFromInt(1),
	}
	fillTriageDerivedFields(&row)
	if !row.QuantityProcessed.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("Diproses harus 5, dapat %s", row.QuantityProcessed)
	}
	if !row.BelumDiproses.Equal(decimal.NewFromInt(5)) || !row.QuantityUnprocessed.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("Belum Diproses harus 5, dapat %s/%s", row.BelumDiproses, row.QuantityUnprocessed)
	}
	if !row.QuantityGood.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("Diterima Baik harus 4, dapat %s", row.QuantityGood)
	}
	if !row.SisaKebutuhan.Equal(decimal.NewFromInt(6)) || !row.QuantityRemainingReal.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("Sisa Kebutuhan Riil harus 6, dapat %s/%s", row.SisaKebutuhan, row.QuantityRemainingReal)
	}
	if !row.QuantityDamaged.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("Rusak Transit harus 1, dapat %s", row.QuantityDamaged)
	}
}

func TestFillTriageDerivedFieldsNeverNegative(t *testing.T) {
	row := TriageLineRow{
		QuantityRequested:   decimal.NewFromInt(3),
		QuantityTransferred: decimal.NewFromInt(5),
		QuantityDelivered:   decimal.NewFromInt(4),
	}
	fillTriageDerivedFields(&row)
	if row.BelumDiproses.IsNegative() || row.SisaKebutuhan.IsNegative() {
		t.Fatalf("nilai turunan tidak boleh negatif: belum=%s sisa=%s", row.BelumDiproses, row.SisaKebutuhan)
	}
	if !row.BelumDiproses.IsZero() || !row.SisaKebutuhan.IsZero() {
		t.Fatalf("kelebihan alokasi/terima harus di-clamp ke 0, dapat belum=%s sisa=%s", row.BelumDiproses, row.SisaKebutuhan)
	}
}
