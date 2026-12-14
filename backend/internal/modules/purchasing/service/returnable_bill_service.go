package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
)

var returnableBillMatchLabels = map[string]string{
	"MATCHED":        "Cocok",
	"DISCREPANCY":    "Selisih",
	"PENDING":        "Menunggu",
	"FORCE_APPROVED": "Disetujui Paksa",
}

// SearchBillsForReturn returns unpaid vendor bills for the debit note form.
func (s *Service) SearchBillsForReturn(ctx context.Context, query string, vendorID *int,
	goodsReceiptID *string, limit int) ([]domain.ReturnableBillOption, error) {
	if goodsReceiptID != nil && strings.TrimSpace(*goodsReceiptID) != "" && !isUUID(*goodsReceiptID) {
		return nil, fmt.Errorf("%w: penerimaan barang tidak valid", ErrInvalidInput)
	}
	items, err := s.repo.SearchReturnableBills(ctx, query, vendorID, goodsReceiptID, limit)
	if err != nil {
		return nil, err
	}
	for i := range items {
		label, ok := returnableBillMatchLabels[strings.ToUpper(strings.TrimSpace(items[i].MatchStatus))]
		if !ok {
			label = "Menunggu"
		}
		items[i].MatchStatusLabel = label
	}
	return items, nil
}

func isUUID(raw string) bool {
	raw = strings.TrimSpace(raw)
	if len(raw) != 36 {
		return false
	}
	for i, ch := range raw {
		switch i {
		case 8, 13, 18, 23:
			if ch != '-' {
				return false
			}
		default:
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
				return false
			}
		}
	}
	return true
}
