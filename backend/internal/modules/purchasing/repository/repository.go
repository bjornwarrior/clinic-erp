package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

var (
	ErrNotFound     = errors.New("data pengadaan tidak ditemukan")
	ErrDuplicate    = errors.New("data pengadaan sudah terdaftar (duplikat)")
	ErrInvalidState = errors.New("status dokumen tidak mengizinkan aksi ini")
	ErrInvalidInput = errors.New("data pengadaan tidak valid")
)

// DBTX is the minimal executor shared by the pool and pgx.Tx so every mutation
// (document header, lines, inventory sync, and audit) commits atomically.
type DBTX = dbtx.DBTX

// rowScanner is satisfied by both pgx.Row and pgx.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// DB exposes the pool as a DBTX for read-only service calls.
func (r *Repository) DB() DBTX { return r.db }

func (r *Repository) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

// NextDocumentNumber produces the sequential monthly number
// (PREFIX-YYYYMM-XXXX) inside the caller's transaction.
func (r *Repository) NextDocumentNumber(ctx context.Context, exec DBTX, table, column, prefix string) (string, error) {
	monthPrefix := prefix + "-" + nowMonth()
	var maxSuffix int
	query := fmt.Sprintf(`SELECT COALESCE(MAX(SUBSTRING(%s FROM '([0-9]+)$')::int), 0)
		FROM %s WHERE %s LIKE $1`, column, table, column)
	if err := exec.QueryRow(ctx, query, monthPrefix+"-%").Scan(&maxSuffix); err != nil {
		return "", fmt.Errorf("generate nomor dokumen: %w", err)
	}
	return fmt.Sprintf("%s-%04d", monthPrefix, maxSuffix+1), nil
}

func nowMonth() string {
	return timeNow().Format("200601")
}

// sortedClause builds a whitelisted ORDER BY clause; user input never reaches
// the SQL string directly.
func sortedClause(sortBy, sortDir string, allowed map[string]string, fallback string) string {
	col, ok := allowed[sortBy]
	if !ok || strings.TrimSpace(sortBy) == "" {
		return fallback
	}
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	if strings.Contains(strings.ToUpper(col), "DATE") || strings.Contains(strings.ToUpper(col), "_AT") {
		return col + " " + dir + " NULLS LAST"
	}
	return col + " " + dir
}

func normalizeDir(dir string) string {
	if strings.EqualFold(strings.TrimSpace(dir), "desc") {
		return "desc"
	}
	return "asc"
}

func dec(s string) decimal.Decimal {
	d, err := decimal.NewFromString(strings.TrimSpace(s))
	if err != nil {
		return decimal.Zero
	}
	return d
}

func argument(idx int) string { return "$" + strconv.Itoa(idx) }

// InsertAudit writes a purchasing audit row. It must always receive the same
// transaction as the business mutation so a failed audit rolls everything back.
func (r *Repository) InsertAudit(ctx context.Context, exec DBTX, entityType, entityID, action string, actorID string, outletID *int, reason *string, oldValues, newValues any) error {
	_, err := exec.Exec(ctx, `INSERT INTO purchasing.purchasing_audit_logs
		(entity_type, entity_id, action, actor_user_id, actor_name, outlet_id, reason, old_values, new_values)
		VALUES ($1, $2::uuid, $3, NULLIF($4, '')::uuid,
			(SELECT full_name FROM iam.users WHERE id = NULLIF($4, '')::uuid),
			$5, $6, $7, $8)`,
		entityType, entityID, action, actorID, outletID, reason, jsonOrNull(oldValues), jsonOrNull(newValues))
	if err != nil {
		return fmt.Errorf("catat audit pengadaan: %w", err)
	}
	return nil
}

// ItemIdentity resolves the human readable name/code for either item type.
type ItemIdentity struct {
	ItemType string
	Code     string
	Name     string
	UnitID   int
}

func (r *Repository) GetItemIdentity(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) (*ItemIdentity, error) {
	var identity ItemIdentity
	identity.ItemType = itemType
	if itemType == "DEVICE" {
		identity.Code = "DEV"
		identity.Name = "Perangkat"
		if err := exec.QueryRow(ctx, `SELECT id FROM master.units WHERE code = 'PCS' AND is_active LIMIT 1`).Scan(&identity.UnitID); err != nil {
			return nil, fmt.Errorf("ambil satuan perangkat: %w", err)
		}
		return &identity, nil
	}
	var err error
	if itemType == "PRODUCT" {
		if productID == nil {
			return nil, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT sku, name, unit_id FROM master.products WHERE id = $1`, *productID).
			Scan(&identity.Code, &identity.Name, &identity.UnitID)
	} else {
		if ingredientID == nil {
			return nil, ErrInvalidInput
		}
		err = exec.QueryRow(ctx, `SELECT code, name, unit_id FROM master.ingredients WHERE id = $1`, *ingredientID).
			Scan(&identity.Code, &identity.Name, &identity.UnitID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil identitas item: %w", err)
	}
	return &identity, nil
}

// ItemConversionFactor returns how many base units one purchase unit contains.
// The base unit itself always maps to factor 1.
func (r *Repository) ItemConversionFactor(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int, unitID int) (decimal.Decimal, error) {
	if strings.EqualFold(strings.TrimSpace(itemType), "DEVICE") {
		return decimal.NewFromInt(1), nil
	}
	identity, err := r.GetItemIdentity(ctx, exec, itemType, productID, ingredientID)
	if err != nil {
		return decimal.Zero, err
	}
	if identity.UnitID == unitID {
		return decimal.NewFromInt(1), nil
	}
	col := "product_id"
	arg := productID
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
		arg = ingredientID
	}
	var raw string
	err = exec.QueryRow(ctx, `SELECT conversion_factor::text FROM master.item_unit_conversions
		WHERE item_type = $1 AND `+col+` = $2 AND from_unit_id = $3 AND is_active = true
		ORDER BY id DESC LIMIT 1`, itemType, *arg, unitID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		// Fallback to the global unit conversion table.
		err = exec.QueryRow(ctx, `SELECT factor::text FROM master.unit_conversions
			WHERE from_unit_id = $1 AND to_unit_id = $2 AND is_active = true
			LIMIT 1`, unitID, identity.UnitID).Scan(&raw)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, fmt.Errorf("%w: rasio konversi satuan belum terdaftar untuk item ini", ErrInvalidInput)
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("ambil rasio konversi: %w", err)
	}
	return dec(raw), nil
}

// ItemDimensions returns weight (gram) and volume (cm3) per base unit.
func (r *Repository) ItemDimensions(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) (decimal.Decimal, decimal.Decimal, error) {
	if strings.EqualFold(strings.TrimSpace(itemType), "DEVICE") {
		return decimal.Zero, decimal.Zero, nil
	}
	var weight, volume string
	var err error
	if itemType == "PRODUCT" {
		err = exec.QueryRow(ctx, `SELECT weight_gram::text, volume_cubic_centimeter::text FROM master.products WHERE id = $1`, *productID).Scan(&weight, &volume)
	} else {
		err = exec.QueryRow(ctx, `SELECT weight_gram::text, volume_cubic_centimeter::text FROM master.ingredients WHERE id = $1`, *ingredientID).Scan(&weight, &volume)
	}
	if err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("ambil dimensi item: %w", err)
	}
	return dec(weight), dec(volume), nil
}

// Options loads every master dropdown required by the workspace.
func (r *Repository) Options(ctx context.Context, userID string) (*domain.Options, error) {
	out := &domain.Options{
		Vendors: []domain.Option{}, Companies: []domain.Option{}, Departments: []domain.Option{},
		Outlets: []domain.Option{}, Couriers: []domain.Option{}, Units: []domain.UnitOption{},
		PaymentMethods: []domain.Option{}, Banks: []domain.Option{}, PaymentGateways: []domain.Option{},
	}
	if err := loadOptions(ctx, r.db, `SELECT id, vendor_code, name FROM master.vendors WHERE is_active = true ORDER BY name`, &out.Vendors); err != nil {
		return nil, err
	}
	if err := loadOptions(ctx, r.db, `SELECT id, code, name FROM master.companies WHERE is_active = true ORDER BY name`, &out.Companies); err != nil {
		return nil, err
	}
	if err := loadCompanyOptions(ctx, r.db, `SELECT id, code, name, company_id FROM master.departments WHERE is_active = true ORDER BY name`, &out.Departments); err != nil {
		return nil, err
	}
	if err := loadCompanyOptions(ctx, r.db, `SELECT id, code, name, company_id FROM master.outlets WHERE is_active = true ORDER BY name`, &out.Outlets); err != nil {
		return nil, err
	}
	if err := loadOptions(ctx, r.db, `SELECT id, code, name FROM master.couriers WHERE is_active = true ORDER BY name`, &out.Couriers); err != nil {
		return nil, err
	}
	if err := loadOptions(ctx, r.db, `SELECT id, code, name FROM master.payment_methods WHERE is_active = true ORDER BY name`, &out.PaymentMethods); err != nil {
		return nil, err
	}
	if err := loadOptions(ctx, r.db, `SELECT id, bank_code, name FROM master.banks WHERE is_active = true ORDER BY name`, &out.Banks); err != nil {
		return nil, err
	}
	if err := loadOptions(ctx, r.db, `SELECT id, code, name FROM master.payment_gateways WHERE is_active = true ORDER BY name`, &out.PaymentGateways); err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `SELECT id, code, name, COALESCE(symbol, '') FROM master.units WHERE is_active = true ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("ambil satuan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u domain.UnitOption
		if err := rows.Scan(&u.ID, &u.Code, &u.Name, &u.Symbol); err != nil {
			return nil, err
		}
		out.Units = append(out.Units, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if userID != "" {
		var companyID, outletID, departmentID *int
		err := r.db.QueryRow(ctx, `
			SELECT e.company_id, e.home_outlet_id, jp.department_id
			  FROM iam.users u
			  JOIN hr.employees e ON e.user_id = u.id AND e.is_active = true
			  LEFT JOIN hr.employee_assignments ea
			         ON ea.employee_id = e.id AND ea.is_primary = true AND ea.is_active = true
			  LEFT JOIN hr.job_positions jp ON jp.id = ea.position_id
			 WHERE u.id = $1 AND u.deleted_at IS NULL
			 LIMIT 1`, userID).Scan(&companyID, &outletID, &departmentID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("ambil default pengguna: %w", err)
		}
		out.DefaultCompanyID = companyID
		out.DefaultOutletID = outletID
		out.DefaultDepartmentID = departmentID
	}
	return out, nil
}

func loadOptions(ctx context.Context, exec DBTX, query string, target *[]domain.Option) error {
	rows, err := exec.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("ambil pilihan data: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var o domain.Option
		if err := rows.Scan(&o.ID, &o.Code, &o.Name); err != nil {
			return err
		}
		*target = append(*target, o)
	}
	return rows.Err()
}

// loadCompanyOptions is loadOptions plus the owning company, used by outlet and
// department dropdowns so the UI can pre-select the matching PT Pembeli.
func loadCompanyOptions(ctx context.Context, exec DBTX, query string, target *[]domain.Option) error {
	rows, err := exec.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("ambil pilihan data: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var o domain.Option
		var companyID int
		if err := rows.Scan(&o.ID, &o.Code, &o.Name, &companyID); err != nil {
			return err
		}
		o.CompanyID = &companyID
		*target = append(*target, o)
	}
	return rows.Err()
}

// PurchaseUnitOptions returns every selectable unit for one item, including
// base and registered packaging conversions.
func (r *Repository) PurchaseUnitOptions(ctx context.Context, exec DBTX, itemType string, productID, ingredientID *int) ([]domain.UnitOption, error) {
	identity, err := r.GetItemIdentity(ctx, exec, itemType, productID, ingredientID)
	if err != nil {
		return nil, err
	}
	out := []domain.UnitOption{}
	var base domain.UnitOption
	if err := exec.QueryRow(ctx, `SELECT id, code, name, COALESCE(symbol, '') FROM master.units WHERE id = $1`, identity.UnitID).
		Scan(&base.ID, &base.Code, &base.Name, &base.Symbol); err != nil {
		return nil, err
	}
	out = append(out, base)
	if strings.EqualFold(strings.TrimSpace(itemType), "DEVICE") {
		return out, nil
	}
	col := "product_id"
	arg := productID
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
		arg = ingredientID
	}
	rows, err := exec.Query(ctx, `SELECT u.id, u.code, u.name, COALESCE(u.symbol, '')
		FROM master.item_unit_conversions c
		JOIN master.units u ON u.id = c.from_unit_id
		WHERE c.item_type = $1 AND c.`+col+` = $2 AND c.is_active = true
		ORDER BY u.name`, itemType, *arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u domain.UnitOption
		if err := rows.Scan(&u.ID, &u.Code, &u.Name, &u.Symbol); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
