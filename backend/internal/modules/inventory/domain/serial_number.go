package domain

import "time"

type SerialNumberRow struct {
	ID            string    `json:"id"`
	ProductID     int       `json:"product_id"`
	ProductCode   string    `json:"product_code"`
	ProductName   string    `json:"product_name"`
	SerialNumber  string    `json:"serial_number"`
	BatchID       *string   `json:"batch_id"`
	BatchNumber   *string   `json:"batch_number"`
	OutletID      *int      `json:"outlet_id"`
	OutletName    *string   `json:"outlet_name"`
	Status        string    `json:"status"`
	WarrantyStart *string   `json:"warranty_start"`
	WarrantyEnd   *string   `json:"warranty_end"`
	WarrantyState string    `json:"warranty_state"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SerialNumberCreateRequest struct {
	ProductID     int     `json:"product_id" validate:"required,gt=0"`
	SerialNumber  string  `json:"serial_number" validate:"required"`
	BatchID       *string `json:"batch_id"`
	OutletID      *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	WarrantyStart *string `json:"warranty_start"`
	WarrantyEnd   *string `json:"warranty_end"`
}

type SerialNumberUpdateRequest struct {
	Status        *string `json:"status" validate:"omitempty,oneof=IN_STOCK RESERVED SOLD RETURNED SCRAPPED IN_TRANSIT"`
	OutletID      *int    `json:"outlet_id" validate:"omitempty,gt=0"`
	WarrantyStart *string `json:"warranty_start"`
	WarrantyEnd   *string `json:"warranty_end"`
	BatchID       *string `json:"batch_id"`
}

type SerialNumberFilter struct {
	Search    string `query:"search"`
	ProductID *int   `query:"product_id"`
	OutletID  *int   `query:"outlet_id"`
	Status    string `query:"status"`
	Page      int    `query:"page"`
	Limit     int    `query:"limit"`
}

// --- Idempotent Offline Delta Sync ------------------------------------------
