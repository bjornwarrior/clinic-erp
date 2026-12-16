package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var (
	ErrNotFound     = errors.New("data limbah medis tidak ditemukan")
	ErrDuplicate    = errors.New("data limbah medis sudah terdaftar (duplikat)")
	ErrInvalidState = errors.New("status dokumen tidak mengizinkan aksi ini")
	ErrInvalidInput = errors.New("data limbah medis tidak valid")
)

// DBTX is shared by pgxpool and pgx.Tx so every waste mutation (document,
// stock reservation, ledger, and audit) commits atomically.
type DBTX = dbtx.DBTX

type rowScanner interface{ Scan(dest ...any) error }

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() DBTX { return r.db }

func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

func dec(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return d
}

func roundValue(v decimal.Decimal, places int32) decimal.Decimal { return v.Round(places) }

func strPtr(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func strValue(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func decimalPtrString(v decimal.Decimal) string { return v.String() }

func jsonOrNull(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(raw)
}

func sortedClause(sortBy, sortDir string, allowed map[string]string, fallback string) string {
	col, ok := allowed[sortBy]
	if !ok || strings.TrimSpace(sortBy) == "" {
		return fallback
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	if strings.Contains(strings.ToUpper(col), "DATE") || strings.Contains(strings.ToUpper(col), "_AT") || strings.Contains(strings.ToUpper(col), "EXPIRY") {
		return col + " " + dir + " NULLS LAST"
	}
	return col + " " + dir
}

func normalizePage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
}

func nowMonth() string { return time.Now().Format("200601") }

// NextDocumentNumber produces PREFIX-YYYYMM-XXXX inside the caller transaction.
func (r *Repository) NextDocumentNumber(ctx context.Context, exec DBTX, table, column, prefix string) (string, error) {
	// Serialise number generation per document family so concurrent
	// transactions (e.g. integration tests across packages) never compute the
	// same MAX+1 and collide on the unique document-number constraint.
	if _, err := exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, table, column); err != nil {
		return "", fmt.Errorf("kunci nomor dokumen: %w", err)
	}
	monthPrefix := prefix + "-" + nowMonth()
	var maxSuffix int
	query := fmt.Sprintf(`SELECT COALESCE(MAX(SUBSTRING(%s FROM '([0-9]+)$')::int), 0)
		FROM %s WHERE %s LIKE $1`, column, table, column)
	if err := exec.QueryRow(ctx, query, monthPrefix+"-%").Scan(&maxSuffix); err != nil {
		return "", fmt.Errorf("generate nomor dokumen: %w", err)
	}
	return fmt.Sprintf("%s-%04d", monthPrefix, maxSuffix+1), nil
}

// InsertAudit writes a waste audit row using the same transaction as the
// business mutation. oldValues/newValues must already be PII-masked.
func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, entityType, entityID, action, actorID string,
	outletID *int, reason *string, oldValues, newValues any) error {
	_, err := exec.Exec(ctx, `INSERT INTO waste.waste_audit_logs
		(entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid,
			(SELECT full_name FROM iam.users WHERE id = NULLIF($4, '')::uuid),
			$5, $6, $7, $8)`,
		entityType, entityID, action, actorID, outletID, reason, jsonOrNull(oldValues), jsonOrNull(newValues))
	if err != nil {
		return fmt.Errorf("catat audit limbah: %w", err)
	}
	return nil
}

func wasteTypeColumnsSQL() string {
	return `id, code, name, waste_class, hazard_classification, max_storage_days,
		default_unit_code, handling_instructions, is_active, created_at, updated_at`
}

func scanWasteType(sc rowScanner) (domain.WasteType, error) {
	var wt domain.WasteType
	err := sc.Scan(&wt.ID, &wt.Code, &wt.Name, &wt.WasteClass, &wt.HazardClassification,
		&wt.MaxStorageDays, &wt.DefaultUnitCode, &wt.HandlingInstructions, &wt.IsActive,
		&wt.CreatedAt, &wt.UpdatedAt)
	return wt, err
}

func (r *Repository) WasteTypes(ctx context.Context, exec DBTX) ([]domain.WasteType, error) {
	rows, err := exec.Query(ctx, `SELECT `+wasteTypeColumnsSQL()+`
		FROM master.waste_types ORDER BY code ASC`)
	if err != nil {
		return nil, fmt.Errorf("ambil jenis limbah: %w", err)
	}
	defer rows.Close()
	out := make([]domain.WasteType, 0)
	for rows.Next() {
		c, err := scanWasteType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) WasteTypeByID(ctx context.Context, exec DBTX, id int) (*domain.WasteType, error) {
	c, err := scanWasteType(exec.QueryRow(ctx, `SELECT `+wasteTypeColumnsSQL()+`
		FROM master.waste_types WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil jenis limbah: %w", err)
	}
	return &c, nil
}

func (r *Repository) WasteTypeByCode(ctx context.Context, exec DBTX, code string) (*domain.WasteType, error) {
	c, err := scanWasteType(exec.QueryRow(ctx, `SELECT `+wasteTypeColumnsSQL()+`
		FROM master.waste_types WHERE code = $1`, strings.ToUpper(strings.TrimSpace(code))))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil jenis limbah: %w", err)
	}
	return &c, nil
}

func isDuplicate(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *Repository) Options(ctx context.Context) (*domain.Options, error) {
	out := &domain.Options{
		WasteTypes:     make([]domain.WasteType, 0),
		Companies:      make([]domain.Option, 0),
		Outlets:        make([]domain.Option, 0),
		Transporters:   make([]domain.VendorOption, 0),
		ContainerTypes: make([]domain.Option, 0),
	}
	wasteTypes, err := r.WasteTypes(ctx, r.db)
	if err != nil {
		return nil, err
	}
	out.WasteTypes = wasteTypes

	rows, err := r.db.Query(ctx, `SELECT id, code, name FROM master.waste_container_types WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o domain.Option
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.ContainerTypes = append(out.ContainerTypes, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = r.db.Query(ctx, `SELECT id, code, name FROM master.companies WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o domain.Option
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Companies = append(out.Companies, o)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT id, code, name FROM master.outlets WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o domain.Option
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out.Outlets = append(out.Outlets, o)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT id, vendor_code, name, environmental_license_number
		FROM master.vendors WHERE is_active = true AND is_hazardous_waste_transporter = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v domain.VendorOption
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.EnvironmentalLicenseNumber); err != nil {
			rows.Close()
			return nil, err
		}
		out.Transporters = append(out.Transporters, v)
	}
	rows.Close()
	return out, nil
}

func (r *Repository) ActiveTransporters(ctx context.Context, exec DBTX) ([]domain.VendorOption, error) {
	rows, err := exec.Query(ctx, `SELECT id, vendor_code, name, environmental_license_number
		FROM master.vendors WHERE is_active = true AND is_hazardous_waste_transporter = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.VendorOption, 0)
	for rows.Next() {
		var v domain.VendorOption
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.EnvironmentalLicenseNumber); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// VialItems lists items flagged requires_empty_container_return.
func (r *Repository) VialItems(ctx context.Context) ([]domain.EmptyContainerItemOption, error) {
	out := make([]domain.EmptyContainerItemOption, 0)
	rows, err := r.db.Query(ctx, `SELECT p.id, p.sku, p.name, p.unit_id, u.code, u.name
		FROM master.products p JOIN master.units u ON u.id = p.unit_id
		WHERE p.is_active = true AND p.requires_empty_container_return = true ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, unitID int
		var it domain.EmptyContainerItemOption
		it.ItemType = "PRODUCT"
		if err := rows.Scan(&id, &it.ItemCode, &it.ItemName, &unitID, &it.UnitCode, &it.UnitName); err != nil {
			rows.Close()
			return nil, err
		}
		it.ProductID = &id
		it.UnitID = unitID
		out = append(out, it)
	}
	rows.Close()

	rows, err = r.db.Query(ctx, `SELECT i.id, i.code, i.name, i.unit_id, u.code, u.name
		FROM master.ingredients i JOIN master.units u ON u.id = i.unit_id
		WHERE i.is_active = true AND i.requires_empty_container_return = true ORDER BY i.name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, unitID int
		var it domain.EmptyContainerItemOption
		it.ItemType = "INGREDIENT"
		if err := rows.Scan(&id, &it.ItemCode, &it.ItemName, &unitID, &it.UnitCode, &it.UnitName); err != nil {
			rows.Close()
			return nil, err
		}
		it.IngredientID = &id
		it.UnitID = unitID
		out = append(out, it)
	}
	rows.Close()
	return out, rows.Err()
}

func (r *Repository) ProductIdentity(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) (code, name string, wasteTypeID *int, err error) {
	if itemType == "PRODUCT" {
		if productID == nil {
			return "", "", nil, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT sku, name, default_waste_type_id
			FROM master.products WHERE id = $1`, *productID).Scan(&code, &name, &wasteTypeID)
	} else {
		if ingredientID == nil {
			return "", "", nil, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT code, name, default_waste_type_id
			FROM master.ingredients WHERE id = $1`, *ingredientID).Scan(&code, &name, &wasteTypeID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, fmt.Errorf("ambil identitas item: %w", err)
	}
	return code, name, wasteTypeID, nil
}
