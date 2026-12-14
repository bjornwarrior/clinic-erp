package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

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
		expiredName, expiredCode := s.itemAuditIdentityByID(ctx, tx, e.ItemType, e.ItemID)
		expiredValues := auditIdentity(map[string]any{
			"status":   "EXPIRED",
			"quantity": e.Quantity,
		}, "", "", expiredName, expiredCode)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", e.ID, "RELEASED", &e.OutletID, e.ActorID, &reason,
			map[string]any{"status": "ACTIVE", "quantity": e.Quantity},
			expiredValues); err != nil {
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
		expiredName, expiredCode := s.itemAuditIdentityByID(ctx, tx, e.ItemType, e.ItemID)
		expiredValues := auditIdentity(map[string]any{
			"status":   "EXPIRED",
			"quantity": e.Quantity,
		}, "", "", expiredName, expiredCode)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", e.ID, "RELEASED", &e.OutletID, e.ActorID, &reason,
			map[string]any{"status": "ACTIVE", "quantity": e.Quantity},
			expiredValues); err != nil {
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
	batchNumber := ""
	if req.BatchID != nil {
		if batch, err := s.repo.GetBatch(ctx, tx, *req.BatchID); err == nil && batch != nil {
			batchNumber = batch.BatchNumber
		}
	}
	itemName, itemCode := s.itemAuditIdentity(ctx, tx, itemType, req.ProductID, req.IngredientID)
	documentNumber := ""
	if req.ReferenceNumber != nil {
		documentNumber = *req.ReferenceNumber
	}
	newValues := auditIdentity(map[string]any{
		"quantity":         req.Quantity,
		"reservation_type": req.ReservationType,
		"source_type":      req.SourceType,
		"reference_number": req.ReferenceNumber,
		"status":           "ACTIVE",
	}, documentNumber, batchNumber, itemName, itemCode)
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
	batchNumber := ""
	if res.BatchNumber != nil {
		batchNumber = *res.BatchNumber
	}
	documentNumber := ""
	if res.ReferenceNumber != nil {
		documentNumber = *res.ReferenceNumber
	}
	releasedValues := auditIdentity(map[string]any{
		"status":   "RELEASED",
		"quantity": res.Quantity,
	}, documentNumber, batchNumber, res.ItemName, res.ItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_RESERVATION", id, "RELEASED", &res.OutletID, actorID, trimmedPtr(&reason),
		map[string]any{"status": res.Status, "quantity": res.Quantity},
		releasedValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---------------------------------------------------------------------------
// Inter-branch transfers
// ---------------------------------------------------------------------------
