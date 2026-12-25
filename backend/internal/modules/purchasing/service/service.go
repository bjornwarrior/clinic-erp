package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
	wastedomain "github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

var (
	ErrNotFound     = repository.ErrNotFound
	ErrDuplicate    = repository.ErrDuplicate
	ErrInvalidState = repository.ErrInvalidState
	ErrInvalidInput = repository.ErrInvalidInput
)

type Service struct {
	repo *repository.Repository
	// writeOffs is injected at wiring time so the QC destroy-on-site pipeline
	// can create a non-stock write-off in the same DBTX.
	writeOffs WriteOffCreator
	// docRevoker is injected at wiring time to revoke QR snapshots atomically.
	docRevoker docrevoke.Revoker
}

// WriteOffCreator is implemented by the waste service.
type WriteOffCreator interface {
	CreateDestroyOnSiteWriteOff(ctx context.Context, tx repository.DBTX, input wastedomain.DestroyOnSiteInput, actorID string) (*wastedomain.SystemWriteOffResult, error)
}

// SetDocumentRevoker wires the same-transaction snapshot revocation hook.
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

func validateItemReference(itemType string, productID, ingredientID *int) error {
	switch strings.ToUpper(strings.TrimSpace(itemType)) {
	case "PRODUCT":
		if productID == nil || *productID <= 0 || ingredientID != nil {
			return fmt.Errorf("%w: referensi produk tidak valid", ErrInvalidInput)
		}
	case "INGREDIENT":
		if ingredientID == nil || *ingredientID <= 0 || productID != nil {
			return fmt.Errorf("%w: referensi bahan baku tidak valid", ErrInvalidInput)
		}
	case "DEVICE":
		if productID != nil || ingredientID != nil {
			return fmt.Errorf("%w: referensi perangkat tidak boleh memakai produk/bahan", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: jenis item harus Produk, Bahan Baku, atau Perangkat", ErrInvalidInput)
	}
	return nil
}

func positive(value decimal.Decimal) bool { return value.GreaterThan(decimal.Zero) }

func nonNegative(value decimal.Decimal) bool { return !value.LessThan(decimal.Zero) }

func round4(value decimal.Decimal) decimal.Decimal { return value.Round(4) }

var validDeviceTypes = map[string]bool{
	"POS": true, "EDC": true, "SCANNER": true, "RFID": true, "PRINTER": true, "MEDICAL": true, "OTHER": true,
}

func trimOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// normalizeDeviceMetadata trims device fields and clears them for non-device
// lines. Device lines always require a human readable name.
func normalizeDeviceMetadata(itemType string, deviceType, deviceName, deviceBrand, deviceModel **string) error {
	if !strings.EqualFold(strings.TrimSpace(itemType), "DEVICE") {
		*deviceType, *deviceName, *deviceBrand, *deviceModel = nil, nil, nil, nil
		return nil
	}
	*deviceType = trimOptional(*deviceType)
	*deviceName = trimOptional(*deviceName)
	*deviceBrand = trimOptional(*deviceBrand)
	*deviceModel = trimOptional(*deviceModel)
	if *deviceName == nil {
		return fmt.Errorf("%w: nama perangkat wajib diisi", ErrInvalidInput)
	}
	if *deviceType != nil {
		normalized := strings.ToUpper(**deviceType)
		*deviceType = &normalized
		if !validDeviceTypes[normalized] {
			return fmt.Errorf("%w: jenis perangkat tidak dikenal", ErrInvalidInput)
		}
	}
	return nil
}

// inheritDeviceMetadataFromRequest fills empty PO device fields with the
// specification recorded on the source purchase request line, so PR-to-PO
// conversion never loses the device description.
func inheritDeviceMetadataFromRequest(item *domain.PurchaseOrderItemInput, ref *domain.PurchaseRequestItemRow) {
	if ref == nil {
		return
	}
	if trimOptional(item.DeviceType) == nil {
		item.DeviceType = cloneString(ref.DeviceType)
	}
	if trimOptional(item.DeviceName) == nil {
		item.DeviceName = cloneString(ref.DeviceName)
	}
	if trimOptional(item.DeviceBrand) == nil {
		item.DeviceBrand = cloneString(ref.DeviceBrand)
	}
	if trimOptional(item.DeviceModel) == nil {
		item.DeviceModel = cloneString(ref.DeviceModel)
	}
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func deviceNameMatches(a, b *string) bool {
	if a == nil || b == nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(*a), strings.TrimSpace(*b))
}

func sameItemRef(aType string, aProduct, aIngredient *int, bType string, bProduct, bIngredient *int) bool {
	if aType != bType {
		return false
	}
	if aType == "PRODUCT" {
		return aProduct != nil && bProduct != nil && *aProduct == *bProduct
	}
	if aType == "DEVICE" {
		return true
	}
	return aIngredient != nil && bIngredient != nil && *aIngredient == *bIngredient
}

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

func (s *Service) Options(ctx context.Context, userID string) (*domain.Options, error) {
	return s.repo.Options(ctx, userID)
}

func (s *Service) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) (*PageResult[domain.AuditLogRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListAuditLogs(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.AuditLogRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func intersectScope(requested int, outletScope *int) int {
	if outletScope != nil {
		return *outletScope
	}
	return requested
}

func validateReason(reason *string, label string) (string, error) {
	if reason == nil || strings.TrimSpace(*reason) == "" {
		return "", fmt.Errorf("%w: %s wajib diisi", ErrInvalidInput, label)
	}
	return strings.TrimSpace(*reason), nil
}

func strPtr(value string) *string { return &value }
