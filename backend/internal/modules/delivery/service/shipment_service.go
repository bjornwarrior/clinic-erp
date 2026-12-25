package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/repository"
	inventorydomain "github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

var (
	ErrNotFound     = repository.ErrNotFound
	ErrDuplicate    = repository.ErrDuplicate
	ErrInvalidState = repository.ErrInvalidState
	ErrInvalidInput = repository.ErrInvalidInput
)

// TransferService is the slice of the inventory transfer service the delivery
// module needs to keep stock mutations, transfer status and item request
// fulfilment in sync. It is injected at wiring time so the delivery repository
// never mutates inventory stock on its own.
type TransferService interface {
	GetTransfer(ctx context.Context, id string) (*inventorydomain.TransferRow, error)
	ShipTransfer(ctx context.Context, id string, req inventorydomain.TransferShipRequest, actorID string) (*inventorydomain.TransferRow, error)
	ReceiveTransfer(ctx context.Context, id string, req inventorydomain.TransferReceiveRequest, actorID string) (*inventorydomain.TransferRow, error)
}

type Service struct {
	repo       *repository.Repository
	transfers  TransferService
	docRevoker docrevoke.Revoker
}

func (s *Service) SetDocumentRevoker(r docrevoke.Revoker) { s.docRevoker = r }

func (s *Service) revokeSnapshot(ctx context.Context, tx repository.DBTX, docType, sourceRef, reason, actorID string) error {
	if s.docRevoker == nil {
		return nil
	}
	return s.docRevoker.RevokeSnapshot(ctx, tx, docType, sourceRef, reason, actorID)
}

func New(repo *repository.Repository, transfers ...TransferService) *Service {
	svc := &Service{repo: repo}
	if len(transfers) > 0 {
		svc.transfers = transfers[0]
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

func round4(value decimal.Decimal) decimal.Decimal { return value.Round(4) }

var validReferenceTypes = map[string]bool{
	"PURCHASE_ORDER": true, "GOODS_RECEIPT": true, "SALES_ORDER": true,
	"STOCK_TRANSFER": true, "FULFILLMENT_ORDER": true, "DEBIT_NOTE": true, "MANUAL": true,
}

var validScopes = map[string]bool{
	"INTERNAL_TRANSFER": true, "EXTERNAL_INBOUND": true, "EXTERNAL_OUTBOUND": true,
}

// deriveScope maps a reference document to its default shipping scope.
func deriveScope(referenceType string) string {
	switch strings.ToUpper(strings.TrimSpace(referenceType)) {
	case "STOCK_TRANSFER":
		return "INTERNAL_TRANSFER"
	case "PURCHASE_ORDER", "GOODS_RECEIPT":
		return "EXTERNAL_INBOUND"
	default:
		return "EXTERNAL_OUTBOUND"
	}
}

func blankPtr(value *string) bool {
	return value == nil || strings.TrimSpace(*value) == ""
}

var validFreightTypes = map[string]bool{
	"BASE_FREIGHT": true, "FUEL_SURCHARGE": true, "INSURANCE": true,
	"LOADING_UNLOADING": true, "CUSTOMS_DUTY": true, "PACKING_FEE": true, "OTHER": true,
}

var validAllocationMethods = map[string]bool{
	"BY_VOLUME": true, "BY_WEIGHT": true, "BY_QUANTITY": true, "BY_VALUE": true,
}

var validBearer = map[string]bool{"BUYER": true, "SELLER": true, "CUSTOMER": true}

func (s *Service) ListShipments(ctx context.Context, f domain.ShipmentFilter, outletScope *int) (*PageResult[domain.ShipmentRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, summary, err := s.repo.ListShipments(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.ShipmentRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit, Summary: summary}, nil
}

func (s *Service) GetShipment(ctx context.Context, id string) (*domain.ShipmentRow, error) {
	return s.repo.GetShipment(ctx, s.repo.DB(), id)
}

func (s *Service) Options(ctx context.Context) (*domain.Options, error) { return s.repo.Options(ctx) }

// SearchReferences powers the AJAX reference picker across all shippable documents
// (when scope is empty or ALL) or filtered to one explicit shipment scope.
func (s *Service) SearchReferences(ctx context.Context, f domain.ReferenceSearchFilter) ([]domain.ReferenceOption, error) {
	f.Scope = strings.ToUpper(strings.TrimSpace(f.Scope))
	if f.Scope == "" || f.Scope == "ALL" {
		f.Scope = "ALL"
	} else if !validScopes[f.Scope] {
		return nil, fmt.Errorf("%w: cakupan referensi pengiriman tidak dikenal", ErrInvalidInput)
	}
	if f.Limit <= 0 {
		f.Limit = 15
	}
	return s.repo.SearchReferences(ctx, f)
}

// GetReferenceDetail exposes one reference document with its item lines.
func (s *Service) GetReferenceDetail(ctx context.Context, referenceType, referenceID string) (*domain.ReferenceDetail, error) {
	referenceType = strings.ToUpper(strings.TrimSpace(referenceType))
	if !validReferenceTypes[referenceType] {
		return nil, fmt.Errorf("%w: jenis referensi pengiriman tidak dikenal", ErrInvalidInput)
	}
	if strings.TrimSpace(referenceID) == "" {
		return nil, fmt.Errorf("%w: dokumen referensi wajib dipilih", ErrInvalidInput)
	}
	return s.repo.GetReferenceDetail(ctx, referenceType, referenceID)
}

var scopeReferenceTypes = map[string]bool{
	"PURCHASE_ORDER": true, "GOODS_RECEIPT": true, "STOCK_TRANSFER": true, "DEBIT_NOTE": true,
}

// prepareShipment normalizes the scope, backfills outlets/vendor/partner data
// from the selected reference, and auto-fills the driver/vehicle from an
// internal courier fleet. Source/target outlets are never trusted from input
// when a reference document already defines them.
func (s *Service) prepareShipment(ctx context.Context, input *domain.ShipmentInput, outletScope *int) error {
	input.ReferenceType = strings.ToUpper(strings.TrimSpace(input.ReferenceType))
	if !validReferenceTypes[input.ReferenceType] {
		return fmt.Errorf("%w: jenis referensi pengiriman tidak dikenal", ErrInvalidInput)
	}
	input.ShipmentScope = strings.ToUpper(strings.TrimSpace(input.ShipmentScope))
	if input.ShipmentScope == "" {
		input.ShipmentScope = deriveScope(input.ReferenceType)
	}
	if !validScopes[input.ShipmentScope] {
		return fmt.Errorf("%w: cakupan pengiriman tidak dikenal", ErrInvalidInput)
	}
	if input.ReferenceType == "MANUAL" && strings.TrimSpace(input.ReferenceID) == "" {
		input.ReferenceID = uuid.NewString()
	}
	var refDetail *domain.ReferenceDetail
	if strings.TrimSpace(input.ReferenceID) != "" && scopeReferenceTypes[input.ReferenceType] {
		detail, err := s.repo.GetReferenceDetail(ctx, input.ReferenceType, input.ReferenceID)
		if err != nil {
			return err
		}
		refDetail = detail
		switch input.ShipmentScope {
		case "INTERNAL_TRANSFER":
			if input.SourceOutletID == nil {
				input.SourceOutletID = detail.SourceOutletID
			}
			if input.TargetOutletID == nil {
				input.TargetOutletID = detail.TargetOutletID
			}
		case "EXTERNAL_INBOUND":
			if input.TargetOutletID == nil {
				input.TargetOutletID = detail.TargetOutletID
			}
			if input.VendorID == nil {
				input.VendorID = detail.VendorID
			}
			if blankPtr(input.ExternalPartyName) {
				input.ExternalPartyName = detail.PartnerName
			}
			if blankPtr(input.ExternalPartyAddress) {
				input.ExternalPartyAddress = detail.PartnerAddress
			}
			if blankPtr(input.ExternalPartyPhone) {
				input.ExternalPartyPhone = detail.PartnerPhone
			}
		case "EXTERNAL_OUTBOUND":
			if input.SourceOutletID == nil {
				input.SourceOutletID = detail.SourceOutletID
			}
			if input.VendorID == nil {
				input.VendorID = detail.VendorID
			}
			if blankPtr(input.ExternalPartyName) {
				input.ExternalPartyName = detail.PartnerName
			}
			if blankPtr(input.ExternalPartyAddress) {
				input.ExternalPartyAddress = detail.PartnerAddress
			}
			if blankPtr(input.ExternalPartyPhone) {
				input.ExternalPartyPhone = detail.PartnerPhone
			}
		}
	}
	if refDetail != nil {
		if input.CompanyID <= 0 && refDetail.CompanyID != nil {
			input.CompanyID = *refDetail.CompanyID
		}
		// Lengkapi metadata perangkat dari baris referensi agar surat jalan
		// tetap menampilkan nama/tipe perangkat meski belum ada unit fisik
		// terdaftar (mis. PO sebelum GRN).
		deviceDetails := make([]domain.ReferenceItem, 0)
		byDeviceID := make(map[int]domain.ReferenceItem)
		for _, line := range refDetail.Items {
			if !strings.EqualFold(strings.TrimSpace(line.ItemType), "DEVICE") {
				continue
			}
			deviceDetails = append(deviceDetails, line)
			if line.DeviceID != nil {
				byDeviceID[*line.DeviceID] = line
			}
		}
		used := make(map[string]bool)
		for i := range input.Items {
			item := &input.Items[i]
			item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
			if item.ItemType != "DEVICE" {
				continue
			}
			var matched *domain.ReferenceItem
			if item.DeviceID != nil {
				if line, ok := byDeviceID[*item.DeviceID]; ok {
					matched = &line
					used[line.ID] = true
				}
			} else {
				for j := range deviceDetails {
					if used[deviceDetails[j].ID] {
						continue
					}
					matched = &deviceDetails[j]
					used[matched.ID] = true
					break
				}
			}
			if matched == nil {
				continue
			}
			if blankPtr(item.DeviceName) {
				item.DeviceName = matched.DeviceName
			}
			if blankPtr(item.DeviceType) {
				item.DeviceType = matched.DeviceType
			}
			if blankPtr(item.SerialNumber) {
				item.SerialNumber = matched.SerialNumber
			}
			if item.UnitID <= 0 {
				item.UnitID = matched.UnitID
			}
		}
	}
	if outletScope != nil && input.ShipmentScope != "EXTERNAL_INBOUND" && input.SourceOutletID == nil {
		input.SourceOutletID = outletScope
	}
	switch input.ShipmentScope {
	case "EXTERNAL_INBOUND":
		input.SourceOutletID = nil
	case "EXTERNAL_OUTBOUND":
		input.TargetOutletID = nil
	}
	if input.CourierID > 0 {
		fleet, err := s.repo.CourierFleet(ctx, s.repo.DB(), input.CourierID)
		if err != nil {
			return err
		}
		if strings.EqualFold(fleet.CourierType, "INTERNAL") {
			if blankPtr(input.DriverName) {
				input.DriverName = fleet.DriverName
			}
			if blankPtr(input.DriverPhone) {
				input.DriverPhone = fleet.DriverPhone
			}
			if blankPtr(input.VehiclePlateNumber) {
				input.VehiclePlateNumber = fleet.VehiclePlateNumber
			}
			if blankPtr(input.VehicleType) {
				input.VehicleType = fleet.VehicleType
			}
		}
	}
	return nil
}

func validateScopeOutlets(input *domain.ShipmentInput) error {
	switch input.ShipmentScope {
	case "INTERNAL_TRANSFER":
		if input.SourceOutletID == nil || input.TargetOutletID == nil {
			return fmt.Errorf("%w: transfer internal wajib memiliki cabang asal dan tujuan", ErrInvalidInput)
		}
		if *input.SourceOutletID == *input.TargetOutletID {
			return fmt.Errorf("%w: cabang asal dan tujuan transfer tidak boleh sama", ErrInvalidInput)
		}
	case "EXTERNAL_INBOUND":
		if input.TargetOutletID == nil {
			return fmt.Errorf("%w: pengiriman masuk wajib memiliki cabang tujuan", ErrInvalidInput)
		}
		if input.VendorID == nil || *input.VendorID <= 0 {
			return fmt.Errorf("%w: pengiriman masuk wajib memiliki vendor asal", ErrInvalidInput)
		}
	case "EXTERNAL_OUTBOUND":
		if input.SourceOutletID == nil {
			return fmt.Errorf("%w: pengiriman keluar wajib memiliki cabang asal", ErrInvalidInput)
		}
		if blankPtr(input.ExternalPartyName) {
			return fmt.Errorf("%w: nama penerima eksternal wajib diisi", ErrInvalidInput)
		}
		if blankPtr(input.ExternalPartyAddress) {
			return fmt.Errorf("%w: alamat penerima eksternal wajib diisi", ErrInvalidInput)
		}
	}
	return nil
}

func (s *Service) ListAuditLogs(ctx context.Context, f domain.AuditFilter, outletScope *int) (*PageResult[domain.AuditLogRow], error) {
	f.Page, f.Limit = normalizePage(f.Page, f.Limit)
	items, total, err := s.repo.ListAuditLogs(ctx, f, outletScope)
	if err != nil {
		return nil, err
	}
	return &PageResult[domain.AuditLogRow]{Items: items, Total: total, Page: f.Page, Limit: f.Limit}, nil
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

func (s *Service) validateInput(ctx context.Context, input *domain.ShipmentInput) (decimal.Decimal, decimal.Decimal, error) {
	input.ReferenceType = strings.ToUpper(strings.TrimSpace(input.ReferenceType))
	if !validReferenceTypes[input.ReferenceType] {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: jenis referensi pengiriman tidak dikenal", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ReferenceID) == "" {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: dokumen referensi wajib dipilih", ErrInvalidInput)
	}
	input.ShipmentScope = strings.ToUpper(strings.TrimSpace(input.ShipmentScope))
	if input.ShipmentScope == "" {
		input.ShipmentScope = deriveScope(input.ReferenceType)
	}
	if !validScopes[input.ShipmentScope] {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: cakupan pengiriman tidak dikenal", ErrInvalidInput)
	}
	if err := validateScopeOutlets(input); err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	if input.CourierID <= 0 || input.CompanyID <= 0 {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: perusahaan dan kurir wajib dipilih", ErrInvalidInput)
	}
	if strings.TrimSpace(input.OriginAddress) == "" || strings.TrimSpace(input.DestinationAddress) == "" {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: alamat asal dan tujuan wajib diisi", ErrInvalidInput)
	}
	if input.TotalPackages <= 0 {
		input.TotalPackages = 1
	}
	if len(input.Items) == 0 {
		return decimal.Zero, decimal.Zero, fmt.Errorf("%w: surat jalan minimal memiliki satu item", ErrInvalidInput)
	}
	totalWeight, totalVolume := decimal.Zero, decimal.Zero
	for i := range input.Items {
		item := &input.Items[i]
		item.ItemType = strings.ToUpper(strings.TrimSpace(item.ItemType))
		if err := validateItemReference(item.ItemType, item.ProductID, item.IngredientID); err != nil {
			return decimal.Zero, decimal.Zero, err
		}
		if item.ItemType == "DEVICE" {
			if item.DeviceID != nil {
				if *item.DeviceID <= 0 {
					return decimal.Zero, decimal.Zero, fmt.Errorf("%w: unit perangkat tidak valid", ErrInvalidInput)
				}
				device, err := s.repo.FindDevice(ctx, s.repo.DB(), *item.DeviceID)
				if err != nil {
					return decimal.Zero, decimal.Zero, err
				}
				if item.UnitID <= 0 {
					item.UnitID = device.UnitID
				}
				if blankPtr(item.DeviceName) {
					name := device.Name
					item.DeviceName = &name
				}
				if blankPtr(item.DeviceType) && strings.TrimSpace(device.DeviceType) != "" {
					deviceType := device.DeviceType
					item.DeviceType = &deviceType
				}
				if blankPtr(item.SerialNumber) {
					item.SerialNumber = device.SerialNumber
				}
				if input.ShipmentScope == "INTERNAL_TRANSFER" &&
					!item.QuantityShipped.Equal(decimal.NewFromInt(1)) {
					return decimal.Zero, decimal.Zero, fmt.Errorf("%w: kuantitas kirim perangkat harus 1 unit", ErrInvalidInput)
				}
			} else {
				if input.ShipmentScope == "INTERNAL_TRANSFER" {
					return decimal.Zero, decimal.Zero, fmt.Errorf("%w: perangkat wajib memilih unit terdaftar", ErrInvalidInput)
				}
				if blankPtr(item.DeviceName) {
					fallbackName := "Perangkat"
					item.DeviceName = &fallbackName
				}
			}
		}
		if item.UnitID <= 0 || !item.QuantityShipped.GreaterThan(decimal.Zero) {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%w: satuan dan kuantitas kirim wajib valid", ErrInvalidInput)
		}
		if item.UnitValueAmount.LessThan(decimal.Zero) || item.WeightGram.LessThan(decimal.Zero) || item.VolumeCubicCentimeter.LessThan(decimal.Zero) {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%w: nilai, berat, dan volume tidak boleh negatif", ErrInvalidInput)
		}
		totalWeight = totalWeight.Add(item.QuantityShipped.Mul(item.WeightGram))
		totalVolume = totalVolume.Add(item.QuantityShipped.Mul(item.VolumeCubicCentimeter))
	}
	for i := range input.FreightCosts {
		cost := &input.FreightCosts[i]
		cost.CostType = strings.ToUpper(strings.TrimSpace(cost.CostType))
		cost.PaymentBearer = strings.ToUpper(strings.TrimSpace(cost.PaymentBearer))
		cost.CurrencyCode = strings.ToUpper(strings.TrimSpace(cost.CurrencyCode))
		if cost.CurrencyCode == "" {
			cost.CurrencyCode = "IDR"
		}
		if !cost.ExchangeRate.GreaterThan(decimal.Zero) {
			cost.ExchangeRate = decimal.NewFromInt(1)
		}
		if !validFreightTypes[cost.CostType] {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%w: komponen biaya pengiriman tidak dikenal", ErrInvalidInput)
		}
		if !validBearer[cost.PaymentBearer] {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%w: penanggung biaya pengiriman harus Pembeli, Penjual, atau Pelanggan", ErrInvalidInput)
		}
		if cost.Amount.LessThan(decimal.Zero) {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%w: nominal biaya pengiriman tidak boleh negatif", ErrInvalidInput)
		}
	}
	return round4(totalWeight), round4(totalVolume), nil
}

func (s *Service) CreateShipment(ctx context.Context, input domain.ShipmentInput, actorID string, outletScope *int) (string, error) {
	if err := s.prepareShipment(ctx, &input, outletScope); err != nil {
		return "", err
	}
	totalWeight, totalVolume, err := s.validateInput(ctx, &input)
	if err != nil {
		return "", err
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	number, err := s.repo.NextShipmentNumber(ctx, tx)
	if err != nil {
		return "", err
	}
	id, err := s.repo.CreateShipment(ctx, tx, input, number, actorID, totalWeight, totalVolume)
	if err != nil {
		return "", err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "CREATED", actorID, input.SourceOutletID, input.Notes,
		nil, map[string]any{
			"status": "DRAFT", "shipment_number": number, "reference_type": input.ReferenceType,
			"reference_number": input.ReferenceID, "item_count": len(input.Items),
		}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit surat jalan: %w", err)
	}
	return id, nil
}

func (s *Service) AddFreightCost(ctx context.Context, id string, input domain.FreightCostInput, actorID string) error {
	input.CostType = strings.ToUpper(strings.TrimSpace(input.CostType))
	input.PaymentBearer = strings.ToUpper(strings.TrimSpace(input.PaymentBearer))
	if !validFreightTypes[input.CostType] || !validBearer[input.PaymentBearer] {
		return fmt.Errorf("%w: komponen biaya atau penanggung biaya tidak dikenal", ErrInvalidInput)
	}
	if input.Amount.LessThan(decimal.Zero) {
		return fmt.Errorf("%w: nominal biaya tidak boleh negatif", ErrInvalidInput)
	}
	if strings.TrimSpace(input.CurrencyCode) == "" {
		input.CurrencyCode = "IDR"
	}
	if !input.ExchangeRate.GreaterThan(decimal.Zero) {
		input.ExchangeRate = decimal.NewFromInt(1)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	shipment, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return err
	}
	if shipment.Status == "DELIVERED" || shipment.Status == "CANCELLED" {
		return fmt.Errorf("%w: biaya tidak dapat diubah pada pengiriman %s", ErrInvalidState, shipment.Status)
	}
	if err := s.repo.AddFreightCost(ctx, tx, id, shipment.CompanyID, input); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "FREIGHT_ADDED", actorID, shipment.SourceOutletID, input.Notes,
		nil, map[string]any{"shipment_number": shipment.ShipmentNumber, "cost_type": input.CostType, "amount": input.Amount}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) ManifestShipment(ctx context.Context, id, actorID string) error {
	return s.transition(ctx, id, actorID, "MANIFESTED", "MANIFESTED")
}

func (s *Service) DispatchShipment(ctx context.Context, id, actorID string) error {
	shipment, err := s.repo.GetShipment(ctx, s.repo.DB(), id)
	if err != nil {
		return err
	}
	if shipment.ReferenceType == "STOCK_TRANSFER" && s.transfers != nil {
		if err := s.dispatchTransfer(ctx, shipment, actorID); err != nil {
			return err
		}
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DispatchShipment(ctx, tx, id); err != nil {
		return err
	}
	if err := s.repo.MarkTransferInTransit(ctx, tx, id); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "DISPATCHED", actorID, current.SourceOutletID, nil,
		map[string]any{"status": current.Status},
		map[string]any{"status": "IN_TRANSIT", "shipment_number": current.ShipmentNumber, "reference_number": current.ReferenceNumber}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// dispatchTransfer runs the inventory transfer shipping mutation (source stock
// deduction, reservation consumption and status transition) before the delivery
// document is dispatched. It is idempotent: a transfer that is already in
// transit is left untouched.
func (s *Service) dispatchTransfer(ctx context.Context, shipment *domain.ShipmentRow, actorID string) error {
	if shipment.ReferenceID == "" {
		return nil
	}
	transfer, err := s.transfers.GetTransfer(ctx, shipment.ReferenceID)
	if err != nil {
		return err
	}
	switch transfer.Status {
	case "IN_TRANSIT", "PARTIALLY_RECEIVED", "COMPLETED":
		return nil
	case "REQUESTED", "DRAFT", "REJECTED", "CANCELLED":
		return fmt.Errorf("%w: transfer berstatus %s harus disetujui sebelum diberangkatkan", ErrInvalidState, transfer.Status)
	}
	items := make([]inventorydomain.TransferShipItem, 0, len(shipment.Items))
	for _, item := range shipment.Items {
		transferItemID := resolveTransferItemID(item, transfer.Items)
		if transferItemID == "" {
			continue
		}
		items = append(items, inventorydomain.TransferShipItem{
			ID:           transferItemID,
			QuantitySent: item.QuantityShipped.InexactFloat64(),
		})
	}
	shippingCost := decimal.Zero
	for _, cost := range shipment.FreightCosts {
		amount := cost.Amount
		if cost.ExchangeRate.GreaterThan(decimal.Zero) {
			amount = amount.Mul(cost.ExchangeRate)
		}
		shippingCost = shippingCost.Add(amount)
	}
	_, err = s.transfers.ShipTransfer(ctx, transfer.ID, inventorydomain.TransferShipRequest{
		CourierID:        &shipment.CourierID,
		TrackingNumber:   shipment.TrackingNumber,
		EstimatedArrival: nil,
		Notes:            shipment.Notes,
		ShippingCost:     shippingCost.InexactFloat64(),
		Items:            items,
	}, actorID)
	return err
}

func resolveTransferItemID(item domain.ShipmentItemRow, items []inventorydomain.TransferItem) string {
	if item.StockTransferItemID != nil && strings.TrimSpace(*item.StockTransferItemID) != "" {
		return strings.TrimSpace(*item.StockTransferItemID)
	}
	for _, candidate := range items {
		if candidate.ItemType != item.ItemType {
			continue
		}
		if item.ProductID != nil && (candidate.ProductID == nil || *candidate.ProductID != *item.ProductID) {
			continue
		}
		if item.IngredientID != nil && (candidate.IngredientID == nil || *candidate.IngredientID != *item.IngredientID) {
			continue
		}
		if item.BatchID != nil && (candidate.BatchID == nil || *candidate.BatchID != *item.BatchID) {
			continue
		}
		if item.DeviceID != nil && (candidate.DeviceID == nil || *candidate.DeviceID != *item.DeviceID) {
			continue
		}
		return candidate.ID
	}
	return ""
}

func (s *Service) DeliverShipment(ctx context.Context, id string, input domain.DeliverInput, actorID string) error {
	input.ReceivedByName = strings.TrimSpace(input.ReceivedByName)
	if input.ReceivedByName == "" {
		return fmt.Errorf("%w: nama penerima wajib diisi", ErrInvalidInput)
	}
	shipment, err := s.repo.GetShipment(ctx, s.repo.DB(), id)
	if err != nil {
		return err
	}
	anyDamaged := false
	for _, item := range input.Items {
		if item.QuantityDamaged.GreaterThan(decimal.Zero) {
			anyDamaged = true
			break
		}
	}
	if anyDamaged {
		if input.DamageEvidencePhotoURL == nil || strings.TrimSpace(*input.DamageEvidencePhotoURL) == "" {
			return fmt.Errorf("%w: foto bukti kerusakan wajib diunggah saat terdapat barang rusak", ErrInvalidInput)
		}
	}
	if shipment.ReferenceType == "STOCK_TRANSFER" && s.transfers != nil {
		if err := s.receiveTransfer(ctx, shipment, input, actorID); err != nil {
			return err
		}
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, item := range input.Items {
		if item.QuantityReceived.LessThan(decimal.Zero) || item.QuantityDamaged.LessThan(decimal.Zero) {
			return fmt.Errorf("%w: kuantitas terima dan rusak tidak boleh negatif", ErrInvalidInput)
		}
	}
	if err := s.repo.CompleteShipment(ctx, tx, id, input); err != nil {
		return err
	}
	if err := s.repo.MarkTransferCompleted(ctx, tx, id); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "DELIVERED", actorID, current.TargetOutletID, input.Notes,
		map[string]any{"status": current.Status},
		map[string]any{"status": "DELIVERED", "shipment_number": current.ShipmentNumber, "received_by": input.ReceivedByName}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// receiveTransfer posts the physical receipt into inventory before the delivery
// document is closed. A transfer that is already completed is skipped so a
// retried delivery never double-receives stock.
func (s *Service) receiveTransfer(ctx context.Context, shipment *domain.ShipmentRow, input domain.DeliverInput, actorID string) error {
	if shipment.ReferenceID == "" {
		return nil
	}
	transfer, err := s.transfers.GetTransfer(ctx, shipment.ReferenceID)
	if err != nil {
		return err
	}
	if transfer.Status == "COMPLETED" {
		return nil
	}
	if transfer.Status != "IN_TRANSIT" && transfer.Status != "PARTIALLY_RECEIVED" {
		return fmt.Errorf("%w: transfer berstatus %s belum dapat diterima", ErrInvalidState, transfer.Status)
	}
	receivedByShipmentItem := map[string]domain.DeliverItemInput{}
	for _, item := range input.Items {
		receivedByShipmentItem[item.ID] = item
	}
	lines := make([]inventorydomain.TransferReceiveItem, 0, len(shipment.Items))
	for _, item := range shipment.Items {
		transferItemID := resolveTransferItemID(item, transfer.Items)
		if transferItemID == "" {
			continue
		}
		received := item.QuantityShipped
		damaged := decimal.Zero
		if override, ok := receivedByShipmentItem[item.ID]; ok {
			received = override.QuantityReceived
			damaged = override.QuantityDamaged
		}
		if received.LessThanOrEqual(decimal.Zero) && damaged.LessThanOrEqual(decimal.Zero) {
			continue
		}
		lines = append(lines, inventorydomain.TransferReceiveItem{
			ID:               transferItemID,
			QuantityReceived: received.InexactFloat64(),
			QuantityDamaged:  damaged.InexactFloat64(),
		})
	}
	if len(lines) == 0 {
		return nil
	}
	shipmentID := shipment.ID
	shipmentNumber := shipment.ShipmentNumber
	courierName := shipment.CourierName
	courierType := shipment.CourierType
	_, err = s.transfers.ReceiveTransfer(ctx, transfer.ID, inventorydomain.TransferReceiveRequest{
		Notes:                  input.Notes,
		Items:                  lines,
		ShipmentID:             &shipmentID,
		ShipmentNumber:         &shipmentNumber,
		DamageEvidencePhotoURL: input.DamageEvidencePhotoURL,
		CourierName:            &courierName,
		CourierType:            &courierType,
	}, actorID)
	return err
}

func (s *Service) CancelShipment(ctx context.Context, id, actorID string, reason *string) error {
	trimmed := ""
	if reason != nil {
		trimmed = strings.TrimSpace(*reason)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	shipment, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.CancelShipment(ctx, tx, id); err != nil {
		return err
	}
	var reasonPtr *string
	if trimmed != "" {
		reasonPtr = &trimmed
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "CANCELLED", actorID, shipment.SourceOutletID, reasonPtr,
		map[string]any{"status": shipment.Status},
		map[string]any{"status": "CANCELLED", "shipment_number": shipment.ShipmentNumber}); err != nil {
		return err
	}
	reasonText := trimmed
	if reasonText == "" {
		reasonText = "Pembatalan pengiriman"
	}
	if err := s.revokeSnapshot(ctx, tx, "DELIVERY_SHIPMENT", id, reasonText, actorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) transition(ctx context.Context, id, actorID, target, action string) error {
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	shipment, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SetShipmentStatus(ctx, tx, id, "DRAFT", "MANIFESTED", target); err != nil {
		return err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, action, actorID, shipment.SourceOutletID, nil,
		map[string]any{"status": shipment.Status},
		map[string]any{"status": target, "shipment_number": shipment.ShipmentNumber}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// --- Landed cost allocation engine (4 methods) ------------------------------

type allocationSource struct {
	ShipmentItemID        string
	ItemType              string
	ProductID             *int
	IngredientID          *int
	ItemCode              string
	ItemName              string
	BatchID               *string
	QuantityShipped       decimal.Decimal
	UnitValueAmount       decimal.Decimal
	WeightGram            decimal.Decimal
	VolumeCubicCentimeter decimal.Decimal
}

// calculateAllocation distributes the freight amount by the chosen base. The
// rounding remainder is pushed to the last line so the sum matches exactly.
func calculateAllocation(sources []allocationSource, freight decimal.Decimal, method string) (*domain.AllocationResult, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if !validAllocationMethods[method] {
		return nil, fmt.Errorf("%w: metode alokasi biaya tidak dikenal", ErrInvalidInput)
	}
	result := &domain.AllocationResult{Method: method, FreightAmount: freight, Lines: []domain.AllocationLine{}}
	if !freight.GreaterThan(decimal.Zero) || len(sources) == 0 {
		return result, nil
	}
	active := make([]allocationSource, 0, len(sources))
	for _, source := range sources {
		if source.QuantityShipped.GreaterThan(decimal.Zero) {
			active = append(active, source)
		}
	}
	if len(active) == 0 {
		return nil, fmt.Errorf("%w: tidak ada kuantitas dikirim untuk dialokasikan", ErrInvalidInput)
	}
	weights := make([]decimal.Decimal, len(active))
	totalWeight := decimal.Zero
	for i, source := range active {
		var weight decimal.Decimal
		switch method {
		case "BY_VOLUME":
			if !source.VolumeCubicCentimeter.GreaterThan(decimal.Zero) {
				return nil, fmt.Errorf("%w: volume item %s masih 0, lengkapi dimensi atau pilih metode lain", ErrInvalidInput, source.ItemName)
			}
			weight = source.QuantityShipped.Mul(source.VolumeCubicCentimeter)
		case "BY_WEIGHT":
			if !source.WeightGram.GreaterThan(decimal.Zero) {
				return nil, fmt.Errorf("%w: berat item %s masih 0, lengkapi dimensi atau pilih metode lain", ErrInvalidInput, source.ItemName)
			}
			weight = source.QuantityShipped.Mul(source.WeightGram)
		case "BY_QUANTITY":
			weight = source.QuantityShipped
		case "BY_VALUE":
			weight = source.QuantityShipped.Mul(source.UnitValueAmount)
		}
		weights[i] = round4(weight)
		totalWeight = totalWeight.Add(weights[i])
	}
	if !totalWeight.GreaterThan(decimal.Zero) {
		return nil, fmt.Errorf("%w: bobot dasar alokasi bernilai 0, periksa nilai item", ErrInvalidInput)
	}
	result.TotalWeight = round4(totalWeight)
	allocatedSum := decimal.Zero
	for i, source := range active {
		allocated := decimal.Zero
		if i == len(active)-1 {
			allocated = freight.Sub(allocatedSum)
		} else {
			allocated = round4(freight.Mul(weights[i]).Div(totalWeight))
			allocatedSum = allocatedSum.Add(allocated)
		}
		portion := round4(weights[i].Mul(decimal.NewFromInt(100)).Div(totalWeight))
		increase := decimal.Zero
		if source.QuantityShipped.GreaterThan(decimal.Zero) {
			increase = round4(allocated.Div(source.QuantityShipped))
		}
		result.Lines = append(result.Lines, domain.AllocationLine{
			ShipmentItemID: source.ShipmentItemID, ItemType: source.ItemType,
			ProductID: source.ProductID, IngredientID: source.IngredientID,
			ItemCode: source.ItemCode, ItemName: source.ItemName, BatchID: source.BatchID,
			QuantityShipped: source.QuantityShipped, UnitValueAmount: source.UnitValueAmount,
			WeightGram: source.WeightGram, VolumeCubicCentimeter: source.VolumeCubicCentimeter,
			Weight: weights[i], PortionPercent: portion, AllocatedAmount: allocated,
			UnitCostIncrease: increase,
		})
	}
	return result, nil
}

func (s *Service) PreviewAllocation(ctx context.Context, id string, req domain.AllocationRequest) (*domain.AllocationResult, error) {
	shipment, err := s.repo.GetShipment(ctx, s.repo.DB(), id)
	if err != nil {
		return nil, err
	}
	freight := req.FreightAmount
	if !freight.GreaterThan(decimal.Zero) {
		freight, err = s.repo.BuyerFreightTotal(ctx, s.repo.DB(), id)
		if err != nil {
			return nil, err
		}
	}
	sources := make([]allocationSource, 0, len(shipment.Items))
	for _, item := range shipment.Items {
		sources = append(sources, allocationSource{
			ShipmentItemID: item.ID, ItemType: item.ItemType, ProductID: item.ProductID,
			IngredientID: item.IngredientID, ItemCode: item.ItemCode, ItemName: item.ItemName,
			BatchID: item.BatchID, QuantityShipped: item.QuantityShipped,
			UnitValueAmount: item.UnitValueAmount, WeightGram: item.WeightGram,
			VolumeCubicCentimeter: item.VolumeCubicCentimeter,
		})
	}
	return calculateAllocation(sources, freight, req.Method)
}

// ApplyAllocation posts the computed landed cost to inventory.cost_adjustments
// and raises inventory.valuation_layers.unit_cost inside one DBTX.
func (s *Service) ApplyAllocation(ctx context.Context, id string, req domain.AllocationRequest, actorID string) (*domain.AllocationResult, error) {
	preview, err := s.PreviewAllocation(ctx, id, req)
	if err != nil {
		return nil, err
	}
	if len(preview.Lines) == 0 {
		return preview, nil
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	shipment, err := s.repo.GetShipment(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	outletID := 1
	if shipment.SourceOutletID != nil {
		outletID = *shipment.SourceOutletID
	} else if shipment.TargetOutletID != nil {
		outletID = *shipment.TargetOutletID
	}
	for _, line := range preview.Lines {
		if line.AllocatedAmount.LessThanOrEqual(decimal.Zero) {
			continue
		}
		var layerID *string
		if line.BatchID != nil {
			layerID, err = s.repo.FindValuationLayer(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, outletID, line.BatchID)
			if err != nil {
				return nil, err
			}
		}
		adjustmentID, err := s.repo.InsertCostAdjustment(ctx, tx, *shipment, line, "FREIGHT", actorID,
			"Alokasi ongkos kirim "+shipment.ShipmentNumber)
		if err != nil {
			return nil, err
		}
		if _, err := s.repo.InsertCostAllocation(ctx, tx, id, line.ShipmentItemID, line, preview.Method, adjustmentID, layerID); err != nil {
			return nil, err
		}
		if layerID != nil && line.UnitCostIncrease.GreaterThan(decimal.Zero) {
			if err := s.repo.IncreaseValuationLayerCost(ctx, tx, *layerID, line.UnitCostIncrease); err != nil {
				return nil, err
			}
		}
	}
	if err := s.repo.MarkFreightCostsApplied(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := s.repo.InsertAudit(ctx, tx, "SHIPMENT", id, "ALLOCATION_APPLIED", actorID, shipment.SourceOutletID, nil,
		nil, map[string]any{
			"shipment_number":   shipment.ShipmentNumber,
			"allocation_method": preview.Method,
			"freight_amount":    preview.FreightAmount,
			"line_count":        len(preview.Lines),
		}); err != nil {
		return nil, err
	}
	if err := s.postFreightAllocationJournal(ctx, tx, shipment, preview, actorID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit alokasi biaya: %w", err)
	}
	return preview, nil
}
