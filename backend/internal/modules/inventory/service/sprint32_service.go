package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

// ---------------------------------------------------------------------------
// Reservations (Real ATP lock engine)
// ---------------------------------------------------------------------------

func defaultReservationExpiry(reservationType string, now time.Time) *time.Time {
	var d time.Time
	switch strings.ToUpper(strings.TrimSpace(reservationType)) {
	case "HOLD", "ORDER":
		d = now.Add(2 * time.Hour)
	case "TREATMENT":
		d = now.Add(24 * time.Hour)
	case "TRANSFER":
		d = now.Add(48 * time.Hour)
	default:
		return nil
	}
	return &d
}

func parseTimePtr(raw *string, fallback *time.Time) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return fallback, nil
	}
	value := strings.TrimSpace(*raw)
	layouts := []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("%w: format waktu tidak valid", ErrInvalidRequest)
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

// releaseExpiredForItem performs the lazy auto-release of expired locks for one
// item before availability is validated.
func (s *Service) releaseExpiredForItem(ctx context.Context, tx repository.DBTX, outletID int, itemType string, itemID int) (int, error) {
	expired, err := s.repo.ListExpiredReservations(ctx, tx, &outletID, itemType, itemID)
	if err != nil {
		return 0, err
	}
	for _, e := range expired {
		if err := s.repo.SetReservationStatus(ctx, tx, e.ID, "EXPIRED"); err != nil {
			return 0, err
		}
		if err := s.repo.AddReservedQuantity(ctx, tx, e.ItemType, e.ItemID, e.OutletID, -e.Quantity); err != nil {
			return 0, err
		}
		reason := "Kedaluwarsa otomatis"
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", e.ID, "RELEASED", &e.OutletID, e.ActorID, &reason,
			map[string]any{"status": "ACTIVE", "quantity": e.Quantity},
			map[string]any{"status": "EXPIRED", "quantity": e.Quantity}); err != nil {
			return 0, err
		}
	}
	return len(expired), nil
}

// ReleaseExpiredReservations is the background ticker body: it releases every
// expired active lock and returns how many were released.
func (s *Service) ReleaseExpiredReservations(ctx context.Context) (int, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	expired, err := s.repo.ListExpiredReservations(ctx, tx, nil, "", 0)
	if err != nil {
		return 0, err
	}
	for _, e := range expired {
		if err := s.repo.SetReservationStatus(ctx, tx, e.ID, "EXPIRED"); err != nil {
			return 0, err
		}
		if err := s.repo.AddReservedQuantity(ctx, tx, e.ItemType, e.ItemID, e.OutletID, -e.Quantity); err != nil {
			return 0, err
		}
		reason := "Kedaluwarsa otomatis (worker)"
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", e.ID, "RELEASED", &e.OutletID, e.ActorID, &reason,
			map[string]any{"status": "ACTIVE", "quantity": e.Quantity},
			map[string]any{"status": "EXPIRED", "quantity": e.Quantity}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit pelepasan reservasi: %w", err)
	}
	return len(expired), nil
}

func (s *Service) ListReservations(ctx context.Context, f domain.ReservationFilter, outletScope *int) (*PageResult[domain.ReservationRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	if _, err := s.ReleaseExpiredReservations(ctx); err != nil {
		return nil, err
	}
	items, total, err := s.repo.ListReservations(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.ReservationRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) CreateReservation(ctx context.Context, req domain.ReservationCreateRequest, actorID string, outletScope *int) (*domain.ReservationRow, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	itemType, err := normalizeItemRefs(req.ItemType, &req.ProductID, &req.IngredientID)
	if err != nil {
		return nil, err
	}
	if req.Quantity <= 0 {
		return nil, fmt.Errorf("%w: kuantitas kunci harus lebih dari 0", ErrInvalidRequest)
	}
	req.ReservationType = strings.ToUpper(strings.TrimSpace(req.ReservationType))
	req.SourceType = strings.ToUpper(strings.TrimSpace(req.SourceType))
	itemID := itemIDFor(itemType, req.ProductID, req.IngredientID)

	expiry, err := parseTimePtr(req.ExpiresAt, defaultReservationExpiry(req.ReservationType, time.Now()))
	if err != nil {
		return nil, err
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if req.BatchID != nil && strings.TrimSpace(*req.BatchID) != "" {
		batchID := strings.TrimSpace(*req.BatchID)
		if err := s.repo.BatchExists(ctx, tx, batchID); err != nil {
			return nil, err
		}
		batch, err := s.repo.GetBatch(ctx, tx, batchID)
		if err != nil {
			return nil, err
		}
		if batch.ItemType != itemType || itemIDFor(itemType, batch.ProductID, batch.IngredientID) != itemID {
			return nil, fmt.Errorf("%w: batch tidak sesuai dengan item", ErrInvalidRequest)
		}
		req.BatchID = &batchID
	} else {
		req.BatchID = nil
	}

	if _, err := s.releaseExpiredForItem(ctx, tx, outletID, itemType, itemID); err != nil {
		return nil, err
	}
	atp, err := s.repo.EffectiveATP(ctx, tx, itemType, itemID, outletID)
	if err != nil {
		return nil, err
	}
	if atp+1e-9 < req.Quantity {
		return nil, fmt.Errorf("%w: stok tersedia %.4f", ErrInsufficientStock, atp)
	}

	resID, err := s.repo.InsertReservation(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, req.BatchID,
		req.Quantity, req.ReservationType, req.SourceType, trimmedPtr(req.SourceID), trimmedPtr(req.ReferenceNumber),
		expiry, trimmedPtr(req.Notes), actorID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.AddReservedQuantity(ctx, tx, itemType, itemID, outletID, req.Quantity); err != nil {
		return nil, err
	}
	newValues := map[string]any{
		"quantity":         req.Quantity,
		"reservation_type": req.ReservationType,
		"source_type":      req.SourceType,
		"reference_number": req.ReferenceNumber,
		"status":           "ACTIVE",
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", resID, "RESERVED", &outletID, actorID, trimmedPtr(req.Notes), nil, newValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetReservation(ctx, tx, resID, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reservasi stok: %w", err)
	}
	return result, nil
}

func (s *Service) ReleaseReservation(ctx context.Context, id, reason, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	res, err := s.repo.GetReservation(ctx, tx, id, true)
	if err != nil {
		return err
	}
	if res.Status != "ACTIVE" {
		return fmt.Errorf("%w: reservasi sudah tidak aktif", ErrInvalidRequest)
	}
	if err := s.repo.SetReservationStatus(ctx, tx, id, "RELEASED"); err != nil {
		return err
	}
	itemID := itemIDFor(res.ItemType, res.ProductID, res.IngredientID)
	if err := s.repo.AddReservedQuantity(ctx, tx, res.ItemType, itemID, res.OutletID, -res.Quantity); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", id, "RELEASED", &res.OutletID, actorID, trimmedPtr(&reason),
		map[string]any{"status": res.Status, "quantity": res.Quantity},
		map[string]any{"status": "RELEASED", "quantity": res.Quantity}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------
// Inter-branch transfers
// ---------------------------------------------------------------------------

func (s *Service) ListTransfers(ctx context.Context, f domain.TransferFilter) (*PageResult[domain.TransferRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListTransfers(ctx, f)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.TransferRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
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

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	number := movementNumber("TRF")
	transferID, err := s.repo.InsertTransfer(ctx, tx, number, sourceID, req.TargetOutletID, actorID, status, trimmedPtr(req.Notes))
	if err != nil {
		return nil, err
	}
	for _, raw := range req.Items {
		item := raw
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
		if _, err := s.repo.InsertTransferItem(ctx, tx, transferID, itemType, item.ProductID, item.IngredientID,
			trimmedPtr(item.BatchID), item.Quantity, 0, nil); err != nil {
			return nil, err
		}
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transferID, "CREATED", &sourceID, actorID, trimmedPtr(req.Notes),
		nil, map[string]any{
			"transfer_number":  number,
			"source_outlet_id": sourceID,
			"target_outlet_id": req.TargetOutletID,
			"status":           status,
			"line_count":       len(req.Items),
		}); err != nil {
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
	requested := map[atpKey]float64{}
	order := make([]atpKey, 0, len(transfer.Items))
	for _, item := range transfer.Items {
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
		if atp+1e-9 < requested[k] {
			return nil, fmt.Errorf("%w: stok tersedia %.4f, dibutuhkan %.4f", ErrInsufficientStock, atp, requested[k])
		}
	}

	expiry := time.Now().Add(48 * time.Hour)
	for _, item := range transfer.Items {
		itemID := itemIDFor(item.ItemType, item.ProductID, item.IngredientID)
		ref := transfer.TransferNumber
		resID, err := s.repo.InsertReservation(ctx, tx, item.ItemType, item.ProductID, item.IngredientID,
			transfer.SourceOutletID, item.BatchID, item.QuantityRequested, "TRANSFER", "TRANSFER",
			&transfer.ID, &ref, &expiry, nil, actorID)
		if err != nil {
			return nil, err
		}
		if err := s.repo.AddReservedQuantity(ctx, tx, item.ItemType, itemID, transfer.SourceOutletID, item.QuantityRequested); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", resID, "RESERVED", &transfer.SourceOutletID, actorID, &ref,
			nil, map[string]any{"quantity": item.QuantityRequested, "reservation_type": "TRANSFER", "transfer_id": transfer.ID}); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, "APPROVED", &actorID); err != nil {
		return nil, err
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "APPROVED", &transfer.SourceOutletID, actorID, nil,
		map[string]any{"status": transfer.Status},
		map[string]any{"status": "APPROVED", "reserved_until": expiry.Format(time.RFC3339)}); err != nil {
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
	if err := s.repo.UpsertShipment(ctx, tx, id, req.CourierID, trimmedPtr(req.TrackingNumber),
		datePtr(req.EstimatedArrival), trimmedPtr(req.Notes)); err != nil {
		return nil, err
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

	if err := s.repo.SetTransferStatus(ctx, tx, id, "IN_TRANSIT", nil); err != nil {
		return nil, err
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "SHIPPED", &transfer.SourceOutletID, actorID, trimmedPtr(req.Notes),
		map[string]any{"status": transfer.Status},
		map[string]any{"status": "IN_TRANSIT", "tracking_number": req.TrackingNumber, "courier_id": req.CourierID}); err != nil {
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
			receivedAt := time.Now()
			if err := s.repo.InsertValuationLayer(ctx, tx, line.ItemType, line.ProductID, line.IngredientID,
				transfer.TargetOutletID, &batch.ID, recvReq.QuantityReceived, unitCost, "FIFO", &receivedAt); err != nil {
				return nil, err
			}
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

	if err := s.repo.MarkShipmentReceived(ctx, tx, id); err != nil {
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
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "RECEIVED", &transfer.TargetOutletID, actorID, trimmedPtr(req.Notes),
		map[string]any{"status": transfer.Status},
		map[string]any{"status": finalStatus}); err != nil {
		return nil, err
	}

	result, err := s.repo.GetTransfer(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit penerimaan transfer: %w", err)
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
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", ref.ID, "RELEASED", &ref.OutletID, actorID, trimmedPtr(&reason),
			map[string]any{"status": "ACTIVE", "quantity": ref.Quantity},
			map[string]any{"status": "RELEASED", "quantity": ref.Quantity}); err != nil {
			return nil, err
		}
	}
	if err := s.repo.SetTransferStatus(ctx, tx, id, "CANCELLED", nil); err != nil {
		return nil, err
	}
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", id, "CANCELLED", &transfer.SourceOutletID, actorID, trimmedPtr(&reason),
		map[string]any{"status": transfer.Status}, map[string]any{"status": "CANCELLED", "released_locks": len(released)}); err != nil {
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

// deterministicSourceID generates a stable UUID for offline deltas that omit a
// document id, so the unique idempotency index still applies.
func deterministicSourceID(syncBatchID, sourceType, itemType string, itemID int) string {
	seed := fmt.Sprintf("%s|%s|%s|%d", syncBatchID, sourceType, itemType, itemID)
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(seed)).String()
}
