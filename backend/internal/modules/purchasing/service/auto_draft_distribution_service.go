package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/repository"
)

// GetAutoDraftDistribution returns the still-draft FIFO allocations of one
// purchase order together with the remaining capacity of every request line.
func (s *Service) GetAutoDraftDistribution(ctx context.Context, purchaseOrderID string) (*domain.AutoDraftDistribution, error) {
	return s.loadAutoDraftDistribution(ctx, s.repo.DB(), purchaseOrderID)
}

func (s *Service) loadAutoDraftDistribution(ctx context.Context, exec repository.DBTX,
	purchaseOrderID string) (*domain.AutoDraftDistribution, error) {
	number, outletID, outletName, err := s.repo.AutoDraftPurchaseOrderContext(ctx, exec, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	lines, err := s.repo.AutoDraftDistributionLines(ctx, exec, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	out := &domain.AutoDraftDistribution{
		PurchaseOrderID:     purchaseOrderID,
		PurchaseOrderNumber: number,
		CentralOutletID:     outletID,
		CentralOutletName:   outletName,
		Transfers:           []domain.AutoDraftDistributionTransfer{},
	}
	positions := map[string]int{}
	for _, line := range lines {
		position, ok := positions[line.TransferID]
		if !ok {
			out.Transfers = append(out.Transfers, domain.AutoDraftDistributionTransfer{
				TransferID:           line.TransferID,
				TransferNumber:       line.TransferNumber,
				PriorityRank:         line.PriorityRank,
				ItemRequestID:        line.ItemRequestID,
				ItemRequestNumber:    line.ItemRequestNumber,
				RequestingOutletID:   line.RequestingOutletID,
				RequestingOutletName: line.RequestingOutletName,
				Items:                []domain.AutoDraftDistributionItem{},
			})
			position = len(out.Transfers) - 1
			positions[line.TransferID] = position
		}
		transfer := &out.Transfers[position]
		transfer.Items = append(transfer.Items, domain.AutoDraftDistributionItem{
			TransferItemID:    line.TransferItemID,
			ItemRequestItemID: line.ItemRequestItemID,
			ItemType:          line.ItemType,
			ProductID:         line.ProductID,
			IngredientID:      line.IngredientID,
			ItemCode:          line.ItemCode,
			ItemName:          line.ItemName,
			UnitID:            line.UnitID,
			UnitName:          line.UnitName,
			QuantityAllocated: line.QuantityAllocated,
			MaximumQuantity:   line.MaximumQuantity,
		})
	}
	return out, nil
}

type allocationEntry struct {
	transferIndex int
	line          repository.AutoDraftDistributionLine
	factor        decimal.Decimal
	newQuantity   decimal.Decimal
}

// ReprioritizeAutoDraftDistribution recomputes the FIFO allocation using the
// branch order chosen by the head of inventory. The total locked quantity per
// item never changes; only the split between requesting branches does, and a
// branch that loses its entire quota has its draft transfer removed.
func (s *Service) ReprioritizeAutoDraftDistribution(ctx context.Context, purchaseOrderID string,
	input domain.AutoDraftReprioritizeInput, actorID string) (*domain.AutoDraftDistribution, error) {
	orderedIDs := make([]string, 0, len(input.TransferIDs))
	seen := map[string]bool{}
	for _, raw := range input.TransferIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			return nil, fmt.Errorf("%w: daftar prioritas berisi transfer kosong atau ganda", ErrInvalidInput)
		}
		seen[id] = true
		orderedIDs = append(orderedIDs, id)
	}

	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	distribution, err := s.loadAutoDraftDistribution(ctx, tx, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	if len(distribution.Transfers) == 0 {
		return nil, fmt.Errorf("%w: tidak ada draf transfer otomatis yang dapat diprioritaskan", ErrInvalidState)
	}
	if len(orderedIDs) != len(distribution.Transfers) {
		return nil, fmt.Errorf("%w: seluruh draf transfer wajib disertakan dalam urutan prioritas", ErrInvalidInput)
	}
	orderIndex := map[string]int{}
	for index, id := range orderedIDs {
		orderIndex[id] = index
	}
	for _, transfer := range distribution.Transfers {
		if _, ok := orderIndex[transfer.TransferID]; !ok {
			return nil, fmt.Errorf("%w: transfer %s bukan bagian dari pesanan ini", ErrInvalidInput, transfer.TransferNumber)
		}
	}

	lines, err := s.repo.AutoDraftDistributionLines(ctx, tx, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	groups := map[string][]*allocationEntry{}
	groupOrder := make([]string, 0)
	for _, line := range lines {
		position, ok := orderIndex[line.TransferID]
		if !ok {
			continue
		}
		factor, err := s.repo.ItemConversionFactor(ctx, tx, line.ItemType, line.ProductID, line.IngredientID, line.UnitID)
		if err != nil || !factor.GreaterThan(decimal.Zero) {
			factor = decimal.NewFromInt(1)
		}
		key := autoDraftItemKey(line.ItemType, line.ProductID, line.IngredientID)
		entry := &allocationEntry{transferIndex: position, line: line, factor: factor}
		if _, exists := groups[key]; !exists {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], entry)
	}

	for _, key := range groupOrder {
		entries := groups[key]
		sort.SliceStable(entries, func(i, j int) bool {
			return entries[i].transferIndex < entries[j].transferIndex
		})
		totalBase := decimal.Zero
		for _, entry := range entries {
			totalBase = totalBase.Add(round4(entry.line.QuantityAllocated.Mul(entry.factor)))
		}
		remaining := totalBase
		for _, entry := range entries {
			capacity := round4(entry.line.MaximumQuantity.Mul(entry.factor))
			allocated := remaining
			if capacity.LessThan(allocated) {
				allocated = capacity
			}
			if allocated.LessThan(decimal.Zero) {
				allocated = decimal.Zero
			}
			quantity := round4(allocated.Div(entry.factor))
			if quantity.GreaterThan(entry.line.MaximumQuantity) {
				quantity = entry.line.MaximumQuantity
			}
			if quantity.LessThan(decimal.Zero) {
				quantity = decimal.Zero
			}
			entry.newQuantity = quantity
			used := round4(quantity.Mul(entry.factor))
			remaining = remaining.Sub(used)
			if remaining.LessThan(decimal.Zero) {
				remaining = decimal.Zero
			}
		}
		// Any harmless rounding residue goes to the highest-priority branch
		// that still has spare capacity, so no physical quantity is lost.
		if remaining.GreaterThan(decimal.Zero) {
			for _, entry := range entries {
				capacity := round4(entry.line.MaximumQuantity.Mul(entry.factor))
				current := round4(entry.newQuantity.Mul(entry.factor))
				if spare := capacity.Sub(current); spare.GreaterThan(decimal.Zero) {
					add := remaining
					if spare.LessThan(add) {
						add = spare
					}
					entry.newQuantity = round4(entry.newQuantity.Add(add.Div(entry.factor)))
					if entry.newQuantity.GreaterThan(entry.line.MaximumQuantity) {
						entry.newQuantity = entry.line.MaximumQuantity
					}
					remaining = remaining.Sub(add)
					if !remaining.GreaterThan(decimal.Zero) {
						break
					}
				}
			}
		}
	}

	touchedRequests := map[string]bool{}
	keptTransfers := make([]domain.AutoDraftDistributionTransfer, 0, len(distribution.Transfers))
	priority := 0
	for _, orderedID := range orderedIDs {
		var transfer *domain.AutoDraftDistributionTransfer
		for index := range distribution.Transfers {
			if distribution.Transfers[index].TransferID == orderedID {
				transfer = &distribution.Transfers[index]
				break
			}
		}
		if transfer == nil {
			continue
		}
		entries := make([]*allocationEntry, 0)
		for _, key := range groupOrder {
			for _, entry := range groups[key] {
				if entry.transferIndex == orderIndex[transfer.TransferID] {
					entries = append(entries, entry)
				}
			}
		}
		if err := s.repo.ReleaseAutoDraftReservations(ctx, tx, transfer.TransferID); err != nil {
			return nil, err
		}
		if err := s.repo.ClearAutoDraftTransferItems(ctx, tx, transfer.TransferID); err != nil {
			return nil, err
		}
		created := 0
		for _, entry := range entries {
			// ClearAutoDraftTransferItems already removed the previous
			// allocation from the request progress, so the new allocation is
			// written back as-is instead of as a delta.
			if err := s.repo.AdjustItemRequestTransferred(ctx, tx, entry.line.ItemRequestItemID, entry.newQuantity); err != nil {
				return nil, err
			}
			touchedRequests[entry.line.ItemRequestID] = true
			if !entry.newQuantity.GreaterThan(decimal.Zero) {
				continue
			}
			transferItemID, err := s.repo.AddAutoDraftTransferItem(ctx, tx, transfer.TransferID, entry.line.ItemType,
				entry.line.ProductID, entry.line.IngredientID, entry.newQuantity)
			if err != nil {
				return nil, err
			}
			if err := s.repo.InsertAutoDraftFulfillment(ctx, tx, entry.line.ItemRequestID, entry.line.ItemRequestItemID,
				transfer.TransferID, transferItemID, entry.line.ItemType, entry.line.ProductID, entry.line.IngredientID,
				entry.line.UnitID, entry.newQuantity, distribution.CentralOutletID, actorID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertAutoDraftReservation(ctx, tx, transfer.TransferID, transfer.TransferNumber,
				entry.line.ItemType, entry.line.ProductID, entry.line.IngredientID, distribution.CentralOutletID,
				entry.newQuantity, actorID); err != nil {
				return nil, err
			}
			created++
		}
		if created == 0 {
			if err := s.repo.DeleteAutoDraftTransfer(ctx, tx, transfer.TransferID); err != nil {
				return nil, err
			}
			if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", purchaseOrderID, "UPDATED", actorID,
				&distribution.CentralOutletID, nil, nil, map[string]any{
					"document_number":     distribution.PurchaseOrderNumber,
					"removed_transfer":    transfer.TransferNumber,
					"item_request_number": transfer.ItemRequestNumber,
					"reason":              "Reprioritas distribusi mengalihkan seluruh kuota cabang ini.",
				}); err != nil {
				return nil, err
			}
			continue
		}
		priority++
		if err := s.repo.SetAutoDraftPriority(ctx, tx, transfer.TransferID, priority); err != nil {
			return nil, err
		}
		transfer.PriorityRank = priority
		keptTransfers = append(keptTransfers, *transfer)
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transfer.TransferID, "AUTO_DRAFTED", actorID,
			&distribution.CentralOutletID, nil, nil, map[string]any{
				"document_number":     transfer.TransferNumber,
				"item_request_number": transfer.ItemRequestNumber,
				"priority_rank":       priority,
				"reason":              "Reprioritas distribusi alokasi otomatis.",
			}); err != nil {
			return nil, err
		}
	}

	for requestID := range touchedRequests {
		if err := s.repo.RefreshItemRequestStatus(ctx, tx, requestID); err != nil {
			return nil, err
		}
	}

	orderedNumbers := make([]string, 0, len(keptTransfers))
	for _, transfer := range keptTransfers {
		orderedNumbers = append(orderedNumbers, transfer.TransferNumber)
	}
	if err := s.repo.InsertAudit(ctx, tx, "PURCHASE_ORDER", purchaseOrderID, "UPDATED", actorID,
		&distribution.CentralOutletID, nil, nil, map[string]any{
			"document_number":     distribution.PurchaseOrderNumber,
			"auto_draft_priority": orderedNumbers,
		}); err != nil {
		return nil, err
	}

	result, err := s.loadAutoDraftDistribution(ctx, tx, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit reprioritas distribusi: %w", err)
	}
	return result, nil
}

func autoDraftItemKey(itemType string, productID, ingredientID *int) string {
	if itemType == "INGREDIENT" && ingredientID != nil {
		return fmt.Sprintf("INGREDIENT:%d", *ingredientID)
	}
	if productID != nil {
		return fmt.Sprintf("PRODUCT:%d", *productID)
	}
	return "UNKNOWN:0"
}
