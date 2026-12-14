// Package uomconv implements per-item multi-unit (UoM) conversion: CRUD for
// master.item_unit_conversions plus reusable helpers to convert an arbitrary
// packaging unit into the item's single stock base unit.
package uomconv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var (
	ErrNotFound           = errors.New("data konversi satuan tidak ditemukan")
	ErrInvalidItem        = errors.New("item konversi satuan tidak valid")
	ErrConversionNotFound = errors.New("rasio konversi satuan belum terdaftar")
)

// DBTX is the minimal executor so conversion lookups can join active
// transactions owned by the inventory service.
type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// Unit is a base unit descriptor.
type Unit struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// Conversion is one packaging-to-base-unit ratio.
type Conversion struct {
	ID                int     `json:"id"`
	ItemType          string  `json:"item_type"`
	ProductID         *int    `json:"product_id"`
	IngredientID      *int    `json:"ingredient_id"`
	FromUnitID        int     `json:"from_unit_id"`
	FromUnitCode      string  `json:"from_unit_code"`
	FromUnitName      string  `json:"from_unit_name"`
	ToUnitID          int     `json:"to_unit_id"`
	ToUnitCode        string  `json:"to_unit_code"`
	ToUnitName        string  `json:"to_unit_name"`
	ConversionFactor  float64 `json:"conversion_factor"`
	IsDefaultPurchase bool    `json:"is_default_purchase"`
	IsDefaultSales    bool    `json:"is_default_sales"`
	IsActive          bool    `json:"is_active"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

// ItemConversionDetail is the full conversion panel for one product/ingredient.
type ItemConversionDetail struct {
	ItemType       string       `json:"item_type"`
	ItemID         int          `json:"item_id"`
	ItemCode       string       `json:"item_code"`
	ItemName       string       `json:"item_name"`
	BaseUnit       Unit         `json:"base_unit"`
	Conversions    []Conversion `json:"conversions"`
	AvailableUnits []Unit       `json:"available_units"`
}

type CreateConversionRequest struct {
	FromUnitID        int     `json:"from_unit_id" validate:"required,gt=0"`
	ConversionFactor  float64 `json:"conversion_factor" validate:"required,gt=0"`
	IsDefaultPurchase bool    `json:"is_default_purchase"`
	IsDefaultSales    bool    `json:"is_default_sales"`
	Reason            *string `json:"reason" validate:"omitempty,max=500"`
}

type Service struct {
	db *pgxpool.Pool
}

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func normalizeItemType(itemType string) (string, error) {
	t := strings.ToUpper(strings.TrimSpace(itemType))
	switch t {
	case "PRODUCT", "INGREDIENT":
		return t, nil
	default:
		return "", fmt.Errorf("%w: tipe item harus PRODUK atau BAHAN", ErrInvalidItem)
	}
}

func idColumn(itemType string) string {
	if itemType == "PRODUCT" {
		return "product_id"
	}
	return "ingredient_id"
}

// loadItem reads the item identity plus its locked base unit.
func loadItem(ctx context.Context, exec DBTX, itemType string, itemID int) (code, name string, base Unit, err error) {
	if itemType == "PRODUCT" {
		err = exec.QueryRow(ctx, `SELECT p.sku, p.name, u.id, u.code, u.name
			FROM master.products p
			JOIN master.units u ON u.id = p.unit_id
			WHERE p.id = $1`, itemID).Scan(&code, &name, &base.ID, &base.Code, &base.Name)
	} else {
		err = exec.QueryRow(ctx, `SELECT i.code, i.name, u.id, u.code, u.name
			FROM master.ingredients i
			JOIN master.units u ON u.id = i.unit_id
			WHERE i.id = $1`, itemID).Scan(&code, &name, &base.ID, &base.Code, &base.Name)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", Unit{}, ErrNotFound
	}
	if err != nil {
		return "", "", Unit{}, fmt.Errorf("load item base unit: %w", err)
	}
	return code, name, base, nil
}

// BaseUnit returns the stock base unit for a product/ingredient.
func BaseUnit(ctx context.Context, exec DBTX, itemType string, itemID int) (Unit, error) {
	t, err := normalizeItemType(itemType)
	if err != nil {
		return Unit{}, err
	}
	_, _, base, err := loadItem(ctx, exec, t, itemID)
	return base, err
}

// FactorFor resolves how many base units one packaging unit represents. A nil
// or base unit returns 1 without touching the database.
func FactorFor(ctx context.Context, exec DBTX, itemType string, itemID int, fromUnitID *int) (decimal.Decimal, error) {
	if fromUnitID == nil || *fromUnitID <= 0 {
		return decimal.NewFromInt(1), nil
	}
	t, err := normalizeItemType(itemType)
	if err != nil {
		return decimal.Decimal{}, err
	}
	base, err := BaseUnit(ctx, exec, t, itemID)
	if err != nil {
		return decimal.Decimal{}, err
	}
	if base.ID == *fromUnitID {
		return decimal.NewFromInt(1), nil
	}

	col := idColumn(t)
	var raw string
	err = exec.QueryRow(ctx, fmt.Sprintf(`SELECT conversion_factor::text
		FROM master.item_unit_conversions
		WHERE %s = $1 AND from_unit_id = $2 AND to_unit_id = $3 AND is_active = true
		LIMIT 1`, col), itemID, *fromUnitID, base.ID).Scan(&raw)
	if err == nil {
		return decimal.NewFromString(raw)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Decimal{}, fmt.Errorf("lookup item conversion: %w", err)
	}

	// Fallback to the global unit conversion table.
	err = exec.QueryRow(ctx, `SELECT factor::text FROM master.unit_conversions
		WHERE from_unit_id = $1 AND to_unit_id = $2 AND is_active = true
		LIMIT 1`, *fromUnitID, base.ID).Scan(&raw)
	if err == nil {
		return decimal.NewFromString(raw)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return decimal.Decimal{}, fmt.Errorf("lookup global conversion: %w", err)
	}
	return decimal.Decimal{}, fmt.Errorf("%w untuk item %s", ErrConversionNotFound, t)
}

// ConvertToBaseUnit converts qty from a packaging unit into the base unit.
func ConvertToBaseUnit(ctx context.Context, exec DBTX, itemType string, itemID int, fromUnitID *int, qty decimal.Decimal) (decimal.Decimal, error) {
	factor, err := FactorFor(ctx, exec, itemType, itemID, fromUnitID)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return qty.Mul(factor), nil
}

// ValidateUnit ensures a BOM row unit is either the base unit or has a
// registered conversion ratio for the referenced item.
func ValidateUnit(ctx context.Context, exec DBTX, itemType string, itemID int, unitID *int) error {
	if unitID == nil || *unitID <= 0 {
		return nil
	}
	_, err := FactorFor(ctx, exec, itemType, itemID, unitID)
	return err
}

func (s *Service) listConversions(ctx context.Context, itemType string, itemID int) ([]Conversion, error) {
	col := idColumn(itemType)
	rows, err := s.db.Query(ctx, fmt.Sprintf(`SELECT c.id, c.item_type, c.product_id, c.ingredient_id,
		c.from_unit_id, uf.code, uf.name, c.to_unit_id, ut.code, ut.name,
		c.conversion_factor::float8, c.is_default_purchase, c.is_default_sales, c.is_active,
		to_char(c.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'), to_char(c.updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM master.item_unit_conversions c
		JOIN master.units uf ON uf.id = c.from_unit_id
		JOIN master.units ut ON ut.id = c.to_unit_id
		WHERE c.%s = $1 AND c.is_active = true
		ORDER BY uf.name`, col), itemID)
	if err != nil {
		return nil, fmt.Errorf("list item conversions: %w", err)
	}
	defer rows.Close()
	out := make([]Conversion, 0)
	for rows.Next() {
		var c Conversion
		if err := rows.Scan(&c.ID, &c.ItemType, &c.ProductID, &c.IngredientID,
			&c.FromUnitID, &c.FromUnitCode, &c.FromUnitName, &c.ToUnitID, &c.ToUnitCode, &c.ToUnitName,
			&c.ConversionFactor, &c.IsDefaultPurchase, &c.IsDefaultSales, &c.IsActive,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) availableUnits(ctx context.Context) ([]Unit, error) {
	rows, err := s.db.Query(ctx, `SELECT id, code, name FROM master.units WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Unit, 0)
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.Code, &u.Name); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Get returns the base unit, available units, and active conversions.
func (s *Service) Get(ctx context.Context, itemType string, itemID int) (*ItemConversionDetail, error) {
	t, err := normalizeItemType(itemType)
	if err != nil {
		return nil, err
	}
	code, name, base, err := loadItem(ctx, s.db, t, itemID)
	if err != nil {
		return nil, err
	}
	conversions, err := s.listConversions(ctx, t, itemID)
	if err != nil {
		return nil, err
	}
	units, err := s.availableUnits(ctx)
	if err != nil {
		return nil, err
	}
	return &ItemConversionDetail{
		ItemType: t, ItemID: itemID, ItemCode: code, ItemName: name,
		BaseUnit: base, Conversions: conversions, AvailableUnits: units,
	}, nil
}

// Create registers a packaging unit ratio; to_unit_id is always forced to the
// item's base unit. The change is written to inventory_audit_logs.
func (s *Service) Create(ctx context.Context, itemType string, itemID int, req CreateConversionRequest, actorID uuid.UUID, outletID *int) (*ItemConversionDetail, error) {
	t, err := normalizeItemType(itemType)
	if err != nil {
		return nil, err
	}
	if req.ConversionFactor <= 0 {
		return nil, fmt.Errorf("%w: rasio konversi harus lebih dari 0", ErrInvalidItem)
	}
	code, name, base, err := loadItem(ctx, s.db, t, itemID)
	if err != nil {
		return nil, err
	}
	if req.FromUnitID == base.ID {
		return nil, fmt.Errorf("%w: satuan kemasan tidak boleh sama dengan satuan dasar %s", ErrInvalidItem, base.Code)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	col := idColumn(t)
	query := fmt.Sprintf(`INSERT INTO master.item_unit_conversions
		(item_type, %s, from_unit_id, to_unit_id, conversion_factor, is_default_purchase, is_default_sales, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true)
		ON CONFLICT (%s, from_unit_id) WHERE %s IS NOT NULL AND is_active = true
		DO UPDATE SET to_unit_id = EXCLUDED.to_unit_id,
			conversion_factor = EXCLUDED.conversion_factor,
			is_default_purchase = EXCLUDED.is_default_purchase,
			is_default_sales = EXCLUDED.is_default_sales,
			updated_at = CURRENT_TIMESTAMP
		RETURNING id`, col, col, col)

	var convID int
	if err := tx.QueryRow(ctx, query, t, itemID, req.FromUnitID, base.ID,
		req.ConversionFactor, req.IsDefaultPurchase, req.IsDefaultSales).Scan(&convID); err != nil {
		return nil, fmt.Errorf("simpan konversi satuan: %w", err)
	}

	var fromUnitCode, fromUnitName string
	if err := tx.QueryRow(ctx, `SELECT code, name FROM master.units WHERE id = $1`, req.FromUnitID).Scan(&fromUnitCode, &fromUnitName); err != nil {
		return nil, fmt.Errorf("load satuan kemasan: %w", err)
	}
	newValues := map[string]any{
		"item_type": t, "item_name": name, "item_code": code,
		"from_unit_id": req.FromUnitID, "from_unit_code": fromUnitCode, "from_unit_name": fromUnitName,
		"to_unit_id": base.ID, "to_unit_code": base.Code, "to_unit_name": base.Name,
		"conversion_factor":   req.ConversionFactor,
		"is_default_purchase": req.IsDefaultPurchase, "is_default_sales": req.IsDefaultSales,
	}
	entityID := auditEntityID(t, itemID, convID)
	if err := insertAudit(ctx, tx, entityID, "CREATED", outletID, actorID, req.Reason, nil, newValues); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit konversi satuan: %w", err)
	}
	return s.Get(ctx, t, itemID)
}

// Delete soft-deactivates a conversion (preserving history) and audits it.
func (s *Service) Delete(ctx context.Context, itemType string, itemID, convID int, actorID uuid.UUID, outletID *int, reason *string) error {
	t, err := normalizeItemType(itemType)
	if err != nil {
		return err
	}
	col := idColumn(t)
	itemCode, itemName, _, err := loadItem(ctx, s.db, t, itemID)
	if err != nil {
		return err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var fromUnitID, toUnitID int
	var fromUnitCode, fromUnitName, toUnitCode, toUnitName string
	var factor float64
	var isActive bool
	err = tx.QueryRow(ctx, fmt.Sprintf(`SELECT c.from_unit_id, uf.code, uf.name,
		c.to_unit_id, ut.code, ut.name, c.conversion_factor::float8, c.is_active
		FROM master.item_unit_conversions c
		JOIN master.units uf ON uf.id = c.from_unit_id
		JOIN master.units ut ON ut.id = c.to_unit_id
		WHERE c.id = $1 AND c.%s = $2 FOR UPDATE OF c`, col), convID, itemID).
		Scan(&fromUnitID, &fromUnitCode, &fromUnitName, &toUnitID, &toUnitCode, &toUnitName, &factor, &isActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load konversi satuan: %w", err)
	}
	if !isActive {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE master.item_unit_conversions
		SET is_active = false, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, convID); err != nil {
		return fmt.Errorf("nonaktifkan konversi satuan: %w", err)
	}
	oldValues := map[string]any{
		"item_type": t, "item_name": itemName, "item_code": itemCode,
		"from_unit_id": fromUnitID, "from_unit_code": fromUnitCode, "from_unit_name": fromUnitName,
		"to_unit_id": toUnitID, "to_unit_code": toUnitCode, "to_unit_name": toUnitName,
		"conversion_factor": factor, "is_active": true,
	}
	newValues := map[string]any{
		"item_type": t, "item_name": itemName, "item_code": itemCode,
		"from_unit_id": fromUnitID, "from_unit_code": fromUnitCode, "from_unit_name": fromUnitName,
		"to_unit_id": toUnitID, "to_unit_code": toUnitCode, "to_unit_name": toUnitName,
		"conversion_factor": factor, "is_active": false,
	}
	if err := insertAudit(ctx, tx, auditEntityID(t, itemID, convID), "UPDATED", outletID, actorID, reason, oldValues, newValues); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func auditEntityID(itemType string, itemID, convID int) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("item_uom:%s:%d:%d", itemType, itemID, convID)))
}

func insertAudit(ctx context.Context, exec execer, entityID uuid.UUID, action string, outletID *int, actorID uuid.UUID, reason *string, oldValues, newValues any) error {
	var trimmed *string
	if reason != nil {
		r := strings.TrimSpace(*reason)
		if r != "" {
			trimmed = &r
		}
	}
	_, err := exec.Exec(ctx, `INSERT INTO inventory.inventory_audit_logs
		(entity_type, entity_id, action, outlet_id, actor_user_id, reason, old_values, new_values)
		VALUES ('ITEM_UOM', $1::uuid, $2, $3, $4::uuid, $5, $6::jsonb, $7::jsonb)`,
		entityID.String(), action, outletID, actorID, trimmed, jsonOrNull(oldValues), jsonOrNull(newValues))
	if err != nil {
		return fmt.Errorf("catat audit konversi satuan: %w", err)
	}
	return nil
}

func jsonOrNull(v any) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
