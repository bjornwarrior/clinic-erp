package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

func (s *Service) ListSerialNumbers(ctx context.Context, f domain.SerialNumberFilter, outletScope *int) (*PageResult[domain.SerialNumberRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListSerialNumbers(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.SerialNumberRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) CreateSerialNumber(ctx context.Context, req domain.SerialNumberCreateRequest, actorID string, outletScope *int) (*domain.SerialNumberRow, error) {
	if req.ProductID <= 0 || strings.TrimSpace(req.SerialNumber) == "" {
		return nil, fmt.Errorf("%w: produk dan nomor seri wajib diisi", ErrInvalidRequest)
	}
	outletID := req.OutletID
	if outletID == nil {
		outletID = outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repo.ItemExists(ctx, tx, "PRODUCT", &req.ProductID, nil); err != nil {
		return nil, err
	}
	var batchID *string
	batchNumber := ""
	if req.BatchID != nil && strings.TrimSpace(*req.BatchID) != "" {
		id := strings.TrimSpace(*req.BatchID)
		batch, err := s.repo.GetBatch(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if batch.ItemType != "PRODUCT" || batch.ProductID == nil || *batch.ProductID != req.ProductID {
			return nil, fmt.Errorf("%w: batch tidak sesuai dengan produk", ErrInvalidRequest)
		}
		batchID = &id
		batchNumber = batch.BatchNumber
	}
	id, err := s.repo.InsertSerialNumber(ctx, tx, req.ProductID, req.SerialNumber, batchID, outletID,
		datePtr(req.WarrantyStart), datePtr(req.WarrantyEnd))
	if err != nil {
		return nil, err
	}
	itemName, itemCode := s.itemAuditIdentity(ctx, tx, "PRODUCT", &req.ProductID, nil)
	serialValues := auditIdentity(map[string]any{
		"serial_number": req.SerialNumber,
		"product_id":    req.ProductID,
		"status":        "IN_STOCK",
	}, req.SerialNumber, batchNumber, itemName, itemCode)
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_SERIAL", id, "CREATED", outletID, actorID, nil,
		nil, serialValues); err != nil {
		return nil, err
	}
	result, err := s.repo.GetSerialNumber(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit registrasi nomor seri: %w", err)
	}
	return result, nil
}

func (s *Service) UpdateSerialNumber(ctx context.Context, id string, req domain.SerialNumberUpdateRequest, actorID string) (*domain.SerialNumberRow, error) {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	before, err := s.repo.GetSerialNumber(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	var status *string
	if req.Status != nil {
		v := strings.ToUpper(strings.TrimSpace(*req.Status))
		status = &v
	}
	if err := s.repo.UpdateSerialNumber(ctx, tx, id, status, req.OutletID, datePtr(req.BatchID),
		datePtr(req.WarrantyStart), datePtr(req.WarrantyEnd)); err != nil {
		return nil, err
	}
	batchNumber := ""
	if before.BatchNumber != nil {
		batchNumber = *before.BatchNumber
	}
	oldValues := auditIdentity(map[string]any{"status": before.Status, "warranty_end": before.WarrantyEnd},
		before.SerialNumber, batchNumber, before.ProductName, before.ProductCode)
	newValues := auditIdentity(map[string]any{
		"status":        req.Status,
		"warranty_end":  req.WarrantyEnd,
		"serial_number": before.SerialNumber,
	}, before.SerialNumber, batchNumber, before.ProductName, before.ProductCode)
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_SERIAL", id, "UPDATED", before.OutletID, actorID, nil, oldValues, newValues); err != nil {
		return nil, err
	}
	result, err := s.repo.GetSerialNumber(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pembaruan nomor seri: %w", err)
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// Idempotent offline delta sync
// ---------------------------------------------------------------------------
