package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func normalizeOptionalUUID(raw *string, label string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, nil
	}
	if _, err := uuid.Parse(value); err != nil {
		return nil, fmt.Errorf("format %s tidak valid", label)
	}
	return &value, nil
}

func datePtr(raw *string) *string {
	if raw == nil {
		return nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil
	}
	return &v
}

func (s *Service) ListTransfers(ctx context.Context, f domain.TransferFilter) (*PageResult[domain.TransferRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListTransfers(ctx, f)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.TransferRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetTransfer(ctx context.Context, id string) (*domain.TransferRow, error) {
	return s.repo.GetTransfer(ctx, nil, id, false)
}

func (s *Service) Couriers(ctx context.Context) ([]domain.CourierOption, error) {
	return s.repo.ListCouriers(ctx)
}

func (s *Service) CreateTransfer(ctx context.Context, req domain.TransferCreateRequest, actorID string, outletScope *int) (*domain.TransferRow, error) {
	sourceID, err := resolveOutlet(req.SourceOutletID, outletScope)
	if err != nil {
		return nil, err
	}
	if req.TargetOutletID <= 0 {
		return nil, fmt.Errorf("%w: cabang tujuan wajib dipilih", ErrInvalidRequest)
	}
	if sourceID == req.TargetOutletID {
		return nil, fmt.Errorf("%w: cabang asal dan tujuan tidak boleh sama", ErrInvalidRequest)
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu item transfer", ErrInvalidRequest)
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "DRAFT" {
		status = "REQUESTED"
	}
	goodsReceiptID, err := normalizeOptionalUUID(req.GoodsReceiptID, "penerimaan barang")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	itemRequestID, err := normalizeOptionalUUID(req.ItemRequestID, "permintaan barang")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if goodsReceiptID != nil {
		exists, err := s.repo.GoodsReceiptExists(ctx, tx, *goodsReceiptID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("%w: penerimaan barang tidak ditemukan", ErrInvalidRequest)
		}
	}
	if itemRequestID != nil {
		exists, err := s.repo.ItemRequestExists(ctx, tx, *itemRequestID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("%w: permintaan barang tidak ditemukan", ErrInvalidRequest)
		}
	}
	// Transfer perangkat manual tetap tertaut ke GRN asal unit fisiknya agar
	// distribusi pasca-GRN terbaca pada alur dokumen.
	if goodsReceiptID == nil {
		for _, item := range req.Items {
			if !strings.EqualFold(strings.TrimSpace(item.ItemType), "DEVICE") || item.DeviceID == nil {
				continue
			}
			linkedGRN, err := s.repo.DeviceGoodsReceiptID(ctx, tx, *item.DeviceID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					continue
				}
				return nil, err
			}
			if linkedGRN != nil {
				goodsReceiptID = linkedGRN
				break
			}
		}
	}

	number := movementNumber("TRF")
	transferID, err := s.repo.InsertTransfer(ctx, tx, number, sourceID, req.TargetOutletID, actorID, status, trimmedPtr(req.Notes), goodsReceiptID, itemRequestID)
	if err != nil {
		return nil, err
	}
	firstItemName, firstItemCode, firstBatchNumber := "", "", ""
	for _, raw := range req.Items {
		item := raw
		if strings.EqualFold(strings.TrimSpace(item.ItemType), "DEVICE") {
			if item.Quantity <= 0 {
				return nil, fmt.Errorf("%w: kuantitas transfer harus lebih dari 0", ErrInvalidRequest)
			}
			if _, err := s.repo.AllocateTransferDevices(ctx, tx, transferID, item.DeviceID,
				decimal.NewFromFloat(item.Quantity)); err != nil {
				return nil, err
			}
			if firstItemName == "" {
				firstItemName, firstItemCode = "Perangkat", "DEV"
			}
			continue
		}
		itemType, err := normalizeItemRefs(item.ItemType, &item.ProductID, &item.IngredientID)
		if err != nil {
			return nil, err
		}
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("%w: kuantitas transfer harus lebih dari 0", ErrInvalidRequest)
		}
		if err := s.repo.ItemExists(ctx, tx, itemType, item.ProductID, item.IngredientID); err != nil {
			return nil, err
		}
		if err := applyInputUnit(ctx, tx, itemType, item.ProductID, item.IngredientID, item.InputUnitID, &item.Quantity, nil); err != nil {
			return nil, err
		}
		if firstItemName == "" {
			firstItemName, firstItemCode = s.itemAuditIdentity(ctx, tx, itemType, item.ProductID, item.IngredientID)
		}
		if item.BatchID != nil && strings.TrimSpace(*item.BatchID) != "" && firstBatchNumber == "" {
			if batch, err := s.repo.GetBatch(ctx, tx, strings.TrimSpace(*item.BatchID)); err == nil && batch != nil {
				firstBatchNumber = batch.BatchNumber
			}
		}
		if _, err := s.repo.InsertTransferItem(ctx, tx, transferID, itemType, item.ProductID, item.IngredientID,
			trimmedPtr(item.BatchID), item.Quantity, 0, nil); err != nil {
			return nil, err
		}
	}
	newValues := auditIdentity(map[string]any{
		"transfer_number":  number,
		"source_outlet_id": sourceID,
		"target_outlet_id": req.TargetOutletID,
		"status":           status,
		"line_count":       len(req.Items),
	}, number, firstBatchNumber, firstItemName, firstItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transferID, "CREATED", &sourceID, actorID, trimmedPtr(req.Notes),
		nil, newValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetTransfer(ctx, tx, transferID, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pengajuan transfer: %w", err)
	}
	return result, nil
}

func (s *Service) ApproveTransfer(ctx context.Context, id, actorID string) (*domain.TransferRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	transfer, err := s.repo.GetTransfer(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if transfer.Status != "REQUESTED" && transfer.Status != "DRAFT" {
		return nil, fmt.Errorf("%w: transfer berstatus %s tidak dapat disetujui", ErrInvalidRequest, transfer.Status)
	}

	// Validate the aggregate ATP per item before locking anything.
	type atpKey struct {
		itemType string
		itemID   int
	}
	// Draft transfers created by the FIFO auto-draft at goods receipt time may
	// already hold reservations. Those locks belong to this transfer, so the
	// approval must not count them as foreign demand nor duplicate them.
	ownRefs, err := s.repo.ListActiveReservationsBySource(ctx, tx, transfer.ID)
	if err != nil {
		return nil, err
	}
	ownReserved := map[atpKey]float64{}
	for _, ref := range ownRefs {
		ownReserved[atpKey{itemType: ref.ItemType, itemID: ref.ItemID}] += ref.Quantity
	}
	requested := map[atpKey]float64{}
	order := make([]atpKey, 0, len(transfer.Items))
	for _, item := range transfer.Items {
		if strings.EqualFold(item.ItemType, "DEVICE") {
			continue
		}
		k := atpKey{itemType: item.ItemType, itemID: itemIDFor(item.ItemType, item.ProductID, item.IngredientID)}
		if _, seen := requested[k]; !seen {
			order = append(order, k)
		}
		requested[k] += item.QuantityRequested
	}
	for _, k := range order {
		if _, err := s.releaseExpiredForItem(ctx, tx, transfer.SourceOutletID, k.itemType, k.itemID); err != nil {
			return nil, err
		}
		atp, err := s.repo.EffectiveATP(ctx, tx, k.itemType, k.itemID, transfer.SourceOutletID)
		if err != nil {
			return nil, err
		}
		if atp+ownReserved[k]+1e-9 < requested[k] {
			return nil, fmt.Errorf("%w: stok tersedia %.4f, dibutuhkan %.4f", ErrInsufficientStock, atp+ownReserved[k], requested[k])
		}
	}

	remainingOwn := map[atpKey]float64{}
	for k, v := range ownReserved {
		remainingOwn[k] = v
	}
	expiry := time.Now().Add(48 * time.Hour)
	for _, item := range transfer.Items {
		if strings.EqualFold(item.ItemType, "DEVICE") {
			continue
		}
		itemID := itemIDFor(item.ItemType, item.ProductID, item.IngredientID)
		ref := transfer.TransferNumber
		need := item.QuantityRequested
		if own := remainingOwn[atpKey{itemType: item.ItemType, itemID: itemID}]; own > 0 {
			covered := need
			if own < covered {
				covered = own
			}
			need -= covered
			remainingOwn[atpKey{itemType: item.ItemType, itemID: itemID}] = own - covered
		}
		if need <= 1e-9 {
			continue
		}
		resID, err := s.repo.InsertReservation(ctx, tx, item.ItemType, item.ProductID, item.IngredientID,
			transfer.SourceOutletID, item.BatchID, need, "TRANSFER", "TRANSFER",
			&transfer.ID, &ref, &expiry, nil, actorID)
		if err != nil {
			return nil, err
		}
		if err := s.repo.AddReservedQuantity(ctx, tx, item.ItemType, itemID, transfer.SourceOutletID, need); err != nil {
			return nil, err
		}
		batchNumber := ""
		if item.BatchNumber != nil {
			batchNumber = *item.BatchNumber
		}
		itemName, itemCode := s.itemAuditIdentity(ctx, tx, item.ItemType, item.ProductID, item.IngredientID)
		reservedValues := auditIdentity(map[string]any{
			"quantity":         need,
			"reservation_type": "TRANSFER",
			"transfer_id":      transfer.ID,
			"reference_number": ref,
		}, ref, batchNumber, itemName, itemCode)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", resID, "RESERVED", &transfer.SourceOutletID, actorID, &ref,
			nil, reservedValues); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, "APPROVED", &actorID); err != nil {
		return nil, err
	}
	approvedValues := auditIdentity(map[string]any{
		"status":         "APPROVED",
		"reserved_until": expiry.Format(time.RFC3339),
	}, transfer.TransferNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "APPROVED", &transfer.SourceOutletID, actorID, nil,
		map[string]any{"status": transfer.Status, "transfer_number": transfer.TransferNumber},
		approvedValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit persetujuan transfer: %w", err)
	}
	return result, nil
}

func (s *Service) ShipTransfer(ctx context.Context, id string, req domain.TransferShipRequest, actorID string) (*domain.TransferRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	transfer, err := s.repo.GetTransfer(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if transfer.Status != "APPROVED" {
		return nil, fmt.Errorf("%w: hanya transfer disetujui yang dapat dikirim", ErrInvalidRequest)
	}
	if req.ShippingCost < 0 {
		return nil, fmt.Errorf("%w: biaya ongkos kirim tidak boleh negatif", ErrInvalidRequest)
	}

	requestByItem := map[string]domain.TransferShipItem{}
	for _, it := range req.Items {
		requestByItem[it.ID] = it
	}

	refs, err := s.repo.ListActiveReservationsBySource(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	usedRef := make([]bool, len(refs))

	movementID, err := s.repo.InsertMovement(ctx, tx, movementNumber("TRFO"), nil, transfer.SourceOutletID, "TRANSFER_OUT",
		strPtr("TRANSFER"), &transfer.TransferNumber, trimmedPtr(req.Notes), actorID)
	if err != nil {
		return nil, err
	}

	for _, line := range transfer.Items {
		sendReq := requestByItem[line.ID]
		qty := sendReq.QuantitySent
		if qty <= 0 {
			qty = line.QuantityRequested
		}
		if qty <= 0 {
			return nil, fmt.Errorf("%w: kuantitas kirim tidak valid", ErrInvalidRequest)
		}
		if qty > line.QuantityRequested+1e-9 {
			return nil, fmt.Errorf("%w: kuantitas kirim melebihi permintaan", ErrInvalidRequest)
		}

		if strings.EqualFold(line.ItemType, "DEVICE") {
			deviceUnitCost := 0.0
			if line.DeviceID != nil {
				device, err := s.repo.GetMovementDevice(ctx, tx, *line.DeviceID)
				if err != nil {
					return nil, err
				}
				if device.AcquisitionCost != nil {
					deviceUnitCost = *device.AcquisitionCost
				}
				if err := s.repo.InsertDeviceMovementDetail(ctx, tx, movementID, *line.DeviceID, device.AcquisitionCost); err != nil {
					return nil, err
				}
			}
			if err := s.repo.UpdateTransferItemShipped(ctx, tx, line.ID, qty, deviceUnitCost, nil); err != nil {
				return nil, err
			}
			continue
		}

		itemID := itemIDFor(line.ItemType, line.ProductID, line.IngredientID)

		// Consume this line's transfer lock.
		consumed := false
		for i, ref := range refs {
			if usedRef[i] || ref.ItemType != line.ItemType || ref.ItemID != itemID {
				continue
			}
			usedRef[i] = true
			over, err := s.repo.ConsumeReservation(ctx, tx, ref, qty)
			if err != nil {
				return nil, err
			}
			if over > 1e-9 {
				return nil, fmt.Errorf("%w: reservasi transfer tidak mencukupi", ErrInvalidRequest)
			}
			consumed = true
			break
		}
		if !consumed {
			return nil, fmt.Errorf("%w: reservasi transfer tidak ditemukan", ErrInvalidRequest)
		}

		// Allocate the physical stock using FEFO (or the requested batch).
		type allocation struct {
			batchID  string
			batchNum string
			quantity float64
		}
		allocations := make([]allocation, 0)
		remaining := qty
		if line.BatchID != nil && strings.TrimSpace(*line.BatchID) != "" {
			batchID := strings.TrimSpace(*line.BatchID)
			available, err := s.repo.LockBatchStock(ctx, tx, batchID, transfer.SourceOutletID)
			if err != nil {
				return nil, err
			}
			if available+1e-9 < remaining {
				return nil, fmt.Errorf("%w: batch terpilih hanya tersedia %.4f", ErrInsufficientStock, available)
			}
			allocations = append(allocations, allocation{batchID: batchID, quantity: remaining})
			remaining = 0
		} else {
			lots, err := s.repo.LockFEFOLots(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, transfer.SourceOutletID, "MAIN")
			if err != nil {
				return nil, err
			}
			for _, lot := range lots {
				if remaining <= 1e-9 {
					break
				}
				take := lot.Quantity
				if take > remaining {
					take = remaining
				}
				allocations = append(allocations, allocation{batchID: lot.BatchID, batchNum: lot.BatchNumber, quantity: take})
				remaining -= take
			}
		}
		if remaining > 1e-9 {
			return nil, fmt.Errorf("%w: kekurangan %.4f untuk item transfer", ErrInsufficientStock, remaining)
		}

		totalCost := decimal.Zero
		totalQty := decimal.Zero
		var primaryBatch *string
		for _, a := range allocations {
			if err := s.repo.AddBatchStock(ctx, tx, a.batchID, transfer.SourceOutletID, -a.quantity); err != nil {
				return nil, err
			}
			unitCost, err := s.repo.ConsumeValuationLayers(ctx, tx, line.ItemType, itemID, transfer.SourceOutletID, a.quantity, "FIFO")
			if err != nil {
				return nil, err
			}
			cost := unitCost
			batchID := a.batchID
			if primaryBatch == nil {
				primaryBatch = &batchID
			}
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				a.quantity, &cost, &batchID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertDelta(ctx, tx, movementID, line.ItemType, line.ProductID, line.IngredientID,
				transfer.SourceOutletID, -a.quantity, "TRANSFER_OUT", &batchID); err != nil {
				return nil, err
			}
			totalCost = totalCost.Add(decimal.NewFromFloat(a.quantity).Mul(decimal.NewFromFloat(cost)))
			totalQty = totalQty.Add(decimal.NewFromFloat(a.quantity))
		}
		if err := s.repo.AddStock(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
			transfer.SourceOutletID, "MAIN", -qty); err != nil {
			return nil, err
		}
		avgCost := 0.0
		if totalQty.GreaterThan(decimal.Zero) {
			avgCost = totalCost.Div(totalQty).InexactFloat64()
		}
		if err := s.repo.UpdateTransferItemShipped(ctx, tx, line.ID, qty, avgCost, primaryBatch); err != nil {
			return nil, err
		}
		if len(sendReq.SerialIDs) > 0 {
			if err := s.repo.MoveSerials(ctx, tx, sendReq.SerialIDs, transfer.SourceOutletID, "IN_TRANSIT"); err != nil {
				return nil, err
			}
		}
	}

	shippedItemName, shippedItemCode, shippedBatchNumber := "", "", ""
	for _, line := range transfer.Items {
		if shippedItemName == "" {
			shippedItemName, shippedItemCode = s.itemAuditIdentity(ctx, tx, line.ItemType, line.ProductID, line.IngredientID)
		}
		if shippedBatchNumber == "" && line.BatchNumber != nil {
			shippedBatchNumber = *line.BatchNumber
		}
	}

	if err := s.repo.SetTransferStatus(ctx, tx, id, "IN_TRANSIT", nil); err != nil {
		return nil, err
	}
	shippedValues := auditIdentity(map[string]any{
		"status":          "IN_TRANSIT",
		"tracking_number": req.TrackingNumber,
		"courier_id":      req.CourierID,
	}, transfer.TransferNumber, shippedBatchNumber, shippedItemName, shippedItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "SHIPPED", &transfer.SourceOutletID, actorID, trimmedPtr(req.Notes),
		map[string]any{"status": transfer.Status, "transfer_number": transfer.TransferNumber},
		shippedValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pengiriman transfer: %w", err)
	}
	return result, nil
}

func (s *Service) ReceiveTransfer(ctx context.Context, id string, req domain.TransferReceiveRequest, actorID string) (*domain.TransferRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	transfer, err := s.repo.GetTransfer(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if transfer.Status != "IN_TRANSIT" && transfer.Status != "PARTIALLY_RECEIVED" {
		return nil, fmt.Errorf("%w: transfer berstatus %s tidak dapat diterima", ErrInvalidRequest, transfer.Status)
	}
	requestByItem := map[string]domain.TransferReceiveItem{}
	for _, it := range req.Items {
		requestByItem[it.ID] = it
	}

	movementIn, err := s.repo.InsertMovement(ctx, tx, movementNumber("TRFI"), nil, transfer.TargetOutletID, "TRANSFER_IN",
		strPtr("TRANSFER"), &transfer.TransferNumber, trimmedPtr(req.Notes), actorID)
	if err != nil {
		return nil, err
	}
	var movementWaste *string

	// Received lines are collected first so the transfer shipping cost can be
	// distributed proportionally before the destination valuation layers are
	// written. This keeps freight and HPP in the same DBTX.
	type receivedLayer struct {
		itemType     string
		productID    *int
		ingredientID *int
		batchID      string
		quantity     float64
		unitCost     float64
	}
	receivedLayers := make([]receivedLayer, 0)
	damagedLayers := make([]transferDamagedLayer, 0)
	damagedDevices := make([]int, 0)

	for _, line := range transfer.Items {
		recvReq, ok := requestByItem[line.ID]
		if !ok {
			continue
		}
		if recvReq.QuantityReceived < 0 || recvReq.QuantityDamaged < 0 {
			return nil, fmt.Errorf("%w: kuantitas terima/rusak tidak boleh negatif", ErrInvalidRequest)
		}
		already := line.QuantityReceived + line.QuantityDamaged
		remaining := line.QuantitySent - already
		if remaining < -1e-9 {
			return nil, fmt.Errorf("%w: item transfer sudah diterima seluruhnya", ErrInvalidRequest)
		}
		if recvReq.QuantityReceived+recvReq.QuantityDamaged > remaining+1e-9 {
			return nil, fmt.Errorf("%w: total terima dan rusak melebihi kuantitas kirim", ErrInvalidRequest)
		}

		if strings.EqualFold(line.ItemType, "DEVICE") {
			if line.DeviceID == nil {
				return nil, fmt.Errorf("%w: perangkat pada baris transfer tidak ditemukan", ErrInvalidRequest)
			}
			status := "AVAILABLE"
			if recvReq.QuantityDamaged > 0 {
				status = "MAINTENANCE"
			}
			if recvReq.QuantityReceived > 0 || recvReq.QuantityDamaged > 0 {
				if err := s.repo.MoveDeviceOutlet(ctx, tx, *line.DeviceID, transfer.TargetOutletID, status); err != nil {
					return nil, err
				}
			}
			if recvReq.QuantityReceived > 0 {
				device, err := s.repo.GetMovementDevice(ctx, tx, *line.DeviceID)
				if err != nil {
					return nil, err
				}
				if err := s.repo.InsertDeviceMovementDetail(ctx, tx, movementIn, *line.DeviceID, device.AcquisitionCost); err != nil {
					return nil, err
				}
			}
			if recvReq.QuantityDamaged > 0 {
				damagedDevices = append(damagedDevices, *line.DeviceID)
			}
			if err := s.repo.UpdateTransferItemReceived(ctx, tx, line.ID, recvReq.QuantityReceived, recvReq.QuantityDamaged); err != nil {
				return nil, err
			}
			continue
		}

		if line.BatchID == nil || strings.TrimSpace(*line.BatchID) == "" {
			return nil, fmt.Errorf("%w: batch asal item transfer tidak ditemukan", ErrInvalidRequest)
		}
		batchID := strings.TrimSpace(*line.BatchID)
		batch, err := s.repo.GetBatchDetail(ctx, tx, batchID)
		if err != nil {
			return nil, err
		}
		unitCost := 0.0
		if line.UnitCost != nil {
			unitCost = *line.UnitCost
		}

		if recvReq.QuantityReceived > 0 {
			if err := s.repo.EnsureStockRow(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, transfer.TargetOutletID, "MAIN", nil); err != nil {
				return nil, err
			}
			if err := s.repo.AddBatchStock(ctx, tx, batch.ID, transfer.TargetOutletID, recvReq.QuantityReceived); err != nil {
				return nil, err
			}
			if err := s.repo.AddStock(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
				transfer.TargetOutletID, "MAIN", recvReq.QuantityReceived); err != nil {
				return nil, err
			}
			receivedLayers = append(receivedLayers, receivedLayer{
				itemType:     line.ItemType,
				productID:    line.ProductID,
				ingredientID: line.IngredientID,
				batchID:      batch.ID,
				quantity:     recvReq.QuantityReceived,
				unitCost:     unitCost,
			})
			if err := s.repo.InsertMovementDetail(ctx, tx, movementIn, line.ItemType, line.ProductID, line.IngredientID,
				recvReq.QuantityReceived, &unitCost, &batch.ID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertDelta(ctx, tx, movementIn, line.ItemType, line.ProductID, line.IngredientID,
				transfer.TargetOutletID, recvReq.QuantityReceived, "TRANSFER_IN", &batch.ID); err != nil {
				return nil, err
			}
			if len(recvReq.SerialIDs) > 0 {
				if err := s.repo.MoveSerials(ctx, tx, recvReq.SerialIDs, transfer.TargetOutletID, "IN_STOCK"); err != nil {
					return nil, err
				}
			}
		}

		if recvReq.QuantityDamaged > 0 {
			// Damaged units physically arrive at the destination so they can be
			// quarantined and reserved for destruction. The Real ATP drops to
			// zero once the auto write-off reservation is created below.
			if err := s.repo.EnsureStockRow(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, transfer.TargetOutletID, "MAIN", nil); err != nil {
				return nil, err
			}
			if err := s.repo.AddBatchStock(ctx, tx, batch.ID, transfer.TargetOutletID, recvReq.QuantityDamaged); err != nil {
				return nil, err
			}
			if err := s.repo.AddStock(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
				transfer.TargetOutletID, "MAIN", recvReq.QuantityDamaged); err != nil {
				return nil, err
			}
			damagedLayers = append(damagedLayers, transferDamagedLayer{
				itemType:     line.ItemType,
				productID:    line.ProductID,
				ingredientID: line.IngredientID,
				batchID:      batch.ID,
				quantity:     recvReq.QuantityDamaged,
				unitCost:     unitCost,
			})
			if movementWaste == nil {
				wasteID, err := s.repo.InsertMovement(ctx, tx, movementNumber("TRFW"), nil, transfer.TargetOutletID, "WASTE",
					strPtr("TRANSFER"), &transfer.TransferNumber, strPtr("Barang rusak dalam perjalanan transfer"), actorID)
				if err != nil {
					return nil, err
				}
				movementWaste = &wasteID
			}
			if err := s.repo.InsertMovementDetail(ctx, tx, *movementWaste, line.ItemType, line.ProductID, line.IngredientID,
				recvReq.QuantityDamaged, &unitCost, &batch.ID); err != nil {
				return nil, err
			}
		}

		if err := s.repo.UpdateTransferItemReceived(ctx, tx, line.ID, recvReq.QuantityReceived, recvReq.QuantityDamaged); err != nil {
			return nil, err
		}
	}

	// Distribute the shipment shipping cost proportionally across all lines
	// received in this transaction, including damaged units. Both good and
	// damaged valuation layers carry the freight uplift so the cost follows the
	// physical goods into destination inventory and the auto write-off.
	shippingCost := 0.0
	if transfer.Shipment != nil {
		shippingCost = transfer.Shipment.ShippingCost
	}
	if shippingCost < 0 {
		shippingCost = 0
	}
	layerCount := len(receivedLayers) + len(damagedLayers)
	freightPosted := false
	if shippingCost > 0 && layerCount > 0 {
		posted, err := s.repo.TransferFreightPosted(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		freightPosted = posted
	}
	shipCost := decimal.NewFromFloat(shippingCost)
	allocations := make([]decimal.Decimal, layerCount)
	if shippingCost > 0 && !freightPosted && layerCount > 0 {
		weights := make([]decimal.Decimal, layerCount)
		totalWeight := decimal.Zero
		for i, l := range receivedLayers {
			weight := decimal.NewFromFloat(l.quantity).Mul(decimal.NewFromFloat(l.unitCost))
			if weight.LessThanOrEqual(decimal.Zero) {
				weight = decimal.NewFromFloat(l.quantity)
			}
			weights[i] = weight
			totalWeight = totalWeight.Add(weight)
		}
		for i, l := range damagedLayers {
			weight := decimal.NewFromFloat(l.quantity).Mul(decimal.NewFromFloat(l.unitCost))
			if weight.LessThanOrEqual(decimal.Zero) {
				weight = decimal.NewFromFloat(l.quantity)
			}
			weights[len(receivedLayers)+i] = weight
			totalWeight = totalWeight.Add(weight)
		}
		if totalWeight.GreaterThan(decimal.Zero) {
			running := decimal.Zero
			for i := range weights {
				if i == len(weights)-1 {
					allocations[i] = shipCost.Sub(running)
				} else {
					allocated := shipCost.Mul(weights[i]).Div(totalWeight).Round(4)
					allocations[i] = allocated
					running = running.Add(allocated)
				}
			}
		}
	}
	receivedAt := time.Now()
	applyFreight := func(layerItemType string, productID, ingredientID *int, batchID string, quantity, baseUnitCost, allocated float64) (float64, error) {
		finalUnitCost := baseUnitCost
		if shippingCost <= 0 || freightPosted || !decimal.NewFromFloat(allocated).GreaterThan(decimal.Zero) || quantity <= 0 {
			return finalUnitCost, nil
		}
		allocatedDec := decimal.NewFromFloat(allocated)
		perUnit := allocatedDec.Div(decimal.NewFromFloat(quantity)).InexactFloat64()
		finalUnitCost = baseUnitCost + perUnit
		freightNotes := "Ongkos kirim transfer " + transfer.TransferNumber
		bid := batchID
		adjustmentID, err := s.repo.InsertTransferFreightAdjustment(ctx, tx, layerItemType, productID, ingredientID,
			transfer.TargetOutletID, &bid, allocated, freightNotes, actorID, id)
		if err != nil {
			return 0, err
		}
		freightItemName, freightItemCode := s.itemAuditIdentity(ctx, tx, layerItemType, productID, ingredientID)
		freightBatchNumber := ""
		if batch, err := s.repo.GetBatch(ctx, tx, batchID); err == nil && batch != nil {
			freightBatchNumber = batch.BatchNumber
		}
		freightValues := auditIdentity(map[string]any{
			"item_type":            layerItemType,
			"batch_id":             batchID,
			"batch_number":         freightBatchNumber,
			"amount":               allocated,
			"per_unit":             perUnit,
			"source_document_type": "STOCK_TRANSFER",
			"transfer_number":      transfer.TransferNumber,
		}, transfer.TransferNumber, freightBatchNumber, freightItemName, freightItemCode)
		if err := s.repo.InsertAudit(ctx, tx, "COST_ADJUSTMENT", adjustmentID, "POSTED", &transfer.TargetOutletID, actorID, &freightNotes,
			nil, freightValues); err != nil {
			return 0, err
		}
		return finalUnitCost, nil
	}
	for i, layer := range receivedLayers {
		allocated := 0.0
		if i < len(allocations) {
			allocated = allocations[i].InexactFloat64()
		}
		finalUnitCost, err := applyFreight(layer.itemType, layer.productID, layer.ingredientID, layer.batchID,
			layer.quantity, layer.unitCost, allocated)
		if err != nil {
			return nil, err
		}
		if err := s.repo.InsertValuationLayer(ctx, tx, layer.itemType, layer.productID, layer.ingredientID,
			transfer.TargetOutletID, &layer.batchID, layer.quantity, finalUnitCost, "FIFO", &receivedAt); err != nil {
			return nil, err
		}
	}

	// Damaged units receive their own valuation layers so the auto write-off can
	// consume the correct cost when it is approved.
	for i := range damagedLayers {
		layer := damagedLayers[i]
		allocated := 0.0
		idx := len(receivedLayers) + i
		if idx < len(allocations) {
			allocated = allocations[idx].InexactFloat64()
		}
		finalUnitCost, err := applyFreight(layer.itemType, layer.productID, layer.ingredientID, layer.batchID,
			layer.quantity, layer.unitCost, allocated)
		if err != nil {
			return nil, err
		}
		damagedLayers[i].unitCost = finalUnitCost
		batchID := layer.batchID
		if err := s.repo.InsertValuationLayer(ctx, tx, layer.itemType, layer.productID, layer.ingredientID,
			transfer.TargetOutletID, &batchID, layer.quantity, finalUnitCost, "FIFO", &receivedAt); err != nil {
			return nil, err
		}
	}
	if len(damagedLayers) > 0 {
		if err := s.createTransferDamageWriteOff(ctx, tx, transfer, damagedLayers, req, actorID); err != nil {
			return nil, err
		}
	}
	if len(damagedDevices) > 0 {
		if err := s.createTransferDeviceDamageWriteOff(ctx, tx, transfer, damagedDevices, req, actorID); err != nil {
			return nil, err
		}
	}

	if err := s.repo.SyncItemRequestDeliveriesForTransfer(ctx, tx, id); err != nil {
		return nil, err
	}
	finalStatus := "PARTIALLY_RECEIVED"
	allComplete := true
	for _, line := range transfer.Items {
		recvReq, ok := requestByItem[line.ID]
		if !ok {
			allComplete = false
			continue
		}
		if line.QuantityReceived+line.QuantityDamaged+recvReq.QuantityReceived+recvReq.QuantityDamaged+1e-9 < line.QuantitySent {
			allComplete = false
		}
	}
	if allComplete {
		finalStatus = "COMPLETED"
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, finalStatus, nil); err != nil {
		return nil, err
	}
	receivedItemName, receivedItemCode, receivedBatchNumber := "", "", ""
	for _, line := range transfer.Items {
		if receivedItemName == "" {
			receivedItemName, receivedItemCode = s.itemAuditIdentity(ctx, tx, line.ItemType, line.ProductID, line.IngredientID)
		}
		if receivedBatchNumber == "" && line.BatchNumber != nil {
			receivedBatchNumber = *line.BatchNumber
		}
	}
	receivedValues := auditIdentity(map[string]any{
		"status":          finalStatus,
		"transfer_number": transfer.TransferNumber,
	}, transfer.TransferNumber, receivedBatchNumber, receivedItemName, receivedItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "RECEIVED", &transfer.TargetOutletID, actorID, trimmedPtr(req.Notes),
		map[string]any{"status": transfer.Status, "transfer_number": transfer.TransferNumber},
		receivedValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if finalStatus == "COMPLETED" {
		companyID, err := s.repo.OutletCompanyID(ctx, tx, transfer.SourceOutletID)
		if err != nil {
			return nil, err
		}
		if err := s.postTransferCompleteJournal(ctx, tx, result, companyID, actorID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit penerimaan transfer: %w", err)
	}
	return result, nil
}

// RejectTransfer refuses a requested transfer. It is separate from Cancel so
// the audit trail keeps the reason distinct and the linked item request lines
// are released in the same transaction.
func (s *Service) RejectTransfer(ctx context.Context, id, reason, actorID string) (*domain.TransferRow, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: alasan penolakan wajib diisi", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	transfer, err := s.repo.GetTransfer(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if transfer.Status != "REQUESTED" && transfer.Status != "DRAFT" {
		return nil, fmt.Errorf("%w: transfer berstatus %s tidak dapat ditolak", ErrInvalidRequest, transfer.Status)
	}
	released, err := s.repo.ReleaseReservationsBySource(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, ref := range released {
		releaseName, releaseCode := s.itemAuditIdentityByID(ctx, tx, ref.ItemType, ref.ItemID)
		releaseValues := auditIdentity(map[string]any{
			"status":   "RELEASED",
			"quantity": ref.Quantity,
		}, transfer.TransferNumber, "", releaseName, releaseCode)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", ref.ID, "RELEASED", &ref.OutletID, actorID, &trimmed,
			map[string]any{"status": "ACTIVE", "quantity": ref.Quantity}, releaseValues); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, "REJECTED", nil); err != nil {
		return nil, err
	}
	if _, err := s.repo.RollbackTransferLinks(ctx, tx, id, "REJECTED"); err != nil {
		return nil, err
	}
	rejectValues := auditIdentity(map[string]any{
		"status":         "REJECTED",
		"reason":         trimmed,
		"released_locks": len(released),
	}, transfer.TransferNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "REJECTED", &transfer.TargetOutletID, actorID, &trimmed,
		map[string]any{"status": transfer.Status, "transfer_number": transfer.TransferNumber}, rejectValues); err != nil {
		return nil, err
	}
	if err := s.revokeSnapshot(ctx, tx, "STOCK_TRANSFER", id, trimmed, actorID); err != nil {
		return nil, err
	}
	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) CancelTransfer(ctx context.Context, id, reason, actorID string) (*domain.TransferRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	transfer, err := s.repo.GetTransfer(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if transfer.Status == "IN_TRANSIT" || transfer.Status == "PARTIALLY_RECEIVED" || transfer.Status == "COMPLETED" {
		return nil, fmt.Errorf("%w: transfer berstatus %s tidak dapat dibatalkan", ErrInvalidRequest, transfer.Status)
	}
	released, err := s.repo.ReleaseReservationsBySource(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, ref := range released {
		releaseName, releaseCode := s.itemAuditIdentityByID(ctx, tx, ref.ItemType, ref.ItemID)
		releaseValues := auditIdentity(map[string]any{
			"status":   "RELEASED",
			"quantity": ref.Quantity,
		}, transfer.TransferNumber, "", releaseName, releaseCode)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", ref.ID, "RELEASED", &ref.OutletID, actorID, trimmedPtr(&reason),
			map[string]any{"status": "ACTIVE", "quantity": ref.Quantity},
			releaseValues); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, "CANCELLED", nil); err != nil {
		return nil, err
	}
	if _, err := s.repo.RollbackTransferLinks(ctx, tx, id, "CANCELLED"); err != nil {
		return nil, err
	}
	cancelValues := auditIdentity(map[string]any{
		"status":         "CANCELLED",
		"released_locks": len(released),
	}, transfer.TransferNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "CANCELLED", &transfer.SourceOutletID, actorID, trimmedPtr(&reason),
		map[string]any{"status": transfer.Status, "transfer_number": transfer.TransferNumber}, cancelValues); err != nil {
		return nil, err
	}

	reasonText := strings.TrimSpace(reason)
	if reasonText == "" {
		reasonText = "Pembatalan transfer stok"
	}
	if err := s.revokeSnapshot(ctx, tx, "STOCK_TRANSFER", id, reasonText, actorID); err != nil {
		return nil, err
	}
	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pembatalan transfer: %w", err)
	}
	return result, nil
}

// transferDamagedLayer is one damaged line received at the destination outlet.
type transferDamagedLayer struct {
	itemType     string
	productID    *int
	ingredientID *int
	batchID      string
	quantity     float64
	unitCost     float64
}

// createTransferDamageWriteOff opens a SUBMITTED write-off for damaged units
// received through an internal transfer. The goods were added to destination
// stock above, so the auto write-off reserves them and drops the Real ATP.
func (s *Service) createTransferDamageWriteOff(ctx context.Context, tx repository.DBTX,
	transfer *domain.TransferRow, layers []transferDamagedLayer,
	req domain.TransferReceiveRequest, actorID string) error {
	if s.writeOffs == nil || len(layers) == 0 {
		return nil
	}
	companyID, err := s.repo.OutletCompanyID(ctx, tx, transfer.TargetOutletID)
	if err != nil {
		return err
	}
	items := make([]wastedomain.AutomatedWriteOffItem, 0, len(layers))
	for _, layer := range layers {
		weightGram := s.repo.ItemWeightGram(ctx, tx, layer.itemType, layer.productID, layer.ingredientID)
		items = append(items, wastedomain.AutomatedWriteOffItem{
			ItemType:        layer.itemType,
			ProductID:       layer.productID,
			IngredientID:    layer.ingredientID,
			BatchID:         layer.batchID,
			Quantity:        decimal.NewFromFloat(layer.quantity),
			EstimatedWeight: decimal.NewFromFloat(layer.quantity * weightGram / 1000),
		})
	}
	sourceID := transfer.ID
	sourceNumber := transfer.TransferNumber
	if req.ShipmentID != nil && strings.TrimSpace(*req.ShipmentID) != "" {
		sourceID = strings.TrimSpace(*req.ShipmentID)
	}
	if req.ShipmentNumber != nil && strings.TrimSpace(*req.ShipmentNumber) != "" {
		sourceNumber = strings.TrimSpace(*req.ShipmentNumber)
	}
	notes := "Barang rusak dalam perjalanan transfer " + transfer.TransferNumber
	if req.CourierName != nil && strings.TrimSpace(*req.CourierName) != "" {
		notes += " (kurir: " + strings.TrimSpace(*req.CourierName) + ")"
	}
	res, err := s.writeOffs.CreateAutomatedWriteOff(ctx, tx, wastedomain.AutomatedWriteOffInput{
		CompanyID:            companyID,
		OutletID:             transfer.TargetOutletID,
		WriteOffReason:       "DAMAGED_IN_TRANSIT",
		ReasonNotes:          notes,
		EvidencePhotoURL:     req.DamageEvidencePhotoURL,
		SourceType:           "DELIVERY_POD",
		SourceDocumentID:     sourceID,
		SourceDocumentNumber: sourceNumber,
		Items:                items,
	}, actorID)
	if err != nil {
		return err
	}
	return s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transfer.ID, "DAMAGE_WRITE_OFF", &transfer.TargetOutletID, actorID,
		&notes, nil, auditIdentity(map[string]any{
			"status":           res.Number,
			"write_off_number": res.Number,
			"source_type":      "Bukti Terima Pengiriman",
			"shipment_number":  sourceNumber,
		}, transfer.TransferNumber, "", "", ""))
}

// createTransferDeviceDamageWriteOff opens a non-stock e-waste write-off for
// devices damaged in transit. Each damaged unit arrives at the destination in
// MAINTENANCE and is logged into the B3 waste book; no batch stock is deducted
// because devices are tracked per unit, not per batch.
func (s *Service) createTransferDeviceDamageWriteOff(ctx context.Context, tx repository.DBTX,
	transfer *domain.TransferRow, deviceIDs []int,
	req domain.TransferReceiveRequest, actorID string) error {
	if s.writeOffs == nil || len(deviceIDs) == 0 {
		return nil
	}
	companyID, err := s.repo.OutletCompanyID(ctx, tx, transfer.TargetOutletID)
	if err != nil {
		return err
	}
	items := make([]wastedomain.AutomatedWriteOffItem, 0, len(deviceIDs))
	for _, deviceID := range deviceIDs {
		id := deviceID
		items = append(items, wastedomain.AutomatedWriteOffItem{
			ItemType: "DEVICE",
			DeviceID: &id,
			Quantity: decimal.NewFromInt(1),
			// Perangkat belum memiliki berat master; 1 kg per unit adalah
			// perkiraan konservatif untuk manifest e-waste dan dapat
			// disesuaikan saat penyerahan limbah.
			EstimatedWeight: decimal.NewFromInt(1),
		})
	}
	sourceID := transfer.ID
	sourceNumber := transfer.TransferNumber
	if req.ShipmentID != nil && strings.TrimSpace(*req.ShipmentID) != "" {
		sourceID = strings.TrimSpace(*req.ShipmentID)
	}
	if req.ShipmentNumber != nil && strings.TrimSpace(*req.ShipmentNumber) != "" {
		sourceNumber = strings.TrimSpace(*req.ShipmentNumber)
	}
	notes := "Perangkat rusak dalam perjalanan transfer " + transfer.TransferNumber
	res, err := s.writeOffs.CreateAutomatedWriteOff(ctx, tx, wastedomain.AutomatedWriteOffInput{
		CompanyID:            companyID,
		OutletID:             transfer.TargetOutletID,
		WriteOffReason:       "DAMAGED_IN_TRANSIT",
		ReasonNotes:          notes,
		EvidencePhotoURL:     req.DamageEvidencePhotoURL,
		SourceType:           "DELIVERY_POD",
		SourceDocumentID:     sourceID,
		SourceDocumentNumber: sourceNumber,
		Items:                items,
	}, actorID)
	if err != nil {
		return err
	}
	return s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transfer.ID, "DAMAGE_WRITE_OFF", &transfer.TargetOutletID, actorID,
		&notes, nil, auditIdentity(map[string]any{
			"status":           res.Number,
			"write_off_number": res.Number,
			"source_type":      "Bukti Terima Pengiriman",
			"shipment_number":  sourceNumber,
			"item_type":        "Perangkat",
		}, transfer.TransferNumber, "", "Perangkat", "DEV"))
}
