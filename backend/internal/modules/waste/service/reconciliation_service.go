package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

func (s *Service) ListReconciliations(ctx context.Context, f domain.EmptyContainerReconciliationFilter) (*domain.PageResult[domain.EmptyContainerReconciliationRow], error) {
	items, total, summary, err := s.repo.ListReconciliations(ctx, s.repo.DB(), f)
	if err != nil {
		return nil, err
	}
	page, limit := f.Page, f.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return &domain.PageResult[domain.EmptyContainerReconciliationRow]{Items: items, Total: total, Page: page, Limit: limit, Summary: summary}, nil
}

func (s *Service) GetReconciliation(ctx context.Context, id string) (*domain.EmptyContainerReconciliationRow, error) {
	return s.repo.GetReconciliation(ctx, s.repo.DB(), id)
}

func (s *Service) VialItems(ctx context.Context) ([]domain.EmptyContainerItemOption, error) {
	return s.repo.VialItems(ctx)
}

func (s *Service) PreviewExpectedConsumption(ctx context.Context, input domain.EmptyContainerReconciliationInput) (*domain.ExpectedConsumption, error) {
	if input.OutletID <= 0 {
		return nil, fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	itemType := strings.ToUpper(strings.TrimSpace(input.ItemType))
	if itemType != "PRODUCT" && itemType != "INGREDIENT" {
		return nil, fmt.Errorf("%w: jenis item tidak valid", ErrInvalidInput)
	}
	if strings.TrimSpace(input.PeriodStartDate) == "" || strings.TrimSpace(input.PeriodEndDate) == "" {
		return nil, fmt.Errorf("%w: rentang tanggal pemakaian wajib diisi", ErrInvalidInput)
	}
	flagged, err := s.repo.ItemFlaggedForReturn(ctx, s.repo.DB(), itemType, input.ProductID, input.IngredientID)
	if err != nil {
		return nil, err
	}
	if !flagged {
		return nil, fmt.Errorf("%w: item tidak ditandai wajib kembali kemasan", ErrInvalidInput)
	}
	expected, err := s.repo.ExpectedConsumption(ctx, s.repo.DB(), itemType, input.ProductID, input.IngredientID,
		input.OutletID, input.PeriodStartDate, input.PeriodEndDate)
	if err != nil {
		return nil, err
	}
	unitCode, unitName, err := s.itemUnit(ctx, input.OutletID, itemType, input.ProductID, input.IngredientID)
	if err != nil {
		return nil, err
	}
	return &domain.ExpectedConsumption{
		ExpectedConsumedQuantity: expected,
		UnitCode:                 unitCode,
		UnitName:                 unitName,
		PeriodStartDate:          input.PeriodStartDate,
		PeriodEndDate:            input.PeriodEndDate,
	}, nil
}

func (s *Service) itemUnit(ctx context.Context, outletID int, itemType string, productID, ingredientID *int) (string, string, error) {
	var code, name string
	var err error
	col, arg := "p.id", productID
	table := "master.products p"
	if itemType == "INGREDIENT" {
		col, arg = "i.id", ingredientID
		table = "master.ingredients i"
	}
	err = s.repo.DB().QueryRow(ctx, `SELECT u.code, u.name FROM `+table+`
		JOIN master.units u ON u.id = `+unitCol(itemType)+` WHERE `+col+` = $1`, *arg).Scan(&code, &name)
	if err != nil {
		return "", "", fmt.Errorf("ambil satuan item: %w", err)
	}
	return code, name, nil
}

func unitCol(itemType string) string {
	if itemType == "INGREDIENT" {
		return "i.unit_id"
	}
	return "p.unit_id"
}

func (s *Service) CreateReconciliation(ctx context.Context, input domain.EmptyContainerReconciliationInput, actorID string) (string, error) {
	if input.OutletID <= 0 {
		return "", fmt.Errorf("%w: cabang wajib dipilih", ErrInvalidInput)
	}
	itemType := strings.ToUpper(strings.TrimSpace(input.ItemType))
	if itemType != "PRODUCT" && itemType != "INGREDIENT" {
		return "", fmt.Errorf("%w: jenis item tidak valid", ErrInvalidInput)
	}
	if input.ReturnedEmptyQuantity.LessThan(decimal.Zero) {
		return "", fmt.Errorf("%w: jumlah vial kosong yang dikembalikan tidak boleh negatif", ErrInvalidInput)
	}
	flagged, err := s.repo.ItemFlaggedForReturn(ctx, s.repo.DB(), itemType, input.ProductID, input.IngredientID)
	if err != nil {
		return "", err
	}
	if !flagged {
		return "", fmt.Errorf("%w: item tidak ditandai wajib kembali kemasan", ErrInvalidInput)
	}
	expected := input.ExpectedConsumedQuantity
	if strings.TrimSpace(input.PeriodStartDate) != "" && strings.TrimSpace(input.PeriodEndDate) != "" {
		expected, err = s.repo.ExpectedConsumption(ctx, s.repo.DB(), itemType, input.ProductID, input.IngredientID,
			input.OutletID, input.PeriodStartDate, input.PeriodEndDate)
		if err != nil {
			return "", err
		}
		input.ExpectedConsumedQuantity = expected
	}
	variance := expected.Sub(input.ReturnedEmptyQuantity)
	if !variance.IsZero() && strings.TrimSpace(strVal(input.DiscrepancyNotes)) == "" {
		return "", fmt.Errorf("%w: catatan investigasi wajib diisi ketika terdapat selisih", ErrInvalidInput)
	}
	var id string
	err = withTx(ctx, s.repo, func(tx pgx.Tx) error {
		companyID, err := s.repo.OutletCompany(ctx, tx, input.OutletID)
		if err != nil {
			return err
		}
		number, err := s.repo.NextDocumentNumber(ctx, tx, "waste.empty_container_reconciliations", "reconciliation_number", "REK")
		if err != nil {
			return err
		}
		id, err = s.repo.InsertReconciliation(ctx, tx, number, input, companyID, actorID)
		if err != nil {
			return err
		}
		return s.repo.InsertAudit(ctx, tx, "EMPTY_CONTAINER_RECONCILIATION", id, "CREATE", actorID, &input.OutletID, nil, nil,
			map[string]any{
				"document_number":            number,
				"item_type":                  itemType,
				"expected_consumed_quantity": expected.String(),
				"returned_empty_quantity":    input.ReturnedEmptyQuantity.String(),
				"variance_quantity":          variance.String(),
				"discrepancy_notes":          strVal(input.DiscrepancyNotes),
			})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}
