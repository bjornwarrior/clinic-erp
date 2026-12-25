package service

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

type autoDraftKey struct {
	itemType     string
	productID    *int
	ingredientID *int
}

func keyOf(itemType string, productID, ingredientID *int) autoDraftKey {
	return autoDraftKey{itemType: itemType, productID: productID, ingredientID: ingredientID}
}

// autoDraftItemRequestTransfers implements FIFO allocation after a central
// warehouse goods receipt: demand at other branches is consumed by urgency and
// needed-by date, then grouped into one draft inter-branch transfer per request.
func (s *Service) autoDraftItemRequestTransfers(ctx context.Context, exec repository.DBTX, receipt *domain.GoodsReceiptRow,
	order *domain.PurchaseOrderRow, actorID string) error {
	available := map[autoDraftKey]decimal.Decimal{}
	for _, item := range receipt.Items {
		if !item.QuantityAccepted.GreaterThan(decimal.Zero) {
			continue
		}
		// Devices are distributed explicitly through triage (item transit) by
		// picking a concrete unit, so automatic FIFO allocation only applies to
		// consumables.
		if strings.EqualFold(item.ItemType, "DEVICE") {
			continue
		}
		factor := repository.ItemBaseUnitFactor(item.ConversionFactor)
		base := round4(item.QuantityAccepted.Mul(factor))
		key := keyOf(item.ItemType, item.ProductID, item.IngredientID)
		available[key] = available[key].Add(base)
	}
	if len(available) == 0 {
		return nil
	}

	transfers := map[string]string{}
	transferNumbers := map[string]string{}
	priority := 0
	for _, item := range receipt.Items {
		if !item.QuantityAccepted.GreaterThan(decimal.Zero) {
			continue
		}
		key := keyOf(item.ItemType, item.ProductID, item.IngredientID)
		remainingBase := available[key]
		if !remainingBase.GreaterThan(decimal.Zero) {
			continue
		}
		pending, err := s.repo.PendingItemRequestLines(ctx, exec, item.ItemType, item.ProductID, item.IngredientID, receipt.DestinationOutletID)
		if err != nil {
			return err
		}
		for _, request := range pending {
			if !remainingBase.GreaterThan(decimal.Zero) {
				break
			}
			factor := decimal.NewFromInt(1)
			if conversion, err := s.repo.ItemConversionFactor(ctx, exec, request.ItemType, request.ProductID, request.IngredientID, request.UnitID); err == nil {
				factor = repository.ItemBaseUnitFactor(conversion)
			}
			maxRequested := round4(remainingBase.Div(factor))
			if !maxRequested.GreaterThan(decimal.Zero) {
				continue
			}
			allocated := request.RemainingQuantity
			if maxRequested.LessThan(allocated) {
				allocated = maxRequested
			}
			if !allocated.GreaterThan(decimal.Zero) {
				continue
			}
			transferID := transfers[request.ItemRequestID]
			number := transferNumbers[request.ItemRequestID]
			if transferID == "" {
				priority++
				number, err = s.repo.NextTransferNumber(ctx, exec)
				if err != nil {
					return err
				}
				notes := repository.NormalizeAutoDraftNote(order.PurchaseOrderNumber, request.ItemRequestNumber)
				transferID, err = s.repo.CreateAutoDraftTransfer(ctx, exec, number, receipt.DestinationOutletID,
					request.RequestingOutletID, order.ID, request.ItemRequestID, actorID, notes, priority)
				if err != nil {
					return err
				}
				transfers[request.ItemRequestID] = transferID
				transferNumbers[request.ItemRequestID] = number
			}
			transferItemID, err := s.repo.AddAutoDraftTransferItem(ctx, exec, transferID, request.ItemType,
				request.ProductID, request.IngredientID, allocated)
			if err != nil {
				return err
			}
			if err := s.repo.InsertAutoDraftFulfillment(ctx, exec, request.ItemRequestID, request.ItemRequestItemID,
				transferID, transferItemID, request.ItemType, request.ProductID, request.IngredientID,
				request.UnitID, allocated, receipt.DestinationOutletID, actorID); err != nil {
				return err
			}
			if err := s.repo.InsertAutoDraftReservation(ctx, exec, transferID, transferNumbers[request.ItemRequestID],
				request.ItemType, request.ProductID, request.IngredientID, receipt.DestinationOutletID,
				allocated, actorID); err != nil {
				return err
			}
			if err := s.repo.IncrementItemRequestTransferred(ctx, exec, request.ItemRequestItemID, allocated); err != nil {
				return err
			}
			if err := s.repo.RefreshItemRequestStatus(ctx, exec, request.ItemRequestID); err != nil {
				return err
			}
			if err := s.repo.InsertAudit(ctx, exec, "ITEM_REQUEST", request.ItemRequestID, "AUTO_DRAFTED",
				actorID, &request.RequestingOutletID, nil, nil, auditIdentity(map[string]any{
					"item_request_number":   request.ItemRequestNumber,
					"transfer_number":       transferNumbers[request.ItemRequestID],
					"purchase_order_number": order.PurchaseOrderNumber,
					"allocated_quantity":    allocated,
					"source_outlet_name":    receipt.OutletName,
				}, request.ItemRequestNumber, "", item.ItemName, item.ItemCode)); err != nil {
				return err
			}
			remainingBase = remainingBase.Sub(round4(allocated.Mul(factor)))
			if remainingBase.LessThan(decimal.Zero) {
				remainingBase = decimal.Zero
			}
		}
		available[key] = remainingBase
	}
	if len(transfers) > 0 {
		// Transfers are already linked to their request via item_request_fulfillments.
	}
	return nil
}
