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
		QuantityGood:        decimal.NewFromInt(4),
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
	if !row.QuantityRemaining.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("kapasitas alokasi harus 6 (5 sisa + 1 defisit), dapat %s", row.QuantityRemaining)
	}
	if !row.QuantityDeficit.Equal(decimal.NewFromInt(1)) || row.ProcurementStage != "DEFISIT_TRANSIT" {
		t.Fatalf("defisit transit harus 1, dapat %s/%s", row.QuantityDeficit, row.ProcurementStage)
	}
}

func TestFillTriageDerivedFieldsNeverNegative(t *testing.T) {
	row := TriageLineRow{
		QuantityRequested:   decimal.NewFromInt(3),
		QuantityTransferred: decimal.NewFromInt(5),
		QuantityGood:        decimal.NewFromInt(4),
	}
	fillTriageDerivedFields(&row)
	if row.BelumDiproses.IsNegative() || row.SisaKebutuhan.IsNegative() {
		t.Fatalf("nilai turunan tidak boleh negatif: belum=%s sisa=%s", row.BelumDiproses, row.SisaKebutuhan)
	}
	if !row.BelumDiproses.IsZero() || !row.SisaKebutuhan.IsZero() || !row.QuantityRemaining.IsZero() {
		t.Fatalf("kelebihan alokasi/terima harus di-clamp ke 0, dapat belum=%s sisa=%s kapasitas=%s", row.BelumDiproses, row.SisaKebutuhan, row.QuantityRemaining)
	}
}

func TestFillTriageDerivedFieldsPRSplitAndFulfilledStage(t *testing.T) {
	row := TriageLineRow{
		QuantityRequested:      decimal.NewFromInt(10),
		QuantityPurchased:      decimal.NewFromInt(10),
		PurchaseRequestNumbers: []string{"PR-1"},
	}
	fillTriageDerivedFields(&row)
	if !row.QuantityProcessed.Equal(decimal.NewFromInt(10)) || !row.BelumDiproses.IsZero() {
		t.Fatalf("PR penuh harus diproses 10 dan belum 0, dapat %s/%s", row.QuantityProcessed, row.BelumDiproses)
	}
	if !row.SisaKebutuhan.Equal(decimal.NewFromInt(10)) || !row.QuantityRemaining.IsZero() {
		t.Fatalf("barang belum diterima: sisa 10 dan kapasitas 0, dapat %s/%s", row.SisaKebutuhan, row.QuantityRemaining)
	}
	if row.ProcurementStage != "PR_DIAJUKAN" {
		t.Fatalf("tahap pengadaan harus PR_DIAJUKAN, dapat %s", row.ProcurementStage)
	}

	row.QuantityGood = decimal.NewFromInt(10)
	row.GoodsReceiptNumbers = []string{"GRN-1"}
	row.VendorBillNumbers = []string{"BILL-1"}
	fillTriageDerivedFields(&row)
	if !row.SisaKebutuhan.IsZero() || !row.QuantityDeficit.IsZero() || row.ProcurementStage != "SELESAI" {
		t.Fatalf("GRN penuh harus selesai tanpa defisit, dapat sisa=%s defisit=%s tahap=%s", row.SisaKebutuhan, row.QuantityDeficit, row.ProcurementStage)
	}
}
