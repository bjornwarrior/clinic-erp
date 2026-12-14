package domain

import "github.com/shopspring/decimal"

// AutoDraftDistributionItem is one FIFO allocation line inside a draft
// inter-branch transfer created automatically after a central goods receipt.
type AutoDraftDistributionItem struct {
	TransferItemID    string          `json:"transfer_item_id"`
	ItemRequestItemID string          `json:"item_request_item_id"`
	ItemType          string          `json:"item_type"`
	ProductID         *int            `json:"product_id"`
	IngredientID      *int            `json:"ingredient_id"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	UnitID            int             `json:"unit_id"`
	UnitName          string          `json:"unit_name"`
	QuantityAllocated decimal.Decimal `json:"quantity_allocated"`
	MaximumQuantity   decimal.Decimal `json:"maximum_quantity"`
}

// AutoDraftDistributionTransfer groups the allocation of one requesting branch
// (one item request) together with its draft transfer.
type AutoDraftDistributionTransfer struct {
	TransferID           string                      `json:"transfer_id"`
	TransferNumber       string                      `json:"transfer_number"`
	PriorityRank         int                         `json:"priority_rank"`
	ItemRequestID        string                      `json:"item_request_id"`
	ItemRequestNumber    string                      `json:"item_request_number"`
	RequestingOutletID   int                         `json:"requesting_outlet_id"`
	RequestingOutletName string                      `json:"requesting_outlet_name"`
	Items                []AutoDraftDistributionItem `json:"items"`
}

// AutoDraftDistribution is the re-prioritisation view for one purchase order.
type AutoDraftDistribution struct {
	PurchaseOrderID     string                          `json:"purchase_order_id"`
	PurchaseOrderNumber string                          `json:"purchase_order_number"`
	CentralOutletID     int                             `json:"central_outlet_id"`
	CentralOutletName   string                          `json:"central_outlet_name"`
	Transfers           []AutoDraftDistributionTransfer `json:"transfers"`
}

// AutoDraftReprioritizeInput is the ordered list of draft transfers, from the
// highest to the lowest priority, chosen by the head of inventory.
type AutoDraftReprioritizeInput struct {
	TransferIDs []string `json:"transfer_ids"`
}
