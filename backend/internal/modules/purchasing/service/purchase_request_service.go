package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

// currentDate is overridable in tests so anti-backdate validation stays deterministic.
var currentDate = time.Now

var validPurposes = map[string]bool{
	"STOCK_REPLENISHMENT": true, "OUTLET_REQUISITION": true, "PROJECT": true, "MAINTENANCE": true, "OTHER": true,
}
var validUrgencies = map[string]bool{"NORMAL": true, "URGENT": true, "EMERGENCY": true}
var validPriorities = map[string]bool{"LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true}

func (s *Service) ListPurchaseRequests(ctx context.Context, f domain.PurchaseRequestFilter, outletScope *int) (*PageResult[domain.PurchaseRequestRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListPurchaseRequests(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.PurchaseRequestRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetPurchaseRequest(ctx context.Context, id string) (*domain.PurchaseRequestRow, error) {
	return s.repo.GetPurchaseRequest(ctx, s.repo.DB(), id)
}

func (s *Service) validatePurchaseRequest(input *domain.PurchaseRequestInput) error {
	input.Purpose = strings.ToUpper(strings.TrimSpace(input.Purpose))
	input.Urgency = strings.ToUpper(strings.TrimSpace(input.Urgency))
	input.Priority = strings.ToUpper(strings.TrimSpace(input.Priority))
	if !validPurposes[input.Purpose] {
		return fmt.Errorf("%w: tujuan permintaan tidak dikenal", ErrInvalidInput)
	}
	if !validUrgencies[input.Urgency] {
		return fmt.Errorf("%w: tingkat urgensi tidak dikenal", ErrInvalidInput)
	}
	if !validPriorities[input.Priority] {
		return fmt.Errorf("%w: prioritas tidak dikenal", ErrInvalidInput)
	}
	if input.RequestingDepartmentID <= 0 || input.DestinationOutletID <= 0 || input.BuyerCompanyID <= 0 {
		return fmt.Errorf("%w: departemen, cabang, dan PT pembeli wajib dipilih", ErrInvalidInput)
	}
	if len(input.Items) == 0 {
		return fmt.Errorf("%w: permintaan pembelian minimal memiliki satu item", ErrInvalidInput)
	}
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		if err := validateItemReference(item.ItemType, item.ProductID, item.IngredientID); err != nil {
			return err
		}
		if err := normalizeDeviceMetadata(item.ItemType, &item.DeviceType, &item.DeviceName, &item.DeviceBrand, &item.DeviceModel); err != nil {
			return err
		}
		if item.UnitID <= 0 {
			return fmt.Errorf("%w: satuan item wajib dipilih", ErrInvalidInput)
		}
		if !positive(item.QuantityRequested) {
			return fmt.Errorf("%w: kuantitas permintaan harus lebih dari 0", ErrInvalidInput)
		}
		if item.BuyerCompanyID <= 0 {
			item.BuyerCompanyID = input.BuyerCompanyID
		}
	}
	if input.ExpectedDeliveryDate != nil && strings.TrimSpace(*input.ExpectedDeliveryDate) == "" {
		input.ExpectedDeliveryDate = nil
	}
	if input.ExpectedDeliveryDate != nil {
		raw := strings.TrimSpace(*input.ExpectedDeliveryDate)
		expected, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return fmt.Errorf("%w: format tanggal perlu tiba harus YYYY-MM-DD", ErrInvalidInput)
		}
		now := currentDate()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		if expected.Before(today) {
			return fmt.Errorf("%w: tanggal perlu tiba tidak boleh lebih awal dari hari ini", ErrInvalidInput)
		}
		normalized := expected.Format("2006-01-02")
		input.ExpectedDeliveryDate = &normalized
	}
	return nil
}

func (s *Service) CreatePurchaseRequest(ctx context.Context, input domain.PurchaseRequestInput, actorID string, outletScope *int) (string, error) {
	if err := s.validatePurchaseRequest(&input); err != nil {
		return "", err
	}
	if outletScope != nil && input.DestinationOutletID != *outletScope {
		input.DestinationOutletID = *outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	number, err := s.repo.NextDocumentNumber(ctx, tx, "purchasing.purchase_requests", "purchase_request_number", "PR")
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreatePurchaseRequest(ctx, tx, input, number, actorID, outletScope)
	if err != nil {
		return "", err
	}
	newValues := auditIdentity(map[string]any{
		"purchase_request_number": number,
		"status":                  "DRAFT",
		"purpose":                 input.Purpose,
		"urgency":                 input.Urgency,
		"priority":                input.Priority,
		"item_count":              len(input.Items),
	}, number, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, "CREATED", actorID, &input.DestinationOutletID, nil, nil, newValues); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit permintaan pembelian: %w", err)
	}
	return id, nil
}

func (s *Service) UpdatePurchaseRequest(ctx context.Context, id string, input domain.PurchaseRequestInput, actorID string, outletScope *int) error {
	if err := s.validatePurchaseRequest(&input); err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	old, err := s.repo.GetPurchaseRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	if outletScope != nil && old.DestinationOutletID != *outletScope {
		return ErrNotFound
	}
	if old.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya draf yang dapat diubah", ErrInvalidState)
	}
	if err := s.repo.UpdatePurchaseRequest(ctx, tx, id, input); err != nil {
		return err
	}
	oldValues := map[string]any{"status": old.Status, "item_count": old.ItemCount}
	newValues := auditIdentity(map[string]any{"status": "DRAFT", "item_count": len(input.Items)}, old.PurchaseRequestNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, "UPDATED", actorID, &old.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) SubmitPurchaseRequest(ctx context.Context, id, actorID string) error {
	return s.purchaseRequestTransition(ctx, id, actorID, "SUBMITTED", "DRAFT", "submit")
}

func (s *Service) ApprovePurchaseRequestLevel1(ctx context.Context, id, actorID string) error {
	return s.purchaseRequestApproval(ctx, id, actorID, 1)
}

func (s *Service) ApprovePurchaseRequestLevel2(ctx context.Context, id, actorID string) error {
	return s.purchaseRequestApproval(ctx, id, actorID, 2)
}

func (s *Service) RejectPurchaseRequest(ctx context.Context, id, actorID string, reason *string) error {
	trimmed, err := validateReason(reason, "alasan penolakan")
	if err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	request, err := s.repo.GetPurchaseRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SetPurchaseRequestApproval(ctx, tx, id, 0, actorID, false, &trimmed); err != nil {
		return err
	}
	if _, err := s.repo.RollbackPurchaseRequestLinks(ctx, tx, id, "REJECTED"); err != nil {
		return err
	}
	oldValues := map[string]any{"status": request.Status}
	newValues := auditIdentity(map[string]any{"status": "REJECTED", "rejection_reason": trimmed}, request.PurchaseRequestNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, "REJECTED", actorID, &request.DestinationOutletID, &trimmed, oldValues, newValues); err != nil {
		return err
	}
	if err := s.revokeSnapshot(ctx, tx, "PURCHASE_REQUEST", id, trimmed, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) CancelPurchaseRequest(ctx context.Context, id, actorID string, reason *string) error {
	trimmed, err := validateReason(reason, "alasan pembatalan")
	if err != nil {
		return err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	request, err := s.repo.GetPurchaseRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	allowed := map[string]bool{"DRAFT": true, "SUBMITTED": true, "APPROVED": true}
	if !allowed[request.Status] {
		return fmt.Errorf("%w: permintaan pembelian dengan status %s tidak dapat dibatalkan", ErrInvalidState, request.Status)
	}
	if request.Status == "APPROVED" {
		hasPO, err := s.repo.HasActivePurchaseOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if hasPO {
			return fmt.Errorf("%w: permintaan pembelian sudah diproses menjadi PO aktif; batalkan PO terkait terlebih dahulu", ErrInvalidState)
		}
	}
	if err := s.repo.UpdatePurchaseRequestStatus(ctx, tx, id, []string{request.Status}, "CANCELLED"); err != nil {
		return err
	}
	if _, err := s.repo.RollbackPurchaseRequestLinks(ctx, tx, id, "CANCELLED"); err != nil {
		return err
	}
	oldValues := map[string]any{"status": request.Status}
	newValues := auditIdentity(map[string]any{"status": "CANCELLED", "cancellation_reason": trimmed}, request.PurchaseRequestNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, "CANCELLED", actorID, &request.DestinationOutletID, &trimmed, oldValues, newValues); err != nil {
		return err
	}
	if err := s.revokeSnapshot(ctx, tx, "PURCHASE_REQUEST", id, trimmed, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) purchaseRequestTransition(ctx context.Context, id, actorID, toStatus string, fromStatuses ...string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	request, err := s.repo.GetPurchaseRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	from := fromStatuses[:len(fromStatuses)-1]
	action := fromStatuses[len(fromStatuses)-1]
	if err := s.repo.UpdatePurchaseRequestStatus(ctx, tx, id, from, toStatus); err != nil {
		return err
	}
	oldValues := map[string]any{"status": request.Status}
	newValues := auditIdentity(map[string]any{"status": toStatus}, request.PurchaseRequestNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, strings.ToUpper(action), actorID, &request.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) purchaseRequestApproval(ctx context.Context, id, actorID string, level int) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	request, err := s.repo.GetPurchaseRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SetPurchaseRequestApproval(ctx, tx, id, level, actorID, true, nil); err != nil {
		return err
	}
	target := "SUBMITTED"
	if level == 2 {
		target = "APPROVED"
	}
	oldValues := map[string]any{"status": request.Status}
	newValues := auditIdentity(map[string]any{
		"status": target, "approval_level": level,
	}, request.PurchaseRequestNumber, "", "", "")
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_REQUEST", id, "APPROVED", actorID, &request.DestinationOutletID, nil, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ApprovedPurchaseRequests(ctx context.Context, outletScope *int) ([]domain.PurchaseRequestRow, error) {
	return s.repo.ApprovedPurchaseRequests(ctx, outletScope)
}
