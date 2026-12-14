package domain

type SyncDeltaItem struct {
	ItemType      string  `json:"item_type" validate:"required,oneof=PRODUCT INGREDIENT"`
	ProductID     *int    `json:"product_id" validate:"omitempty,gt=0"`
	IngredientID  *int    `json:"ingredient_id" validate:"omitempty,gt=0"`
	SourceType    string  `json:"source_type" validate:"required"`
	SourceID      *string `json:"source_id"`
	DeltaQuantity float64 `json:"delta_quantity" validate:"required"`
	BatchID       *string `json:"batch_id"`
}

type SyncDeltaRequest struct {
	SyncBatchID string          `json:"sync_batch_id" validate:"required"`
	OutletID    int             `json:"outlet_id" validate:"required,gt=0"`
	Items       []SyncDeltaItem `json:"items" validate:"required,min=1,dive"`
}

type SyncDeltaResult struct {
	SyncBatchID    string `json:"sync_batch_id"`
	Applied        int    `json:"applied"`
	AlreadyApplied int    `json:"already_applied"`
	Skipped        int    `json:"skipped"`
	Status         string `json:"status"`
}
