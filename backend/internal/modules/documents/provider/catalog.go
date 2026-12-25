package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// -----------------------------------------------------------------------------
// Catalog helpers
// -----------------------------------------------------------------------------

var catalogItemTypeLabels = map[string]string{
	"PRODUCT": "Produk", "TREATMENT": "Tindakan", "PACKAGE": "Paket",
	"MEMBERSHIP": "Membership", "ADMIN_FEE": "Biaya Administrasi",
}

func catalogItemTypeLabel(t string) string {
	if label, ok := catalogItemTypeLabels[strings.ToUpper(strings.TrimSpace(t))]; ok {
		return label
	}
	return statusLabel(t)
}

// avgUnitCost computes the weighted-average remaining inventory cost for an
// item (PRODUCT or INGREDIENT) from valuation layers.
func avgUnitCost(ctx context.Context, q dbtx.DBTX, itemType string, itemID int) decimal.Decimal {
	if itemID <= 0 {
		return decimal.Zero
	}
	col := "product_id"
	if itemType == "INGREDIENT" {
		col = "ingredient_id"
	}
	var raw string
	query := fmt.Sprintf(`SELECT COALESCE(SUM(quantity_remaining * unit_cost) / NULLIF(SUM(quantity_remaining), 0), 0)::text
		FROM inventory.valuation_layers
		WHERE item_type = $1 AND %s = $2 AND quantity_remaining > 0`, col)
	if err := q.QueryRow(ctx, query, itemType, itemID).Scan(&raw); err != nil {
		return decimal.Zero
	}
	return dec(raw)
}

func treatmentBOMCost(ctx context.Context, q dbtx.DBTX, treatmentID int) decimal.Decimal {
	rows, err := q.Query(ctx, `SELECT ti.item_type, ti.product_id, ti.ingredient_id, ti.standard_quantity::text
		FROM master.treatment_ingredients ti
		WHERE ti.treatment_id = $1 AND ti.is_active = TRUE`, treatmentID)
	if err != nil {
		return decimal.Zero
	}
	defer rows.Close()
	total := decimal.Zero
	for rows.Next() {
		var itemType string
		var productID, ingredientID *int
		var qtyRaw string
		if err := rows.Scan(&itemType, &productID, &ingredientID, &qtyRaw); err != nil {
			continue
		}
		qty := dec(qtyRaw)
		if strings.EqualFold(itemType, "PRODUCT") && productID != nil {
			total = total.Add(qty.Mul(avgUnitCost(ctx, q, "PRODUCT", *productID)))
		} else if ingredientID != nil {
			total = total.Add(qty.Mul(avgUnitCost(ctx, q, "INGREDIENT", *ingredientID)))
		}
	}
	return total
}

func packageBenefitCost(ctx context.Context, q dbtx.DBTX, benefitID int) decimal.Decimal {
	var quotaRaw string
	if err := q.QueryRow(ctx, `SELECT COALESCE(quota_quantity,0)::text FROM master.package_benefits WHERE id = $1`, benefitID).Scan(&quotaRaw); err != nil {
		return decimal.Zero
	}
	quota := dec(quotaRaw)
	rows, err := q.Query(ctx, `SELECT item_type, treatment_id, product_id
		FROM master.package_benefit_items WHERE package_benefit_id = $1 AND is_active = TRUE`, benefitID)
	if err != nil {
		return decimal.Zero
	}
	defer rows.Close()
	sum := decimal.Zero
	count := 0
	for rows.Next() {
		var itemType string
		var treatmentID, productID *int
		if err := rows.Scan(&itemType, &treatmentID, &productID); err != nil {
			continue
		}
		if strings.EqualFold(itemType, "PRODUCT") && productID != nil {
			sum = sum.Add(avgUnitCost(ctx, q, "PRODUCT", *productID))
			count++
		} else if strings.EqualFold(itemType, "TREATMENT") && treatmentID != nil {
			sum = sum.Add(treatmentBOMCost(ctx, q, *treatmentID))
			count++
		}
	}
	if count == 0 {
		return decimal.Zero
	}
	avg := sum.Div(decimal.NewFromInt(int64(count)))
	return avg.Mul(quota)
}

func moneyValue(raw string) string {
	d := dec(raw)
	return formatIDR(d)
}

func formatMarginPercent(margin, regular decimal.Decimal) string {
	if regular.LessThanOrEqual(decimal.Zero) {
		return "-"
	}
	pct := margin.Div(regular).Mul(decimal.NewFromInt(100)).Round(2)
	s := pct.StringFixed(2)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return strings.ReplaceAll(s, ".", ",") + "%"
}

func priceColumnsForItem() []domain.ColumnDef {
	return mapColumns(
		col("item_type", "Jenis Item"), col("item_code", "Kode"), col("item_name", "Nama Item"),
		col("category_name", "Kategori"), col("outlet_name", "Cabang"),
		col("regular_price", "Harga Jual", "right"), col("bottom_price", "Harga Batas Bawah", "right"),
		col("cost_amount", "Harga Pokok (HPP)", "right"), col("margin_amount", "Margin", "right"),
	)
}

func bomColumns() []domain.ColumnDef {
	return mapColumns(
		col("bom_item_name", "Bahan Pakai"), col("bom_quantity", "Kuantitas", "right"),
		col("bom_unit", "Satuan Bahan"), col("bom_wastage", "Susut (%)", "right"),
		col("bom_unit_cost", "Biaya Satuan", "right"), col("bom_line_cost", "Total Biaya", "right"),
	)
}

func catalogContext(ctx context.Context, q dbtx.DBTX, actor domain.ActorContext, outletID int) (company domain.PartyBlock, outlet domain.PartyBlock, companyID int, resolvedOutletID int, err error) {
	resolvedOutletID = outletID
	if resolvedOutletID <= 0 && actor.OutletID != nil && *actor.OutletID > 0 {
		resolvedOutletID = *actor.OutletID
	}
	if resolvedOutletID <= 0 {
		var firstOutlet int
		if e := q.QueryRow(ctx, `SELECT id FROM master.outlets ORDER BY id LIMIT 1`).Scan(&firstOutlet); e == nil {
			resolvedOutletID = firstOutlet
		}
	}
	if resolvedOutletID > 0 {
		outlet, err = fetchOutlet(ctx, q, resolvedOutletID)
		if err != nil {
			outlet = domain.PartyBlock{}
		}
		if err := q.QueryRow(ctx, `SELECT company_id FROM master.outlets WHERE id = $1`, resolvedOutletID).Scan(&companyID); err != nil {
			companyID = 0
		}
	}
	if companyID <= 0 {
		if err := q.QueryRow(ctx, `SELECT id FROM master.companies ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
			return company, outlet, 0, resolvedOutletID, fmt.Errorf("ambil perusahaan: %w", err)
		}
	}
	company, err = fetchCompany(ctx, q, companyID)
	if err != nil {
		return company, outlet, companyID, resolvedOutletID, err
	}
	return company, outlet, companyID, resolvedOutletID, nil
}

// -----------------------------------------------------------------------------
// CATALOG_SKU_SHEET
// -----------------------------------------------------------------------------

type catalogSKUSheetProvider struct{}

func (catalogSKUSheetProvider) DocType() string            { return "CATALOG_SKU_SHEET" }
func (catalogSKUSheetProvider) RequiredPermission() string { return "master:product:read" }

func parseCatalogSKURef(sourceRef string) (kind string, id int, err error) {
	parts := strings.Split(strings.TrimSpace(sourceRef), ":")
	if len(parts) != 2 {
		return "", 0, ErrNotFound
	}
	kind = strings.ToUpper(strings.TrimSpace(parts[0]))
	if kind != "PRODUCT" && kind != "TREATMENT" && kind != "PACKAGE" {
		return "", 0, ErrNotFound
	}
	n, convErr := strconv.Atoi(strings.TrimSpace(parts[1]))
	if convErr != nil || n <= 0 {
		return "", 0, ErrNotFound
	}
	return kind, n, nil
}

func (catalogSKUSheetProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, actor domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	kind, id, err := parseCatalogSKURef(sourceRef)
	if err != nil {
		return nil, err
	}
	var code, name, description, categoryName, unitName string
	var isActive bool
	var identityQuery string
	switch kind {
	case "PRODUCT":
		identityQuery = `SELECT p.sku, p.name, COALESCE(p.description,''), COALESCE(cat.name,''),
			COALESCE(un.symbol, un.name, '-'), p.is_active
			FROM master.products p
			LEFT JOIN master.catalog_categories cat ON cat.id = p.category_id
			LEFT JOIN master.units un ON un.id = p.unit_id
			WHERE p.id = $1`
	case "TREATMENT":
		identityQuery = `SELECT t.code, t.name, COALESCE(t.description,''), COALESCE(cat.name,''),
			'-', t.is_active
			FROM master.treatments t
			LEFT JOIN master.catalog_categories cat ON cat.id = t.category_id
			WHERE t.id = $1`
	case "PACKAGE":
		identityQuery = `SELECT pk.code, pk.name, COALESCE(pk.description,''), COALESCE(cat.name,''),
			'-', pk.is_active
			FROM master.packages pk
			LEFT JOIN master.catalog_categories cat ON cat.id = pk.category_id
			WHERE pk.id = $1`
	}
	err = q.QueryRow(ctx, identityQuery, id).Scan(&code, &name, &description, &categoryName, &unitName, &isActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil item katalog: %w", err)
	}

	bomRows := make([]map[string]any, 0)
	hpp := decimal.Zero
	switch kind {
	case "PRODUCT":
		rows, err := q.Query(ctx, `SELECT i.name, COALESCE(un.symbol, un.name, '-'),
			pri.quantity::text, pri.wastage_percent::text, i.id
			FROM master.product_recipe_items pri
			JOIN master.ingredients i ON i.id = pri.ingredient_id
			LEFT JOIN master.units un ON un.id = COALESCE(pri.unit_id, i.unit_id)
			WHERE pri.product_id = $1
			ORDER BY pri.line_number, pri.created_at, pri.id`, id)
		if err != nil {
			return nil, fmt.Errorf("ambil bahan pakai produk: %w", err)
		}
		for rows.Next() {
			var itemName, unit, qtyRaw, wastageRaw string
			var ingredientID int
			if err := rows.Scan(&itemName, &unit, &qtyRaw, &wastageRaw, &ingredientID); err != nil {
				rows.Close()
				return nil, err
			}
			qty := dec(qtyRaw)
			wastage := dec(wastageRaw)
			unitCost := avgUnitCost(ctx, q, "INGREDIENT", ingredientID)
			lineCost := qty.Mul(decimal.NewFromInt(1).Add(wastage.Div(decimal.NewFromInt(100)))).Mul(unitCost)
			hpp = hpp.Add(lineCost)
			bomRows = append(bomRows, map[string]any{
				"bom_item_name": itemName, "bom_quantity": formatQty(qty), "bom_unit": unit,
				"bom_wastage": formatQty(wastage), "bom_unit_cost": formatIDR(unitCost),
				"bom_line_cost": formatIDR(lineCost),
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		if len(bomRows) == 0 {
			hpp = avgUnitCost(ctx, q, "PRODUCT", id)
		}
	case "TREATMENT":
		rows, err := q.Query(ctx, `SELECT COALESCE(p.name, i.name, '-'), COALESCE(un.symbol, un.name, '-'),
			ti.standard_quantity::text, ti.item_type, ti.product_id, ti.ingredient_id
			FROM master.treatment_ingredients ti
			LEFT JOIN master.products p ON p.id = ti.product_id
			LEFT JOIN master.ingredients i ON i.id = ti.ingredient_id
			LEFT JOIN master.units un ON un.id = COALESCE(ti.unit_id, p.unit_id, i.unit_id)
			WHERE ti.treatment_id = $1 AND ti.is_active = TRUE
			ORDER BY ti.id`, id)
		if err != nil {
			return nil, fmt.Errorf("ambil bahan pakai tindakan: %w", err)
		}
		for rows.Next() {
			var itemName, unit, qtyRaw, itemType string
			var productID, ingredientID *int
			if err := rows.Scan(&itemName, &unit, &qtyRaw, &itemType, &productID, &ingredientID); err != nil {
				rows.Close()
				return nil, err
			}
			qty := dec(qtyRaw)
			unitCost := decimal.Zero
			if strings.EqualFold(itemType, "PRODUCT") && productID != nil {
				unitCost = avgUnitCost(ctx, q, "PRODUCT", *productID)
			} else if ingredientID != nil {
				unitCost = avgUnitCost(ctx, q, "INGREDIENT", *ingredientID)
			}
			lineCost := qty.Mul(unitCost)
			hpp = hpp.Add(lineCost)
			bomRows = append(bomRows, map[string]any{
				"bom_item_name": itemName, "bom_quantity": formatQty(qty), "bom_unit": unit,
				"bom_wastage": "0", "bom_unit_cost": formatIDR(unitCost),
				"bom_line_cost": formatIDR(lineCost),
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	case "PACKAGE":
		rows, err := q.Query(ctx, `SELECT pb.id, pb.name, COALESCE(un.symbol, un.name, '-'), pb.quota_quantity::text
			FROM master.package_benefits pb
			LEFT JOIN master.units un ON un.id = pb.unit_id
			WHERE pb.package_id = $1 AND pb.is_active = TRUE
			ORDER BY pb.sort_order, pb.id`, id)
		if err != nil {
			return nil, fmt.Errorf("ambil manfaat paket: %w", err)
		}
		for rows.Next() {
			var benefitID int
			var itemName, unit, qtyRaw string
			if err := rows.Scan(&benefitID, &itemName, &unit, &qtyRaw); err != nil {
				rows.Close()
				return nil, err
			}
			qty := dec(qtyRaw)
			benefitCost := packageBenefitCost(ctx, q, benefitID)
			unitCost := decimal.Zero
			if qty.GreaterThan(decimal.Zero) {
				unitCost = benefitCost.Div(qty)
			}
			hpp = hpp.Add(benefitCost)
			bomRows = append(bomRows, map[string]any{
				"bom_item_name": itemName, "bom_quantity": formatQty(qty), "bom_unit": unit,
				"bom_wastage": "0", "bom_unit_cost": formatIDR(unitCost),
				"bom_line_cost": formatIDR(benefitCost),
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	priceCol := map[string]string{"PRODUCT": "product_id", "TREATMENT": "treatment_id", "PACKAGE": "package_id"}[kind]
	// Resolve company/outlet context first so outlet-specific prices are preferred.
	preferredOutlet := 0
	if actor.OutletID != nil && *actor.OutletID > 0 {
		preferredOutlet = *actor.OutletID
	}
	var regularRaw, bottomRaw string
	var priceOutletID *int
	var effectiveFrom time.Time
	priceQuery := fmt.Sprintf(`SELECT regular_price::text, bottom_price::text, outlet_id, effective_from
		FROM master.catalog_prices
		WHERE item_type = $1 AND %s = $2 AND is_active = TRUE
		ORDER BY (outlet_id IS NOT DISTINCT FROM NULLIF($3,0)) DESC, (outlet_id IS NULL) DESC, effective_from DESC, id DESC LIMIT 1`, priceCol)
	priceErr := q.QueryRow(ctx, priceQuery, kind, id, preferredOutlet).Scan(&regularRaw, &bottomRaw, &priceOutletID, &effectiveFrom)
	if priceErr != nil && !errors.Is(priceErr, pgx.ErrNoRows) {
		return nil, fmt.Errorf("ambil harga katalog: %w", priceErr)
	}
	hasPrice := priceErr == nil
	regular := decimal.Zero
	bottom := decimal.Zero
	if hasPrice {
		regular = dec(regularRaw)
		bottom = dec(bottomRaw)
	}
	margin := regular.Sub(hpp)

	outletID := preferredOutlet
	if priceOutletID != nil {
		outletID = *priceOutletID
	}
	company, outlet, companyID, resolvedOutletID, err := catalogContext(ctx, q, actor, outletID)
	if err != nil {
		return nil, err
	}
	_ = resolvedOutletID

	itemTypeLabel := catalogItemTypeLabel(kind)
	regularText, bottomText := "-", "-"
	if hasPrice {
		regularText = formatIDR(regular)
		bottomText = formatIDR(bottom)
	}
	costText := formatIDR(hpp)
	marginText := "-"
	marginPctText := "-"
	if hasPrice {
		marginText = formatIDR(margin)
		marginPctText = formatMarginPercent(margin, regular)
	}
	statusLabelText := "Nonaktif"
	if isActive {
		statusLabelText = "Aktif"
	}
	docNumber := "KATALOG-" + strings.TrimSpace(code)
	docDate := time.Now()
	if hasPrice && !effectiveFrom.IsZero() {
		docDate = effectiveFrom
	}
	outletName := "Semua Cabang"
	if outlet.Name != "" {
		outletName = outlet.Name
	}

	ph := map[string]string{
		"item_type": itemTypeLabel, "item_code": code, "item_name": name,
		"category_name": strVal(categoryName), "unit_name": strVal(unitName),
		"description": strVal(description), "photo_url": "",
		"bom_count": strconv.Itoa(len(bomRows)), "regular_price": regularText,
		"bottom_price": bottomText, "cost_amount": costText, "margin_amount": marginText,
		"margin_percent": marginPctText,
	}
	sections := []domain.DocumentSection{
		{
			Key: "identitas", Title: "Identitas Item", Layout: "key_value_2col",
			Fields: []domain.LabelValue{
				lv("Jenis Item", itemTypeLabel), lv("Kode Item", code), lv("Nama Item", name),
				lv("Kategori", categoryName), lv("Satuan", unitName), lv("Deskripsi", description),
				lv("Status", statusLabelText),
			},
		},
		{
			Key: "harga", Title: "Informasi Harga", Layout: "key_value_2col",
			Fields: []domain.LabelValue{
				lv("Harga Jual", regularText), lv("Harga Batas Bawah", bottomText),
				lv("Harga Pokok (HPP)", costText), lv("Margin", marginText),
				lv("Persentase Margin", marginPctText), lv("Cakupan Cabang", outletName),
			},
		},
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   docDate,
		StatusLabel:    statusLabelText,
		CompanyID:      companyID,
		OutletID:       resolvedOutletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Jenis Item", itemTypeLabel), lv("Kode Item", code), lv("Nama Item", name),
			lv("Kategori", categoryName), lv("Satuan", unitName), lv("Status", statusLabelText),
		},
		Sections:     sections,
		Columns:      bomColumns(),
		Rows:         bomRows,
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// CATALOG_PRICE_LIST
// -----------------------------------------------------------------------------

type catalogPriceListProvider struct{}

func (catalogPriceListProvider) DocType() string            { return "CATALOG_PRICE_LIST" }
func (catalogPriceListProvider) RequiredPermission() string { return "master:catalog_price:read" }

type priceListScope struct {
	Scope      string // ALL, COMPANY, OUTLET
	ID         int
	CategoryID int
}

func parsePriceListRef(sourceRef string) (priceListScope, error) {
	raw := strings.TrimSpace(sourceRef)
	if raw == "" {
		return priceListScope{}, ErrNotFound
	}
	out := priceListScope{Scope: "ALL"}
	parts := strings.Split(raw, "|")
	main := strings.TrimSpace(parts[0])
	upperMain := strings.ToUpper(main)
	if upperMain == "ALL" {
		out.Scope = "ALL"
	} else {
		kv := strings.SplitN(main, ":", 2)
		if len(kv) != 2 {
			return out, ErrNotFound
		}
		prefix := strings.ToUpper(strings.TrimSpace(kv[0]))
		n, err := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err != nil || n <= 0 {
			return out, ErrNotFound
		}
		if prefix != "COMPANY" && prefix != "OUTLET" {
			return out, ErrNotFound
		}
		out.Scope = prefix
		out.ID = n
	}
	if len(parts) > 1 {
		for _, extra := range parts[1:] {
			extra = strings.TrimSpace(extra)
			if extra == "" {
				continue
			}
			kv := strings.SplitN(extra, ":", 2)
			if len(kv) != 2 || !strings.EqualFold(strings.TrimSpace(kv[0]), "CATEGORY") {
				return out, ErrNotFound
			}
			n, err := strconv.Atoi(strings.TrimSpace(kv[1]))
			if err != nil || n <= 0 {
				return out, ErrNotFound
			}
			out.CategoryID = n
		}
	}
	return out, nil
}

func (catalogPriceListProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, actor domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	scope, err := parsePriceListRef(sourceRef)
	if err != nil {
		return nil, err
	}
	companyID := 0
	outletID := 0
	scopeLabel := "Seluruh Cabang"
	switch scope.Scope {
	case "COMPANY":
		var name string
		err := q.QueryRow(ctx, `SELECT COALESCE(name,'') FROM master.companies WHERE id = $1`, scope.ID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("ambil perusahaan cakupan harga: %w", err)
		}
		companyID = scope.ID
		scopeLabel = "Perusahaan: " + name
	case "OUTLET":
		var name string
		var cid int
		err := q.QueryRow(ctx, `SELECT COALESCE(name,''), company_id FROM master.outlets WHERE id = $1`, scope.ID).Scan(&name, &cid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("ambil cabang cakupan harga: %w", err)
		}
		outletID = scope.ID
		companyID = cid
		scopeLabel = "Cabang: " + name
	}
	categoryName := "Semua Kategori"
	if scope.CategoryID > 0 {
		err := q.QueryRow(ctx, `SELECT COALESCE(name,'') FROM master.catalog_categories WHERE id = $1`, scope.CategoryID).Scan(&categoryName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("ambil kategori cakupan harga: %w", err)
		}
	}

	conditions := []string{"cp.is_active = TRUE"}
	args := make([]any, 0)
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if scope.Scope == "OUTLET" {
		conditions = append(conditions, "cp.outlet_id = "+addArg(scope.ID))
	} else if scope.Scope == "COMPANY" {
		conditions = append(conditions, "(cp.outlet_id IS NULL OR o.company_id = "+addArg(scope.ID)+")")
	}
	categoryExpr := "COALESCE(p.category_id, t.category_id, pk.category_id, m.category_id, af.category_id)"
	if scope.CategoryID > 0 {
		conditions = append(conditions, categoryExpr+" = "+addArg(scope.CategoryID))
	}
	query := fmt.Sprintf(`SELECT cp.item_type,
		CASE cp.item_type
			WHEN 'PRODUCT' THEN COALESCE(p.sku,'')
			WHEN 'TREATMENT' THEN COALESCE(t.code,'')
			WHEN 'PACKAGE' THEN COALESCE(pk.code,'')
			WHEN 'MEMBERSHIP' THEN COALESCE(m.code,'')
			WHEN 'ADMIN_FEE' THEN COALESCE(af.code,'')
			ELSE '' END,
		CASE cp.item_type
			WHEN 'PRODUCT' THEN COALESCE(p.name,'')
			WHEN 'TREATMENT' THEN COALESCE(t.name,'')
			WHEN 'PACKAGE' THEN COALESCE(pk.name,'')
			WHEN 'MEMBERSHIP' THEN COALESCE(m.name,'')
			WHEN 'ADMIN_FEE' THEN COALESCE(af.name,'')
			ELSE '' END,
		COALESCE(cat.name,''),
		COALESCE(o.name,'Semua Cabang'),
		cp.product_id, cp.treatment_id, cp.package_id, cp.membership_id, cp.administration_fee_id,
		cp.regular_price::text, cp.bottom_price::text
		FROM master.catalog_prices cp
		LEFT JOIN master.products p ON p.id = cp.product_id
		LEFT JOIN master.treatments t ON t.id = cp.treatment_id
		LEFT JOIN master.packages pk ON pk.id = cp.package_id
		LEFT JOIN master.memberships m ON m.id = cp.membership_id
		LEFT JOIN master.administration_fees af ON af.id = cp.administration_fee_id
		LEFT JOIN master.catalog_categories cat ON cat.id = %s
		LEFT JOIN master.outlets o ON o.id = cp.outlet_id
		WHERE %s
		ORDER BY cp.item_type, 2, cp.outlet_id NULLS FIRST, cp.id`, categoryExpr, strings.Join(conditions, " AND "))
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("ambil daftar harga katalog: %w", err)
	}
	defer rows.Close()

	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var itemType, code, name, cat, outletName, regularRaw, bottomRaw string
		var productID, treatmentID, packageID, membershipID, adminFeeID *int
		if err := rows.Scan(&itemType, &code, &name, &cat, &outletName,
			&productID, &treatmentID, &packageID, &membershipID, &adminFeeID,
			&regularRaw, &bottomRaw); err != nil {
			return nil, err
		}
		regular := dec(regularRaw)
		row := map[string]any{
			"item_type": catalogItemTypeLabel(itemType), "item_code": code, "item_name": name,
			"category_name": strVal(cat), "outlet_name": outletName,
			"regular_price": formatIDR(regular), "bottom_price": formatIDR(dec(bottomRaw)),
		}
		if actor.IsFinance {
			cost := decimal.Zero
			switch strings.ToUpper(itemType) {
			case "PRODUCT":
				if productID != nil {
					cost = avgUnitCost(ctx, q, "PRODUCT", *productID)
				}
			case "TREATMENT":
				if treatmentID != nil {
					cost = treatmentBOMCost(ctx, q, *treatmentID)
				}
			}
			row["cost_amount"] = formatIDR(cost)
			row["margin_amount"] = formatIDR(regular.Sub(cost))
		}
		tableRows = append(tableRows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if companyID <= 0 {
		if err := q.QueryRow(ctx, `SELECT id FROM master.companies ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
			return nil, fmt.Errorf("ambil perusahaan: %w", err)
		}
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	var outlet domain.PartyBlock
	if outletID > 0 {
		outlet, _ = fetchOutlet(ctx, q, outletID)
	}
	now := time.Now()
	docNumber := fmt.Sprintf("HARGA-%s-%s", scope.Scope, now.Format("20060102"))
	if scope.ID > 0 {
		docNumber = fmt.Sprintf("HARGA-%s%d-%s", scope.Scope, scope.ID, now.Format("20060102"))
	}
	generatedAt := formatDateLong(now) + " " + now.Format("15:04")
	ph := map[string]string{
		"scope_label": scopeLabel, "category_filter": categoryName,
		"total_items": strconv.Itoa(len(tableRows)), "generated_at": generatedAt,
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: docNumber,
		DocumentDate:   now,
		StatusLabel:    "Aktif",
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Cakupan Daftar Harga", scopeLabel), lv("Filter Kategori", categoryName),
			lv("Jumlah Item", strconv.Itoa(len(tableRows))), lv("Waktu Dibuat", generatedAt),
		},
		Sections: []domain.DocumentSection{
			{
				Key: "ringkasan", Title: "Ringkasan Daftar Harga", Layout: "key_value_2col",
				Fields: []domain.LabelValue{
					lv("Cakupan Daftar Harga", scopeLabel), lv("Filter Kategori", categoryName),
					lv("Jumlah Item", strconv.Itoa(len(tableRows))), lv("Waktu Dibuat", generatedAt),
				},
			},
		},
		Columns: priceColumnsForItem(),
		Rows:    tableRows,
		Totals: []domain.LabelValue{
			lv("Jumlah Item", strconv.Itoa(len(tableRows))),
		},
		Placeholders: ph,
	}
	mergeCommon(data)
	return data, nil
}
