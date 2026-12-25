package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
	"github.com/username/project-erp/backend/internal/modules/master/uomconv"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

var (
	ErrNotFound          = repository.ErrNotFound
	ErrDuplicate         = repository.ErrDuplicate
	ErrInsufficientStock = repository.ErrInsufficientStock
	ErrInvalidState      = repository.ErrInvalidState
	ErrInvalidRequest    = errors.New("permintaan inventory tidak valid")
	// ErrInsufficientDeviceUnits maps to HTTP 400 with the exact sentence the
	// triage picker shows when the source warehouse runs out of matching units.
	ErrInsufficientDeviceUnits = repository.ErrInsufficientDeviceUnits
	// ErrInvalidDeviceUnit maps to HTTP 400 when an explicitly picked unit is
	// unavailable or already locked by another transfer.
	ErrInvalidDeviceUnit = repository.ErrInvalidDeviceUnit
)

type Service struct {
	repo *repository.Repository
	// writeOffs is injected at wiring time so opname damage/expiry and delivery
	// POD damage can open a write-off in the same transaction.
	writeOffs WriteOffCreator
	docRevoker docrevoke.Revoker
}

// WriteOffCreator is implemented by the waste service.
type WriteOffCreator interface {
	CreateAutomatedWriteOff(ctx context.Context, tx repository.DBTX, input wastedomain.AutomatedWriteOffInput, actorID string) (*wastedomain.SystemWriteOffResult, error)
}

func (s *Service) SetDocumentRevoker(r docrevoke.Revoker) { s.docRevoker = r }

func (s *Service) revokeSnapshot(ctx context.Context, tx repository.DBTX, docType, sourceRef, reason, actorID string) error {
	if s.docRevoker == nil {
		return nil
	}
	return s.docRevoker.RevokeSnapshot(ctx, tx, docType, sourceRef, reason, actorID)
}

func New(repo *repository.Repository, creators ...WriteOffCreator) *Service {
	svc := &Service{repo: repo}
	if len(creators) > 0 {
		svc.writeOffs = creators[0]
	}
	return svc
}

// auditIdentity decorates an audit payload with the human-readable identifiers
// that the Audit Inventory page renders as badges. Empty values are skipped so
// the SQL COALESCE fallback can still resolve a legacy key.
func auditIdentity(values map[string]any, documentNumber, batchNumber, itemName, itemCode string) map[string]any {
	if values == nil {
		values = make(map[string]any, 4)
	}
	if v := strings.TrimSpace(documentNumber); v != "" {
		values["document_number"] = v
	}
	if v := strings.TrimSpace(batchNumber); v != "" {
		values["batch_number"] = v
	}
	if v := strings.TrimSpace(itemName); v != "" {
		values["item_name"] = v
	}
	if v := strings.TrimSpace(itemCode); v != "" {
		values["item_code"] = v
	}
	return values
}

// itemAuditIdentity resolves an item name/code for audit payloads. Enrichment
// is best-effort: a failed lookup must never abort the business transaction.
func (s *Service) itemAuditIdentity(ctx context.Context, exec repository.DBTX, itemType string, productID, ingredientID *int) (string, string) {
	identity, err := s.repo.GetItemIdentity(ctx, exec, itemType, productID, ingredientID)
	if err != nil || identity == nil {
		return "", ""
	}
	return identity.Name, identity.Code
}

// itemAuditIdentityByID is the same enrichment for callers that only hold the
// generic item id (reservations and expired locks).
func (s *Service) itemAuditIdentityByID(ctx context.Context, exec repository.DBTX, itemType string, itemID int) (string, string) {
	if itemType == "PRODUCT" {
		return s.itemAuditIdentity(ctx, exec, itemType, &itemID, nil)
	}
	return s.itemAuditIdentity(ctx, exec, itemType, nil, &itemID)
}

type PageResult[T any] struct {
	Items   []T   `json:"items"`
	Total   int64 `json:"total"`
	Page    int   `json:"page"`
	Limit   int   `json:"limit"`
	Summary any   `json:"summary,omitempty"`
}

func normalizePage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 20
	}
	return page, limit
}

func (s *Service) ListStocks(ctx context.Context, f domain.StockFilter, outletScope *int) (*PageResult[domain.StockRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	if f.Consolidated {
		items, total, err := s.repo.ListConsolidatedStocks(ctx, f)
		if err != nil {
			return nil, err
		}
		return &PageResult[domain.StockRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
	}
	items, total, err := s.repo.ListStocks(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.StockRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) SearchItems(ctx context.Context, f domain.ItemSearchFilter, outletScope *int) ([]domain.SearchItem, error) {
	if f.OutletID == nil && outletScope != nil {
		f.OutletID = outletScope
	}
	return s.repo.SearchItems(ctx, f)
}

// SetReorderPoint updates the per-outlet minimum stock threshold atomically
// with its audit entry.
func (s *Service) SetReorderPoint(ctx context.Context, stockID string, value float64, reason *string, actorID string) (*domain.StockRow, error) {
	if value < 0 {
		return nil, fmt.Errorf("%w: batas minimum tidak boleh negatif", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row, err := s.repo.GetStockRow(ctx, tx, stockID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateReorderPoint(ctx, tx, stockID, value); err != nil {
		return nil, err
	}
	oldValues := map[string]any{"reorder_point": row.ReorderPoint, "item_name": row.ItemName, "item_code": row.ItemCode}
	newValues := map[string]any{
		"reorder_point": value,
		"item_name":     row.ItemName,
		"item_code":     row.ItemCode,
		"outlet_name":   row.OutletName,
	}
	if err := s.repo.InsertAudit(ctx, tx, "PRODUCT_STOCK", stockID, "UPDATED", &row.OutletID, actorID, trimmedPtr(reason), oldValues, newValues); err != nil {
		return nil, err
	}
	row.ReorderPoint = value
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit batas minimum: %w", err)
	}
	return row, nil
}

func (s *Service) ListBatches(ctx context.Context, f domain.BatchFilter, outletScope *int) (*PageResult[domain.BatchRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListBatches(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.BatchRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) ListMovements(ctx context.Context, f domain.MovementFilter, outletScope *int) (*PageResult[domain.MovementRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListMovements(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.MovementRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) (*PageResult[domain.AuditRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListAuditLogs(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.AuditRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

func (s *Service) Options(ctx context.Context) (*domain.Options, error) { return s.repo.Options(ctx) }

func normalizeItemRefs(itemType string, productID, ingredientID **int) (string, error) {
	t := strings.ToUpper(strings.TrimSpace(itemType))
	if t == "" {
		if *productID != nil {
			t = "PRODUCT"
		} else {
			t = "INGREDIENT"
		}
	}
	switch t {
	case "PRODUCT":
		if *productID == nil {
			return "", fmt.Errorf("%w: produk wajib dipilih", ErrInvalidRequest)
		}
		*ingredientID = nil
	case "INGREDIENT":
		if *ingredientID == nil {
			return "", fmt.Errorf("%w: bahan baku wajib dipilih", ErrInvalidRequest)
		}
		*productID = nil
	default:
		return "", fmt.Errorf("%w: tipe item harus PRODUK atau BAHAN", ErrInvalidRequest)
	}
	return t, nil
}

func resolveOutlet(requested *int, scope *int) (int, error) {
	if requested != nil && *requested > 0 {
		return *requested, nil
	}
	if scope != nil && *scope > 0 {
		return *scope, nil
	}
	return 0, fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidRequest)
}

func itemIDFor(itemType string, productID, ingredientID *int) int {
	if itemType == "PRODUCT" && productID != nil {
		return *productID
	}
	if ingredientID != nil {
		return *ingredientID
	}
	return 0
}

// sameItemRef reports whether a batch item reference matches the requested item.
func sameItemRef(batchProduct, batchIngredient, productID, ingredientID *int) bool {
	if productID != nil {
		return batchProduct != nil && *batchProduct == *productID
	}
	if ingredientID != nil {
		return batchIngredient != nil && *batchIngredient == *ingredientID
	}
	return false
}

// applyInputUnit converts a packaging quantity/cost into the item base unit in
// place. A nil or base input unit is a no-op.
func applyInputUnit(ctx context.Context, exec uomconv.DBTX, itemType string, productID, ingredientID *int, inputUnitID *int, qty *float64, unitCost **float64) error {
	if inputUnitID == nil || *inputUnitID <= 0 {
		return nil
	}
	id := itemIDFor(itemType, productID, ingredientID)
	if id == 0 {
		return fmt.Errorf("%w: item konversi tidak ditemukan", ErrInvalidRequest)
	}
	factor, err := uomconv.FactorFor(ctx, exec, itemType, id, inputUnitID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	*qty = decimal.NewFromFloat(*qty).Mul(factor).InexactFloat64()
	if unitCost != nil && *unitCost != nil {
		converted := decimal.NewFromFloat(**unitCost).Div(factor).InexactFloat64()
		*unitCost = &converted
	}
	return nil
}

func strPtr(s string) *string { return &s }

func trimmedPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func defaultLocation(loc *string) string {
	if loc != nil && strings.TrimSpace(*loc) != "" {
		return strings.ToUpper(strings.TrimSpace(*loc))
	}
	return "MAIN"
}

func movementNumber(prefix string) string {
	return fmt.Sprintf("%s-%s-%06d", prefix, time.Now().Format("20060102"), time.Now().UnixNano()%1000000)
}

func deltaSourceType(movementType string) string {
	switch movementType {
	case "PURCHASE_RECEIPT":
		return "PURCHASE"
	case "RETURN_IN":
		return "RETURN"
	case "TRANSFER_IN":
		return "TRANSFER_IN"
	case "TRANSFER_OUT":
		return "TRANSFER_OUT"
	case "SALE":
		return "SALE"
	case "WASTE":
		return "WASTE"
	case "RECIPE_DEDUCT":
		return "RECIPE_DEDUCT"
	case "BOM_DEDUCT":
		return "BOM_DEDUCT"
	case "OPNAME":
		return "OPNAME"
	default:
		return "ADJUSTMENT"
	}
}

func validMovementType(movementType, direction string) bool {
	inbound := map[string]bool{
		"PURCHASE_RECEIPT": true, "TRANSFER_IN": true, "RETURN_IN": true,
		"ADJUSTMENT": true, "OPNAME": true,
		"ROOM_RELOCATION": true, "MAINTENANCE_IN": true, "ADJUSTMENT_IN": true,
	}
	outbound := map[string]bool{
		"TRANSFER_OUT": true, "SALE": true, "WASTE": true,
		"RECIPE_DEDUCT": true, "BOM_DEDUCT": true, "ADJUSTMENT": true, "OPNAME": true,
		"ROOM_RELOCATION": true, "MAINTENANCE_OUT": true,
	}
	if direction == "IN" {
		return inbound[movementType]
	}
	return outbound[movementType]
}

var deviceMovementActions = map[string]bool{
	"ROOM_RELOCATION": true,
	"MAINTENANCE_OUT": true,
	"MAINTENANCE_IN":  true,
	"ADJUSTMENT_IN":   true,
}

// OpeningBalance records the first batch and stock balance for an item at an outlet.
func (s *Service) OpeningBalance(ctx context.Context, req domain.OpeningBalanceRequest, actorID string, outletScope *int) (*domain.MovementRow, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	itemType, err := normalizeItemRefs(req.ItemType, &req.ProductID, &req.IngredientID)
	if err != nil {
		return nil, err
	}
	if req.Quantity <= 0 {
		return nil, fmt.Errorf("%w: kuantitas saldo awal harus lebih dari 0", ErrInvalidRequest)
	}
	location := defaultLocation(req.LocationCode)
	batchNumber := "OB-SALDO-AWAL"
	if req.BatchNumber != nil && strings.TrimSpace(*req.BatchNumber) != "" {
		batchNumber = strings.ToUpper(strings.TrimSpace(*req.BatchNumber))
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := s.repo.ItemExists(ctx, tx, itemType, req.ProductID, req.IngredientID); err != nil {
		return nil, err
	}
	if err := applyInputUnit(ctx, tx, itemType, req.ProductID, req.IngredientID, req.InputUnitID, &req.Quantity, &req.UnitCost); err != nil {
		return nil, err
	}
	if err := s.repo.EnsureStockRow(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, location, req.ReorderPoint); err != nil {
		return nil, err
	}
	batchID, err := s.repo.UpsertBatch(ctx, tx, itemType, req.ProductID, req.IngredientID, batchNumber, req.SupplierID, req.ManufacturedDate, req.ExpiryDate, req.Quantity)
	if err != nil {
		return nil, err
	}
	if err := s.repo.AddBatchStock(ctx, tx, batchID, outletID, req.Quantity); err != nil {
		return nil, err
	}
	if err := s.repo.AddStock(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, location, req.Quantity); err != nil {
		return nil, err
	}
	openingCost := 0.0
	if req.UnitCost != nil {
		openingCost = *req.UnitCost
	}
	receivedAt := time.Now()
	if err := s.repo.InsertValuationLayer(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, &batchID,
		req.Quantity, openingCost, "FIFO", &receivedAt); err != nil {
		return nil, err
	}

	movementNumberOB := movementNumber("OB")
	movementID, err := s.repo.InsertMovement(ctx, tx, movementNumberOB, nil, outletID, "ADJUSTMENT",
		strPtr("OPENING_BALANCE"), nil, trimmedPtr(req.Reason), actorID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.InsertMovementDetail(ctx, tx, movementID, itemType, req.ProductID, req.IngredientID, req.Quantity, req.UnitCost, &batchID); err != nil {
		return nil, err
	}
	if err := s.repo.InsertDelta(ctx, tx, movementID, itemType, req.ProductID, req.IngredientID, outletID, req.Quantity, "ADJUSTMENT", &batchID); err != nil {
		return nil, err
	}
	itemName, itemCode := s.itemAuditIdentity(ctx, tx, itemType, req.ProductID, req.IngredientID)
	newValues := map[string]any{
		"batch_number":  batchNumber,
		"quantity":      req.Quantity,
		"expiry_date":   req.ExpiryDate,
		"location":      location,
		"movement_type": "SALDO_AWAL",
	}
	newValues = auditIdentity(newValues, movementNumberOB, batchNumber, itemName, itemCode)
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_BATCH", batchID, "CREATED", &outletID, actorID, trimmedPtr(req.Reason), nil, newValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetMovement(ctx, tx, movementID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit saldo awal: %w", err)
	}
	return result, nil
}

// CreateManualMovement posts a manual stock-in or stock-out mutation. Stock-out
// deductions always follow FEFO unless a specific batch is requested.
func (s *Service) CreateManualMovement(ctx context.Context, req domain.ManualMovementRequest, idempotencyKey string, actorID string, outletScope *int) (*domain.MovementRow, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	req.MovementType = strings.ToUpper(strings.TrimSpace(req.MovementType))
	req.Direction = strings.ToUpper(strings.TrimSpace(req.Direction))
	if !validMovementType(req.MovementType, req.Direction) {
		return nil, fmt.Errorf("%w: kombinasi jenis mutasi dan arah tidak valid", ErrInvalidRequest)
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: minimal satu item mutasi", ErrInvalidRequest)
	}
	if idempotencyKey != "" {
		if existing, err := s.repo.FindMovementByIdempotencyKey(ctx, nil, idempotencyKey); err == nil {
			return s.repo.GetMovement(ctx, nil, existing)
		} else if !errors.Is(err, repository.ErrNotFound) {
			return nil, err
		}
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var keyPtr *string
	if idempotencyKey != "" {
		keyPtr = &idempotencyKey
	}
	movementNo := movementNumber("MV")
	movementID, err := s.repo.InsertMovement(ctx, tx, movementNo, keyPtr, outletID, req.MovementType,
		strPtr("MANUAL"), trimmedPtr(req.ReferenceNumber), trimmedPtr(req.Notes), actorID)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) && idempotencyKey != "" {
			_ = tx.Rollback(ctx)
			if existing, findErr := s.repo.FindMovementByIdempotencyKey(ctx, nil, idempotencyKey); findErr == nil {
				return s.repo.GetMovement(ctx, nil, existing)
			}
		}
		return nil, err
	}

	auditItems := make([]map[string]any, 0, len(req.Items))
	firstItemName, firstItemCode, firstBatchNumber := "", "", ""
	for _, raw := range req.Items {
		item := raw
		if deviceMovementActions[req.MovementType] && !strings.EqualFold(strings.TrimSpace(item.ItemType), "DEVICE") {
			return nil, fmt.Errorf("%w: jenis mutasi perangkat hanya berlaku untuk item perangkat", ErrInvalidRequest)
		}
		if strings.EqualFold(strings.TrimSpace(item.ItemType), "DEVICE") {
			auditEntry, deviceName, deviceCode, err := s.postDeviceMovement(ctx, tx, movementID, outletID, req.MovementType, req.Direction, item)
			if err != nil {
				return nil, err
			}
			if firstItemName == "" {
				firstItemName, firstItemCode = deviceName, deviceCode
			}
			auditItems = append(auditItems, auditEntry)
			continue
		}
		itemType, err := normalizeItemRefs(item.ItemType, &item.ProductID, &item.IngredientID)
		if err != nil {
			return nil, err
		}
		if item.Quantity <= 0 {
			return nil, fmt.Errorf("%w: kuantitas item harus lebih dari 0", ErrInvalidRequest)
		}
		if err := s.repo.ItemExists(ctx, tx, itemType, item.ProductID, item.IngredientID); err != nil {
			return nil, err
		}
		if err := applyInputUnit(ctx, tx, itemType, item.ProductID, item.IngredientID, item.InputUnitID, &item.Quantity, &item.UnitCost); err != nil {
			return nil, err
		}
		location := defaultLocation(item.LocationCode)
		if err := s.repo.EnsureStockRow(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID, location, nil); err != nil {
			return nil, err
		}
		itemNameText, itemCodeText := s.itemAuditIdentity(ctx, tx, itemType, item.ProductID, item.IngredientID)
		if firstItemName == "" {
			firstItemName, firstItemCode = itemNameText, itemCodeText
		}

		if req.Direction == "IN" {
			batchNumber := strings.ToUpper(strings.TrimSpace(valueOr(item.BatchNumber, movementNumber("BTH"))))
			batchID, err := s.repo.UpsertBatch(ctx, tx, itemType, item.ProductID, item.IngredientID, batchNumber, item.SupplierID, item.ManufacturedDate, item.ExpiryDate, item.Quantity)
			if err != nil {
				return nil, err
			}
			if firstBatchNumber == "" {
				firstBatchNumber = batchNumber
			}
			if err := s.repo.AddBatchStock(ctx, tx, batchID, outletID, item.Quantity); err != nil {
				return nil, err
			}
			if err := s.repo.AddStock(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID, location, item.Quantity); err != nil {
				return nil, err
			}
			inboundCost := 0.0
			if item.UnitCost != nil {
				inboundCost = *item.UnitCost
			}
			receivedAt := time.Now()
			if err := s.repo.InsertValuationLayer(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID,
				&batchID, item.Quantity, inboundCost, "FIFO", &receivedAt); err != nil {
				return nil, err
			}
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, itemType, item.ProductID, item.IngredientID, item.Quantity, item.UnitCost, &batchID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertDelta(ctx, tx, movementID, itemType, item.ProductID, item.IngredientID, outletID, item.Quantity, deltaSourceType(req.MovementType), &batchID); err != nil {
				return nil, err
			}
			auditItems = append(auditItems, map[string]any{
				"item_type": itemType, "product_id": item.ProductID, "ingredient_id": item.IngredientID,
				"item_name": itemNameText, "item_code": itemCodeText,
				"quantity": item.Quantity, "batch_number": batchNumber, "direction": "IN",
			})
			continue
		}

		stockQty, err := s.repo.GetStockForUpdate(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID, location)
		if err != nil {
			return nil, err
		}
		if stockQty+1e-9 < item.Quantity {
			return nil, fmt.Errorf("%w: stok %s hanya %.4f", ErrInsufficientStock, itemName(item), stockQty)
		}

		type allocation struct {
			batchID     string
			batchNumber string
			quantity    float64
		}
		allocations := make([]allocation, 0)
		remaining := item.Quantity
		if item.BatchID != nil && strings.TrimSpace(*item.BatchID) != "" {
			batchID := strings.TrimSpace(*item.BatchID)
			available, err := s.repo.LockBatchStock(ctx, tx, batchID, outletID)
			if err != nil {
				return nil, err
			}
			if available+1e-9 < remaining {
				return nil, fmt.Errorf("%w: batch terpilih hanya tersedia %.4f", ErrInsufficientStock, available)
			}
			batchNumber := ""
			if batch, err := s.repo.GetBatch(ctx, tx, batchID); err == nil && batch != nil {
				batchNumber = batch.BatchNumber
			}
			allocations = append(allocations, allocation{batchID: batchID, batchNumber: batchNumber, quantity: remaining})
			remaining = 0
		} else {
			lots, err := s.repo.LockFEFOLots(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID, location)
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
				allocations = append(allocations, allocation{batchID: lot.BatchID, batchNumber: lot.BatchNumber, quantity: take})
				remaining -= take
			}
		}
		if remaining > 1e-9 {
			return nil, fmt.Errorf("%w: kekurangan %.4f untuk %s", ErrInsufficientStock, remaining, itemName(item))
		}

		if err := s.repo.AddStock(ctx, tx, itemType, item.ProductID, item.IngredientID, outletID, location, -item.Quantity); err != nil {
			return nil, err
		}
		batchNumberText := ""
		for _, a := range allocations {
			if batchNumberText == "" {
				batchNumberText = a.batchNumber
			}
			if err := s.repo.AddBatchStock(ctx, tx, a.batchID, outletID, -a.quantity); err != nil {
				return nil, fmt.Errorf("%w (batch %s, qty %.4f, lots %+v)", err, a.batchID, a.quantity, allocations)
			}
			cost := item.UnitCost
			if actual, err := s.repo.ConsumeValuationLayers(ctx, tx, itemType, itemIDFor(itemType, item.ProductID, item.IngredientID), outletID, a.quantity, "FIFO"); err != nil {
				return nil, err
			} else if actual > 0 {
				cost = &actual
			}
			if err := s.repo.InsertMovementDetail(ctx, tx, movementID, itemType, item.ProductID, item.IngredientID, a.quantity, cost, &a.batchID); err != nil {
				return nil, err
			}
			batchID := a.batchID
			if err := s.repo.InsertDelta(ctx, tx, movementID, itemType, item.ProductID, item.IngredientID, outletID, -a.quantity, deltaSourceType(req.MovementType), &batchID); err != nil {
				return nil, err
			}
		}
		if firstBatchNumber == "" {
			firstBatchNumber = batchNumberText
		}
		auditItems = append(auditItems, map[string]any{
			"item_type": itemType, "product_id": item.ProductID, "ingredient_id": item.IngredientID,
			"item_name": itemNameText, "item_code": itemCodeText, "batch_number": batchNumberText,
			"quantity": item.Quantity, "direction": "OUT", "fefo_allocations": len(allocations),
		})
	}

	newValues := map[string]any{
		"movement_type":   req.MovementType,
		"direction":       req.Direction,
		"items":           auditItems,
		"reference":       req.ReferenceNumber,
		"movement_number": movementNo,
	}
	newValues = auditIdentity(newValues, movementNo, firstBatchNumber, firstItemName, firstItemCode)
	if err := s.repo.InsertAudit(ctx, tx, "STOCK_MOVEMENT", movementID, "POSTED", &outletID, actorID, trimmedPtr(req.Reason), nil, newValues); err != nil {
		return nil, err
	}

	result, err := s.repo.GetMovement(ctx, tx, movementID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit mutasi stok: %w", err)
	}
	return result, nil
}

// postDeviceMovement applies one non-stock DEVICE action (room relocation,
// maintenance toggle, or inbound adjustment) and appends its movement line.
func (s *Service) postDeviceMovement(ctx context.Context, exec repository.DBTX, movementID string, outletID int,
	movementType, direction string, item domain.ManualMovementItem) (map[string]any, string, string, error) {
	if item.DeviceID == nil || *item.DeviceID <= 0 {
		return nil, "", "", fmt.Errorf("%w: perangkat wajib dipilih", ErrInvalidRequest)
	}
	if !deviceMovementActions[movementType] {
		return nil, "", "", fmt.Errorf("%w: jenis mutasi %s tidak mendukung perangkat", ErrInvalidRequest, movementType)
	}
	if item.Quantity < 1-1e-9 || item.Quantity > 1+1e-9 {
		return nil, "", "", fmt.Errorf("%w: kuantitas perangkat harus tepat 1 unit", ErrInvalidRequest)
	}
	device, err := s.repo.GetMovementDevice(ctx, exec, *item.DeviceID)
	if err != nil {
		return nil, "", "", err
	}
	if device.OutletID != outletID {
		return nil, "", "", fmt.Errorf("%w: perangkat %s bukan milik cabang aktif", ErrInvalidRequest, device.DeviceCode)
	}
	if device.OperationalStatus == "IN_TRANSIT" {
		return nil, "", "", fmt.Errorf("%w: perangkat %s sedang dalam perjalanan", ErrInvalidRequest, device.DeviceCode)
	}
	if device.OperationalStatus == "RETIRED" {
		return nil, "", "", fmt.Errorf("%w: perangkat %s sudah dipensiunkan", ErrInvalidRequest, device.DeviceCode)
	}

	switch movementType {
	case "ROOM_RELOCATION":
		if item.RoomID == nil || *item.RoomID <= 0 {
			return nil, "", "", fmt.Errorf("%w: ruangan tujuan wajib dipilih", ErrInvalidRequest)
		}
		ok, err := s.repo.RoomBelongsToOutlet(ctx, exec, *item.RoomID, outletID)
		if err != nil {
			return nil, "", "", err
		}
		if !ok {
			return nil, "", "", fmt.Errorf("%w: ruangan tujuan tidak berada pada cabang aktif", ErrInvalidRequest)
		}
		if device.RoomID != nil && *device.RoomID == *item.RoomID {
			return nil, "", "", fmt.Errorf("%w: perangkat sudah berada pada ruangan tersebut", ErrInvalidRequest)
		}
		if err := s.repo.UpdateDeviceRoom(ctx, exec, device.ID, *item.RoomID); err != nil {
			return nil, "", "", err
		}
	case "MAINTENANCE_OUT":
		if device.OperationalStatus == "MAINTENANCE" {
			return nil, "", "", fmt.Errorf("%w: perangkat %s sudah dalam perawatan", ErrInvalidRequest, device.DeviceCode)
		}
		if err := s.repo.UpdateDeviceOperationalStatus(ctx, exec, device.ID, "MAINTENANCE"); err != nil {
			return nil, "", "", err
		}
	case "MAINTENANCE_IN":
		if device.OperationalStatus != "MAINTENANCE" {
			return nil, "", "", fmt.Errorf("%w: hanya perangkat dalam perawatan yang dapat diselesaikan", ErrInvalidRequest)
		}
		if err := s.repo.UpdateDeviceOperationalStatus(ctx, exec, device.ID, "AVAILABLE"); err != nil {
			return nil, "", "", err
		}
	case "ADJUSTMENT_IN":
		if err := s.repo.UpdateDeviceOperationalStatus(ctx, exec, device.ID, "AVAILABLE"); err != nil {
			return nil, "", "", err
		}
		if item.RoomID != nil && *item.RoomID > 0 {
			ok, err := s.repo.RoomBelongsToOutlet(ctx, exec, *item.RoomID, outletID)
			if err != nil {
				return nil, "", "", err
			}
			if !ok {
				return nil, "", "", fmt.Errorf("%w: ruangan perangkat tidak berada pada cabang aktif", ErrInvalidRequest)
			}
			if err := s.repo.UpdateDeviceRoom(ctx, exec, device.ID, *item.RoomID); err != nil {
				return nil, "", "", err
			}
		}
	}

	if err := s.repo.InsertDeviceMovementDetail(ctx, exec, movementID, device.ID, device.AcquisitionCost); err != nil {
		return nil, "", "", err
	}
	entry := map[string]any{
		"item_type":   "DEVICE",
		"device_id":   device.ID,
		"device_code": device.DeviceCode,
		"device_name": device.DeviceName,
		"device_type": device.DeviceType,
		"quantity":    1,
		"direction":   direction,
		"action":      movementType,
	}
	if device.SerialNumber != nil {
		entry["serial_number"] = *device.SerialNumber
	}
	if item.RoomID != nil {
		entry["room_id"] = *item.RoomID
	}
	return entry, device.DeviceName, device.DeviceCode, nil
}

// PreviewFEFO returns the batch allocation plan without mutating stock.
func (s *Service) PreviewFEFO(ctx context.Context, req domain.FEFORequest, outletScope *int) (*domain.FEFOResult, error) {
	outletID, err := resolveOutlet(req.OutletID, outletScope)
	if err != nil {
		return nil, err
	}
	itemType, err := normalizeItemRefs(req.ItemType, &req.ProductID, &req.IngredientID)
	if err != nil {
		return nil, err
	}
	if req.Quantity <= 0 {
		return nil, fmt.Errorf("%w: kuantitas harus lebih dari 0", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.repo.ItemExists(ctx, tx, itemType, req.ProductID, req.IngredientID); err != nil {
		return nil, err
	}
	lots, err := s.repo.LockFEFOLots(ctx, tx, itemType, req.ProductID, req.IngredientID, outletID, "MAIN")
	if err != nil {
		return nil, err
	}
	result := &domain.FEFOResult{Requested: req.Quantity, Allocations: []domain.FEFOAllocation{}}
	remaining := req.Quantity
	for _, lot := range lots {
		if remaining <= 1e-9 {
			break
		}
		take := lot.Quantity
		if take > remaining {
			take = remaining
		}
		result.Allocations = append(result.Allocations, domain.FEFOAllocation{
			BatchID: lot.BatchID, BatchNumber: lot.BatchNumber, ExpiryDate: lot.ExpiryDate,
			Quantity: take, Remaining: lot.Quantity - take,
		})
		result.Allocated += take
		remaining -= take
	}
	if remaining > 1e-9 {
		result.Shortage = remaining
	}
	return result, nil
}

// SetBatchQuarantine activates or quarantines a batch.
func (s *Service) SetBatchQuarantine(ctx context.Context, batchID string, active bool, reason *string, actorID string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	batch, err := s.repo.GetBatch(ctx, tx, batchID)
	if err != nil {
		return err
	}
	if err := s.repo.SetBatchActive(ctx, tx, batchID, active); err != nil {
		return err
	}
	action := "UPDATED"
	itemNameText, itemCodeText := s.itemAuditIdentity(ctx, tx, batch.ItemType, batch.ProductID, batch.IngredientID)
	oldValues := map[string]any{"is_active": batch.IsActive, "batch_number": batch.BatchNumber}
	newValues := auditIdentity(map[string]any{"is_active": active, "batch_number": batch.BatchNumber},
		"", batch.BatchNumber, itemNameText, itemCodeText)
	if err := s.repo.InsertAudit(ctx, tx, "ITEM_BATCH", batchID, action, nil, actorID, trimmedPtr(reason), oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func valueOr(v *string, fallback string) string {
	if v != nil && strings.TrimSpace(*v) != "" {
		return *v
	}
	return fallback
}

func itemName(item domain.ManualMovementItem) string {
	if item.ProductID != nil {
		return fmt.Sprintf("produk #%d", *item.ProductID)
	}
	if item.IngredientID != nil {
		return fmt.Sprintf("bahan #%d", *item.IngredientID)
	}
	return "item"
}
