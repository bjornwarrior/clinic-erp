package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

var reconciliationSortColumns = map[string]string{
	"reconciliation_number":      "r.reconciliation_number",
	"reconciliation_date":        "r.reconciliation_date",
	"outlet_name":                "o.name",
	"item_name":                  "COALESCE(p.name, g.name, '')",
	"expected_consumed_quantity": "r.expected_consumed_quantity",
	"returned_empty_quantity":    "r.returned_empty_quantity",
	"variance_quantity":          "r.variance_quantity",
	"created_at":                 "r.created_at",
}

const reconciliationSelect = `SELECT r.id::text, r.reconciliation_number, r.company_id, c.name, r.outlet_id, o.name,
	to_char(r.reconciliation_date, 'YYYY-MM-DD'), r.item_type, r.product_id, r.ingredient_id,
	COALESCE(p.sku, g.code, ''), COALESCE(p.name, g.name, ''), r.unit_id, COALESCE(u.code, ''), COALESCE(u.name, ''),
	r.expected_consumed_quantity::text, r.returned_empty_quantity::text, r.variance_quantity::text,
	r.discrepancy_notes, COALESCE(vu.full_name, ''), r.created_at
	FROM waste.empty_container_reconciliations r
	JOIN master.companies c ON c.id = r.company_id
	JOIN master.outlets o ON o.id = r.outlet_id
	LEFT JOIN master.products p ON p.id = r.product_id
	LEFT JOIN master.ingredients g ON g.id = r.ingredient_id
	LEFT JOIN master.units u ON u.id = r.unit_id
	LEFT JOIN iam.users vu ON vu.id = r.verified_by_user_id`

func scanReconciliation(sc rowScanner) (domain.EmptyContainerReconciliationRow, error) {
	var row domain.EmptyContainerReconciliationRow
	var expected, returned, variance string
	err := sc.Scan(&row.ID, &row.ReconciliationNumber, &row.CompanyID, &row.CompanyName, &row.OutletID, &row.OutletName,
		&row.ReconciliationDate, &row.ItemType, &row.ProductID, &row.IngredientID,
		&row.ItemCode, &row.ItemName, &row.UnitID, &row.UnitCode, &row.UnitName,
		&expected, &returned, &variance, &row.DiscrepancyNotes, &row.VerifiedByName, &row.CreatedAt)
	if err != nil {
		return row, err
	}
	row.ExpectedConsumedQuantity = dec(expected)
	row.ReturnedEmptyQuantity = dec(returned)
	row.VarianceQuantity = dec(variance)
	return row, nil
}

func buildReconciliationWhere(f domain.EmptyContainerReconciliationFilter) *whereBuilder {
	w := &whereBuilder{}
	if f.OutletID != nil {
		w.add("r.outlet_id = $%d", *f.OutletID)
	}
	if strings.TrimSpace(f.ItemType) != "" {
		w.add("r.item_type = $%d", strings.TrimSpace(f.ItemType))
	}
	if strings.TrimSpace(f.Search) != "" {
		w.add("(r.reconciliation_number ILIKE '%%' || $%d || '%%' OR COALESCE(p.name, g.name, '') ILIKE '%%' || $%d || '%%' OR COALESCE(p.sku, g.code, '') ILIKE '%%' || $%d || '%%')",
			strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search))
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		w.add("r.reconciliation_date >= $%d::date", strings.TrimSpace(f.DateFrom))
	}
	if strings.TrimSpace(f.DateTo) != "" {
		w.add("r.reconciliation_date <= $%d::date", strings.TrimSpace(f.DateTo))
	}
	return w
}

func (r *Repository) ListReconciliations(ctx context.Context, exec DBTX, f domain.EmptyContainerReconciliationFilter) ([]domain.EmptyContainerReconciliationRow, int64, *domain.EmptyContainerReconciliationSummary, error) {
	page, limit := normalizePage(f.Page, f.Limit)
	where := buildReconciliationWhere(f)

	summary := &domain.EmptyContainerReconciliationSummary{}
	var expected, returned, variance string
	var total int64
	err := exec.QueryRow(ctx, `SELECT COUNT(*)::bigint,
		COALESCE(SUM(r.expected_consumed_quantity), 0)::text,
		COALESCE(SUM(r.returned_empty_quantity), 0)::text,
		COALESCE(SUM(r.variance_quantity), 0)::text,
		COUNT(*) FILTER (WHERE r.variance_quantity <> 0)::bigint
		FROM waste.empty_container_reconciliations r
		LEFT JOIN master.products p ON p.id = r.product_id
		LEFT JOIN master.ingredients g ON g.id = r.ingredient_id
		WHERE `+where.sql(), where.args...).
		Scan(&total, &expected, &returned, &variance, &summary.WithVarianceCount)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("hitung ringkasan rekonsiliasi vial: %w", err)
	}
	summary.TotalReconciliations = total
	summary.TotalExpected = dec(expected)
	summary.TotalReturned = dec(returned)
	summary.TotalVariance = dec(variance)

	orderBy := sortedClause(f.SortBy, f.SortDir, reconciliationSortColumns, "r.reconciliation_date DESC, r.created_at DESC")
	args := append([]any{}, where.args...)
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`%s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, reconciliationSelect, where.sql(), orderBy, len(args)-1, len(args))
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ambil daftar rekonsiliasi vial: %w", err)
	}
	defer rows.Close()
	out := make([]domain.EmptyContainerReconciliationRow, 0)
	for rows.Next() {
		row, err := scanReconciliation(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, row)
	}
	return out, total, summary, rows.Err()
}

func (r *Repository) GetReconciliation(ctx context.Context, exec DBTX, id string) (*domain.EmptyContainerReconciliationRow, error) {
	row, err := scanReconciliation(exec.QueryRow(ctx, reconciliationSelect+` WHERE r.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil rekonsiliasi vial: %w", err)
	}
	return &row, nil
}

// ExpectedConsumption sums outbound usage of one vial-flagged item inside the
// given date range.
func (r *Repository) ExpectedConsumption(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int,
	outletID int, periodStart, periodEnd string) (decimal.Decimal, error) {
	col, arg := "d.product_id", productID
	if itemType == "INGREDIENT" {
		col, arg = "d.ingredient_id", ingredientID
	}
	var raw string
	err := exec.QueryRow(ctx, `SELECT COALESCE(SUM(d.quantity), 0)::text
		FROM inventory.stock_movement_details d
		JOIN inventory.stock_movements m ON m.id = d.stock_movement_id
		WHERE d.item_type = $1 AND `+col+` = $2 AND m.outlet_id = $3
		  AND m.movement_type IN ('SALE','RECIPE_DEDUCT','BOM_DEDUCT','WASTE','ADJUSTMENT')
		  AND m.posted_at::date >= $4::date AND m.posted_at::date <= $5::date`,
		itemType, arg, outletID, strings.TrimSpace(periodStart), strings.TrimSpace(periodEnd)).Scan(&raw)
	if err != nil {
		return decimal.Zero, fmt.Errorf("hitung pemakaian vial: %w", err)
	}
	return dec(raw), nil
}

func (r *Repository) InsertReconciliation(ctx context.Context, exec DBTX, number string,
	input domain.EmptyContainerReconciliationInput, companyID int, actorID string) (string, error) {
	variance := input.ExpectedConsumedQuantity.Sub(input.ReturnedEmptyQuantity)
	var id string
	err := exec.QueryRow(ctx, `INSERT INTO waste.empty_container_reconciliations
		(reconciliation_number, company_id, outlet_id, reconciliation_date, item_type, product_id, ingredient_id,
		 unit_id, expected_consumed_quantity, returned_empty_quantity, variance_quantity, discrepancy_notes, verified_by_user_id)
		VALUES ($1, $2, $3, COALESCE(NULLIF($4, '')::date, CURRENT_DATE), $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13, '')::uuid)
		RETURNING id::text`,
		number, companyID, input.OutletID, strings.TrimSpace(input.ReconciliationDate), input.ItemType,
		input.ProductID, input.IngredientID, input.UnitID, input.ExpectedConsumedQuantity,
		input.ReturnedEmptyQuantity, variance, strPtr(input.DiscrepancyNotes), actorID).Scan(&id)
	if err != nil {
		if isDuplicate(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("catat rekonsiliasi vial: %w", err)
	}
	return id, nil
}

// ItemFlaggedForReturn checks the master flag of the selected item.
func (r *Repository) ItemFlaggedForReturn(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) (bool, error) {
	var flagged bool
	var err error
	if itemType == "PRODUCT" {
		if productID == nil {
			return false, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT requires_empty_container_return FROM master.products WHERE id = $1`, *productID).Scan(&flagged)
	} else {
		if ingredientID == nil {
			return false, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT requires_empty_container_return FROM master.ingredients WHERE id = $1`, *ingredientID).Scan(&flagged)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("ambil penanda vial kembali: %w", err)
	}
	return flagged, nil
}
