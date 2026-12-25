package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

// itemRequestCurrentDate is overridable in tests so anti-backdate validation
// stays deterministic.
var itemRequestCurrentDate = time.Now

var (
	validItemRequestPurposes = map[string]bool{
		"OUTLET_REPLENISHMENT": true, "CLINICAL_SERVICE": true,
		"URGENT_SHORTAGE": true, "CAMPAIGN_EVENT": true, "OTHER": true,
	}
	validUrgencies = map[string]bool{"NORMAL": true, "URGENT": true, "EMERGENCY": true}
)

func (s *Service) ListItemRequests(ctx context.Context, f domain.ItemRequestFilter, outletScope *int) (*PageResult[domain.ItemRequestRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListItemRequests(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.ItemRequestRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetItemRequest(ctx context.Context, id string) (*domain.ItemRequestRow, error) {
	return s.repo.GetItemRequest(ctx, s.repo.DB(), id)
}

func (s *Service) ItemRequestOptions(ctx context.Context) (*domain.ItemRequestOptions, error) {
	return s.repo.ItemRequestOptions(ctx)
}

func (s *Service) ListTriageLines(ctx context.Context, f domain.TriageFilter) (*PageResult[repository.TriageLineRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListTriageLines(ctx, f)
	if err != nil {
		return nil, err
	}
	return &PageResult[repository.TriageLineRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func normalizeItemRequestInput(input *domain.ItemRequestInput) error {
	if input.RequestingOutletID <= 0 {
		return fmt.Errorf("%w: cabang pemohon wajib dipilih", ErrInvalidRequest)
	}
	if input.RequestingDepartmentID <= 0 {
		return fmt.Errorf("%w: departemen pemohon wajib dipilih", ErrInvalidRequest)
	}
	input.Purpose = strings.ToUpper(strings.TrimSpace(input.Purpose))
	if input.Purpose == "" {
		input.Purpose = "OUTLET_REPLENISHMENT"
	}
	if !validItemRequestPurposes[input.Purpose] {
		return fmt.Errorf("%w: tujuan permintaan barang tidak dikenal", ErrInvalidRequest)
	}
	input.Urgency = strings.ToUpper(strings.TrimSpace(input.Urgency))
	if input.Urgency == "" {
		input.Urgency = "NORMAL"
	}
	if !validUrgencies[input.Urgency] {
		return fmt.Errorf("%w: tingkat urgensi harus Normal, Mendesak, atau Darurat", ErrInvalidRequest)
	}
	if err := validateNeededByDate(input.NeededByDate); err != nil {
		return err
	}
	if len(input.Items) == 0 {
		return fmt.Errorf("%w: minimal satu item permintaan", ErrInvalidRequest)
	}
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		switch item.ItemType {
		case "PRODUCT":
			if item.ProductID == nil || *item.ProductID <= 0 {
				return fmt.Errorf("%w: produk pada baris %d belum dipilih", ErrInvalidRequest, i+1)
			}
			item.IngredientID = nil
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID = nil, nil, nil, nil, nil
		case "INGREDIENT":
			if item.IngredientID == nil || *item.IngredientID <= 0 {
				return fmt.Errorf("%w: bahan baku pada baris %d belum dipilih", ErrInvalidRequest, i+1)
			}
			item.ProductID = nil
			item.DeviceType, item.DeviceName, item.DeviceBrand, item.DeviceModel, item.ReferenceDeviceID = nil, nil, nil, nil, nil
		case "DEVICE":
			item.ProductID, item.IngredientID = nil, nil
			item.DeviceType = trimOptionalString(item.DeviceType)
			item.DeviceName = trimOptionalString(item.DeviceName)
			item.DeviceBrand = trimOptionalString(item.DeviceBrand)
			item.DeviceModel = trimOptionalString(item.DeviceModel)
			if item.DeviceName == nil {
				return fmt.Errorf("%w: nama perangkat pada baris %d wajib diisi", ErrInvalidRequest, i+1)
			}
			if item.DeviceType != nil {
				normalized := strings.ToUpper(*item.DeviceType)
				item.DeviceType = &normalized
				if !validDeviceTypes[normalized] {
					return fmt.Errorf("%w: jenis perangkat pada baris %d tidak dikenal", ErrInvalidRequest, i+1)
				}
			}
			if item.ReferenceDeviceID != nil && *item.ReferenceDeviceID <= 0 {
				item.ReferenceDeviceID = nil
			}
		default:
			return fmt.Errorf("%w: jenis item harus Produk, Bahan Baku, atau Perangkat", ErrInvalidRequest)
		}
		if !item.Quantity.GreaterThan(decimal.Zero) {
			return fmt.Errorf("%w: kuantitas pada baris %d harus lebih dari 0", ErrInvalidRequest, i+1)
		}
		if item.UnitID <= 0 {
			return fmt.Errorf("%w: satuan pada baris %d belum dipilih", ErrInvalidRequest, i+1)
		}
	}
	return nil
}

var validDeviceTypes = map[string]bool{
	"POS": true, "EDC": true, "SCANNER": true, "RFID": true, "PRINTER": true, "MEDICAL": true, "OTHER": true,
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateNeededByDate(value *string) error {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return fmt.Errorf("%w: format tanggal perlu tiba tidak valid", ErrInvalidRequest)
	}
	today := itemRequestCurrentDate()
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	if parsed.Before(todayDate) {
		return fmt.Errorf("%w: Tanggal perlu tiba tidak boleh lebih awal dari hari ini.", ErrInvalidRequest)
	}
	return nil
}

func (s *Service) CreateItemRequest(ctx context.Context, input domain.ItemRequestInput, actorID string, outletScope *int) (*domain.ItemRequestRow, error) {
	if err := normalizeItemRequestInput(&input); err != nil {
		return nil, err
	}
	if outletScope != nil {
		input.RequestingOutletID = *outletScope
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	number, err := s.repo.NextItemRequestNumber(ctx, tx)
	if err != nil {
		return nil, err
	}
	id, err := s.repo.CreateItemRequest(ctx, tx, input, number, actorID)
	if err != nil {
		return nil, err
	}
	var total decimal.Decimal
	for _, item := range input.Items {
		total = total.Add(item.Quantity)
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", id, "CREATED", &input.RequestingOutletID, actorID,
		input.Notes, nil, auditIdentity(map[string]any{
			"status": "DRAFT", "item_request_number": number,
			"item_count": len(input.Items), "total_quantity": total,
			"urgency": input.Urgency, "purpose": input.Purpose,
		}, number, "", "", "")); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetItemRequest(ctx, id)
}

func (s *Service) SubmitItemRequest(ctx context.Context, id, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.repo.GetItemRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	if row.Status != "DRAFT" {
		return fmt.Errorf("%w: hanya permintaan berstatus Draf yang dapat diajukan", ErrInvalidRequest)
	}
	if err := validateNeededByDate(row.NeededByDate); err != nil {
		return err
	}
	if _, err := s.repo.UpdateItemRequestStatus(ctx, tx, id, []string{"DRAFT"}, "SUBMITTED", "", actorID, nil); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", id, "SUBMITTED", &row.RequestingOutletID, actorID, nil,
		auditIdentity(map[string]any{"status": row.Status}, row.ItemRequestNumber, "", "", ""),
		auditIdentity(map[string]any{"status": "SUBMITTED"}, row.ItemRequestNumber, "", "", "")); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ValidateItemRequest(ctx context.Context, id, actorID string) error {
	return s.changeItemRequestStatus(ctx, id, actorID, []string{"SUBMITTED"}, "VALIDATED_BY_MANAGER",
		"validated_by_manager_user_id", nil, "VALIDATED")
}

func (s *Service) ApproveItemRequest(ctx context.Context, id, actorID string) error {
	return s.changeItemRequestStatus(ctx, id, actorID, []string{"SUBMITTED", "VALIDATED_BY_MANAGER"}, "APPROVED",
		"approved_by_head_office_user_id", nil, "APPROVED")
}

func (s *Service) RejectItemRequest(ctx context.Context, id, actorID, reason string) error {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return fmt.Errorf("%w: alasan penolakan wajib diisi", ErrInvalidRequest)
	}
	return s.changeItemRequestStatus(ctx, id, actorID, []string{"SUBMITTED", "VALIDATED_BY_MANAGER"}, "REJECTED",
		"", &trimmed, "REJECTED")
}

func (s *Service) CancelItemRequest(ctx context.Context, id, actorID, reason string) error {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return fmt.Errorf("%w: alasan pembatalan wajib diisi", ErrInvalidRequest)
	}
	return s.changeItemRequestStatus(ctx, id, actorID,
		[]string{"DRAFT", "SUBMITTED", "VALIDATED_BY_MANAGER", "APPROVED", "PROCESSING", "PARTIALLY_FULFILLED"},
		"CANCELLED", "", &trimmed, "CANCELLED")
}

func (s *Service) changeItemRequestStatus(ctx context.Context, id, actorID string, from []string, toStatus,
	actorColumn string, reason *string, action string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.repo.GetItemRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	old, err := s.repo.UpdateItemRequestStatus(ctx, tx, id, from, toStatus, actorColumn, actorID, reason)
	if err != nil {
		return err
	}
	oldValues := map[string]any{"status": old, "item_request_number": row.ItemRequestNumber}
	newValues := map[string]any{"status": toStatus, "item_request_number": row.ItemRequestNumber}
	if reason != nil {
		newValues["reason"] = *reason
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", id, action, &row.RequestingOutletID, actorID, reason,
		auditIdentity(oldValues, row.ItemRequestNumber, "", "", ""),
		auditIdentity(newValues, row.ItemRequestNumber, "", "", "")); err != nil {
		return err
	}
	if toStatus == "REJECTED" || toStatus == "CANCELLED" {
		reasonText := "Pembatalan permintaan barang"
		if toStatus == "REJECTED" {
			reasonText = "Penolakan permintaan barang"
		}
		if reason != nil && strings.TrimSpace(*reason) != "" {
			reasonText = strings.TrimSpace(*reason)
		}
		if err := s.revokeSnapshot(ctx, tx, "ITEM_REQUEST", id, reasonText, actorID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) ForwardItemRequest(ctx context.Context, id, actorID, notes string) error {
	trimmed := strings.TrimSpace(notes)
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.repo.GetItemRequest(ctx, tx, id)
	if err != nil {
		return err
	}
	if row.Status != "APPROVED" && row.Status != "PROCESSING" && row.Status != "PARTIALLY_FULFILLED" {
		return fmt.Errorf("%w: hanya permintaan yang disetujui dapat diteruskan ke Purchasing", ErrInvalidRequest)
	}
	old, err := s.repo.ForwardItemRequest(ctx, tx, id, actorID, trimmed)
	if err != nil {
		return err
	}
	var reasonPtr *string
	if trimmed != "" {
		reasonPtr = &trimmed
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", id, "FORWARDED", &row.RequestingOutletID, actorID, reasonPtr,
		auditIdentity(map[string]any{"status": old}, row.ItemRequestNumber, "", "", ""),
		auditIdentity(map[string]any{"status": row.Status, "forwarded_to_purchasing": true}, row.ItemRequestNumber, "", "", "")); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) FulfillItemRequest(ctx context.Context, id string, input domain.FulfillInput, actorID string) (*domain.ItemRequestRow, error) {
	if len(input.Allocations) == 0 {
		return nil, fmt.Errorf("%w: minimal satu alokasi pemenuhan", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.repo.GetItemRequest(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if row.Status != "APPROVED" && row.Status != "PROCESSING" && row.Status != "PARTIALLY_FULFILLED" {
		return nil, fmt.Errorf("%w: permintaan barang berstatus %s belum dapat dipenuhi", ErrInvalidRequest, row.Status)
	}
	items := make(map[string]domain.ItemRequestItemRow, len(row.Items))
	for _, item := range row.Items {
		items[item.ID] = item
	}
	options, err := s.repo.ItemRequestOptions(ctx)
	if err != nil {
		return nil, err
	}
	centralID := 0
	if options.CentralWarehouse != nil {
		centralID = options.CentralWarehouse.ID
	}
	companyID, err := s.repo.ItemRequestCompanyID(ctx, tx, row.RequestingOutletID)
	if err != nil {
		return nil, err
	}

	transferIDs := map[int]string{}
	transferNumbers := map[int]string{}
	transferItems := map[string]string{}
	purchaseRequestID := ""
	var purchaseRequestNumber string

	for _, allocation := range input.Allocations {
		requestItem, ok := items[allocation.ItemRequestItemID]
		if !ok {
			return nil, fmt.Errorf("%w: baris permintaan tidak ditemukan", ErrInvalidRequest)
		}
		if !allocation.Quantity.GreaterThan(decimal.Zero) {
			return nil, fmt.Errorf("%w: kuantitas pemenuhan harus lebih dari 0", ErrInvalidRequest)
		}
		if allocation.Quantity.GreaterThan(requestItem.RemainingQuantity) {
			return nil, fmt.Errorf("%w: kuantitas %s melebihi sisa permintaan %s", ErrInvalidRequest,
				allocation.Quantity.String(), requestItem.RemainingQuantity.String())
		}
		channel := strings.ToUpper(strings.TrimSpace(allocation.Channel))
		sourceOutletID := centralID
		if allocation.SourceOutletID != nil && *allocation.SourceOutletID > 0 {
			sourceOutletID = *allocation.SourceOutletID
		}
		switch channel {
		case "STOCK_TRANSFER":
			if sourceOutletID <= 0 {
				return nil, fmt.Errorf("%w: gudang pusat belum ditandai, pilih cabang asal transfer", ErrInvalidRequest)
			}
			var deviceIDs []int
			if strings.EqualFold(strings.TrimSpace(requestItem.ItemType), "DEVICE") {
				if !allocation.Quantity.Equal(allocation.Quantity.Truncate(0)) || allocation.Quantity.IntPart() < 1 {
					return nil, fmt.Errorf("%w: kuantitas perangkat harus bilangan bulat minimal 1", ErrInvalidRequest)
				}
				deviceIDs = allocation.FulfilledDeviceIDs
				if len(deviceIDs) == 0 && allocation.FulfilledDeviceID != nil {
					deviceIDs = []int{*allocation.FulfilledDeviceID}
				}
			}
			transferID := transferIDs[sourceOutletID]
			if transferID == "" {
				number := movementNumber("TRF")
				created, err := s.repo.CreateStockTransfer(ctx, tx, number, sourceOutletID, row.RequestingOutletID, actorID,
					"Pemenuhan permintaan barang "+row.ItemRequestNumber)
				if err != nil {
					return nil, err
				}
				transferID = created
				transferIDs[sourceOutletID] = created
				transferNumbers[sourceOutletID] = number
			}
			transferItemID, err := s.repo.AddStockTransferItem(ctx, tx, transferID, requestItem, allocation.Quantity, deviceIDs)
			if err != nil {
				return nil, err
			}
			transferItems[requestItem.ID] = transferItemID
			allocation.SourceOutletID = &sourceOutletID
			// inventory.item_request_fulfillments only accepts PRODUCT and
			// INGREDIENT rows, so a DEVICE allocation is recorded through the
			// transfer link that keeps cancellation rollback and delivery sync
			// working exactly like the bulk triage path.
			if strings.EqualFold(strings.TrimSpace(requestItem.ItemType), "DEVICE") {
				if err := s.repo.InsertTransferLink(ctx, tx, id, requestItem.ID, transferID, transferItemID,
					allocation.Quantity, actorID); err != nil {
					return nil, err
				}
			} else if err := s.repo.InsertItemRequestFulfillment(ctx, tx, id, requestItem, allocation,
				transferID, transferItemID, "", "", actorID); err != nil {
				return nil, err
			}
		case "PURCHASE_REQUEST":
			if purchaseRequestID == "" {
				number := movementNumber("PR")
				created, err := s.repo.CreatePurchaseRequestForItemRequest(ctx, tx, number, row, actorID, companyID)
				if err != nil {
					return nil, err
				}
				purchaseRequestID = created
				purchaseRequestNumber = number
			}
			purchaseItemID, err := s.repo.AddPurchaseRequestItem(ctx, tx, purchaseRequestID, requestItem, allocation.Quantity, companyID)
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(strings.TrimSpace(requestItem.ItemType), "DEVICE") {
				if err := s.repo.InsertPurchaseRequestLink(ctx, tx, id, requestItem.ID, purchaseRequestID, purchaseItemID,
					allocation.Quantity, actorID); err != nil {
					return nil, err
				}
			} else if err := s.repo.InsertItemRequestFulfillment(ctx, tx, id, requestItem, allocation,
				"", "", purchaseRequestID, purchaseItemID, actorID); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: kanal pemenuhan harus Transfer Stok atau Permintaan Pembelian", ErrInvalidRequest)
		}
		if err := s.repo.AddItemRequestItemProgress(ctx, tx, requestItem.ID, channel, allocation.Quantity); err != nil {
			return nil, err
		}
	}
	if input.Notes != nil {
		_ = s.repo.SetItemRequestFulfillmentNote(ctx, tx, id, input.Notes)
	}
	nextStatus, err := s.repo.RefreshItemRequestFulfillmentStatus(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	newValues := map[string]any{
		"status": nextStatus, "item_request_number": row.ItemRequestNumber,
	}
	if len(transferIDs) > 0 {
		numbers := make([]string, 0, len(transferIDs))
		for _, number := range transferNumbers {
			numbers = append(numbers, number)
		}
		newValues["stock_transfer_numbers"] = numbers
	}
	if purchaseRequestID != "" {
		newValues["purchase_request_number"] = purchaseRequestNumber
	}
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", id, "FULFILLED", &row.RequestingOutletID, actorID,
		input.Notes, auditIdentity(map[string]any{"status": row.Status}, row.ItemRequestNumber, "", "", ""),
		auditIdentity(newValues, row.ItemRequestNumber, "", "", "")); err != nil {
		return nil, err
	}
	for sourceOutletID, transferID := range transferIDs {
		outlet := sourceOutletID
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transferID, "CREATED", &outlet, actorID, nil,
			nil, map[string]any{"status": "REQUESTED", "item_request_number": row.ItemRequestNumber}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetItemRequest(ctx, id)
}
