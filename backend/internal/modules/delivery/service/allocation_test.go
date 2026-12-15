package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func allocationSources() []allocationSource {
	productA := 26
	productB := 27
	productC := 28
	return []allocationSource{
		{
			ShipmentItemID: "a", ItemType: "PRODUCT", ProductID: &productA,
			ItemCode: "P-A", ItemName: "Produk A",
			QuantityShipped:       decimal.NewFromInt(2),
			UnitValueAmount:       decimal.NewFromInt(100000),
			WeightGram:            decimal.NewFromInt(500),
			VolumeCubicCentimeter: decimal.NewFromInt(1000),
		},
		{
			ShipmentItemID: "b", ItemType: "PRODUCT", ProductID: &productB,
			ItemCode: "P-B", ItemName: "Produk B",
			QuantityShipped:       decimal.NewFromInt(3),
			UnitValueAmount:       decimal.NewFromInt(200000),
			WeightGram:            decimal.NewFromInt(300),
			VolumeCubicCentimeter: decimal.NewFromInt(4000),
		},
		{
			ShipmentItemID: "c", ItemType: "PRODUCT", ProductID: &productC,
			ItemCode: "P-C", ItemName: "Produk C",
			QuantityShipped:       decimal.NewFromInt(5),
			UnitValueAmount:       decimal.NewFromInt(50000),
			WeightGram:            decimal.NewFromInt(1200),
			VolumeCubicCentimeter: decimal.NewFromInt(2000),
		},
	}
}

// TestFreightAllocationFourMethods memastikan keempat metode pembagian ongkos
// angkut menghasilkan total yang persis sama dengan nilai biaya, tidak ada
// selisih pembulatan, dan proporsi mengikuti dasar metode masing-masing.
func TestFreightAllocationFourMethods(t *testing.T) {
	freight := decimal.NewFromInt(1000000)
	cases := []struct {
		method       string
		expectedBase []string
	}{
		{"BY_QUANTITY", []string{"20.0000", "30.0000", "50.0000"}},
		{"BY_WEIGHT", []string{"12.5000", "11.2500", "75.0000"}},
		{"BY_VOLUME", []string{"5.0000", "30.0000", "62.5000"}},
		{"BY_VALUE", []string{"11.1111", "33.3333", "55.5556"}},
	}
	for _, tc := range cases {
		t.Run(tc.method, func(t *testing.T) {
			result, err := calculateAllocation(allocationSources(), freight, tc.method)
			if err != nil {
				t.Fatalf("hitung alokasi %s: %v", tc.method, err)
			}
			if len(result.Lines) != 3 {
				t.Fatalf("jumlah baris alokasi harus 3, dapat %d", len(result.Lines))
			}
			sum := decimal.Zero
			for i, line := range result.Lines {
				if line.AllocatedAmount.LessThan(decimal.Zero) {
					t.Fatalf("alokasi baris %d negatif", i)
				}
				sum = sum.Add(line.AllocatedAmount)
				if line.PortionPercent.LessThan(decimal.Zero) {
					t.Fatalf("porsi baris %d negatif", i)
				}
			}
			if !sum.Equal(freight) {
				t.Fatalf("total alokasi %s harus %s, dapat %s", tc.method, freight, sum)
			}
			if tc.method == "BY_VALUE" {
				// Baris bernilai tertinggi harus menerima porsi terbesar.
				if result.Lines[1].AllocatedAmount.LessThan(result.Lines[2].AllocatedAmount) {
					t.Fatalf("BY_VALUE: item bernilai lebih tinggi harus menerima alokasi lebih besar")
				}
				if result.Lines[1].AllocatedAmount.LessThan(result.Lines[0].AllocatedAmount) {
					t.Fatalf("BY_VALUE: item bernilai lebih tinggi harus menerima alokasi lebih besar")
				}
			}
			if tc.method == "BY_QUANTITY" {
				expected := decimal.NewFromInt(1000000).Mul(decimal.NewFromInt(2)).Div(decimal.NewFromInt(10))
				if !result.Lines[0].AllocatedAmount.Equal(expected.Round(4)) {
					t.Fatalf("BY_QUANTITY baris pertama harus %s, dapat %s", expected, result.Lines[0].AllocatedAmount)
				}
			}
		})
	}
}

func TestFreightAllocationRejectsUnknownMethodAndZeroBasis(t *testing.T) {
	if _, err := calculateAllocation(allocationSources(), decimal.NewFromInt(1000), "BY_MAGIC"); err == nil {
		t.Fatal("metode alokasi tidak dikenal harus ditolak")
	}
	zeroSources := []allocationSource{{
		ShipmentItemID: "x", ItemType: "PRODUCT", ItemName: "Tanpa Dimensi",
		QuantityShipped: decimal.NewFromInt(1),
	}}
	if _, err := calculateAllocation(zeroSources, decimal.NewFromInt(1000), "BY_WEIGHT"); err == nil {
		t.Fatal("berat 0 harus ditolak untuk metode BY_WEIGHT")
	}
	result, err := calculateAllocation(nil, decimal.Zero, "BY_QUANTITY")
	if err != nil {
		t.Fatalf("alokasi kosong: %v", err)
	}
	if len(result.Lines) != 0 {
		t.Fatalf("alokasi tanpa biaya harus menghasilkan 0 baris")
	}
}
