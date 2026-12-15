package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// WasteCategory is the master classification of medical hazardous waste (KLHK).
type WasteCategory struct {
	ID                   string    `json:"id"`
	CategoryCode         string    `json:"category_code"`
	CategoryName         string    `json:"category_name"`
	HazardClassification string    `json:"hazard_classification"`
	HazardLabel          string    `json:"hazard_label"`
	MaxStorageDays       int       `json:"max_storage_days"`
	DefaultUnitCode      string    `json:"default_unit_code"`
	HandlingInstructions *string   `json:"handling_instructions"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// StockWriteOffFilter drives the server-side list, KPI summary, and sorting.
type StockWriteOffFilter struct {
	Search   string `query:"search"`
	OutletID *int   `query:"outlet_id"`
	Status   string `query:"status"`
	Reason   string `query:"write_off_reason"`
	DateFrom string `query:"date_from"`
	DateTo   string `query:"date_to"`
	Page     int    `query:"page"`
	Limit    int    `query:"limit"`
	SortBy   string `query:"sort_by"`
	SortDir  string `query:"sort_dir"`
}

// StockWriteOffItem is one batch line earmarked for destruction.
type StockWriteOffItem struct {
	ID                 string          `json:"id"`
	ItemType           string          `json:"item_type"`
	ProductID          *int            `json:"product_id"`
	IngredientID       *int            `json:"ingredient_id"`
	ItemCode           string          `json:"item_code"`
	ItemName           string          `json:"item_name"`
	UnitID             int             `json:"unit_id"`
	UnitCode           string          `json:"unit_code"`
	UnitName           string          `json:"unit_name"`
	BatchID            string          `json:"batch_id"`
	BatchNumber        string          `json:"batch_number"`
	ExpiryDate         *string         `json:"expiry_date"`
	WasteCategoryID    string          `json:"waste_category_id"`
	WasteCategoryCode  string          `json:"waste_category_code"`
	WasteCategoryName  string          `json:"waste_category_name"`
	QuantityWrittenOff decimal.Decimal `json:"quantity_written_off"`
	UnitCostOfGoodsSold decimal.Decimal `json:"unit_cost_of_goods_sold"`
	TotalLoss          decimal.Decimal `json:"total_cost_of_goods_sold_loss"`
	EstimatedWeight    decimal.Decimal `json:"estimated_weight_kilogram"`
	StockReservationID *string         `json:"stock_reservation_id"`
	Notes              *string         `json:"notes"`
}

// StockWriteOffRow is the document header plus its batch lines.
type StockWriteOffRow struct {
	ID                  string               `json:"id"`
	WriteOffNumber      string               `json:"write_off_number"`
	CompanyID           int                  `json:"company_id"`
	CompanyName         string               `json:"company_name"`
	OutletID            int                  `json:"outlet_id"`
	OutletName          string               `json:"outlet_name"`
	WriteOffReason      string               `json:"write_off_reason"`
	ReasonLabel         string               `json:"reason_label"`
	ReasonNotes         string               `json:"reason_notes"`
	EvidencePhotoURL    *string              `json:"evidence_photo_url"`
	DeductsInventory    bool                 `json:"deducts_inventory"`
	SourceType          string               `json:"source_type"`
	SourceTypeLabel     string               `json:"source_type_label"`
	SourceDocumentID    *string              `json:"source_document_id"`
	SourceDocumentNumber *string             `json:"source_document_number"`
	SettlementScheme    *string              `json:"settlement_scheme"`
	SettlementSchemeLabel string             `json:"settlement_scheme_label"`
	Status              string               `json:"status"`
	StatusLabel         string               `json:"status_label"`
	TotalLoss           decimal.Decimal      `json:"total_cost_of_goods_sold_loss"`
	TotalWeight         decimal.Decimal      `json:"total_estimated_weight_kilogram"`
	RequestedByName     string               `json:"requested_by_name"`
	SubmittedAt         *time.Time           `json:"submitted_at"`
	ApprovedByName      *string              `json:"approved_by_name"`
	ApprovedAt          *time.Time           `json:"approved_at"`
	RejectionReason     *string              `json:"rejection_reason"`
	ItemCount           int                  `json:"item_count"`
	TotalQuantity       decimal.Decimal      `json:"total_quantity"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
	Items               []StockWriteOffItem  `json:"items,omitempty"`
}

// StockWriteOffSummary powers the four KPI cards using the same WHERE clause.
type StockWriteOffSummary struct {
	TotalDocuments    int64           `json:"total_documents"`
	SubmittedCount    int64           `json:"submitted_count"`
	ApprovedCount     int64           `json:"approved_count"`
	TotalLoss         decimal.Decimal `json:"total_cost_of_goods_sold_loss"`
	TotalWeight       decimal.Decimal `json:"total_estimated_weight_kilogram"`
	TotalQuantity     decimal.Decimal `json:"total_quantity"`
}

// StockWriteOffItemInput is one line on the create payload.
type StockWriteOffItemInput struct {
	ItemType            string          `json:"item_type"`
	ProductID           *int            `json:"product_id"`
	IngredientID        *int            `json:"ingredient_id"`
	UnitID              int             `json:"unit_id"`
	BatchID             string          `json:"batch_id"`
	WasteCategoryID     string          `json:"waste_category_id"`
	QuantityWrittenOff  decimal.Decimal `json:"quantity_written_off"`
	EstimatedWeight     decimal.Decimal `json:"estimated_weight_kilogram"`
	Notes               *string         `json:"notes"`
}

// StockWriteOffInput is the create payload for POST /waste/write-offs.
type StockWriteOffInput struct {
	CompanyID        int                     `json:"company_id"`
	OutletID         int                     `json:"outlet_id"`
	WriteOffReason   string                  `json:"write_off_reason"`
	ReasonNotes      string                  `json:"reason_notes"`
	EvidencePhotoURL *string                 `json:"evidence_photo_url"`
	Items            []StockWriteOffItemInput `json:"items"`
}

// AutomatedWriteOffItem is one batch line generated by an upstream pipeline
// (stock opname damage/expiry or delivery proof-of-delivery damage).
type AutomatedWriteOffItem struct {
	ItemType             string          `json:"item_type"`
	ProductID            *int            `json:"product_id"`
	IngredientID         *int            `json:"ingredient_id"`
	UnitID               int             `json:"unit_id"`
	BatchID              string          `json:"batch_id"`
	WasteCategoryID      string          `json:"waste_category_id"`
	Quantity             decimal.Decimal `json:"quantity_written_off"`
	EstimatedWeight      decimal.Decimal `json:"estimated_weight_kilogram"`
}

// AutomatedWriteOffInput is the contract used by the inventory module when a
// stock opname or a proof of delivery automatically opens a write-off.
type AutomatedWriteOffInput struct {
	CompanyID            int                   `json:"company_id"`
	OutletID             int                   `json:"outlet_id"`
	WriteOffReason       string                `json:"write_off_reason"`
	ReasonNotes          string                `json:"reason_notes"`
	EvidencePhotoURL     *string               `json:"evidence_photo_url"`
	SourceType           string                `json:"source_type"`
	SourceDocumentID     string                `json:"source_document_id"`
	SourceDocumentNumber string                `json:"source_document_number"`
	Items                []AutomatedWriteOffItem `json:"items"`
}

// DestroyOnSiteItemInput is one rejected GRN line destroyed at the vendor site.
type DestroyOnSiteItemInput struct {
	GoodsReceiptItemID string          `json:"goods_receipt_item_id"`
	ItemType           string          `json:"item_type"`
	ProductID          *int            `json:"product_id"`
	IngredientID       *int            `json:"ingredient_id"`
	UnitID             int             `json:"unit_id"`
	Quantity           decimal.Decimal `json:"quantity_to_destroy"`
	WasteCategoryID    string          `json:"waste_category_id"`
	EstimatedWeight    decimal.Decimal `json:"estimated_weight_kilogram"`
	UnitPrice          decimal.Decimal `json:"unit_price"`
}

// DestroyOnSiteInput is the payload for the QC destroy-on-site pipeline. The
// inventory is never deducted because the rejected goods never entered stock.
type DestroyOnSiteInput struct {
	GoodsReceiptID     string                   `json:"goods_receipt_id"`
	GoodsReceiptNumber string                   `json:"goods_receipt_number"`
	CompanyID          int                      `json:"company_id"`
	OutletID           int                      `json:"outlet_id"`
	SettlementScheme   string                   `json:"settlement_scheme"`
	EvidencePhotoURL   string                   `json:"evidence_photo_url"`
	Notes              string                   `json:"notes"`
	Items              []DestroyOnSiteItemInput `json:"items"`
}

// SystemWriteOffResult carries the generated document identity back upstream.
type SystemWriteOffResult struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

// FinancialDebitNoteItem is one financial return line (no batch movement).
type FinancialDebitNoteItem struct {
	ItemType     string          `json:"item_type"`
	ProductID    *int            `json:"product_id"`
	IngredientID *int            `json:"ingredient_id"`
	UnitID       int             `json:"unit_id"`
	Quantity     decimal.Decimal `json:"quantity_returned"`
	UnitPrice    decimal.Decimal `json:"unit_price"`
}

// FinancialDebitNoteInput asks purchasing to auto-issue a debit note without
// touching stock. It is used when the vendor settlement scheme is a credit.
type FinancialDebitNoteInput struct {
	GoodsReceiptID string                   `json:"goods_receipt_id"`
	VendorBillID   *string                  `json:"vendor_bill_id"`
	ReturnReason   string                   `json:"return_reason"`
	Notes          string                   `json:"notes"`
	Items          []FinancialDebitNoteItem `json:"items"`
}

// FinancialDebitNoteResult carries the generated debit note identity.
type FinancialDebitNoteResult struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

// ClinicalWasteLogFilter drives the TPS ledger list and KPI.
type ClinicalWasteLogFilter struct {
	Search    string `query:"search"`
	OutletID  *int   `query:"outlet_id"`
	CategoryID string `query:"waste_category_id"`
	Status    string `query:"status"`
	SourceType string `query:"source_type"`
	DateFrom  string `query:"date_from"`
	DateTo    string `query:"date_to"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
	SortBy    string `query:"sort_by"`
	SortDir   string `query:"sort_dir"`
}

// ClinicalWasteLogRow is one TPS entry.
type ClinicalWasteLogRow struct {
	ID                   string          `json:"id"`
	WasteLogNumber       string          `json:"waste_log_number"`
	CompanyID            int             `json:"company_id"`
	CompanyName          string          `json:"company_name"`
	OutletID             int             `json:"outlet_id"`
	OutletName           string          `json:"outlet_name"`
	WasteCategoryID      string          `json:"waste_category_id"`
	WasteCategoryCode    string          `json:"waste_category_code"`
	WasteCategoryName    string          `json:"waste_category_name"`
	HazardLabel          string          `json:"hazard_label"`
	SourceType           string          `json:"source_type"`
	SourceTypeLabel      string          `json:"source_type_label"`
	SourceDocumentID     *string         `json:"source_document_id"`
	SourceDocumentNumber *string         `json:"source_document_number"`
	WeightKilogram       decimal.Decimal `json:"weight_kilogram"`
	ContainerCount       int             `json:"container_count"`
	ContainerType        string          `json:"container_type"`
	ContainerTypeLabel   string          `json:"container_type_label"`
	StorageLocationCode  *string         `json:"storage_location_code"`
	GeneratedAt          time.Time       `json:"generated_at"`
	StorageDeadlineAt    time.Time       `json:"storage_deadline_at"`
	DaysRemaining        int             `json:"days_remaining"`
	Status               string          `json:"status"`
	StatusLabel          string          `json:"status_label"`
	RecordedByName       string          `json:"recorded_by_name"`
	ManifestID           *string         `json:"manifest_id"`
	ManifestNumber       *string         `json:"manifest_number"`
	Notes                *string         `json:"notes"`
	CreatedAt            time.Time       `json:"created_at"`
}

// ClinicalWasteLogSummary powers the TPS KPI cards.
type ClinicalWasteLogSummary struct {
	ActiveWeight       decimal.Decimal `json:"active_weight"`
	NearDeadlineCount  int64           `json:"near_deadline_count"`
	ReadyForPickupCount int64          `json:"ready_for_pickup_count"`
	HandedOverWeight   decimal.Decimal `json:"handed_over_weight"`
	TotalActiveLogs    int64           `json:"total_active_logs"`
}

// ClinicalWasteLogInput is used both by manual TPS entry and the future EMR
// bridge (RecordClinicalWaste).
type ClinicalWasteLogInput struct {
	CompanyID            int             `json:"company_id"`
	OutletID             int             `json:"outlet_id"`
	WasteCategoryID      string          `json:"waste_category_id"`
	SourceType           string          `json:"source_type"`
	SourceDocumentID     *string         `json:"source_document_id"`
	SourceDocumentNumber *string         `json:"source_document_number"`
	WeightKilogram       decimal.Decimal `json:"weight_kilogram"`
	ContainerCount       int             `json:"container_count"`
	ContainerType        string          `json:"container_type"`
	StorageLocationCode  *string         `json:"storage_location_code"`
	GeneratedAt          *time.Time      `json:"generated_at"`
	Notes                *string         `json:"notes"`
}

// WasteManifestFilter drives the transport manifest list.
type WasteManifestFilter struct {
	Search     string `query:"search"`
	OutletID   *int   `query:"outlet_id"`
	Status     string `query:"status"`
	VendorID   *int   `query:"transporter_vendor_id"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
	SortBy     string `query:"sort_by"`
	SortDir    string `query:"sort_dir"`
}

// WasteManifestItem is one TPS entry loaded on a manifest.
type WasteManifestItem struct {
	ID                 string          `json:"id"`
	ClinicalWasteLogID string          `json:"clinical_waste_log_id"`
	WasteLogNumber     string          `json:"waste_log_number"`
	WasteCategoryCode  string          `json:"waste_category_code"`
	WasteCategoryName  string          `json:"waste_category_name"`
	WeightKilogram     decimal.Decimal `json:"weight_kilogram"`
	ContainerCount     int             `json:"container_count"`
}

// WasteManifestRow is the transport manifest header + lines.
type WasteManifestRow struct {
	ID                        string              `json:"id"`
	ManifestNumber            string              `json:"manifest_number"`
	FestronikManifestNumber   *string             `json:"festronik_manifest_number"`
	CompanyID                 int                 `json:"company_id"`
	CompanyName               string              `json:"company_name"`
	OutletID                  int                 `json:"outlet_id"`
	OutletName                string              `json:"outlet_name"`
	TransporterVendorID       int                 `json:"transporter_vendor_id"`
	TransporterVendorName     string              `json:"transporter_vendor_name"`
	EnvironmentalLicenseNumber *string            `json:"environmental_license_number"`
	VehiclePlateNumber        string              `json:"vehicle_plate_number"`
	DriverName                string              `json:"driver_name"`
	DriverLicenseNumber       *string             `json:"driver_license_number"`
	InternalWitnessName       string              `json:"internal_witness_name"`
	PickupScheduledAt         *time.Time          `json:"pickup_scheduled_at"`
	HandedOverAt              *time.Time          `json:"handed_over_at"`
	TotalWeightKilogram       decimal.Decimal     `json:"total_weight_kilogram"`
	TotalContainers           int                 `json:"total_containers"`
	HandoverPhotoURL          *string             `json:"handover_photo_url"`
	DestructionCertificateNumber *string          `json:"destruction_certificate_number"`
	DestructionCertificateURL *string             `json:"destruction_certificate_url"`
	CertifiedDestroyedAt      *time.Time          `json:"certified_destroyed_at"`
	Status                    string              `json:"status"`
	StatusLabel               string              `json:"status_label"`
	CreatedByName             string              `json:"created_by_name"`
	ItemCount                 int                 `json:"item_count"`
	Notes                     *string             `json:"notes"`
	CreatedAt                 time.Time           `json:"created_at"`
	UpdatedAt                 time.Time           `json:"updated_at"`
	Items                     []WasteManifestItem `json:"items,omitempty"`
}

// WasteManifestSummary powers the manifest KPI cards.
type WasteManifestSummary struct {
	TotalManifests     int64           `json:"total_manifests"`
	DraftCount         int64           `json:"draft_count"`
	HandedOverCount    int64           `json:"handed_over_count"`
	CertifiedCount     int64           `json:"certified_count"`
	TotalWeight        decimal.Decimal `json:"total_weight_kilogram"`
	TotalContainers    int64           `json:"total_containers"`
}

// WasteManifestInput is the create payload.
type WasteManifestInput struct {
	OutletID             int      `json:"outlet_id"`
	TransporterVendorID  int      `json:"transporter_vendor_id"`
	VehiclePlateNumber   string   `json:"vehicle_plate_number"`
	DriverName           string   `json:"driver_name"`
	DriverLicenseNumber  *string  `json:"driver_license_number"`
	InternalWitnessName  string   `json:"internal_witness_name"`
	PickupScheduledAt    *string  `json:"pickup_scheduled_at"`
	ClinicalWasteLogIDs  []string `json:"clinical_waste_log_ids"`
	Notes                *string  `json:"notes"`
}

// WasteManifestHandoverInput records the Festronik handover.
type WasteManifestHandoverInput struct {
	FestronikManifestNumber *string `json:"festronik_manifest_number"`
	VehiclePlateNumber      string  `json:"vehicle_plate_number"`
	DriverName              string  `json:"driver_name"`
	DriverLicenseNumber     *string `json:"driver_license_number"`
	InternalWitnessName     string  `json:"internal_witness_name"`
	HandedOverAt            *string `json:"handed_over_at"`
	HandoverPhotoURL        *string `json:"handover_photo_url"`
	Notes                   *string `json:"notes"`
}

// WasteManifestCertifyInput uploads the final destruction certificate.
type WasteManifestCertifyInput struct {
	DestructionCertificateNumber string  `json:"destruction_certificate_number"`
	DestructionCertificateURL    *string `json:"destruction_certificate_url"`
	CertifiedDestroyedAt         *string `json:"certified_destroyed_at"`
	Notes                        *string `json:"notes"`
}

// EmptyContainerReconciliationFilter drives the vial audit list.
type EmptyContainerReconciliationFilter struct {
	Search     string `query:"search"`
	OutletID   *int   `query:"outlet_id"`
	ItemType   string `query:"item_type"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
	SortBy     string `query:"sort_by"`
	SortDir    string `query:"sort_dir"`
}

// EmptyContainerReconciliationRow is one vial audit record.
type EmptyContainerReconciliationRow struct {
	ID                        string          `json:"id"`
	ReconciliationNumber      string          `json:"reconciliation_number"`
	CompanyID                 int             `json:"company_id"`
	CompanyName               string          `json:"company_name"`
	OutletID                  int             `json:"outlet_id"`
	OutletName                string          `json:"outlet_name"`
	ReconciliationDate        string          `json:"reconciliation_date"`
	ItemType                  string          `json:"item_type"`
	ProductID                 *int            `json:"product_id"`
	IngredientID              *int            `json:"ingredient_id"`
	ItemCode                  string          `json:"item_code"`
	ItemName                  string          `json:"item_name"`
	UnitID                    int             `json:"unit_id"`
	UnitCode                  string          `json:"unit_code"`
	UnitName                  string          `json:"unit_name"`
	ExpectedConsumedQuantity  decimal.Decimal `json:"expected_consumed_quantity"`
	ReturnedEmptyQuantity     decimal.Decimal `json:"returned_empty_quantity"`
	VarianceQuantity          decimal.Decimal `json:"variance_quantity"`
	DiscrepancyNotes          *string         `json:"discrepancy_notes"`
	VerifiedByName            string          `json:"verified_by_name"`
	CreatedAt                 time.Time       `json:"created_at"`
}

// EmptyContainerReconciliationSummary powers the vial audit KPI cards.
type EmptyContainerReconciliationSummary struct {
	TotalReconciliations int64           `json:"total_reconciliations"`
	TotalExpected        decimal.Decimal `json:"total_expected_consumed_quantity"`
	TotalReturned        decimal.Decimal `json:"total_returned_empty_quantity"`
	TotalVariance        decimal.Decimal `json:"total_variance_quantity"`
	WithVarianceCount    int64           `json:"with_variance_count"`
}

// EmptyContainerReconciliationInput is the create payload.
type EmptyContainerReconciliationInput struct {
	OutletID                 int             `json:"outlet_id"`
	ReconciliationDate       string          `json:"reconciliation_date"`
	PeriodStartDate          string          `json:"period_start_date"`
	PeriodEndDate            string          `json:"period_end_date"`
	ItemType                 string          `json:"item_type"`
	ProductID                *int            `json:"product_id"`
	IngredientID             *int            `json:"ingredient_id"`
	UnitID                   int             `json:"unit_id"`
	ExpectedConsumedQuantity decimal.Decimal `json:"expected_consumed_quantity"`
	ReturnedEmptyQuantity    decimal.Decimal `json:"returned_empty_quantity"`
	DiscrepancyNotes         *string         `json:"discrepancy_notes"`
}

// EmptyContainerItemOption is one item flagged requires_empty_container_return.
type EmptyContainerItemOption struct {
	ItemType     string `json:"item_type"`
	ProductID    *int   `json:"product_id"`
	IngredientID *int   `json:"ingredient_id"`
	ItemCode     string `json:"item_code"`
	ItemName     string `json:"item_name"`
	UnitID       int    `json:"unit_id"`
	UnitCode     string `json:"unit_code"`
	UnitName     string `json:"unit_name"`
}

// ExpectedConsumption is the auto-computed used/returned comparison preview.
type ExpectedConsumption struct {
	ExpectedConsumedQuantity decimal.Decimal `json:"expected_consumed_quantity"`
	UnitCode                 string          `json:"unit_code"`
	UnitName                 string          `json:"unit_name"`
	PeriodStartDate          string          `json:"period_start_date"`
	PeriodEndDate            string          `json:"period_end_date"`
}

// BatchOption is one batch row for the AJAX picker on the write-off form.
type BatchOption struct {
	BatchID             string          `json:"batch_id"`
	BatchNumber         string          `json:"batch_number"`
	ItemType            string          `json:"item_type"`
	ProductID           *int            `json:"product_id"`
	IngredientID        *int            `json:"ingredient_id"`
	ItemCode            string          `json:"item_code"`
	ItemName            string          `json:"item_name"`
	UnitID              int             `json:"unit_id"`
	UnitCode            string          `json:"unit_code"`
	UnitName            string          `json:"unit_name"`
	ExpiryDate          *string         `json:"expiry_date"`
	AvailableQuantity   decimal.Decimal `json:"available_quantity"`
	ReservedQuantity    decimal.Decimal `json:"reserved_quantity"`
	UnitCostOfGoodsSold decimal.Decimal `json:"unit_cost_of_goods_sold"`
}

// AuditLogFilter drives the human-readable waste audit trail.
type AuditLogFilter struct {
	Search     string `query:"search"`
	OutletID   *int   `query:"outlet_id"`
	EntityType string `query:"entity_type"`
	Action     string `query:"action"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Page       int    `query:"page"`
	Limit      int    `query:"limit"`
	SortBy     string `query:"sort_by"`
	SortDir    string `query:"sort_dir"`
}

// AuditLogRow is a flattened, human-readable audit row. The frontend renders
// OldValues/NewValues as an "Atribut | Sebelum | Sesudah" comparison table.
type AuditLogRow struct {
	ID              int64          `json:"id"`
	EntityType      string         `json:"entity_type"`
	EntityTypeLabel string         `json:"entity_type_label"`
	EntityID        string         `json:"entity_id"`
	Action          string         `json:"action"`
	ActionLabel     string         `json:"action_label"`
	ActorName       string         `json:"actor_name"`
	OutletID        *int           `json:"outlet_id"`
	OutletName      *string        `json:"outlet_name"`
	DocumentNumber  *string        `json:"document_number"`
	BatchNumber     *string        `json:"batch_number"`
	ItemName        *string        `json:"item_name"`
	ItemCode        *string        `json:"item_code"`
	Reason          *string        `json:"reason"`
	OldValues       map[string]any `json:"old_values"`
	NewValues       map[string]any `json:"new_values"`
	CreatedAt       time.Time      `json:"created_at"`
}

// Options groups every dropdown required by the waste workspace.
type Options struct {
	Categories      []WasteCategory `json:"categories"`
	Companies       []Option        `json:"companies"`
	Outlets         []Option        `json:"outlets"`
	Transporters    []VendorOption  `json:"transporters"`
	ContainerTypes  []Option        `json:"container_types"`
	CompanyID       *int            `json:"default_company_id,omitempty"`
	OutletID        *int            `json:"default_outlet_id,omitempty"`
}

// Option is a compact master dropdown item.
type Option struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// VendorOption carries the transporter license so the UI can reassure the user.
type VendorOption struct {
	ID                         int     `json:"id"`
	Code                       string  `json:"code"`
	Name                       string  `json:"name"`
	EnvironmentalLicenseNumber *string `json:"environmental_license_number"`
}

// PageResult is the generic paginated response.
type PageResult[T any] struct {
	Items   []T   `json:"items"`
	Total   int64 `json:"total"`
	Page    int   `json:"page"`
	Limit   int   `json:"limit"`
	Summary any   `json:"summary,omitempty"`
}

// WasteCategoryInput is the create/update payload for KLHK waste categories.
type WasteCategoryInput struct {
	CategoryCode         string  `json:"category_code"`
	CategoryName         string  `json:"category_name"`
	HazardClassification string  `json:"hazard_classification"`
	MaxStorageDays       int     `json:"max_storage_days"`
	DefaultUnitCode      string  `json:"default_unit_code"`
	HandlingInstructions *string `json:"handling_instructions"`
	IsActive             bool    `json:"is_active"`
}
