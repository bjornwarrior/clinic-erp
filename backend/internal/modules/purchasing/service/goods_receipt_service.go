package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

var validAllocationMethods = map[string]bool{
	"BY_VOLUME": true, "BY_WEIGHT": true, "BY_QUANTITY": true, "BY_VALUE": true,
}
var validPaidBy = map[string]bool{"BUYER": true, "SUPPLIER": true, "SHARED": true}

func (s *Service) ListGoodsReceipts(ctx context.Context, f domain.GoodsReceiptFilter, outletScope *int) (*PageResult[domain.GoodsReceiptRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListGoodsReceipts(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.GoodsReceiptRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetGoodsReceipt(ctx context.Context, id string) (*domain.GoodsReceiptRow, error) {
	return s.repo.GetGoodsReceipt(ctx, s.repo.DB(), id)
}

func (s *Service) validateGoodsReceiptHeader(input *domain.GoodsReceiptInput) error {
	input.ShippingCostPaidBy = strings.ToUpper(strings.TrimSpace(input.ShippingCostPaidBy))
	input.CostAllocationMethod = strings.ToUpper(strings.TrimSpace(input.CostAllocationMethod))
	if input.ShippingCostPaidBy == "" {
		input.ShippingCostPaidBy = "BUYER"
	}
	if input.CostAllocationMethod == "" {
		input.CostAllocationMethod = "BY_VALUE"
	}
	if !validPaidBy[input.ShippingCostPaidBy] {
		return fmt.Errorf("%w: pihak penanggung ongkos kirim tidak dikenal", ErrInvalidInput)
	}
	if !validAllocationMethods[input.CostAllocationMethod] {
		return fmt.Errorf("%w: metode pembagian biaya tidak dikenal", ErrInvalidInput)
	}
	if input.ShippingCost.LessThan(decimal.Zero) {
		return fmt.Errorf("%w: ongkos kirim tidak boleh negatif", ErrInvalidInput)
	}
	if input.DestinationOutletID <= 0 || input.ReceiverCompanyID <= 0 {
		return fmt.Errorf("%w: cabang penerima dan PT penerima wajib dipilih", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return fmt.Errorf("%w: penerimaan minimal memiliki satu item", ErrInvalidInput)
	}
	return nil
}

func (s *Service) CreateGoodsReceipt(ctx context.Context, input domain.GoodsReceiptInput, actorID string, outletScope *int) (string, error) {
	if err := s.validateGoodsReceiptHeader(&input); err != nil {
		return "", err
	}
	if outletScope != nil {
		input.DestinationOutletID = *outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	order, err := s.repo.GetPurchaseOrder(ctx, tx, input.PurchaseOrderID)
	if err != nil {
		return "", err
	}
	if order.Status != "APPROVED" && order.Status != "PARTIALLY_RECEIVED" {
		return "", fmt.Errorf("%w: penerimaan hanya untuk PO Disetujui atau Diterima Sebagian", ErrInvalidState)
	}
	if outletScope != nil && order.DestinationOutletID != *outletScope {
		return "", ErrNotFound
	}
	if input.ShipmentID == nil || strings.TrimSpace(*input.ShipmentID) == "" {
		input.ShipmentID = order.ShipmentID
	} else {
		trimmed := strings.TrimSpace(*input.ShipmentID)
		input.ShipmentID = &trimmed
	}
	if input.ShipmentID != nil && *input.ShipmentID != "" {
		if existing, err := s.repo.ActiveGoodsReceiptForShipment(ctx, tx, *input.ShipmentID); err != nil {
			return "", err
		} else if existing != "" {
			return "", fmt.Errorf("%w: pengiriman ini sudah memiliki penerimaan barang aktif (%s)", ErrInvalidState, existing)
		}
	} else {
		input.ShipmentID = nil
	}
	// Anti-dobel ongkos kirim: bila modul delivery sudah mencatat freight cost
	// aktif pada PO ini, GRN wajib mengirim shipping_cost = 0 agar HPP tidak terbebani ganda.
	if hasDeliveryFreight, deliveryFreightTotal, shipmentNumbers, err := s.repo.CheckPurchaseOrderDeliveryFreight(ctx, tx, order.ID); err != nil {
		return "", err
	} else if hasDeliveryFreight && input.ShippingCost.GreaterThan(decimal.Zero) {
		return "", fmt.Errorf(
			"%w: ongkos kirim sudah tercatat pada modul pengiriman (%s sebesar Rp %s). Kosongkan ongkos kirim pada GRN agar HPP tidak terbebani ganda",
			ErrInvalidInput,
			strings.Join(shipmentNumbers, ", "),
			deliveryFreightTotal.StringFixed(0),
		)
	}
	orderItems := make(map[string]domain.PurchaseOrderItemRow, len(order.Items))
	for _, item := range order.Items {
		orderItems[item.ID] = item
	}
	seen := map[string]bool{}
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		ref, ok := orderItems[item.PurchaseOrderItemID]
		if !ok {
			return "", fmt.Errorf("%w: item penerimaan tidak berasal dari PO ini", ErrInvalidInput)
		}
		if seen[item.PurchaseOrderItemID] {
			return "", fmt.Errorf("%w: satu item PO hanya boleh diterima sekali per dokumen", ErrInvalidInput)
		}
		seen[item.PurchaseOrderItemID] = true
		if !sameItemRef(item.ItemType, item.ProductID, item.IngredientID, ref.ItemType, ref.ProductID, ref.IngredientID) ||
			item.UnitID != ref.UnitID {
			return "", fmt.Errorf("%w: referensi item/satuan penerimaan tidak sesuai PO", ErrInvalidInput)
		}
		if item.ItemType == "DEVICE" {
			if err := normalizeGoodsReceiptDeviceInput(item, ref); err != nil {
				return "", err
			}
			if _, err := validateDeviceUnits(domain.GoodsReceiptItemRow{
				ItemName:         ref.ItemName,
				ItemCode:         ref.ItemCode,
				QuantityAccepted: item.QuantityAccepted,
				DeviceUnits:      item.DeviceUnits,
			}); err != nil {
				return "", err
			}
		} else {
			item.DeviceUnits = nil
		}
		if item.QuantityReceived.LessThan(decimal.Zero) || item.QuantityAccepted.LessThan(decimal.Zero) || item.QuantityRejected.LessThan(decimal.Zero) {
			return "", fmt.Errorf("%w: kuantitas penerimaan tidak boleh negatif", ErrInvalidInput)
		}
		if !item.QuantityAccepted.Add(item.QuantityRejected).Equal(item.QuantityReceived) {
			return "", fmt.Errorf("%w: kuantitas lolos + ditolak harus sama dengan kuantitas diterima", ErrInvalidInput)
		}
		if item.QuantityReceived.GreaterThan(ref.RemainingQuantity) {
			return "", fmt.Errorf("%w: kuantitas diterima melebihi sisa pesanan %s (sisa %s)", ErrInvalidState, ref.ItemName, ref.RemainingQuantity.StringFixed(4))
		}
		if item.QuantityRejected.GreaterThan(decimal.Zero) && (item.RejectionReason == nil || strings.TrimSpace(*item.RejectionReason) == "") {
			return "", fmt.Errorf("%w: alasan penolakan wajib diisi bila ada barang ditolak", ErrInvalidInput)
		}
		if item.ExpiryDate != nil && strings.TrimSpace(*item.ExpiryDate) == "" {
			item.ExpiryDate = nil
		}
	}

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.goods_receipts", "goods_receipt_number", "GRN")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateGoodsReceipt(ctx, tx, input, number, actorID)
	if err != nil {
		return "", err
	}
	newValues := auditIdentity(map[string]any{
		"status":                 "DRAFT",
		"purchase_order_number":  order.PurchaseOrderNumber,
		"shipping_cost":          input.ShippingCost,
		"cost_allocation_method": input.CostAllocationMethod,
		"item_count":             len(input.Items),
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "GOODS_RECEIPT", id, "CREATED", actorID, &input.DestinationOutletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit penerimaan barang: %w", err)
	}
	return id, nil
}

// --- Landed cost allocation engine ------------------------------------------

type allocationSource struct {
	ItemType              string
	ProductID             *int
	IngredientID          *int
	ItemCode              string
	ItemName              string
	BaseQuantityAccepted  decimal.Decimal
	BaseUnitCost          decimal.Decimal
	WeightGram            decimal.Decimal
	VolumeCubicCentimeter decimal.Decimal
	BatchID               string
	RefID                 string
}

// calculateCostAllocation implements the four PRD-015 methods with 4-decimal
// rounding; the rounding remainder is always pushed to the last line so the
// allocated sum equals the shipping cost exactly.
func calculateCostAllocation(sources []allocationSource, shippingCost decimal.Decimal, method string) (*domain.CostAllocationResult, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if !validAllocationMethods[method] {
		return nil, fmt.Errorf("%w: metode pembagian biaya tidak dikenal", ErrInvalidInput)
	}
	result := &domain.CostAllocationResult{Method: method, ShippingCost: shippingCost, Lines: []domain.CostAllocationLine{}}
	if shippingCost.LessThanOrEqual(decimal.Zero) || len(sources) == 0 {
		return result, nil
	}
	active := make([]allocationSource, 0, len(sources))
	for _, source := range sources {
		if source.BaseQuantityAccepted.GreaterThan(decimal.Zero) {
			active = append(active, source)
		}
	}
	if len(active) == 0 {
		return nil, fmt.Errorf("%w: tidak ada kuantitas lolos QC untuk dialokasikan", ErrInvalidInput)
	}

	weights := make([]decimal.Decimal, len(active))
	totalWeight := decimal.Zero
	for i, source := range active {
		var weight decimal.Decimal
		switch method {
		case "BY_VOLUME":
			if source.VolumeCubicCentimeter.LessThanOrEqual(decimal.Zero) {
				return nil, fmt.Errorf("%w: volume item %s masih 0, lengkapi dimensi master atau pilih metode lain", ErrInvalidInput, source.ItemName)
			}
			weight = source.BaseQuantityAccepted.Mul(source.VolumeCubicCentimeter)
		case "BY_WEIGHT":
			if source.WeightGram.LessThanOrEqual(decimal.Zero) {
				return nil, fmt.Errorf("%w: berat item %s masih 0, lengkapi dimensi master atau pilih metode lain", ErrInvalidInput, source.ItemName)
			}
			weight = source.BaseQuantityAccepted.Mul(source.WeightGram)
		case "BY_QUANTITY":
			weight = source.BaseQuantityAccepted
		case "BY_VALUE":
			weight = source.BaseQuantityAccepted.Mul(source.BaseUnitCost)
		}
		weights[i] = round4(weight)
		totalWeight = totalWeight.Add(weights[i])
	}
	if totalWeight.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: bobot dasar alokasi bernilai 0, periksa nilai/harga item", ErrInvalidInput)
	}
	result.TotalWeight = round4(totalWeight)

	allocatedSum := decimal.Zero
	for i, source := range active {
		allocated := decimal.Zero
		if i == len(active)-1 {
			allocated = shippingCost.Sub(allocatedSum)
		} else {
			allocated = round4(shippingCost.Mul(weights[i]).Div(totalWeight))
			allocatedSum = allocatedSum.Add(allocated)
		}
		portion := round4(weights[i].Mul(decimal.NewFromInt(100)).Div(totalWeight))
		increase := decimal.Zero
		if source.BaseQuantityAccepted.GreaterThan(decimal.Zero) {
			increase = round4(allocated.Div(source.BaseQuantityAccepted))
		}
		result.Lines = append(result.Lines, domain.CostAllocationLine{
			ItemType:              source.ItemType,
			ProductID:             source.ProductID,
			IngredientID:          source.IngredientID,
			ItemCode:              source.ItemCode,
			ItemName:              source.ItemName,
			BaseQuantityAccepted:  source.BaseQuantityAccepted,
			BaseUnitCost:          source.BaseUnitCost,
			WeightGram:            source.WeightGram,
			VolumeCubicCentimeter: source.VolumeCubicCentimeter,
			Weight:                weights[i],
			PortionPercent:        portion,
			AllocatedAmount:       allocated,
			UnitCostIncrease:      increase,
			BatchID:               source.BatchID,
			RefID:                 source.RefID,
		})
	}
	return result, nil
}

// PreviewGoodsReceiptAllocation resolves PO lines and returns the live
// allocation preview without writing anything.
func (s *Service) PreviewGoodsReceiptAllocation(ctx context.Context, input domain.GoodsReceiptInput) (*domain.CostAllocationResult, error) {
	if err := s.validateGoodsReceiptHeader(&input); err != nil {
		return nil, err
	}
	if input.ShippingCostPaidBy == "SUPPLIER" || !input.ShippingCost.GreaterThan(decimal.Zero) {
		return &domain.CostAllocationResult{Method: input.CostAllocationMethod, ShippingCost: input.ShippingCost, Lines: []domain.CostAllocationLine{}}, nil
	}
	order, err := s.repo.GetPurchaseOrder(ctx, s.repo.DB(), input.PurchaseOrderID)
	if err != nil {
		return nil, err
	}
	refs := map[string]domain.PurchaseOrderItemRow{}
	for _, item := range order.Items {
		refs[item.ID] = item
	}
	sources := make([]allocationSource, 0, len(input.Items))
	for _, item := range input.Items {
		ref, ok := refs[item.PurchaseOrderItemID]
		if !ok {
			return nil, fmt.Errorf("%w: item penerimaan tidak berasal dari PO ini", ErrInvalidInput)
		}
		factor, err := s.repo.ItemConversionFactor(ctx, s.repo.DB(), ref.ItemType, ref.ProductID, ref.IngredientID, ref.UnitID)
		if err != nil {
			return nil, err
		}
		baseUnitCost := baseUnitCost(ref, order.ExchangeRate, factor)
		sources = append(sources, allocationSource{
			ItemType: ref.ItemType, ProductID: ref.ProductID, IngredientID: ref.IngredientID,
			ItemCode: ref.ItemCode, ItemName: ref.ItemName,
			BaseQuantityAccepted:  round4(item.QuantityAccepted.Mul(factor)),
			BaseUnitCost:          baseUnitCost,
			WeightGram:            ref.WeightGram,
			VolumeCubicCentimeter: ref.VolumeCubicCentimeter,
		})
	}
	return calculateCostAllocation(sources, input.ShippingCost, input.CostAllocationMethod)
}

func baseUnitCost(ref domain.PurchaseOrderItemRow, exchangeRate, factor decimal.Decimal) decimal.Decimal {
	if !positive(factor) || !positive(ref.QuantityOrdered) {
		return decimal.Zero
	}
	discountPerUnit := ref.DiscountAmount.Div(ref.QuantityOrdered)
	netUnit := ref.UnitPrice.Sub(discountPerUnit)
	if netUnit.LessThan(decimal.Zero) {
		netUnit = decimal.Zero
	}
	return round4(netUnit.Mul(exchangeRate).Div(factor))
}

// CancelGoodsReceipt membatalkan draf penerimaan yang belum diposting sehingga
// tidak ada pergerakan stok, batch, maupun lapisan valuasi yang terbentuk.
func (s *Service) CancelGoodsReceipt(ctx context.Context, id, actorID string, reason *string) error {
	trimmedReason := ""
	if reason != nil {
		trimmedReason = strings.TrimSpace(*reason)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	receipt, err := s.repo.LockGoodsReceipt(ctx, tx, id)
	if err != nil {
		return err
	}
	if receipt.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya draf penerimaan yang dapat dibatalkan", ErrInvalidState)
	}
	if err := s.repo.SetGoodsReceiptCancelled(ctx, tx, id); err != nil {
		return err
	}
	var reasonPtr *string
	if trimmedReason != "" {
		reasonPtr = &trimmedReason
	}
	oldValues := auditIdentity(map[string]any{"status": receipt.Status}, receipt.GoodsReceiptNumber, "", "", "")
	newValues := auditIdentity(map[string]any{"status": "CANCELLED"}, receipt.GoodsReceiptNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "GOODS_RECEIPT", id, "CANCELLED", actorID, &receipt.DestinationOutletID, reasonPtr, oldValues, newValues); err != nil {
		return err
	}
	reasonText := trimmedReason
	if reasonText == "" {
		reasonText = "Pembatalan penerimaan barang"
	}
	if err := s.revokeSnapshot(ctx, tx, "GOODS_RECEIPT", id, reasonText, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// normalizeGoodsReceiptDeviceInput copies device metadata from the PO line when
// the GRN omits it and converts legacy serial lists into per-unit objects.
func normalizeGoodsReceiptDeviceInput(item *domain.GoodsReceiptItemInput, ref domain.PurchaseOrderItemRow) error {
	if len(item.DeviceUnits) == 0 && len(item.SerialNumbers) > 0 {
		for _, serial := range item.SerialNumbers {
			trimmed := strings.TrimSpace(serial)
			if trimmed != "" {
				item.DeviceUnits = append(item.DeviceUnits, domain.DeviceUnit{SerialNumber: trimmed})
			}
		}
	}
	if item.DeviceType == nil {
		item.DeviceType = ref.DeviceType
	}
	if item.DeviceName == nil {
		item.DeviceName = ref.DeviceName
	}
	if item.DeviceBrand == nil {
		item.DeviceBrand = ref.DeviceBrand
	}
	if item.DeviceModel == nil {
		item.DeviceModel = ref.DeviceModel
	}
	if item.ReferenceDeviceID == nil {
		item.ReferenceDeviceID = ref.ReferenceDeviceID
	}
	item.DeviceType = trimOptional(item.DeviceType)
	item.DeviceName = trimOptional(item.DeviceName)
	item.DeviceBrand = trimOptional(item.DeviceBrand)
	item.DeviceModel = trimOptional(item.DeviceModel)
	if item.DeviceName == nil {
		return fmt.Errorf("%w: nama perangkat pada baris penerimaan wajib diisi", ErrInvalidInput)
	}
	if item.DeviceType != nil {
		normalized := strings.ToUpper(*item.DeviceType)
		item.DeviceType = &normalized
		if !validDeviceTypes[normalized] {
			return fmt.Errorf("%w: jenis perangkat tidak dikenal", ErrInvalidInput)
		}
	}
	// Devices never use batch tracking.
	item.BatchNumber = nil
	item.ExpiryDate = nil
	item.SerialNumbers = nil
	for i := range item.DeviceUnits {
		item.DeviceUnits[i].SerialNumber = strings.TrimSpace(item.DeviceUnits[i].SerialNumber)
		item.DeviceUnits[i].WarrantyExpiresAt = trimOptional(item.DeviceUnits[i].WarrantyExpiresAt)
	}
	return nil
}

// validateDeviceUnits enforces one serial number per accepted unit and rejects
// duplicates inside the receipt and against the existing device registry.
func validateDeviceUnits(item domain.GoodsReceiptItemRow) ([]domain.DeviceUnit, error) {
	accepted := item.QuantityAccepted
	if !accepted.Equal(accepted.Truncate(0)) {
		return nil, fmt.Errorf("%w: kuantitas lolos perangkat %s harus bilangan bulat", ErrInvalidInput, item.ItemName)
	}
	expected := int(accepted.IntPart())
	if expected < 0 {
		return nil, fmt.Errorf("%w: kuantitas lolos perangkat tidak valid", ErrInvalidInput)
	}
	if len(item.DeviceUnits) != expected {
		return nil, fmt.Errorf("%w: nomor seri perangkat %s harus %d unit, diterima %d", ErrInvalidInput,
			item.ItemName, expected, len(item.DeviceUnits))
	}
	seen := map[string]bool{}
	units := make([]domain.DeviceUnit, 0, expected)
	for _, unit := range item.DeviceUnits {
		serial := strings.TrimSpace(unit.SerialNumber)
		if serial == "" {
			return nil, fmt.Errorf("%w: nomor seri perangkat %s tidak boleh kosong", ErrInvalidInput, item.ItemName)
		}
		key := strings.ToLower(serial)
		if seen[key] {
			return nil, fmt.Errorf("%w: nomor seri %s duplikat dalam penerimaan", ErrInvalidInput, serial)
		}
		seen[key] = true
		unit.SerialNumber = serial
		unit.WarrantyExpiresAt = trimOptional(unit.WarrantyExpiresAt)
		units = append(units, unit)
	}
	return units, nil
}

// PostGoodsReceipt performs the atomic GRN posting: batch FEFO creation, branch// balances, stock card, valuation layers, serial numbers, landed cost
// allocation, PO receipt status, and audit — all in one DBTX transaction.
func (s *Service) PostGoodsReceipt(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	receipt, err := s.repo.LockGoodsReceipt(ctx, tx, id)
	if err != nil {
		return err
	}
	if receipt.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya draf penerimaan yang dapat diposting", ErrInvalidState)
	}
	order, err := s.repo.GetPurchaseOrder(ctx, tx, receipt.PurchaseOrderID)
	if err != nil {
		return err
	}
	if order.Status != "APPROVED" && order.Status != "PARTIALLY_RECEIVED" {
		return fmt.Errorf("%w: status PO tidak mengizinkan penerimaan", ErrInvalidState)
	}
	if receipt.ShippingCost.GreaterThan(decimal.Zero) {
		if hasDeliveryFreight, deliveryFreightTotal, shipmentNumbers, err := s.repo.CheckPurchaseOrderDeliveryFreight(ctx, tx, order.ID); err != nil {
			return err
		} else if hasDeliveryFreight {
			return fmt.Errorf(
				"%w: ongkos kirim sudah tercatat pada modul pengiriman (%s sebesar Rp %s). Batalkan draf dan buat ulang dengan ongkos kirim Rp 0 agar HPP tidak terbebani ganda",
				ErrInvalidInput,
				strings.Join(shipmentNumbers, ", "),
				deliveryFreightTotal.StringFixed(0),
			)
		}
	}
	orderItems := make(map[string]domain.PurchaseOrderItemRow, len(order.Items))
	for _, item := range order.Items {
		orderItems[item.ID] = item
	}

	type movementLine struct {
		itemType     string
		productID    *int
		ingredientID *int
		quantity     decimal.Decimal
		unitCost     decimal.Decimal
		batchID      string
	}
	movementLines := make([]movementLine, 0, len(receipt.Items))
	allocSources := make([]allocationSource, 0, len(receipt.Items))
	batchNumbers := make(map[string]string, len(receipt.Items))

	type deviceLine struct {
		index    int
		item     domain.GoodsReceiptItemRow
		ref      domain.PurchaseOrderItemRow
		baseQty  decimal.Decimal
		unitCost decimal.Decimal
	}
	deviceLines := make([]deviceLine, 0)
	deviceUnitsByItem := make(map[string][]domain.DeviceUnit)
	deviceCostIncrease := make(map[string]decimal.Decimal)
	journalAmounts := make(map[journalAmount]decimal.Decimal)

	for index, item := range receipt.Items {
		ref, ok := orderItems[item.PurchaseOrderItemID]
		if !ok {
			return fmt.Errorf("%w: item penerimaan tidak lagi ditemukan pada PO", ErrInvalidInput)
		}
		if item.ItemType == "DEVICE" {
			if item.QuantityAccepted.GreaterThan(decimal.Zero) {
				units, err := validateDeviceUnits(item)
				if err != nil {
					return err
				}
				for _, unit := range units {
					inUse, err := s.repo.DeviceSerialInUse(ctx, tx, unit.SerialNumber)
					if err != nil {
						return err
					}
					if inUse {
						return fmt.Errorf("%w: nomor seri perangkat %s sudah terdaftar", ErrInvalidInput, unit.SerialNumber)
					}
				}
				factor := decimal.NewFromInt(1)
				baseQty := round4(item.QuantityAccepted.Mul(factor))
				unitCost := baseUnitCost(ref, order.ExchangeRate, factor)
				acceptedValue := round4(baseQty.Mul(unitCost))
				if acceptedValue.GreaterThan(decimal.Zero) {
					key := journalAmount{ItemType: "DEVICE", DeviceType: deviceTypeValue(item.DeviceType)}
					journalAmounts[key] = journalAmounts[key].Add(acceptedValue)
				}
				weight := item.WeightGram
				if weight.LessThanOrEqual(decimal.Zero) {
					weight = decimal.NewFromInt(1)
				}
				volume := item.VolumeCubicCentimeter
				if volume.LessThanOrEqual(decimal.Zero) {
					volume = decimal.NewFromInt(1)
				}
				allocSources = append(allocSources, allocationSource{
					ItemType: item.ItemType, ProductID: item.ProductID, IngredientID: item.IngredientID,
					ItemCode: item.ItemCode, ItemName: item.ItemName,
					BaseQuantityAccepted: baseQty, BaseUnitCost: unitCost,
					WeightGram: weight, VolumeCubicCentimeter: volume,
					RefID: item.ID,
				})
				deviceLines = append(deviceLines, deviceLine{index: index, item: item, ref: ref, baseQty: baseQty, unitCost: unitCost})
				deviceUnitsByItem[item.ID] = units
			}
			if err := s.repo.AddReceivedQuantity(ctx, tx, item.PurchaseOrderItemID, item.QuantityAccepted); err != nil {
				return err
			}
			continue
		}
		if item.QuantityAccepted.GreaterThan(decimal.Zero) {
			factor, err := s.repo.ItemConversionFactor(ctx, tx, item.ItemType, item.ProductID, item.IngredientID, item.UnitID)
			if err != nil {
				return err
			}
			baseQty := round4(item.QuantityAccepted.Mul(factor))
			unitCost := baseUnitCost(ref, order.ExchangeRate, factor)
			acceptedValue := round4(baseQty.Mul(unitCost))
			if acceptedValue.GreaterThan(decimal.Zero) {
				itemType := strings.ToUpper(strings.TrimSpace(item.ItemType))
				key := journalAmount{ItemType: itemType}
				journalAmounts[key] = journalAmounts[key].Add(acceptedValue)
			}
			batchNumber := ""
			if item.BatchNumber != nil {
				batchNumber = strings.TrimSpace(*item.BatchNumber)
			}
			if batchNumber == "" {
				batchNumber = fmt.Sprintf("%s-%02d", receipt.GoodsReceiptNumber, index+1)
			}
			batchID, err := s.repo.UpsertInventoryBatch(ctx, tx, item.ItemType, item.ProductID, item.IngredientID,
				batchNumber, &order.VendorID, item.ExpiryDate, baseQty)
			if err != nil {
				return err
			}
			batchNumbers[item.ID] = batchNumber
			if err := s.repo.SetGoodsReceiptItemBatch(ctx, tx, item.ID, batchID); err != nil {
				return err
			}
			if err := s.repo.AddInventoryBatchStock(ctx, tx, batchID, receipt.DestinationOutletID, baseQty); err != nil {
				return err
			}
			if err := s.repo.EnsureInventoryStock(ctx, tx, item.ItemType, item.ProductID, item.IngredientID, receipt.DestinationOutletID); err != nil {
				return err
			}
			if err := s.repo.AddInventoryStock(ctx, tx, item.ItemType, item.ProductID, item.IngredientID, receipt.DestinationOutletID, baseQty); err != nil {
				return err
			}
			if err := s.repo.InsertValuationLayer(ctx, tx, item.ItemType, item.ProductID, item.IngredientID,
				receipt.DestinationOutletID, batchID, baseQty, unitCost); err != nil {
				return err
			}
			if item.ItemType == "PRODUCT" {
				for _, serial := range item.SerialNumbers {
					if strings.TrimSpace(serial) == "" {
						continue
					}
					if err := s.repo.UpsertSerialNumber(ctx, tx, item.ProductID, serial, batchID, receipt.DestinationOutletID, nil, nil); err != nil {
						return err
					}
				}
			}
			movementLines = append(movementLines, movementLine{
				itemType: item.ItemType, productID: item.ProductID, ingredientID: item.IngredientID,
				quantity: baseQty, unitCost: unitCost, batchID: batchID,
			})
			allocSources = append(allocSources, allocationSource{
				ItemType: item.ItemType, ProductID: item.ProductID, IngredientID: item.IngredientID,
				ItemCode: item.ItemCode, ItemName: item.ItemName,
				BaseQuantityAccepted: baseQty, BaseUnitCost: unitCost,
				WeightGram: item.WeightGram, VolumeCubicCentimeter: item.VolumeCubicCentimeter,
				BatchID: batchID,
			})
		}
		if err := s.repo.AddReceivedQuantity(ctx, tx, item.PurchaseOrderItemID, item.QuantityAccepted); err != nil {
			return err
		}
	}

	movementID, err := s.repo.InsertStockMovement(ctx, tx, receipt.GoodsReceiptNumber, "purchasing-grn-"+receipt.ID,
		receipt.DestinationOutletID, receipt.GoodsReceiptNumber, actorID, receipt.Notes, receipt.ID)
	if err != nil {
		return err
	}
	for _, line := range movementLines {
		if err := s.repo.InsertStockMovementDetail(ctx, tx, movementID, line.itemType, line.productID, line.ingredientID,
			line.quantity, line.unitCost, line.batchID); err != nil {
			return err
		}
	}

	if receipt.ShippingCost.GreaterThan(decimal.Zero) && receipt.ShippingCostPaidBy != "SUPPLIER" {
		allocation, err := calculateCostAllocation(allocSources, receipt.ShippingCost, receipt.CostAllocationMethod)
		if err != nil {
			return err
		}
		for _, line := range allocation.Lines {
			if line.RefID != "" {
				deviceCostIncrease[line.RefID] = line.UnitCostIncrease
				continue
			}
			batchID := line.BatchID
			if batchID == "" {
				continue
			}
			if err := s.repo.InsertCostAdjustment(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
				receipt.DestinationOutletID, batchID, line.AllocatedAmount, receipt.ID, actorID, strPtr("Alokasi ongkos kirim "+receipt.GoodsReceiptNumber)); err != nil {
				return err
			}
			if err := s.repo.IncreaseValuationLayerCost(ctx, tx, batchID, receipt.DestinationOutletID,
				line.ItemType, line.ProductID, line.IngredientID, line.UnitCostIncrease); err != nil {
				return err
			}
		}
	}

	if len(deviceLines) > 0 {
		itemRequestID, err := s.repo.ItemRequestIDForOrder(ctx, tx, order.ID)
		if err != nil {
			return err
		}
		purchaseDate := receipt.ReceivedAt.Format("2006-01-02")
		for _, line := range deviceLines {
			units := deviceUnitsByItem[line.item.ID]
			acquisitionCost := line.unitCost.Add(deviceCostIncrease[line.item.ID])
			createdIDs := make([]int, 0, len(units))
			for _, unit := range units {
				code, err := s.repo.NextDeviceCode(ctx, tx)
				if err != nil {
					return err
				}
				deviceType := "OTHER"
				if line.item.DeviceType != nil && strings.TrimSpace(*line.item.DeviceType) != "" {
					deviceType = strings.ToUpper(strings.TrimSpace(*line.item.DeviceType))
				}
				deviceID, err := s.repo.RegisterDevice(ctx, tx, repository.DeviceRegistration{
					OutletID:          receipt.DestinationOutletID,
					DeviceCode:        code,
					DeviceName:        line.item.ItemName,
					DeviceType:        deviceType,
					SerialNumber:      unit.SerialNumber,
					Brand:             line.item.DeviceBrand,
					ModelName:         line.item.DeviceModel,
					RoomID:            unit.RoomID,
					OperationalStatus: "AVAILABLE",
					PurchaseDate:      &purchaseDate,
					WarrantyExpiresAt: unit.WarrantyExpiresAt,
					AcquisitionCost:   acquisitionCost,
					ItemRequestID:     itemRequestID,
					PurchaseOrderID:   &order.ID,
					GoodsReceiptID:    &receipt.ID,
				})
				if err != nil {
					return err
				}
				if err := s.repo.InsertStockMovementDeviceDetail(ctx, tx, movementID, deviceID, acquisitionCost); err != nil {
					return err
				}
				createdIDs = append(createdIDs, deviceID)
			}
			if err := s.repo.SetGoodsReceiptItemDevices(ctx, tx, line.item.ID, createdIDs); err != nil {
				return err
			}
			receipt.Items[line.index].CreatedDeviceIDs = createdIDs
		}
	}

	if err := s.repo.SetGoodsReceiptPosted(ctx, tx, id); err != nil {
		return err
	}
	if err := s.repo.UpdatePurchaseOrderReceiptStatus(ctx, tx, order.ID); err != nil {
		return err
	}
	if err := s.repo.SyncItemRequestDeliveriesForGoodsReceipt(ctx, tx, id); err != nil {
		return err
	}
	if err := s.autoDraftItemRequestTransfers(ctx, tx, receipt, order, actorID); err != nil {
		return err
	}
	newValues := auditIdentity(map[string]any{
		"status":                 "RECEIVED",
		"purchase_order_number":  order.PurchaseOrderNumber,
		"shipping_cost":          receipt.ShippingCost,
		"cost_allocation_method": receipt.CostAllocationMethod,
		"item_count":             len(receipt.Items),
	}, receipt.GoodsReceiptNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "GOODS_RECEIPT", id, "POSTED", actorID, &receipt.DestinationOutletID, nil, nil, newValues); err != nil {
		return err
	}
	for _, item := range receipt.Items {
		if item.QuantityAccepted.LessThanOrEqual(decimal.Zero) {
			continue
		}
		payload := auditIdentity(map[string]any{
			"quantity_accepted": item.QuantityAccepted,
			"batch_id":          item.BatchID,
			"item_type":         item.ItemType,
		}, receipt.GoodsReceiptNumber, batchNumbers[item.ID], item.ItemName, item.ItemCode)
		if err := s.repo.InsertAudit(ctx, tx, "ITEM_BATCH", id, "POSTED", actorID, &receipt.DestinationOutletID, nil, nil, payload); err != nil {
			return err
		}
	}
	if err := s.postGoodsReceiptJournal(ctx, tx, receipt, order, journalAmounts, actorID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit posting penerimaan: %w", err)
	}
	return nil
}
