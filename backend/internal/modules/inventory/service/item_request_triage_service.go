package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
	"github.com/username/project-erp/backend/internal/modules/inventory/repository"
)

// BulkTriagePurchaseRequests converts the selected triage lines into a single
// combined purchase request. Every line is linked to its created item so a
// later rejection or cancellation can roll the request back precisely.
func (s *Service) BulkTriagePurchaseRequests(ctx context.Context, input domain.BulkPurchaseRequestInput, actorID string, outletScope *int) (*domain.BulkTriageResult, error) {
	requestedIDs := append([]string{}, input.LineIDs...)
	for _, item := range input.Items {
		requestedIDs = append(requestedIDs, item.ItemRequestItemID)
	}
	lineIDs := normalizeLineIDs(requestedIDs)
	if len(lineIDs) == 0 {
		return nil, fmt.Errorf("%w: pilih minimal satu baris triage", ErrInvalidRequest)
	}
	explicitItems := len(input.Items) > 0
	quantityOverrides := map[string]decimal.Decimal{}
	selectedLines := map[string]bool{}
	for _, item := range input.Items {
		id := strings.TrimSpace(item.ItemRequestItemID)
		if id == "" {
			continue
		}
		selectedLines[id] = true
		if item.Quantity.GreaterThan(decimal.Zero) {
			quantityOverrides[id] = item.Quantity
		}
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lines, err := s.repo.TriageLinesByIDs(ctx, tx, lineIDs)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: baris triage terpilih sudah tidak memiliki sisa permintaan", ErrInvalidRequest)
	}

	destination := input.DestinationOutletID
	if destination <= 0 {
		destination = defaultCentralOutletID(lines)
	}
	if destination <= 0 {
		return nil, fmt.Errorf("%w: cabang tujuan permintaan pembelian wajib dipilih", ErrInvalidRequest)
	}
	if outletScope != nil {
		destination = *outletScope
	}
	companyID := input.BuyerCompanyID
	if companyID <= 0 {
		companyID, err = s.repo.ItemRequestCompanyID(ctx, tx, destination)
		if err != nil {
			return nil, fmt.Errorf("%w: cabang tujuan tidak ditemukan", ErrInvalidRequest)
		}
	}

	departmentID := input.RequestingDepartmentID
	if departmentID <= 0 {
		departmentID = lines[0].RequestingDepartmentID
	}
	if departmentID <= 0 {
		departmentID, err = s.repo.FirstActiveDepartmentID(ctx, tx)
		if err != nil {
			return nil, fmt.Errorf("%w: departemen peminta wajib dipilih", ErrInvalidRequest)
		}
	}
	urgency := strings.ToUpper(strings.TrimSpace(input.Urgency))
	if _, ok := map[string]bool{"NORMAL": true, "URGENT": true, "EMERGENCY": true}[urgency]; !ok {
		urgency = highestUrgency(lines)
	}
	priority := urgencyToPriorityForService(urgency)
	expectedDate := resolveBulkExpectedDeliveryDate(input.ExpectedDeliveryDate, lines)
	notes := fmt.Sprintf("Triage gabungan %d baris", len(lines))
	if input.Notes != nil && strings.TrimSpace(*input.Notes) != "" {
		notes = strings.TrimSpace(*input.Notes)
	}
	number := movementNumber("PR")
	purchaseRequestID, err := s.repo.CreateBulkPurchaseRequest(ctx, tx, number, departmentID, destination, companyID,
		urgency, priority, expectedDate, notes, actorID, nil)
	if err != nil {
		return nil, err
	}

	for _, line := range lines {
		if explicitItems && !selectedLines[line.ID] {
			continue
		}
		qty := line.QuantityRemaining
		if override, ok := quantityOverrides[line.ID]; ok {
			qty = decimal.Min(override, line.QuantityRemaining)
		}
		if !qty.GreaterThan(decimal.Zero) {
			continue
		}
		itemID, err := s.repo.AddPurchaseRequestItemRaw(ctx, tx, purchaseRequestID, line, line.UnitID, qty, companyID)
		if err != nil {
			return nil, err
		}
		if err := s.repo.InsertPurchaseRequestLink(ctx, tx, line.ItemRequestID, line.ID,
			purchaseRequestID, itemID, qty, actorID); err != nil {
			return nil, err
		}
		if err := s.repo.AddItemRequestItemProgress(ctx, tx, line.ID, "PURCHASE_REQUEST", qty); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", line.ItemRequestID, "TRIAGED_TO_PURCHASE_REQUEST",
			&line.RequestingOutletID, actorID, nil,
			auditIdentity(map[string]any{"status": line.Status}, line.ItemRequestNumber, "", "", ""),
			auditIdentity(map[string]any{
				"status":                  "PROCESSING",
				"purchase_request_number": number,
				"item_name":               line.ItemName,
				"quantity":                qty,
			}, line.ItemRequestNumber, "", line.ItemName, line.ItemCode)); err != nil {
			return nil, err
		}
	}

	if _, err := s.repo.RecalculateItemRequestStatuses(ctx, tx, uniqueRequestIDs(lines)); err != nil {
		return nil, err
	}
	if err := s.repo.InsertPurchasingAudit(ctx, tx, "PURCHASE_REQUEST", purchaseRequestID, "CREATED_FROM_TRIAGE", actorID, &destination,
		trimmedStringPtr(input.Notes), nil, map[string]any{
			"status": "SUBMITTED", "purchase_request_number": number, "line_count": len(lines),
		}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &domain.BulkTriageResult{
		PurchaseRequestID:     purchaseRequestID,
		PurchaseRequestNumber: number,
		LineCount:             len(lines),
	}, nil
}

// BulkTriageTransfers groups the selected lines per requesting outlet and
// creates one stock transfer per outlet, automatically pulling from each
// outlet's default source (central) warehouse.
func (s *Service) BulkTriageTransfers(ctx context.Context, input domain.BulkTransferInput, actorID string, outletScope *int) (*domain.BulkTriageResult, error) {
	lineIDs := normalizeLineIDs(input.LineIDs)
	if len(lineIDs) == 0 {
		return nil, fmt.Errorf("%w: pilih minimal satu baris triage", ErrInvalidRequest)
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lines, err := s.repo.TriageLinesByIDs(ctx, tx, lineIDs)
	if err != nil {
		return nil, err
	}
	if outletScope != nil {
		filtered := make([]repository.TriageLineRow, 0, len(lines))
		for _, line := range lines {
			if line.RequestingOutletID == *outletScope {
				filtered = append(filtered, line)
			}
		}
		lines = filtered
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: tidak ada baris triage untuk cabang aktif", ErrInvalidRequest)
	}

	// The frontend builds device_ids by walking line_ids in order, so the rows
	// are re-sorted to that exact order before a single unit id is consumed.
	lines = reorderTriageLines(lines, lineIDs)
	devicePicks, err := assignTriageDeviceIDs(lines, input.DeviceIDs)
	if err != nil {
		return nil, err
	}

	grouped := map[int][]repository.TriageLineRow{}
	order := make([]int, 0)
	for _, line := range lines {
		if _, exists := grouped[line.RequestingOutletID]; !exists {
			order = append(order, line.RequestingOutletID)
		}
		grouped[line.RequestingOutletID] = append(grouped[line.RequestingOutletID], line)
	}

	result := &domain.BulkTriageResult{TransferIDs: []string{}, TransferNumbers: []string{}}
	for _, target := range order {
		group := grouped[target]
		source := input.SourceOutletID
		if source <= 0 {
			source = defaultSourceOutletID(group)
		}
		if source <= 0 {
			return nil, fmt.Errorf("%w: cabang sumber acuan belum ditetapkan untuk %s", ErrInvalidRequest, group[0].RequestingOutletName)
		}
		if source == target {
			return nil, fmt.Errorf("%w: cabang sumber transfer tidak boleh sama dengan cabang peminta", ErrInvalidRequest)
		}
		number := movementNumber("TRF")
		notes := "Triage transfer " + group[0].ItemRequestNumber
		transferID, err := s.repo.CreateStockTransfer(ctx, tx, number, source, target, actorID, notes)
		if err != nil {
			return nil, err
		}
		lineCount := 0
		for _, line := range group {
			qty := line.QuantityRemaining
			if !qty.GreaterThan(decimal.Zero) {
				continue
			}
			transferItemID, err := s.repo.AddStockTransferItemForLine(ctx, tx, transferID, line, qty, devicePicks[line.ID])
			if err != nil {
				return nil, err
			}
			if err := s.repo.InsertTransferLink(ctx, tx, line.ItemRequestID, line.ID, transferID, transferItemID, qty, actorID); err != nil {
				return nil, err
			}
			if err := s.repo.AddItemRequestItemProgress(ctx, tx, line.ID, "STOCK_TRANSFER", qty); err != nil {
				return nil, err
			}
			lineCount++
			if err := s.repo.InsertAudit(ctx, tx, "ITEM_REQUEST", line.ItemRequestID, "TRIAGED_TO_TRANSFER",
				&line.RequestingOutletID, actorID, nil,
				auditIdentity(map[string]any{"status": line.Status}, line.ItemRequestNumber, "", "", ""),
				auditIdentity(map[string]any{
					"status":          "PROCESSING",
					"transfer_number": number,
					"item_name":       line.ItemName,
					"quantity":        qty,
				}, line.ItemRequestNumber, "", line.ItemName, line.ItemCode)); err != nil {
				return nil, err
			}
		}
		if lineCount == 0 {
			continue
		}
		if _, err := s.repo.RecalculateItemRequestStatuses(ctx, tx, uniqueRequestIDs(group)); err != nil {
			return nil, err
		}
		if err := s.repo.InsertAudit(ctx, tx, "STOCK_TRANSFER", transferID, "CREATED", &source, actorID, trimmedStringPtr(input.Notes),
			nil, map[string]any{"status": "REQUESTED", "transfer_number": number, "line_count": lineCount}); err != nil {
			return nil, err
		}
		result.TransferIDs = append(result.TransferIDs, transferID)
		result.TransferNumbers = append(result.TransferNumbers, number)
		result.LineCount += lineCount
	}
	if len(result.TransferIDs) == 0 {
		return nil, fmt.Errorf("%w: tidak ada baris triage yang dapat ditransfer", ErrInvalidRequest)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func normalizeLineIDs(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

// reorderTriageLines sorts the loaded rows into the exact order of the
// requested line ids. The database returns them in its own order, while the
// flat device_ids payload was built by the frontend in line_ids order.
func reorderTriageLines(lines []repository.TriageLineRow, order []string) []repository.TriageLineRow {
	position := make(map[string]int, len(order))
	for i, id := range order {
		position[id] = i
	}
	sort.SliceStable(lines, func(i, j int) bool {
		return position[lines[i].ID] < position[lines[j].ID]
	})
	return lines
}

// assignTriageDeviceIDs slices the flat device_ids payload per DEVICE line in
// line order: PRODUCT and INGREDIENT lines never consume an id, and a payload
// that runs out before every DEVICE line is covered fails with
// ErrInsufficientDeviceUnits instead of silently allocating other units.
func assignTriageDeviceIDs(lines []repository.TriageLineRow, deviceIDs []int) (map[string][]int, error) {
	picks := map[string][]int{}
	remaining := deviceIDs
	explicit := len(deviceIDs) > 0
	for _, line := range lines {
		if !strings.EqualFold(strings.TrimSpace(line.ItemType), "DEVICE") {
			continue
		}
		qty := line.QuantityRemaining
		if !qty.GreaterThan(decimal.Zero) {
			continue
		}
		if !qty.Equal(qty.Truncate(0)) || qty.IntPart() < 1 {
			return nil, fmt.Errorf("%w: kuantitas perangkat harus bilangan bulat minimal 1", ErrInvalidRequest)
		}
		if !explicit {
			continue
		}
		needed := int(qty.IntPart())
		if len(remaining) < needed {
			return nil, ErrInsufficientDeviceUnits
		}
		picks[line.ID] = append([]int{}, remaining[:needed]...)
		remaining = remaining[needed:]
	}
	return picks, nil
}

func uniqueRequestIDs(lines []repository.TriageLineRow) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if seen[line.ItemRequestID] {
			continue
		}
		seen[line.ItemRequestID] = true
		out = append(out, line.ItemRequestID)
	}
	return out
}

func defaultCentralOutletID(lines []repository.TriageLineRow) int {
	for _, line := range lines {
		if line.DefaultSourceOutletID != nil && *line.DefaultSourceOutletID > 0 {
			return *line.DefaultSourceOutletID
		}
	}
	return 0
}

func defaultSourceOutletID(lines []repository.TriageLineRow) int {
	for _, line := range lines {
		if line.DefaultSourceOutletID != nil && *line.DefaultSourceOutletID > 0 {
			return *line.DefaultSourceOutletID
		}
		if line.SourceOutletID != nil && *line.SourceOutletID > 0 {
			return *line.SourceOutletID
		}
	}
	return 0
}

func highestUrgency(lines []repository.TriageLineRow) string {
	rank := map[string]int{"NORMAL": 0, "URGENT": 1, "EMERGENCY": 2}
	best := "NORMAL"
	for _, line := range lines {
		if rank[line.Urgency] > rank[best] {
			best = line.Urgency
		}
	}
	return best
}

func urgencyToPriorityForService(urgency string) string {
	switch strings.ToUpper(strings.TrimSpace(urgency)) {
	case "EMERGENCY":
		return "CRITICAL"
	case "URGENT":
		return "HIGH"
	default:
		return "MEDIUM"
	}
}

// resolveBulkExpectedDeliveryDate never sends a past date to purchasing. It
// uses the earliest needed-by date from the source requests, clamped to today.
func resolveBulkExpectedDeliveryDate(explicit *string, lines []repository.TriageLineRow) string {
	today := time.Now().Format("2006-01-02")
	if explicit != nil {
		if value := strings.TrimSpace(*explicit); value != "" {
			if value < today {
				return today
			}
			return value
		}
	}
	earliest := ""
	for _, line := range lines {
		if line.NeededByDate == nil {
			continue
		}
		value := strings.TrimSpace(*line.NeededByDate)
		if value == "" {
			continue
		}
		if earliest == "" || value < earliest {
			earliest = value
		}
	}
	if earliest == "" || earliest < today {
		return today
	}
	return earliest
}

func trimmedStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
