// Command gen generates a complete fullstack CRUD module (Go backend, React UI,
// routing, permission registry, and Mermaid API documentation) from PostgreSQL
// table metadata.
//
// Usage (run from the backend/ directory):
//
//	go run ./gen -schema=master -table=companies -force
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

// -----------------------------------------------------------------------------
// Metadata
// -----------------------------------------------------------------------------

type LabelField struct {
	GoName     string
	ColumnName string
	RefColumn  string
}

type FKMeta struct {
	ColumnName  string
	RefSchema   string
	RefTable    string
	RefPackage  string
	RefRoute    string
	Alias       string
	Prefix      string
	LabelFields []LabelField
	HasCode     bool
	HasName     bool
	CodeField   LabelField
	NameField   LabelField
	IsAuditFK   bool
}

type ColumnMeta struct {
	ColumnName   string
	DataType     string
	UDTName      string
	IsNullable   bool
	MaxLength    *int
	HasDefault   bool
	DefaultExpr  *string
	IsPrimaryKey bool

	// Computed Go metadata
	GoName         string
	BaseGoType     string
	GoType         string
	IsAuditCol     bool
	IsSearchable   bool
	IsFilterable   bool
	FilterGoType   string
	CreateValidate string
	UpdateValidate string

	// Computed UI metadata
	Title      string
	Required   bool
	TSType     string
	InputKind  string
	DefaultTS  string
	SampleJSON string
	FK         *FKMeta
}

type ScanField struct {
	GoName string
}

type SortEntry struct {
	Key string
	SQL string
}

type TemplateData struct {
	BT              string
	Fence           string
	ModulePath      string
	PackageName     string
	Schema          string
	Table           string
	RouteSegment    string
	PermPrefix      string
	PermResource    string
	EntityName      string
	EntityPlural    string
	SingularTitle   string
	PluralTitle     string
	ResourceLabel   string
	IconName        string
	PKColumn        string
	PKGoType        string
	HasCreatedAt    bool
	HasUpdatedAt    bool
	HasDeletedAt    bool
	HasBoolEditable bool
	NeedsTime       bool
	NeedsUUID       bool
	NeedsJSON       bool

	Columns      []ColumnMeta
	EditableCols []ColumnMeta
	SearchCols   []ColumnMeta
	SearchExprs  []string
	FilterCols   []ColumnMeta
	FKs          []FKMeta
	OptionFKs    []FKMeta
	LabelFields  []LabelField
	ReadFields   []ScanField
	SortEntries  []SortEntry

	SelectColumnsSQL      string
	FromClauseSQL         string
	InsertColumnsSQL      string
	InsertPlaceholdersSQL string
	UpdateSetSQL          string
	DefaultSortSQL        string
}

func main() {
	schema := flag.String("schema", "master", "Nama schema PostgreSQL (contoh: master)")
	table := flag.String("table", "", "Nama tabel PostgreSQL (contoh: outlets, product_brands)")
	pkgName := flag.String("pkg", "", "Override nama package Go (opsional, default dari nama tabel)")
	permRes := flag.String("resource", "", "Override nama resource permission (opsional, default singular dari tabel)")
	force := flag.Bool("force", false, "Timpa file yang sudah ada jika direktori target tidak kosong")
	flag.Parse()

	if *table == "" {
		fmt.Println("Error: flag -table wajib diisi. Contoh: go run ./gen -schema=master -table=companies")
		os.Exit(1)
	}

	_ = godotenv.Load(".env", "../.env")

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Println("Error: DATABASE_URL tidak ditemukan di environment maupun file .env")
		os.Exit(1)
	}
	if strings.Contains(dsn, "@postgres:") {
		dsn = strings.Replace(dsn, "@postgres:", "@localhost:", 1)
	}

	modPath, err := readGoModulePath("go.mod")
	if err != nil {
		fmt.Printf("Error membaca go.mod (pastikan perintah dijalankan dari folder backend/): %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Printf("Error koneksi ke PostgreSQL: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	cols, err := introspectTable(ctx, conn, *schema, *table)
	if err != nil {
		fmt.Printf("Error membaca metadata tabel %s.%s: %v\n", *schema, *table, err)
		os.Exit(1)
	}
	if len(cols) == 0 {
		fmt.Printf("Error: tabel %s.%s tidak ditemukan atau tidak memiliki kolom.\n", *schema, *table)
		os.Exit(1)
	}

	fks, err := introspectForeignKeys(ctx, conn, *schema, *table)
	if err != nil {
		fmt.Printf("Error membaca relasi foreign key %s.%s: %v\n", *schema, *table, err)
		os.Exit(1)
	}

	data, err := buildTemplateData(ctx, conn, modPath, *schema, *table, *pkgName, *permRes, cols, fks)
	if err != nil {
		fmt.Printf("Error membangun metadata generator: %v\n", err)
		os.Exit(1)
	}
	if len(data.EditableCols) == 0 {
		fmt.Printf("Error: tabel %s.%s tidak memiliki kolom yang dapat diubah.\n", *schema, *table)
		os.Exit(1)
	}

	backendOutDir := filepath.Join("internal", "modules", data.Schema, data.PackageName)
	if !*force {
		if _, err := os.Stat(filepath.Join(backendOutDir, "handler.go")); err == nil {
			fmt.Printf("Batal: file di %s sudah ada. Gunakan flag -force untuk menimpa.\n", backendOutDir)
			os.Exit(1)
		}
	}
	if err := os.MkdirAll(backendOutDir, 0o755); err != nil {
		fmt.Printf("Error membuat direktori %s: %v\n", backendOutDir, err)
		os.Exit(1)
	}

	backendFiles := map[string]string{
		"dto.go":        dtoTemplate,
		"repository.go": repoTemplate,
		"service.go":    serviceTemplate,
		"handler.go":    handlerTemplate,
	}
	for filename, tmplStr := range backendFiles {
		if err := renderAndWriteGo(filepath.Join(backendOutDir, filename), tmplStr, data); err != nil {
			fmt.Printf("Error generate %s: %v\n", filename, err)
			os.Exit(1)
		}
	}

	if err := writeJSON(filepath.Join(backendOutDir, "meta.json"), buildMeta(data)); err != nil {
		fmt.Printf("Error menulis meta backend: %v\n", err)
		os.Exit(1)
	}

	frontendRoot := filepath.Join("..", "frontend", "src")
	frontendOutDir := filepath.Join(frontendRoot, "modules", data.Schema, data.PackageName)
	if err := os.MkdirAll(frontendOutDir, 0o755); err != nil {
		fmt.Printf("Error membuat direktori frontend %s: %v\n", frontendOutDir, err)
		os.Exit(1)
	}

	frontendFiles := map[string]string{
		"types.ts":      typesTemplate,
		"api.ts":        apiTemplate,
		"FormModal.tsx": formModalTemplate,
		"ListPage.tsx":  listPageTemplate,
	}
	for filename, tmplStr := range frontendFiles {
		if err := renderAndWriteText(filepath.Join(frontendOutDir, filename), tmplStr, data); err != nil {
			fmt.Printf("Error generate frontend %s: %v\n", filename, err)
			os.Exit(1)
		}
	}
	if err := writeJSON(filepath.Join(frontendOutDir, "meta.json"), buildMeta(data)); err != nil {
		fmt.Printf("Error menulis meta frontend: %v\n", err)
		os.Exit(1)
	}

	docsDir := filepath.Join("..", "docs", data.Schema)
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		fmt.Printf("Error membuat direktori docs %s: %v\n", docsDir, err)
		os.Exit(1)
	}
	if err := renderAndWriteText(filepath.Join(docsDir, data.Table+".md"), docsTemplate, data); err != nil {
		fmt.Printf("Error generate dokumentasi API: %v\n", err)
		os.Exit(1)
	}

	if err := generateBackendRegistry(modPath, data.Schema); err != nil {
		fmt.Printf("Error generate backend registry: %v\n", err)
		os.Exit(1)
	}
	if err := generateFrontendRouting(frontendRoot); err != nil {
		fmt.Printf("Error generate frontend routing: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Sukses generate fullstack modul %s.%s\n", data.Schema, data.Table)
	fmt.Printf("  - Backend Go   : %s/\n", backendOutDir)
	fmt.Printf("  - Frontend UI  : %s/\n", frontendOutDir)
	fmt.Printf("  - Dokumentasi  : docs/%s/%s.md\n", data.Schema, data.Table)
	fmt.Printf("  - Route Prefix : /api/v1/%s/%s\n", data.Schema, data.RouteSegment)
	fmt.Printf("  - Permissions  : %s:{create,read,update,delete}\n", data.PermPrefix)
	fmt.Printf("  - Registry     : internal/modules/%s/generated_registry.go\n", data.Schema)
}

// -----------------------------------------------------------------------------
// Introspection
// -----------------------------------------------------------------------------

type rawFK struct {
	ColumnName string
	RefSchema  string
	RefTable   string
}

func introspectTable(ctx context.Context, conn *pgx.Conn, schema, table string) ([]ColumnMeta, error) {
	pkMap := make(map[string]bool)
	pkQuery := `
		SELECT kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name = kcu.constraint_name
		 AND tc.table_schema = kcu.table_schema
		WHERE tc.constraint_type = 'PRIMARY KEY'
		  AND tc.table_schema = $1
		  AND tc.table_name = $2`

	pkRows, err := conn.Query(ctx, pkQuery, schema, table)
	if err != nil {
		return nil, err
	}
	for pkRows.Next() {
		var col string
		if err := pkRows.Scan(&col); err == nil {
			pkMap[col] = true
		}
	}
	pkRows.Close()

	colQuery := `
		SELECT column_name, data_type, udt_name, is_nullable, character_maximum_length, column_default
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position ASC`

	rows, err := conn.Query(ctx, colQuery, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []ColumnMeta
	for rows.Next() {
		var c ColumnMeta
		var nullableStr string
		var colDefault *string
		if err := rows.Scan(&c.ColumnName, &c.DataType, &c.UDTName, &nullableStr, &c.MaxLength, &colDefault); err != nil {
			return nil, err
		}
		c.IsNullable = strings.EqualFold(nullableStr, "YES")
		c.HasDefault = colDefault != nil
		c.DefaultExpr = colDefault
		c.IsPrimaryKey = pkMap[c.ColumnName]
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func introspectForeignKeys(ctx context.Context, conn *pgx.Conn, schema, table string) ([]rawFK, error) {
	const q = `
		SELECT kcu.column_name, ccu.table_schema, ccu.table_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name = kcu.constraint_name
		 AND tc.constraint_schema = kcu.constraint_schema
		JOIN information_schema.referential_constraints rc
		  ON rc.constraint_name = tc.constraint_name
		 AND rc.constraint_schema = tc.constraint_schema
		JOIN information_schema.constraint_column_usage ccu
		  ON ccu.constraint_name = rc.unique_constraint_name
		 AND ccu.constraint_schema = rc.unique_constraint_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND tc.table_schema = $1
		  AND tc.table_name = $2
		ORDER BY kcu.ordinal_position`

	rows, err := conn.Query(ctx, q, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []rawFK
	seen := make(map[string]bool)
	for rows.Next() {
		var fk rawFK
		if err := rows.Scan(&fk.ColumnName, &fk.RefSchema, &fk.RefTable); err != nil {
			return nil, err
		}
		key := fk.ColumnName + "->" + fk.RefSchema + "." + fk.RefTable
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, fk)
	}
	return out, rows.Err()
}

func refTableColumns(ctx context.Context, conn *pgx.Conn, schema, table string) (map[string]bool, error) {
	const q = `
		SELECT column_name
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2`
	rows, err := conn.Query(ctx, q, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err == nil {
			cols[col] = true
		}
	}
	return cols, rows.Err()
}

// -----------------------------------------------------------------------------
// Metadata builder
// -----------------------------------------------------------------------------

func buildTemplateData(
	ctx context.Context,
	conn *pgx.Conn,
	modPath, schema, table, pkgOverride, resOverride string,
	rawCols []ColumnMeta,
	rawFKs []rawFK,
) (TemplateData, error) {
	singular := singularize(table)
	pkg := strings.ReplaceAll(singular, "_", "")
	if pkgOverride != "" {
		pkg = strings.ToLower(pkgOverride)
	}

	permRes := singular
	if resOverride != "" {
		permRes = strings.ToLower(resOverride)
	}

	pluralTitle := toPascalCase(table)
	resourceLabel := resourceLabelFor(table, pluralTitle)

	td := TemplateData{
		BT:            "`",
		Fence:         "```",
		ModulePath:    modPath,
		PackageName:   pkg,
		Schema:        schema,
		Table:         table,
		RouteSegment:  strings.ReplaceAll(table, "_", "-"),
		PermPrefix:    fmt.Sprintf("%s:%s", schema, permRes),
		PermResource:  permRes,
		EntityName:    toPascalCase(singular),
		EntityPlural:  pluralTitle,
		SingularTitle: strings.ReplaceAll(singular, "_", " "),
		PluralTitle:   strings.ReplaceAll(table, "_", " "),
		ResourceLabel: resourceLabel,
		IconName:      iconForTable(table),
		PKColumn:      "id",
		PKGoType:      "int",
	}

	baseColumnNames := make(map[string]bool)
	for _, c := range rawCols {
		baseColumnNames[c.ColumnName] = true
	}

	var selectParts []string
	var joinParts []string
	var labelFields []LabelField

	for _, raw := range rawFKs {
		refCols, err := refTableColumns(ctx, conn, raw.RefSchema, raw.RefTable)
		if err != nil {
			return td, err
		}
		prefix := strings.TrimSuffix(raw.ColumnName, "_id")
		refPkg := strings.ReplaceAll(singularize(raw.RefTable), "_", "")
		fk := FKMeta{
			ColumnName: raw.ColumnName,
			RefSchema:  raw.RefSchema,
			RefTable:   raw.RefTable,
			RefPackage: refPkg,
			RefRoute:   strings.ReplaceAll(raw.RefTable, "_", "-"),
			Alias:      "fk_" + raw.ColumnName,
			Prefix:     toPascalCase(prefix),
			IsAuditFK:  isAuditUserColumn(raw.ColumnName),
		}

		codeCol := ""
		for _, cand := range []string{"code", "device_code", "account_code", "iso_code", "sku", "bank_code", "tax_code"} {
			if refCols[cand] {
				codeCol = cand
				break
			}
		}
		nameCol := ""
		for _, cand := range []string{"name", "full_name", "title", "device_name", "account_name", "description"} {
			if refCols[cand] {
				nameCol = cand
				break
			}
		}

		if codeCol != "" {
			field := LabelField{
				GoName:     toPascalCase(prefix + "_code"),
				ColumnName: prefix + "_code",
				RefColumn:  codeCol,
			}
			if !baseColumnNames[field.ColumnName] {
				fk.HasCode = true
				fk.CodeField = field
				fk.LabelFields = append(fk.LabelFields, field)
				labelFields = append(labelFields, field)
			}
		}
		if nameCol != "" {
			field := LabelField{
				GoName:     toPascalCase(prefix + "_name"),
				ColumnName: prefix + "_name",
				RefColumn:  nameCol,
			}
			if !baseColumnNames[field.ColumnName] {
				fk.HasName = true
				fk.NameField = field
				fk.LabelFields = append(fk.LabelFields, field)
				labelFields = append(labelFields, field)
			}
		}

		td.FKs = append(td.FKs, fk)
		if !fk.IsAuditFK {
			td.OptionFKs = append(td.OptionFKs, fk)
		}
		joinParts = append(joinParts, fmt.Sprintf("LEFT JOIN %s.%s %s ON t.%s = %s.id", quoteIdent(raw.RefSchema), quoteIdent(raw.RefTable), fk.Alias, quoteIdent(raw.ColumnName), fk.Alias))
	}

	orderMap := make(map[string]int)
	for i, c := range rawCols {
		orderMap[c.ColumnName] = i
	}

	for _, raw := range rawCols {
		c := raw
		c.GoName = toPascalCase(c.ColumnName)
		c.BaseGoType = mapPgTypeToGo(c.DataType, c.UDTName)
		c.Title = humanTitle(c.ColumnName)
		c.TSType = tsType(c.BaseGoType)

		if c.BaseGoType == "json.RawMessage" {
			c.GoType = "json.RawMessage"
			td.NeedsJSON = true
		} else if c.IsNullable {
			c.GoType = "*" + c.BaseGoType
		} else {
			c.GoType = c.BaseGoType
		}

		if c.BaseGoType == "time.Time" {
			td.NeedsTime = true
		}
		if c.BaseGoType == "uuid.UUID" {
			td.NeedsUUID = true
		}

		if c.IsPrimaryKey {
			td.PKColumn = c.ColumnName
			td.PKGoType = c.BaseGoType
		}

		switch c.ColumnName {
		case "created_at":
			td.HasCreatedAt = true
			c.IsAuditCol = true
		case "updated_at":
			td.HasUpdatedAt = true
			c.IsAuditCol = true
		case "deleted_at":
			td.HasDeletedAt = true
			c.IsAuditCol = true
		}
		if isAuditUserColumn(c.ColumnName) {
			// Audit stamp columns are populated by the application/trigger context,
			// never directly by CRUD forms.
			c.IsAuditCol = true
		}
		if c.IsPrimaryKey {
			c.IsAuditCol = true
		}

		// Attach FK metadata (pointer to a stable slice element).
		for i := range td.FKs {
			if td.FKs[i].ColumnName == c.ColumnName {
				c.FK = &td.FKs[i]
				c.Title = humanTitle(strings.TrimSuffix(c.ColumnName, "_id"))
				break
			}
		}

		c.InputKind = inputKindFor(c)
		c.SampleJSON = sampleJSON(c)

		if !c.IsAuditCol {
			c.CreateValidate, c.UpdateValidate = buildValidationTags(c)
			c.Required = strings.Contains(c.CreateValidate, "required")
			c.DefaultTS = defaultTS(c)
			if c.InputKind == "boolean" {
				td.HasBoolEditable = true
			}
			td.EditableCols = append(td.EditableCols, c)

			if c.BaseGoType == "string" && c.ColumnName != "password_hash" && c.InputKind != "json" {
				c.IsSearchable = true
				td.SearchCols = append(td.SearchCols, c)
			}

			if c.BaseGoType == "bool" || c.FK != nil {
				c.IsFilterable = true
				c.FilterGoType = "*" + c.BaseGoType
				if c.BaseGoType == "uuid.UUID" {
					td.NeedsUUID = true
				}
				td.FilterCols = append(td.FilterCols, c)
			}
		}

		td.Columns = append(td.Columns, c)
		selectParts = append(selectParts, "t."+quoteIdent(c.ColumnName))
		td.ReadFields = append(td.ReadFields, ScanField{GoName: c.GoName})
		td.SortEntries = append(td.SortEntries, SortEntry{Key: c.ColumnName, SQL: "t." + quoteIdent(c.ColumnName)})
	}

	// Ensure label fields are ordered after base columns for SELECT/scan consistency.
	for _, fk := range td.FKs {
		for _, lf := range fk.LabelFields {
			td.LabelFields = append(td.LabelFields, lf)
			td.ReadFields = append(td.ReadFields, ScanField{GoName: lf.GoName})
			selectParts = append(selectParts, fmt.Sprintf("%s.%s AS %s", fk.Alias, quoteIdent(lf.RefColumn), quoteIdent(lf.ColumnName)))
			td.SortEntries = append(td.SortEntries, SortEntry{Key: lf.ColumnName, SQL: fk.Alias + "." + quoteIdent(lf.RefColumn)})
		}
	}

	_ = labelFields

	td.SelectColumnsSQL = strings.Join(selectParts, ", ")
	td.FromClauseSQL = quoteIdent(schema) + "." + quoteIdent(table) + " t"
	if len(joinParts) > 0 {
		td.FromClauseSQL += "\n" + strings.Join(joinParts, "\n")
	}

	insertCols := make([]string, 0, len(td.EditableCols))
	insertPlaceholders := make([]string, 0, len(td.EditableCols))
	for i, c := range td.EditableCols {
		insertCols = append(insertCols, quoteIdent(c.ColumnName))
		insertPlaceholders = append(insertPlaceholders, "$"+strconv.Itoa(i+1))
	}
	td.InsertColumnsSQL = strings.Join(insertCols, ", ")
	td.InsertPlaceholdersSQL = strings.Join(insertPlaceholders, ", ")

	updateParts := make([]string, 0, len(td.EditableCols)+1)
	for i, c := range td.EditableCols {
		updateParts = append(updateParts, fmt.Sprintf("%s = $%d", quoteIdent(c.ColumnName), i+1))
	}
	if td.HasUpdatedAt {
		updateParts = append(updateParts, "updated_at = NOW()")
	}
	td.UpdateSetSQL = strings.Join(updateParts, ", ")

	if td.HasCreatedAt {
		td.DefaultSortSQL = "t.created_at"
	} else {
		// Rendered inside a double-quoted Go string literal in the template,
		// so keep the identifier unquoted here. All generated PKs are `id`.
		td.DefaultSortSQL = "t." + td.PKColumn
	}

	// Search expressions: own text columns + joined parent labels.
	for _, c := range td.SearchCols {
		td.SearchExprs = append(td.SearchExprs, "t."+quoteIdent(c.ColumnName))
	}
	for _, fk := range td.FKs {
		for _, lf := range fk.LabelFields {
			td.SearchExprs = append(td.SearchExprs, fk.Alias+"."+quoteIdent(lf.RefColumn))
		}
	}

	_ = orderMap
	return td, nil
}

func buildMeta(td TemplateData) map[string]any {
	return map[string]any{
		"schema":     td.Schema,
		"table":      td.Table,
		"package":    td.PackageName,
		"route":      td.RouteSegment,
		"entity":     td.EntityName,
		"label":      td.ResourceLabel,
		"icon":       td.IconName,
		"permission": td.PermPrefix + ":read",
		"nav_group":  navGroupFor(td.Table),
	}
}

func navGroupFor(table string) string {
	switch table {
	case "companies", "divisions", "departments", "outlets", "rooms", "devices":
		return "Master: Organization"
	case "products", "treatments", "administration_fees", "packages", "memberships":
		// Only catalog parent entities are exposed in the sidebar. Child tables
		// and audit logs are managed inline from their parent workspace.
		return "Master: Catalog"
	case "catalog_categories", "brands", "units", "unit_conversions",
		"ingredients", "treatment_ingredients", "package_benefits", "package_benefit_items",
		"membership_benefits", "membership_benefit_items", "catalog_prices",
		"catalog_price_histories", "treatment_ingredient_histories":
		return "Master: Catalog & Services"
	case "customers", "customer_groups", "vendors", "vendor_categories":
		return "Master: Parties"
	case "practitioner_specialties", "medical_icd10", "consent_templates":
		return "Master: Clinical & Legal"
	case "chart_of_accounts", "payment_methods", "payment_gateways", "banks", "tax_rates":
		return "Master: Finance & Tax"
	case "currencies", "countries", "regions":
		return "Master: Geography"
	case "document_types", "sequence_numbers", "integration_endpoints", "system_parameters", "asset_categories", "equity_types", "waste_types", "couriers":
		return "Master: System & Ops"
	default:
		return "Master Data"
	}
}

// isAuditUserColumn reports whether a column is an application-managed actor
// stamp. These columns are still joined for read-only display (e.g. audit
// timelines) but never rendered as form inputs or reference-option selects.
func isAuditUserColumn(column string) bool {
	switch column {
	case "created_by_user_id", "updated_by_user_id", "changed_by_user_id":
		return true
	default:
		return false
	}
}

// navHiddenFor marks generated modules that must not appear in the sidebar.
// Their routes stay registered so they can still be reached through deep links
// or inline workspaces (pricing matrix, BOM builder, benefit builder, audit).
func navHiddenFor(table string) bool {
	switch table {
	case "catalog_categories", "brands", "units", "unit_conversions",
		"ingredients", "treatment_ingredients", "package_benefits", "package_benefit_items",
		"membership_benefits", "membership_benefit_items", "catalog_prices",
		"catalog_price_histories", "treatment_ingredient_histories":
		return true
	default:
		return false
	}
}

func resourceLabelFor(table, fallback string) string {
	switch table {
	// Organization
	case "companies":
		return "Companies"
	case "divisions":
		return "Divisions"
	case "departments":
		return "Departments"
	case "outlets":
		return "Outlets & Branches"
	case "rooms":
		return "Treatment Rooms"
	case "devices":
		return "Hardware Devices"

	// Catalog & Services (Sprint 1.3)
	case "catalog_categories":
		return "Catalog Categories"
	case "brands":
		return "Brands & Principals"
	case "units":
		return "Units of Measure"
	case "unit_conversions":
		return "Unit Conversions"
	case "products":
		return "Products"
	case "ingredients":
		return "Ingredients & Raw Materials"
	case "treatments":
		return "Treatments"
	case "treatment_ingredients":
		return "Treatment Formularium (BOM)"
	case "administration_fees":
		return "Administration Fees"
	case "packages":
		return "Packages (Bundles)"
	case "package_benefits":
		return "Package Benefits"
	case "package_benefit_items":
		return "Package Benefit Items"
	case "memberships":
		return "Memberships"
	case "membership_benefits":
		return "Membership Benefits"
	case "membership_benefit_items":
		return "Membership Benefit Items"
	case "catalog_prices":
		return "Catalog Prices"
	case "catalog_price_histories":
		return "Catalog Price Histories"
	case "treatment_ingredient_histories":
		return "Treatment Ingredient Histories"

	// Parties
	case "customers":
		return "Customers & Patients"
	case "customer_groups":
		return "Customer Groups"
	case "vendors":
		return "Vendors & Suppliers"
	case "vendor_categories":
		return "Vendor Categories"

	// Clinical & Legal
	case "practitioner_specialties":
		return "Practitioner Specialties"
	case "medical_icd10":
		return "ICD-10 Diagnoses"
	case "consent_templates":
		return "Consent Templates"

	// Finance & Tax
	case "chart_of_accounts":
		return "Chart of Accounts"
	case "payment_methods":
		return "Payment Methods"
	case "payment_gateways":
		return "Payment Gateways"
	case "banks":
		return "Banks"
	case "tax_rates":
		return "Tax Rates"

	// Geography
	case "currencies":
		return "Currencies"
	case "countries":
		return "Countries"
	case "regions":
		return "Regions & Areas"

	// System & Operations
	case "document_types":
		return "Document Types"
	case "sequence_numbers":
		return "Sequence Numbers"
	case "integration_endpoints":
		return "Integration Endpoints"
	case "system_parameters":
		return "System Parameters"
	case "asset_categories":
		return "Asset Categories"
	case "equity_types":
		return "Equity Types"
	case "waste_types":
		return "Waste Types"
	case "couriers":
		return "Couriers & Logistics"

	default:
		if fallback != "" {
			return humanTitle(table)
		}
		return fallback
	}
}

func iconForTable(table string) string {
	switch table {
	// Organization
	case "companies":
		return "Building2"
	case "divisions":
		return "Network"
	case "departments":
		return "FolderTree"
	case "outlets":
		return "Store"
	case "rooms":
		return "DoorOpen"
	case "devices":
		return "MonitorSmartphone"

	// Catalog & Services (Sprint 1.3)
	case "catalog_categories":
		return "FolderTree"
	case "brands":
		return "Award"
	case "units":
		return "Ruler"
	case "unit_conversions":
		return "ArrowLeftRight"
	case "products":
		return "Package"
	case "ingredients":
		return "FlaskConical"
	case "treatments":
		return "Stethoscope"
	case "treatment_ingredients":
		return "ClipboardList"
	case "administration_fees":
		return "Receipt"
	case "packages":
		return "Gift"
	case "package_benefits":
		return "Layers"
	case "package_benefit_items":
		return "ListChecks"
	case "memberships":
		return "Crown"
	case "membership_benefits":
		return "CalendarClock"
	case "membership_benefit_items":
		return "ListChecks"
	case "catalog_prices":
		return "Banknote"
	case "catalog_price_histories":
		return "History"
	case "treatment_ingredient_histories":
		return "History"

	// Parties
	case "customers":
		return "Users"
	case "customer_groups":
		return "Contact"
	case "vendors":
		return "Truck"
	case "vendor_categories":
		return "Tags"

	// Clinical & Legal
	case "practitioner_specialties":
		return "GraduationCap"
	case "medical_icd10":
		return "FileText"
	case "consent_templates":
		return "FileCheck"

	// Finance & Tax
	case "chart_of_accounts":
		return "BookOpen"
	case "payment_methods":
		return "CreditCard"
	case "payment_gateways":
		return "Wallet"
	case "banks":
		return "Landmark"
	case "tax_rates":
		return "Percent"

	// Geography
	case "currencies":
		return "Coins"
	case "countries":
		return "Globe"
	case "regions":
		return "MapPin"

	// System & Operations
	case "document_types":
		return "FileSpreadsheet"
	case "sequence_numbers":
		return "Hash"
	case "integration_endpoints":
		return "Link2"
	case "system_parameters":
		return "Sliders"
	case "asset_categories":
		return "Briefcase"
	case "equity_types":
		return "PieChart"
	case "waste_types":
		return "Trash2"
	case "couriers":
		return "Truck"

	default:
		return "Boxes"
	}
}

func humanTitle(name string) string {
	pascal := toPascalCase(name)
	runes := []rune(pascal)
	var out strings.Builder
	for i, r := range runes {
		if i > 0 {
			prev := runes[i-1]
			var next rune
			if i+1 < len(runes) {
				next = runes[i+1]
			}
			if r >= 'A' && r <= 'Z' {
				if prev >= 'a' && prev <= 'z' {
					out.WriteRune(' ')
				} else if prev >= 'A' && prev <= 'Z' && next >= 'a' && next <= 'z' {
					out.WriteRune(' ')
				}
			}
			if r >= '0' && r <= '9' && ((prev >= 'A' && prev <= 'Z') || (prev >= 'a' && prev <= 'z')) {
				out.WriteRune(' ')
			}
		}
		out.WriteRune(r)
	}
	return out.String()
}

func quoteIdent(raw string) string {
	return `"` + strings.ReplaceAll(raw, `"`, `""`) + `"`
}

func mapPgTypeToGo(dataType, udtName string) string {
	dt := strings.ToLower(dataType)
	udt := strings.ToLower(udtName)

	switch {
	case dt == "uuid" || udt == "uuid":
		return "uuid.UUID"
	case dt == "boolean" || udt == "bool":
		return "bool"
	case dt == "bigint" || udt == "int8":
		return "int64"
	case dt == "integer" || dt == "smallint" || udt == "int4" || udt == "int2":
		return "int"
	case dt == "numeric" || dt == "decimal" || dt == "real" || dt == "double precision":
		return "float64"
	case dt == "json" || dt == "jsonb":
		return "json.RawMessage"
	case strings.HasPrefix(dt, "timestamp") || dt == "date":
		return "time.Time"
	default:
		return "string"
	}
}

func tsType(baseGoType string) string {
	switch baseGoType {
	case "bool":
		return "boolean"
	case "int", "int64", "float64":
		return "number"
	case "json.RawMessage":
		return "unknown"
	default:
		return "string"
	}
}

func inputKindFor(c ColumnMeta) string {
	if c.FK != nil {
		return "fk"
	}
	if c.BaseGoType == "bool" {
		return "boolean"
	}
	if c.BaseGoType == "time.Time" {
		return "datetime"
	}
	if c.BaseGoType == "json.RawMessage" {
		return "json"
	}
	if c.BaseGoType == "int" || c.BaseGoType == "int64" || c.BaseGoType == "float64" {
		return "number"
	}
	lower := strings.ToLower(c.ColumnName)
	if c.DataType == "text" || strings.Contains(lower, "address") || strings.Contains(lower, "description") || strings.Contains(lower, "body_text") || strings.Contains(lower, "notes") {
		return "textarea"
	}
	return "text"
}

func buildValidationTags(c ColumnMeta) (string, string) {
	var createRules []string
	var updateRules []string

	if !c.IsNullable && c.BaseGoType != "bool" && !c.HasDefault {
		createRules = append(createRules, "required")
		updateRules = append(updateRules, "required")
	} else {
		createRules = append(createRules, "omitempty")
		updateRules = append(updateRules, "omitempty")
	}

	if c.MaxLength != nil && *c.MaxLength > 0 && c.BaseGoType == "string" {
		maxRule := fmt.Sprintf("max=%d", *c.MaxLength)
		createRules = append(createRules, maxRule)
		updateRules = append(updateRules, maxRule)
	}

	if strings.Contains(c.ColumnName, "email") && c.BaseGoType == "string" {
		createRules = append(createRules, "email")
		updateRules = append(updateRules, "email")
	}

	if (c.FK != nil || strings.HasSuffix(c.ColumnName, "_id")) && (c.BaseGoType == "int" || c.BaseGoType == "int64") {
		createRules = append(createRules, "gt=0")
		updateRules = append(updateRules, "gt=0")
	}

	return strings.Join(createRules, ","), strings.Join(updateRules, ",")
}

func defaultTS(c ColumnMeta) string {
	if c.DefaultExpr != nil {
		if lit, ok := parseDefaultLiteral(*c.DefaultExpr); ok {
			return lit
		}
	}
	switch c.BaseGoType {
	case "bool":
		return "false"
	case "int", "int64", "float64":
		if c.IsNullable {
			return "null"
		}
		return "0"
	case "json.RawMessage":
		return "null"
	case "time.Time":
		return "''"
	}
	if c.IsNullable {
		return "null"
	}
	return "''"
}

func parseDefaultLiteral(raw string) (string, bool) {
	expr := strings.TrimSpace(raw)
	if strings.Contains(expr, "::") {
		expr = strings.TrimSpace(strings.SplitN(expr, "::", 2)[0])
	}
	upper := strings.ToUpper(expr)
	if strings.Contains(upper, "CURRENT_TIMESTAMP") || strings.Contains(upper, "NOW()") || strings.Contains(upper, "GEN_RANDOM") || strings.Contains(upper, "NEXTVAL") {
		return "", false
	}
	if strings.HasPrefix(expr, "'") && strings.HasSuffix(expr, "'") && len(expr) >= 2 {
		inner := strings.TrimSuffix(strings.TrimPrefix(expr, "'"), "'")
		inner = strings.ReplaceAll(inner, "''", "'")
		return strconv.Quote(inner), true
	}
	switch upper {
	case "TRUE":
		return "true", true
	case "FALSE":
		return "false", true
	case "NULL":
		return "null", true
	}
	if _, err := strconv.ParseFloat(expr, 64); err == nil {
		return expr, true
	}
	return "", false
}

func sampleJSON(c ColumnMeta) string {
	if c.BaseGoType == "uuid.UUID" {
		return strconv.Quote("00000000-0000-0000-0000-000000000001")
	}
	if c.FK != nil {
		return "1"
	}
	switch c.BaseGoType {
	case "bool":
		return "true"
	case "int", "int64", "float64":
		return "1"
	case "time.Time":
		return strconv.Quote("2026-01-01T00:00:00Z")
	case "json.RawMessage":
		return "{}"
	}
	switch {
	case strings.Contains(c.ColumnName, "email"):
		return strconv.Quote("admin@example.com")
	case strings.Contains(c.ColumnName, "timezone"):
		return strconv.Quote("Asia/Jakarta")
	case strings.Contains(c.ColumnName, "code") || strings.HasSuffix(c.ColumnName, "_code"):
		return strconv.Quote("CODE-001")
	case strings.Contains(c.ColumnName, "phone"):
		return strconv.Quote("08123456789")
	default:
		return strconv.Quote("Contoh " + humanTitle(c.ColumnName))
	}
}

func toPascalCase(s string) string {
	acronyms := map[string]string{
		"id":   "ID",
		"url":  "URL",
		"uri":  "URI",
		"ip":   "IP",
		"sku":  "SKU",
		"coa":  "COA",
		"npwp": "NPWP",
		"nik":  "NIK",
		"bpom": "BPOM",
		"icd":  "ICD",
		"pos":  "POS",
		"qr":   "QR",
		"csv":  "CSV",
		"pdf":  "PDF",
	}

	parts := strings.Split(s, "_")
	var out strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		if acr, ok := acronyms[lower]; ok {
			out.WriteString(acr)
		} else {
			out.WriteString(strings.ToUpper(lower[:1]) + lower[1:])
		}
	}
	return out.String()
}

func singularize(table string) string {
	switch {
	case strings.HasSuffix(table, "ies") && len(table) > 3:
		return table[:len(table)-3] + "y"
	case strings.HasSuffix(table, "ses") && len(table) > 3:
		return table[:len(table)-2]
	case strings.HasSuffix(table, "s") && !strings.HasSuffix(table, "ss") && len(table) > 1:
		return table[:len(table)-1]
	default:
		return table
	}
}

// -----------------------------------------------------------------------------
// File rendering
// -----------------------------------------------------------------------------

func readGoModulePath(goModPath string) (string, error) {
	f, err := os.Open(goModPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", fmt.Errorf("deklarasi module tidak ditemukan di %s", goModPath)
}

func renderTemplate(tmplStr string, data TemplateData) ([]byte, error) {
	funcs := template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
	}
	tmpl, err := template.New("generated").Funcs(funcs).Parse(tmplStr)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderAndWriteGo(destPath, tmplStr string, data TemplateData) error {
	raw, err := renderTemplate(tmplStr, data)
	if err != nil {
		return err
	}
	formatted, err := format.Source(raw)
	if err != nil {
		_ = os.WriteFile(destPath, raw, 0o644)
		return fmt.Errorf("gofmt gagal pada %s: %w", destPath, err)
	}
	return os.WriteFile(destPath, formatted, 0o644)
}

func renderAndWriteText(destPath, tmplStr string, data TemplateData) error {
	raw, err := renderTemplate(tmplStr, data)
	if err != nil {
		return err
	}
	return os.WriteFile(destPath, raw, 0o644)
}

func writeJSON(path string, payload any) error {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

// -----------------------------------------------------------------------------
// Backend registry + frontend routing scanners
// -----------------------------------------------------------------------------

type moduleMeta struct {
	Schema     string `json:"schema"`
	Table      string `json:"table"`
	Package    string `json:"package"`
	Route      string `json:"route"`
	Entity     string `json:"entity"`
	Label      string `json:"label"`
	Icon       string `json:"icon"`
	Permission string `json:"permission"`
	NavGroup   string `json:"nav_group"`
}

func scanModuleMeta(root string) ([]moduleMeta, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var metas []moduleMeta
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name(), "meta.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var meta moduleMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			continue
		}
		if meta.Package == "" {
			meta.Package = entry.Name()
		}
		metas = append(metas, meta)
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].Table < metas[j].Table })
	return metas, nil
}

func generateBackendRegistry(modPath, schema string) error {
	metas, err := scanModuleMeta(filepath.Join("internal", "modules", schema))
	if err != nil {
		return err
	}

	var imports strings.Builder
	var routeCalls strings.Builder
	var resourceCalls strings.Builder
	for _, m := range metas {
		fmt.Fprintf(&imports, "\t%q\n", modPath+"/internal/modules/"+schema+"/"+m.Package)
		fmt.Fprintf(&routeCalls, "\t%s.NewHandler(%s.NewService(%s.NewRepository(db))).RegisterRoutes(v1, mw)\n", m.Package, m.Package, m.Package)
		fmt.Fprintf(&resourceCalls, "\t\t%s.ResourceDefinition(),\n", m.Package)
	}

	content := `// Code generated by backend/gen. DO NOT EDIT.
package ` + schema + `

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"{{.ModulePath}}/internal/modules/iam"
{{.Imports}})

// RegisterGeneratedRoutes mounts every generated ` + schema + ` module under /api/v1.
func RegisterGeneratedRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
{{.Routes}}}

// GeneratedResources exposes generated permission metadata so IAM can merge it
// into PermissionRegistry during startup (Filament Shield matrix).
func GeneratedResources() []iam.ResourceDef {
	return []iam.ResourceDef{
{{.Resources}}	}
}

func init() {
	iam.RegisterGeneratedResources(GeneratedResources())
}
`
	raw := strings.NewReplacer(
		"{{.ModulePath}}", modPath,
		"{{.Imports}}", imports.String(),
		"{{.Routes}}", routeCalls.String(),
		"{{.Resources}}", resourceCalls.String(),
	).Replace(content)

	if err := os.MkdirAll(filepath.Join("internal", "modules", schema), 0o755); err != nil {
		return err
	}
	return renderAndWriteGo(filepath.Join("internal", "modules", schema, "generated_registry.go"), raw, TemplateData{})
}

func generateFrontendRouting(frontendRoot string) error {
	var metas []moduleMeta
	for _, schema := range []string{"master", "logs"} {
		schemaMetas, err := scanModuleMeta(filepath.Join(frontendRoot, "modules", schema))
		if err != nil {
			return err
		}
		metas = append(metas, schemaMetas...)
	}
	sort.Slice(metas, func(i, j int) bool {
		if metas[i].Schema != metas[j].Schema {
			return metas[i].Schema < metas[j].Schema
		}
		return metas[i].Table < metas[j].Table
	})

	// generatedRoutes.tsx
	var routeImports strings.Builder
	var routeEntries strings.Builder
	for _, m := range metas {
		fmt.Fprintf(&routeImports, "import { %sListPage } from '../modules/%s/%s/ListPage'\n", m.Entity, m.Schema, m.Package)
		fmt.Fprintf(&routeEntries, "  {\n    path: '/%s/%s',\n    permission: '%s',\n    element: <%sListPage />,\n  },\n", m.Schema, m.Route, m.Permission, m.Entity)
	}

	routes := `// Code generated by backend/gen. DO NOT EDIT.
import type { ReactNode } from 'react'
{{.Imports}}
export interface GeneratedRouteDef {
  path: string
  permission: string
  element: ReactNode
}

export const generatedRoutes: GeneratedRouteDef[] = [
{{.Entries}}]
`
	routes = strings.NewReplacer(
		"{{.Imports}}", routeImports.String(),
		"{{.Entries}}", routeEntries.String(),
	).Replace(routes)
	if err := os.MkdirAll(filepath.Join(frontendRoot, "routes"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(frontendRoot, "routes", "generatedRoutes.tsx"), []byte(routes), 0o644); err != nil {
		return err
	}

	// generatedNav.ts
	iconSet := make(map[string]bool)
	var navEntries strings.Builder
	groupSet := make(map[string]bool)
	for _, m := range metas {
		if navHiddenFor(m.Table) {
			continue
		}
		icon := iconForTable(m.Table)
		if icon == "" {
			icon = m.Icon
		}
		if icon == "" {
			icon = "Boxes"
		}
		label := resourceLabelFor(m.Table, m.Label)
		if label == "" {
			label = m.Label
		}
		iconSet[icon] = true
		group := navGroupFor(m.Table)
		if group == "" {
			group = m.NavGroup
		}
		if group == "" {
			group = "Master Data"
		}
		groupSet[group] = true
		fmt.Fprintf(&navEntries, "  {\n    to: '/%s/%s',\n    label: %q,\n    permission: '%s',\n    icon: %s,\n    group: %q,\n  },\n", m.Schema, m.Route, label, m.Permission, icon, group)
	}

	icons := make([]string, 0, len(iconSet))
	for icon := range iconSet {
		icons = append(icons, icon)
	}
	sort.Strings(icons)
	groups := make([]string, 0, len(groupSet))
	for group := range groupSet {
		groups = append(groups, group)
	}
	sort.Strings(groups)

	nav := `// Code generated by backend/gen. DO NOT EDIT.
import { {{.Icons}} } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'

export interface GeneratedNavItem {
  to: string
  label: string
  permission: string
  icon: LucideIcon
  group: string
}

export const generatedMasterNav: GeneratedNavItem[] = [
{{.Entries}}]
`
	nav = strings.NewReplacer(
		"{{.Icons}}", strings.Join(icons, ", "),
		"{{.Entries}}", navEntries.String(),
	).Replace(nav)
	if len(icons) == 0 {
		nav = strings.Replace(nav, "import {  } from 'lucide-react'", "import type { LucideIcon } from 'lucide-react'", 1)
	}
	return os.WriteFile(filepath.Join(frontendRoot, "routes", "generatedNav.ts"), []byte(nav), 0o644)
}

// -----------------------------------------------------------------------------
// Go templates
// -----------------------------------------------------------------------------

const dtoTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}. DO NOT EDIT unless customizing business logic.
package {{.PackageName}}

import (
	{{- if .NeedsJSON}}
	"encoding/json"
	{{- end}}
	{{- if .NeedsTime}}
	"time"
	{{- end}}
	{{- if .NeedsUUID}}
	"github.com/google/uuid"
	{{- end}}
)

type {{.EntityName}} struct {
	{{- range .Columns}}
	{{.GoName}} {{.GoType}} {{$.BT}}json:"{{.ColumnName}}"{{$.BT}}
	{{- end}}
	{{- range .LabelFields}}
	{{.GoName}} *string {{$.BT}}json:"{{.ColumnName}},omitempty"{{$.BT}}
	{{- end}}
}

type Create{{.EntityName}}Request struct {
	{{- range .EditableCols}}
	{{.GoName}} {{.GoType}} {{$.BT}}json:"{{.ColumnName}}"{{if .CreateValidate}} validate:"{{.CreateValidate}}"{{end}}{{$.BT}}
	{{- end}}
}

type Update{{.EntityName}}Request struct {
	{{- range .EditableCols}}
	{{.GoName}} {{.GoType}} {{$.BT}}json:"{{.ColumnName}}"{{if .UpdateValidate}} validate:"{{.UpdateValidate}}"{{end}}{{$.BT}}
	{{- end}}
}

type List{{.EntityName}}Filter struct {
	Search    string {{$.BT}}query:"search"{{$.BT}}
	Page      int    {{$.BT}}query:"page"{{$.BT}}
	Limit     int    {{$.BT}}query:"limit"{{$.BT}}
	SortBy    string {{$.BT}}query:"sort_by"{{$.BT}}
	SortOrder string {{$.BT}}query:"sort_order"{{$.BT}}
	{{- range .FilterCols}}
	{{.GoName}} {{.FilterGoType}} {{$.BT}}query:"{{.ColumnName}}"{{$.BT}}
	{{- end}}
}

type List{{.EntityName}}Response struct {
	Items []{{.EntityName}} {{$.BT}}json:"items"{{$.BT}}
	Total int64          {{$.BT}}json:"total"{{$.BT}}
	Page  int            {{$.BT}}json:"page"{{$.BT}}
	Limit int            {{$.BT}}json:"limit"{{$.BT}}
}
`

const repoTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}.
package {{.PackageName}}

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"{{.ModulePath}}/internal/shared/queryutil"
)

var (
	ErrNotFound  = errors.New("data {{.SingularTitle}} tidak ditemukan")
	ErrDuplicate = errors.New("data {{.SingularTitle}} sudah terdaftar (duplikat)")
)

const (
	selectColumnsSQL = ` + "`" + `{{.SelectColumnsSQL}}` + "`" + `
	fromClauseSQL    = ` + "`" + `{{.FromClauseSQL}}` + "`" + `
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, req Create{{.EntityName}}Request) (*{{.EntityName}}, error) {
	query := ` + "`" + `
		INSERT INTO {{.Schema}}.{{.Table}} ({{.InsertColumnsSQL}})
		VALUES ({{.InsertPlaceholdersSQL}})
		RETURNING {{.PKColumn}}` + "`" + `

	var id {{.PKGoType}}
	err := r.db.QueryRow(ctx, query,
		{{- range .EditableCols}}
		req.{{.GoName}},
		{{- end}}
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, fmt.Errorf("create {{.Table}}: %w", err)
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) GetByID(ctx context.Context, id {{.PKGoType}}) (*{{.EntityName}}, error) {
	query := fmt.Sprintf("SELECT %s FROM %s WHERE t.{{.PKColumn}} = $1{{if .HasDeletedAt}} AND t.deleted_at IS NULL{{end}}", selectColumnsSQL, fromClauseSQL)

	var item {{.EntityName}}
	err := r.db.QueryRow(ctx, query, id).Scan(
		{{- range .ReadFields}}
		&item.{{.GoName}},
		{{- end}}
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get {{.Table}} by id: %w", err)
	}
	return &item, nil
}

func (r *Repository) List(ctx context.Context, filter List{{.EntityName}}Filter) ([]{{.EntityName}}, int64, error) {
	conditions := []string{ {{- if .HasDeletedAt}}"t.deleted_at IS NULL"{{- else}}"1=1"{{- end}} }
	var args []interface{}
	argIdx := 1

	{{- if .SearchExprs}}
	if strings.TrimSpace(filter.Search) != "" {
		escaped := queryutil.EscapeLikePattern(strings.TrimSpace(filter.Search))
		placeholder := "$" + strconv.Itoa(argIdx)
		searchParts := []string{
			{{- range .SearchExprs}}
			` + "`" + `{{.}} ILIKE '%' || ` + "`" + ` + placeholder + ` + "`" + ` || '%' ESCAPE '\'` + "`" + `,
			{{- end}}
		}
		conditions = append(conditions, "("+strings.Join(searchParts, " OR ")+")")
		args = append(args, escaped)
		argIdx++
	}
	{{- end}}

	{{- range .FilterCols}}
	if filter.{{.GoName}} != nil {
		conditions = append(conditions, ` + "`" + `t.{{.ColumnName}} = $` + "`" + `+strconv.Itoa(argIdx))
		args = append(args, *filter.{{.GoName}})
		argIdx++
	}
	{{- end}}

	whereClause := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	countQuery := "SELECT COUNT(*) FROM " + fromClauseSQL + " " + whereClause
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count {{.Table}}: %w", err)
	}

	allowedSort := map[string]string{
		{{- range .SortEntries}}
		"{{.Key}}": ` + "`" + `{{.SQL}}` + "`" + `,
		{{- end}}
	}
	sortCol, sortDir := queryutil.SanitizeSort(filter.SortBy, filter.SortOrder, allowedSort, "{{.DefaultSortSQL}}")

	limitPlaceholder := "$" + strconv.Itoa(argIdx)
	offsetPlaceholder := "$" + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, (filter.Page-1)*filter.Limit)

	listQuery := fmt.Sprintf("SELECT %s FROM %s %s ORDER BY %s %s LIMIT %s OFFSET %s",
		selectColumnsSQL, fromClauseSQL, whereClause, sortCol, sortDir, limitPlaceholder, offsetPlaceholder)

	rows, err := r.db.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list {{.Table}}: %w", err)
	}
	defer rows.Close()

	items := make([]{{.EntityName}}, 0)
	for rows.Next() {
		var item {{.EntityName}}
		if err := rows.Scan(
			{{- range .ReadFields}}
			&item.{{.GoName}},
			{{- end}}
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}

	return items, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, id {{.PKGoType}}, req Update{{.EntityName}}Request) (*{{.EntityName}}, error) {
	query := ` + "`" + `
		UPDATE {{.Schema}}.{{.Table}}
		SET {{.UpdateSetSQL}}
		WHERE {{.PKColumn}} = ${{add (len .EditableCols) 1}}{{if .HasDeletedAt}} AND deleted_at IS NULL{{end}}` + "`" + `

	tag, err := r.db.Exec(ctx, query,
		{{- range .EditableCols}}
		req.{{.GoName}},
		{{- end}}
		id,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, fmt.Errorf("update {{.Table}}: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return r.GetByID(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id {{.PKGoType}}) error {
	{{- if .HasDeletedAt}}
	query := ` + "`" + `UPDATE {{.Schema}}.{{.Table}} SET deleted_at = NOW() WHERE {{.PKColumn}} = $1 AND deleted_at IS NULL` + "`" + `
	{{- else}}
	query := ` + "`" + `DELETE FROM {{.Schema}}.{{.Table}} WHERE {{.PKColumn}} = $1` + "`" + `
	{{- end}}

	tag, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete {{.Table}}: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
`

const serviceTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}.
package {{.PackageName}}

import (
	"context"
)

type {{.EntityName}}Service struct {
	repo *Repository
}

func NewService(repo *Repository) *{{.EntityName}}Service {
	return &{{.EntityName}}Service{repo: repo}
}

func (s *{{.EntityName}}Service) Create(ctx context.Context, req Create{{.EntityName}}Request) (*{{.EntityName}}, error) {
	return s.repo.Create(ctx, req)
}

func (s *{{.EntityName}}Service) GetByID(ctx context.Context, id {{.PKGoType}}) (*{{.EntityName}}, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *{{.EntityName}}Service) List(ctx context.Context, filter List{{.EntityName}}Filter) (*List{{.EntityName}}Response, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}

	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &List{{.EntityName}}Response{
		Items: items,
		Total: total,
		Page:  filter.Page,
		Limit: filter.Limit,
	}, nil
}

func (s *{{.EntityName}}Service) Update(ctx context.Context, id {{.PKGoType}}, req Update{{.EntityName}}Request) (*{{.EntityName}}, error) {
	return s.repo.Update(ctx, id, req)
}

func (s *{{.EntityName}}Service) Delete(ctx context.Context, id {{.PKGoType}}) error {
	return s.repo.Delete(ctx, id)
}
`

const handlerTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}.
package {{.PackageName}}

import (
	"errors"
	"net/http"
	{{- if eq .PKGoType "int"}}
	"strconv"
	{{- else if eq .PKGoType "int64"}}
	"strconv"
	{{- else if eq .PKGoType "uuid.UUID"}}

	"github.com/google/uuid"
	{{- end}}
	"github.com/labstack/echo/v4"
	"{{.ModulePath}}/internal/modules/iam"
	"{{.ModulePath}}/internal/shared/response"
)

type Handler struct {
	service *{{.EntityName}}Service
}

func NewHandler(service *{{.EntityName}}Service) *Handler {
	return &Handler{service: service}
}

// RequiredPermissions mengembalikan daftar kode permission untuk didaftarkan ke IAM Permission Registry.
func RequiredPermissions() []string {
	return []string{
		"{{.PermPrefix}}:create",
		"{{.PermPrefix}}:read",
		"{{.PermPrefix}}:update",
		"{{.PermPrefix}}:delete",
	}
}

// ResourceDefinition memungkinkan IAM PermissionRegistry digabungkan otomatis saat startup.
func ResourceDefinition() iam.ResourceDef {
	return iam.ResourceDef{
		Module:   "{{.Schema}}",
		Resource: "{{.PermResource}}",
		Label:    "{{.ResourceLabel}}",
		Permissions: []iam.PermissionDef{
			{Action: "create", Name: "Tambah {{.ResourceLabel}}", Description: "Membuat data {{.SingularTitle}} baru"},
			{Action: "read", Name: "Lihat {{.ResourceLabel}}", Description: "Melihat daftar dan detail {{.SingularTitle}}"},
			{Action: "update", Name: "Ubah {{.ResourceLabel}}", Description: "Memperbarui data {{.SingularTitle}}"},
			{Action: "delete", Name: "Hapus {{.ResourceLabel}}", Description: "Menghapus data {{.SingularTitle}}"},
		},
	}
}

func (h *Handler) RegisterRoutes(v1 *echo.Group, mw *iam.Middleware) {
	g := v1.Group("/{{.Schema}}/{{.RouteSegment}}", mw.Authenticate)
	g.POST("", h.Create, mw.RequirePermission("{{.PermPrefix}}:create"))
	g.GET("", h.List, mw.RequirePermission("{{.PermPrefix}}:read"))
	g.GET("/:id", h.GetByID, mw.RequirePermission("{{.PermPrefix}}:read"))
	g.PUT("/:id", h.Update, mw.RequirePermission("{{.PermPrefix}}:update"))
	g.DELETE("/:id", h.Delete, mw.RequirePermission("{{.PermPrefix}}:delete"))
}

func (h *Handler) Create(c echo.Context) error {
	var req Create{{.EntityName}}Request
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}

	res, err := h.service.Create(c.Request().Context(), req)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return response.JSON(c, http.StatusConflict, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal membuat data {{.SingularTitle}}", nil)
	}

	return response.JSON(c, http.StatusCreated, "{{.SingularTitle}} berhasil dibuat", res)
}

func (h *Handler) List(c echo.Context) error {
	var filter List{{.EntityName}}Filter
	if err := c.Bind(&filter); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}

	res, err := h.service.List(c.Request().Context(), filter)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat daftar {{.SingularTitle}}", nil)
	}

	totalPages := 0
	if res.Limit > 0 {
		totalPages = int((res.Total + int64(res.Limit) - 1) / int64(res.Limit))
	}

	return response.JSONWithMeta(c, http.StatusOK, "daftar {{.SingularTitle}}", res.Items, response.PaginationMeta{
		Page:       res.Page,
		Limit:      res.Limit,
		TotalItems: res.Total,
		TotalPages: totalPages,
	})
}

func (h *Handler) GetByID(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}

	res, err := h.service.GetByID(c.Request().Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal mengambil detail {{.SingularTitle}}", nil)
	}

	return response.JSON(c, http.StatusOK, "detail {{.SingularTitle}}", res)
}

func (h *Handler) Update(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}

	var req Update{{.EntityName}}Request
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}

	res, err := h.service.Update(c.Request().Context(), id, req)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		if errors.Is(err, ErrDuplicate) {
			return response.JSON(c, http.StatusConflict, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal memperbarui {{.SingularTitle}}", nil)
	}

	return response.JSON(c, http.StatusOK, "{{.SingularTitle}} berhasil diperbarui", res)
}

func (h *Handler) Delete(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}

	if err := h.service.Delete(c.Request().Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal menghapus {{.SingularTitle}}", nil)
	}

	return response.JSON(c, http.StatusOK, "{{.SingularTitle}} berhasil dihapus", nil)
}

func parseID(raw string) ({{.PKGoType}}, error) {
	{{- if eq .PKGoType "uuid.UUID"}}
	return uuid.Parse(raw)
	{{- else if eq .PKGoType "int64"}}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
	{{- else}}
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
	{{- end}}
}
`

// -----------------------------------------------------------------------------
// Frontend templates
// -----------------------------------------------------------------------------

const typesTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}. DO NOT EDIT.
export interface {{.EntityName}} {
{{- range .Columns}}
  {{.ColumnName}}: {{.TSType}}{{if .IsNullable}} | null{{end}}
{{- end}}
{{- range .LabelFields}}
  {{.ColumnName}}?: string | null
{{- end}}
}

export interface Create{{.EntityName}}Payload {
{{- range .EditableCols}}
  {{.ColumnName}}: {{.TSType}}{{if .IsNullable}} | null{{end}}
{{- end}}
}

export type Update{{.EntityName}}Payload = Create{{.EntityName}}Payload

export interface List{{.EntityName}}Filter {
  search?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
{{- range .FilterCols}}
  {{.ColumnName}}?: {{if eq .BaseGoType "bool"}}boolean | ''{{else}}{{.TSType}} | ''{{end}}
{{- end}}
}
`

const apiTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}. DO NOT EDIT.
import { apiClient, type ApiEnvelope } from '../../../api/client'
import type { Create{{.EntityName}}Payload, List{{.EntityName}}Filter, {{.EntityName}}, Update{{.EntityName}}Payload } from './types'

const BASE = '/{{.Schema}}/{{.RouteSegment}}'

function cleanParams(params: List{{.EntityName}}Filter): Record<string, string | number | boolean> {
  const clean: Record<string, string | number | boolean> = {
    page: params.page ?? 1,
    limit: params.limit ?? 10,
  }
  if (params.search?.trim()) clean.search = params.search.trim()
  if (params.sort_by) clean.sort_by = params.sort_by
  if (params.sort_order) clean.sort_order = params.sort_order
{{- range .FilterCols}}
  {{- if eq .BaseGoType "bool"}}
  if (params.{{.ColumnName}} === true || params.{{.ColumnName}} === false) clean.{{.ColumnName}} = params.{{.ColumnName}}
  {{- else}}
  if (params.{{.ColumnName}} !== undefined && params.{{.ColumnName}} !== '') clean.{{.ColumnName}} = params.{{.ColumnName}}
  {{- end}}
{{- end}}
  return clean
}

export const {{.PackageName}}Api = {
  list: async (params: List{{.EntityName}}Filter = {}) => {
    const res = await apiClient.get<ApiEnvelope<{{.EntityName}}[]>>(BASE, { params: cleanParams(params) })
    return res.data
  },
  getById: async (id: {{if eq .PKGoType "uuid.UUID"}}string{{else}}number{{end}}) => {
    const res = await apiClient.get<ApiEnvelope<{{.EntityName}}>>(BASE + '/' + id)
    return res.data.data
  },
  create: async (payload: Create{{.EntityName}}Payload) => {
    const res = await apiClient.post<ApiEnvelope<{{.EntityName}}>>(BASE, payload)
    return res.data.data
  },
  update: async (id: {{if eq .PKGoType "uuid.UUID"}}string{{else}}number{{end}}, payload: Update{{.EntityName}}Payload) => {
    const res = await apiClient.put<ApiEnvelope<{{.EntityName}}>>(BASE + '/' + id, payload)
    return res.data.data
  },
  delete: async (id: {{if eq .PKGoType "uuid.UUID"}}string{{else}}number{{end}}) => {
    const res = await apiClient.delete<ApiEnvelope<null>>(BASE + '/' + id)
    return res.data
  },
}
`

const formModalTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}. DO NOT EDIT.
import { useMutation{{if .OptionFKs}}, useQuery{{end}} } from '@tanstack/react-query'
{{- if .HasBoolEditable}}
import { Check, Minus, X } from 'lucide-react'
{{- else}}
import { X } from 'lucide-react'
{{- end}}
import { useState, type FormEvent } from 'react'
import { {{if .OptionFKs}}apiClient, {{end}}extractErrorMessage{{if .OptionFKs}}, type ApiEnvelope{{end}} } from '../../../api/client'
import { {{.PackageName}}Api } from './api'
import type { Create{{.EntityName}}Payload, {{.EntityName}} } from './types'
{{- if .OptionFKs}}

interface ReferenceOption {
  id: number | string
  code?: string | null
  name?: string | null
  full_name?: string | null
  title?: string | null
  [key: string]: unknown
}
{{- end}}
{{- if .HasBoolEditable}}

interface FieldToggleProps {
  checked: boolean
  indeterminate?: boolean
  onChange: () => void
  label: string
}

function FieldToggle({ checked, indeterminate = false, onChange, label }: FieldToggleProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={indeterminate ? 'mixed' : checked}
      aria-label={label}
      onClick={onChange}
      className={'relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors ' + ((checked || indeterminate) ? 'border-[var(--primary)] bg-[var(--primary)]' : 'border-[var(--border-card)] bg-[var(--bg-muted)]')}
    >
      <span className={'inline-flex h-4 w-4 items-center justify-center rounded-full bg-white text-[var(--primary)] shadow-xs transition-transform ' + ((checked || indeterminate) ? 'translate-x-5' : 'translate-x-1')}>
        {indeterminate && <Minus className="h-2.5 w-2.5 stroke-[3]" />}
        {!indeterminate && checked && <Check className="h-2.5 w-2.5 stroke-[3]" />}
      </span>
    </button>
  )
}
{{- end}}

{{range .OptionFKs}}
function use{{.Prefix}}Options() {
  return useQuery({
    queryKey: ['reference-options', '/{{.RefSchema}}/{{.RefRoute}}'],
    queryFn: async () => {
      const res = await apiClient.get<ApiEnvelope<ReferenceOption[] | { items?: ReferenceOption[] }>>('/{{.RefSchema}}/{{.RefRoute}}', { params: { limit: 100 } })
      const payload = res.data.data
      if (Array.isArray(payload)) return payload
      return payload?.items ?? []
    },
    staleTime: 60_000,
  })
}

function format{{.Prefix}}Option(option: ReferenceOption): string {
  {{- if .HasCode}}
  const code = option.{{.CodeField.RefColumn}}
  {{- end}}
  {{- if .HasName}}
  const label = option.{{.NameField.RefColumn}}
  {{- end}}
  {{- if and .HasCode .HasName}}
  const parts = [code ? '[' + String(code) + ']' : '', label ? String(label) : ''].filter(Boolean)
  return parts.length > 0 ? parts.join(' ') : '#' + String(option.id)
  {{- else if .HasCode}}
  return code ? '[' + String(code) + ']' : '#' + String(option.id)
  {{- else if .HasName}}
  return label ? String(label) : '#' + String(option.id)
  {{- else}}
  return '#' + String(option.id)
  {{- end}}
}
{{end}}

function emptyForm(): Create{{.EntityName}}Payload {
  return {
    {{- range .EditableCols}}
    {{.ColumnName}}: {{.DefaultTS}},
    {{- end}}
  }
}

function toForm(item: {{.EntityName}}): Create{{.EntityName}}Payload {
  return {
    {{- range .EditableCols}}
    {{- if eq .InputKind "datetime"}}
    {{.ColumnName}}: item.{{.ColumnName}} ? item.{{.ColumnName}}.slice(0, 16) : '',
    {{- else if eq .InputKind "fk"}}
    {{.ColumnName}}: item.{{.ColumnName}} ?? {{if .IsNullable}}null{{else}}{{if eq .TSType "string"}}''{{else}}0{{end}}{{end}},
    {{- else}}
    {{.ColumnName}}: item.{{.ColumnName}},
    {{- end}}
    {{- end}}
  }
}

function buildPayload(form: Create{{.EntityName}}Payload): Create{{.EntityName}}Payload {
  return {
    ...form,
    {{- range .EditableCols}}
    {{- if eq .InputKind "datetime"}}
    {{.ColumnName}}: form.{{.ColumnName}} ? new Date(form.{{.ColumnName}}).toISOString() : {{if .IsNullable}}null{{else}}''{{end}},
    {{- end}}
    {{- end}}
  }
}

interface {{.EntityName}}FormModalProps {
  item: {{.EntityName}} | null
  onClose: () => void
  onSaved: (message: string) => void
}

export function {{.EntityName}}FormModal({ item, onClose, onSaved }: {{.EntityName}}FormModalProps) {
  const isEdit = Boolean(item)
  const [form, setForm] = useState<Create{{.EntityName}}Payload>(() => (item ? toForm(item) : emptyForm()))
  const [error, setError] = useState<string | null>(null)

  {{- range .OptionFKs}}
  const {{.Prefix}}Options = use{{.Prefix}}Options()
  {{- end}}

  const saveMutation = useMutation({
    mutationFn: () => {
      const payload = buildPayload(form)
      return item ? {{.PackageName}}Api.update(item.id, payload) : {{.PackageName}}Api.create(payload)
    },
    onSuccess: () => onSaved(isEdit ? 'Data {{.SingularTitle}} berhasil diperbarui.' : 'Data {{.SingularTitle}} baru berhasil dibuat.'),
    onError: (err) => setError(extractErrorMessage(err, 'Gagal menyimpan data {{.SingularTitle}}')),
  })

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    saveMutation.mutate()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
      <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
        <div className="mb-5 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
          <div>
            <h2 className="text-lg font-bold text-[var(--text-primary)]">
              {isEdit ? 'Edit {{.ResourceLabel}}' : 'Tambah {{.ResourceLabel}}'}
            </h2>
            <p className="text-xs text-[var(--text-secondary)]">Lengkapi data {{.SingularTitle}} di bawah ini.</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
            <X className="h-5 w-5" />
          </button>
        </div>

        {error && (
          <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          {{- range .EditableCols}}
          <div>
            <label htmlFor="field-{{.ColumnName}}" className="mb-1 block text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              {{.Title}}{{if .Required}} <span className="text-rose-500">*</span>{{end}}
            </label>
            {{- if eq .InputKind "fk"}}
            <select
              id="field-{{.ColumnName}}"
              value={ {{- if eq .TSType "string"}}form.{{.ColumnName}} === null || form.{{.ColumnName}} === undefined || form.{{.ColumnName}} === '' ? '' : String(form.{{.ColumnName}}){{else}}form.{{.ColumnName}} === null || form.{{.ColumnName}} === undefined || form.{{.ColumnName}} === 0 ? '' : String(form.{{.ColumnName}}){{end}} }
              required={ {{- .Required -}} }
              onChange={(e) => {
                const raw = e.target.value
                setForm((prev) => ({
                  ...prev,
                  {{.ColumnName}}: raw === '' ? {{if .IsNullable}}null{{else}}{{if eq .TSType "string"}}''{{else}}0{{end}}{{end}} : {{if eq .BaseGoType "uuid.UUID"}}raw{{else}}Number(raw){{end}},
                }))
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            >
              <option value="">Pilih {{.Title}}...</option>
              { {{- .FK.Prefix -}}Options.data?.map((option) => (
                <option key={option.id} value={option.id}>{format{{.FK.Prefix}}Option(option)}</option>
              ))}
            </select>
            {{- else if eq .InputKind "boolean"}}
            <div className="flex items-center gap-3 rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2.5">
              <FieldToggle
                checked={Boolean(form.{{.ColumnName}})}
                label="{{.Title}}"
                onChange={() => setForm((prev) => ({ ...prev, {{.ColumnName}}: !prev.{{.ColumnName}} }))}
              />
              <span className="text-xs font-medium text-[var(--text-secondary)]">{form.{{.ColumnName}} ? 'Aktif' : 'Nonaktif'}</span>
            </div>
            {{- else if eq .InputKind "number"}}
            <input
              id="field-{{.ColumnName}}"
              type="number"
              step="any"
              required={ {{- .Required -}} }
              value={form.{{.ColumnName}} ?? ''}
              onChange={(e) => {
                const raw = e.target.value
                setForm((prev) => ({
                  ...prev,
                  {{.ColumnName}}: raw === '' ? {{if .IsNullable}}null{{else}}0{{end}} : Number(raw),
                }))
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            />
            {{- else if eq .InputKind "datetime"}}
            <input
              id="field-{{.ColumnName}}"
              type="datetime-local"
              required={ {{- .Required -}} }
              value={form.{{.ColumnName}} ?? ''}
              onChange={(e) => {
                const val = e.target.value
                setForm((prev) => ({
                  ...prev,
                  {{.ColumnName}}: {{if .IsNullable}}val === '' ? null : val{{else}}val{{end}},
                }))
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            />
            {{- else if or (eq .InputKind "textarea") (eq .InputKind "json")}}
            <textarea
              id="field-{{.ColumnName}}"
              rows={3}
              required={ {{- .Required -}} }
              value={form.{{.ColumnName}} === null || form.{{.ColumnName}} === undefined ? '' : String(form.{{.ColumnName}})}
              onChange={(e) => {
                const val = e.target.value
                setForm((prev) => ({
                  ...prev,
                  {{.ColumnName}}: {{if .IsNullable}}val === '' ? null : val{{else}}val{{end}},
                }))
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            />
            {{- else}}
            <input
              id="field-{{.ColumnName}}"
              type="text"
              required={ {{- .Required -}} }
              {{- if .MaxLength}}
              maxLength={ {{- .MaxLength -}} }
              {{- end}}
              value={form.{{.ColumnName}} ?? ''}
              onChange={(e) => {
                const val = e.target.value
                setForm((prev) => ({
                  ...prev,
                  {{.ColumnName}}: {{if .IsNullable}}val === '' ? null : val{{else}}val{{end}},
                }))
              }}
              className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
            />
            {{- end}}
          </div>
          {{- end}}

          <div className="flex justify-end gap-2.5 border-t border-[var(--border-card)] pt-4">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={saveMutation.isPending}
              className="rounded-xl bg-[var(--primary)] px-5 py-2 text-xs font-semibold text-white hover:bg-[var(--primary-hover)] disabled:opacity-60"
            >
              {saveMutation.isPending ? 'Menyimpan...' : 'Simpan Data'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}
`

const listPageTemplate = `// Code generated by backend/gen for {{.Schema}}.{{.Table}}. DO NOT EDIT.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, Pencil, Plus, Search, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { {{if .OptionFKs}}apiClient, {{end}}extractErrorMessage{{if .OptionFKs}}, type ApiEnvelope{{end}} } from '../../../api/client'
import { PermissionGuard } from '../../../components/PermissionGuard'
import { {{.PackageName}}Api } from './api'
import { {{.EntityName}}FormModal } from './FormModal'
import type { List{{.EntityName}}Filter, {{.EntityName}} } from './types'
{{- if .OptionFKs}}

interface ReferenceOption {
  id: number | string
  code?: string | null
  name?: string | null
  full_name?: string | null
  title?: string | null
  [key: string]: unknown
}
{{- end}}

{{range .OptionFKs}}
function use{{.Prefix}}Options() {
  return useQuery({
    queryKey: ['reference-options', '/{{.RefSchema}}/{{.RefRoute}}'],
    queryFn: async () => {
      const res = await apiClient.get<ApiEnvelope<ReferenceOption[] | { items?: ReferenceOption[] }>>('/{{.RefSchema}}/{{.RefRoute}}', { params: { limit: 100 } })
      const payload = res.data.data
      if (Array.isArray(payload)) return payload
      return payload?.items ?? []
    },
    staleTime: 60_000,
  })
}

function format{{.Prefix}}Option(option: ReferenceOption): string {
  {{- if .HasCode}}
  const code = option.{{.CodeField.RefColumn}}
  {{- end}}
  {{- if .HasName}}
  const label = option.{{.NameField.RefColumn}}
  {{- end}}
  {{- if and .HasCode .HasName}}
  const parts = [code ? '[' + String(code) + ']' : '', label ? String(label) : ''].filter(Boolean)
  return parts.length > 0 ? parts.join(' ') : '#' + String(option.id)
  {{- else if .HasCode}}
  return code ? '[' + String(code) + ']' : '#' + String(option.id)
  {{- else if .HasName}}
  return label ? String(label) : '#' + String(option.id)
  {{- else}}
  return '#' + String(option.id)
  {{- end}}
}
{{end}}

export function {{.EntityName}}ListPage() {
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<{{.EntityName}} | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<{{.EntityName}} | null>(null)
  const [banner, setBanner] = useState<{ type: 'success' | 'error'; text: string } | null>(null)
  {{- range .FilterCols}}
  {{- if eq .BaseGoType "bool"}}
  const [filter{{.GoName}}, setFilter{{.GoName}}] = useState<'true' | 'false' | ''>('')
  {{- else if eq .BaseGoType "uuid.UUID"}}
  const [filter{{.GoName}}, setFilter{{.GoName}}] = useState<string>('')
  {{- else}}
  const [filter{{.GoName}}, setFilter{{.GoName}}] = useState<number | ''>('')
  {{- end}}
  {{- end}}

  {{- range .OptionFKs}}
  const {{.Prefix}}Options = use{{.Prefix}}Options()
  {{- end}}

  const filterParams: List{{.EntityName}}Filter = {
    search,
    page,
    limit: 10,
    {{- range .FilterCols}}
    {{- if eq .BaseGoType "bool"}}
    {{.ColumnName}}: filter{{.GoName}} === '' ? '' : filter{{.GoName}} === 'true',
    {{- else}}
    {{.ColumnName}}: filter{{.GoName}},
    {{- end}}
    {{- end}}
  }

  const listQuery = useQuery({
    queryKey: ['{{.Schema}}-{{.Table}}', search, page{{range .FilterCols}}, filter{{.GoName}}{{end}}],
    queryFn: () => {{.PackageName}}Api.list(filterParams),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: {{if eq .PKGoType "uuid.UUID"}}string{{else}}number{{end}}) => {{.PackageName}}Api.delete(id),
    onSuccess: () => {
      setDeleteTarget(null)
      setBanner({ type: 'success', text: 'Data {{.SingularTitle}} berhasil dihapus.' })
      void queryClient.invalidateQueries({ queryKey: ['{{.Schema}}-{{.Table}}'] })
    },
    onError: (err) => {
      setDeleteTarget(null)
      setBanner({ type: 'error', text: extractErrorMessage(err, 'Gagal menghapus data {{.SingularTitle}}') })
    },
  })

  const meta = listQuery.data?.meta
  const items = listQuery.data?.data ?? []

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-[var(--text-primary)]">{{.ResourceLabel}}</h1>
          <p className="text-sm text-[var(--text-secondary)]">Kelola data master {{.SingularTitle}} lengkap dengan relasi antar entitas.</p>
        </div>

        <PermissionGuard permission="{{.PermPrefix}}:create">
          <button
            type="button"
            onClick={() => {
              setEditing(null)
              setModalOpen(true)
            }}
            className="inline-flex items-center gap-2 self-start rounded-xl bg-[var(--primary)] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-[var(--primary-hover)]"
          >
            <Plus className="h-4 w-4" />
            <span>Tambah {{.ResourceLabel}}</span>
          </button>
        </PermissionGuard>
      </div>

      {banner && (
        <div className={'flex items-center justify-between rounded-xl border px-4 py-3 text-sm ' + (banner.type === 'success' ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400' : 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400')}>
          <span>{banner.text}</span>
          <button type="button" onClick={() => setBanner(null)} className="ml-4 opacity-70 hover:opacity-100">
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      <div className="flex flex-col gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 lg:flex-row lg:items-center lg:justify-between">
        <div className="relative flex-1 lg:max-w-sm">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
          <input
            type="text"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value)
              setPage(1)
            }}
            placeholder="Cari data {{.SingularTitle}}..."
            className="w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] py-2 pl-10 pr-4 text-sm text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {{- range .FilterCols}}
          {{- if eq .BaseGoType "bool"}}
          <select
            aria-label="Filter {{.Title}}"
            value={filter{{.GoName}}}
            onChange={(e) => {
              setFilter{{.GoName}}(e.target.value as 'true' | 'false' | '')
              setPage(1)
            }}
            className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
          >
            <option value="">{{.Title}}: Semua</option>
            <option value="true">Aktif</option>
            <option value="false">Nonaktif</option>
          </select>
          {{- else}}
          <select
            aria-label="Filter {{.Title}}"
            value={filter{{.GoName}}}
            onChange={(e) => {
              setFilter{{.GoName}}(e.target.value ? {{if eq .BaseGoType "uuid.UUID"}}e.target.value{{else}}Number(e.target.value){{end}} : '')
              setPage(1)
            }}
            className="rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3 py-2 text-xs font-semibold text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none"
          >
            <option value="">{{.Title}}: Semua</option>
            { {{- .FK.Prefix -}}Options.data?.map((option) => (
              <option key={option.id} value={option.id}>{format{{.FK.Prefix}}Option(option)}</option>
            ))}
          </select>
          {{- end}}
          {{- end}}
        </div>
      </div>

      <div className="overflow-hidden rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-[var(--border-card)] bg-[var(--bg-muted)]/60 text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                {{- range .Columns}}
                {{- if not .IsAuditCol}}
                <th className="px-5 py-3.5">{{.Title}}</th>
                {{- end}}
                {{- end}}
                <th className="px-5 py-3.5 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-card)]">
              {listQuery.isLoading && (
                <tr>
                  <td colSpan={99} className="px-5 py-8 text-center text-[var(--text-secondary)]">Memuat data {{.SingularTitle}}...</td>
                </tr>
              )}
              {!listQuery.isLoading && items.length === 0 && (
                <tr>
                  <td colSpan={99} className="px-5 py-8 text-center text-[var(--text-secondary)]">Belum ada data {{.SingularTitle}} yang sesuai filter.</td>
                </tr>
              )}
              {items.map((item) => (
                <tr key={item.id} className="transition hover:bg-[var(--bg-muted)]/40">
                  {{- range .Columns}}
                  {{- if not .IsAuditCol}}
                  <td className="px-5 py-4 align-top">
                    {{- if eq .InputKind "fk"}}
                    { {{- if eq .TSType "string"}}item.{{.ColumnName}} === null || item.{{.ColumnName}} === undefined || item.{{.ColumnName}} === ''{{else}}item.{{.ColumnName}} === null || item.{{.ColumnName}} === undefined || item.{{.ColumnName}} === 0{{end}} ? (
                      <span className="text-xs text-[var(--text-secondary)]">-</span>
                    ) : (
                      {{- if .FK.HasName}}
                      <span className="inline-flex flex-wrap items-center gap-1.5">
                        {{- if .FK.HasCode}}
                        {item.{{.FK.CodeField.ColumnName}} && (
                          <span className="rounded-md bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-bold text-[var(--primary-soft-text)]">
                            {item.{{.FK.CodeField.ColumnName}}}
                          </span>
                        )}
                        {{- end}}
                        <span className="text-sm font-medium text-[var(--text-primary)]">
                          {item.{{.FK.NameField.ColumnName}} || '#' + String(item.{{.ColumnName}})}
                        </span>
                      </span>
                      {{- else if .FK.HasCode}}
                      <span className="inline-flex flex-wrap items-center gap-1.5">
                        {item.{{.FK.CodeField.ColumnName}} ? (
                          <span className="rounded-md bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-bold text-[var(--primary-soft-text)]">
                            {item.{{.FK.CodeField.ColumnName}}}
                          </span>
                        ) : (
                          <span className="font-mono text-xs text-[var(--text-secondary)]">{'#' + String(item.{{.ColumnName}})}</span>
                        )}
                      </span>
                      {{- else}}
                      <span className="font-mono text-xs text-[var(--text-secondary)]">{'#' + String(item.{{.ColumnName}})}</span>
                      {{- end}}
                    )}
                    {{- else if eq .InputKind "boolean"}}
                    {item.{{.ColumnName}} ? (
                      <span className="inline-flex rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">Aktif</span>
                    ) : (
                      <span className="inline-flex rounded-full bg-slate-500/15 px-2.5 py-0.5 text-xs font-semibold text-slate-600 dark:text-slate-300">Nonaktif</span>
                    )}
                    {{- else if eq .InputKind "datetime"}}
                    <span className="text-xs text-[var(--text-secondary)]">{item.{{.ColumnName}} ? new Date(String(item.{{.ColumnName}})).toLocaleString('id-ID') : '-'}</span>
                    {{- else if eq .InputKind "number"}}
                    <span className="font-mono text-xs text-[var(--text-primary)]">{item.{{.ColumnName}} !== null && item.{{.ColumnName}} !== undefined ? String(item.{{.ColumnName}}) : '-'}</span>
                    {{- else}}
                    <span className="line-clamp-2 max-w-[28ch] text-sm text-[var(--text-primary)]" title={item.{{.ColumnName}} ? String(item.{{.ColumnName}}) : ''}>{item.{{.ColumnName}} ? String(item.{{.ColumnName}}) : '-'}</span>
                    {{- end}}
                  </td>
                  {{- end}}
                  {{- end}}
                  <td className="px-5 py-4 align-top">
                    <div className="flex items-center justify-end gap-2">
                      <PermissionGuard permission="{{.PermPrefix}}:update">
                        <button
                          type="button"
                          onClick={() => {
                            setEditing(item)
                            setModalOpen(true)
                          }}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-[var(--text-primary)] transition hover:border-[var(--primary)] hover:text-[var(--primary)]"
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          <span>Edit</span>
                        </button>
                      </PermissionGuard>
                      <PermissionGuard permission="{{.PermPrefix}}:delete">
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(item)}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 text-xs font-semibold text-rose-600 transition hover:bg-rose-500/10 dark:text-rose-400"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          <span>Hapus</span>
                        </button>
                      </PermissionGuard>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {meta && (
          <div className="flex items-center justify-between border-t border-[var(--border-card)] px-5 py-3 text-xs text-[var(--text-secondary)]">
            <span>
              Halaman <strong>{meta.page}</strong> dari <strong>{Math.max(1, meta.total_pages)}</strong> ({meta.total_items} data)
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 font-semibold hover:bg-[var(--bg-muted)] disabled:opacity-40"
              >
                <ChevronLeft className="h-3.5 w-3.5" /> Prev
              </button>
              <button
                type="button"
                disabled={page >= Math.max(1, meta.total_pages)}
                onClick={() => setPage((p) => p + 1)}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-card)] px-2.5 py-1.5 font-semibold hover:bg-[var(--bg-muted)] disabled:opacity-40"
              >
                Next <ChevronRight className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}
      </div>

      {modalOpen && (
        <{{.EntityName}}FormModal
          key={editing?.id ?? 'new'}
          item={editing}
          onClose={() => setModalOpen(false)}
          onSaved={(message) => {
            setModalOpen(false)
            setBanner({ type: 'success', text: message })
            void queryClient.invalidateQueries({ queryKey: ['{{.Schema}}-{{.Table}}'] })
          }}
        />
      )}

      {deleteTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
          <div className="w-full max-w-md rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
            <h2 className="text-lg font-bold text-[var(--text-primary)]">Hapus {{.ResourceLabel}}?</h2>
            <p className="mt-2 text-sm text-[var(--text-secondary)]">
              Data {{.SingularTitle}} yang dihapus tidak dapat ditampilkan kembali pada daftar aktif.
            </p>
            <div className="mt-5 flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="rounded-xl border border-[var(--border-card)] px-4 py-2 text-xs font-semibold text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={deleteMutation.isPending}
                onClick={() => deleteMutation.mutate(deleteTarget.id)}
                className="rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white hover:bg-rose-700 disabled:opacity-60"
              >
                {deleteMutation.isPending ? 'Menghapus...' : 'Ya, Hapus'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
`

// -----------------------------------------------------------------------------
// Documentation template
// -----------------------------------------------------------------------------

const docsTemplate = `# {{.ResourceLabel}} — Modul ` + "`{{.Schema}}.{{.Table}}`" + `

> Dokumentasi ini di-generate otomatis oleh ` + "`backend/gen`" + `. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | ` + "`{{.Schema}}`" + ` |
| Tabel | ` + "`{{.Table}}`" + ` |
| Route prefix | ` + "`/api/v1/{{.Schema}}/{{.RouteSegment}}`" + ` |
| Soft delete | {{if .HasDeletedAt}}Ya, kolom ` + "`deleted_at`" + ` diisi saat DELETE{{else}}Tidak (hard delete){{end}} |
| Permission create | ` + "`{{.PermPrefix}}:create`" + ` |
| Permission read | ` + "`{{.PermPrefix}}:read`" + ` |
| Permission update | ` + "`{{.PermPrefix}}:update`" + ` |
| Permission delete | ` + "`{{.PermPrefix}}:delete`" + ` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
{{- range .Columns}}
| ` + "`{{.ColumnName}}`" + ` | ` + "`{{.DataType}}`" + ` | {{if .IsNullable}}Ya{{else}}Tidak{{end}} | {{if .IsPrimaryKey}}Ya{{else}}-{{end}} | {{if .FK}}{{.FK.RefSchema}}.{{.FK.RefTable}} ({{.FK.ColumnName}}){{else}}-{{end}} |
{{- end}}

## Diagram Relasi Entitas

{{.Fence}}mermaid
erDiagram
    {{.Table}} {
{{- range .Columns}}
        {{.UDTName}} {{.ColumnName}}{{if .IsPrimaryKey}} PK{{else if .FK}} FK{{end}}
{{- end}}
    }
{{- range .FKs}}
    {{.RefTable}} ||--o{ {{$.Table}} : "{{.ColumnName}}"
{{- end}}
{{.Fence}}

## Diagram Alur Request & Keamanan

{{.Fence}}mermaid
sequenceDiagram
    autonumber
    participant UI as React UI ({{.ResourceLabel}})
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as {{.EntityName}} Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /{{.Schema}}/{{.RouteSegment}}
    AX->>RL: GET /api/v1/{{.Schema}}/{{.RouteSegment}}?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission {{.PermPrefix}}:read sesuai outlet
    alt Tidak memiliki permission
        RB-->>UI: 403 Forbidden (envelope error)
    else Permission valid
        RB->>HA: Teruskan request
        HA->>DB: SELECT ... LEFT JOIN tabel induk (auto-JOIN label)
        DB-->>HA: Rows + count
        HA-->>AX: 200 JSONWithMeta(data, PaginationMeta)
        AX-->>UI: Render tabel & badge relasi
    end
{{.Fence}}

## Kontrak API REST

### 1. ` + "`GET /api/v1/{{.Schema}}/{{.RouteSegment}}`" + `

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| ` + "`search`" + ` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| ` + "`page`" + ` | integer | Tidak | Halaman data, default ` + "`1`" + `. |
| ` + "`limit`" + ` | integer | Tidak | Jumlah baris per halaman, default ` + "`20`" + `, maksimum ` + "`100`" + `. |
| ` + "`sort_by`" + ` | string | Tidak | Whitelist kolom: {{range $i, $c := .Columns}}{{if $i}}, {{end}}` + "`{{$c.ColumnName}}`" + `{{end}}. |
| ` + "`sort_order`" + ` | string | Tidak | ` + "`asc`" + ` atau ` + "`desc`" + `. |
{{- range .FilterCols}}
| ` + "`{{.ColumnName}}`" + ` | {{if eq .BaseGoType "bool"}}boolean{{else if eq .BaseGoType "uuid.UUID"}}string{{else}}integer{{end}} | Tidak | Filter presisi kolom {{.ColumnName}}. |
{{- end}}

**Contoh request**

{{.Fence}}http
GET /api/v1/{{.Schema}}/{{.RouteSegment}}?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
{{.Fence}}

**Response 200 OK**

{{.Fence}}json
{
  "success": true,
  "message": "daftar {{.SingularTitle}}",
  "data": [
    {
{{- range $i, $c := .Columns}}
      "{{$c.ColumnName}}": {{$c.SampleJSON}}{{if lt $i (sub (len $.Columns) 1)}},{{end}}
{{- end}}
    }
  ],
  "meta": {
    "page": 1,
    "limit": 10,
    "total_items": 1,
    "total_pages": 1
  }
}
{{.Fence}}

### 2. ` + "`POST /api/v1/{{.Schema}}/{{.RouteSegment}}`" + `

Membuat data baru. Memerlukan permission ` + "`{{.PermPrefix}}:create`" + `.

**Contoh payload**

{{.Fence}}json
{
{{- range $i, $c := .EditableCols}}
  "{{$c.ColumnName}}": {{$c.SampleJSON}}{{if lt $i (sub (len $.EditableCols) 1)}},{{end}}
{{- end}}
}
{{.Fence}}

**Response 201 Created**

{{.Fence}}json
{
  "success": true,
  "message": "{{.SingularTitle}} berhasil dibuat",
  "data": {
{{- range $i, $c := .Columns}}
    "{{$c.ColumnName}}": {{$c.SampleJSON}}{{if lt $i (sub (len $.Columns) 1)}},{{end}}
{{- end}}
  }
}
{{.Fence}}

### 3. ` + "`GET /api/v1/{{.Schema}}/{{.RouteSegment}}/:id`" + `

Mengambil detail satu data berdasarkan primary key ` + "`{{.PKColumn}}`" + `.

**Response 200 OK**

{{.Fence}}json
{
  "success": true,
  "message": "detail {{.SingularTitle}}",
  "data": {
{{- range $i, $c := .Columns}}
    "{{$c.ColumnName}}": {{$c.SampleJSON}}{{if lt $i (sub (len $.Columns) 1)}},{{end}}
{{- end}}
  }
}
{{.Fence}}

### 4. ` + "`PUT /api/v1/{{.Schema}}/{{.RouteSegment}}/:id`" + `

Memperbarui seluruh field yang dapat diubah. Memerlukan permission ` + "`{{.PermPrefix}}:update`" + `.

**Contoh payload**

{{.Fence}}json
{
{{- range $i, $c := .EditableCols}}
  "{{$c.ColumnName}}": {{$c.SampleJSON}}{{if lt $i (sub (len $.EditableCols) 1)}},{{end}}
{{- end}}
}
{{.Fence}}

**Response 200 OK** — mengembalikan envelope ` + "`success: true`" + ` dengan data terbaru.

### 5. ` + "`DELETE /api/v1/{{.Schema}}/{{.RouteSegment}}/:id`" + `

{{if .HasDeletedAt}}Melakukan soft delete dengan mengisi ` + "`deleted_at = NOW()`" + `. Data tidak lagi muncul pada list/get.{{else}}Menghapus data secara permanen.{{end}} Memerlukan permission ` + "`{{.PermPrefix}}:delete`" + `.

**Response 200 OK**

{{.Fence}}json
{
  "success": true,
  "message": "{{.SingularTitle}} berhasil dihapus"
}
{{.Fence}}

## Matriks Status HTTP

| Status | Kondisi |
| --- | --- |
| ` + "`200 OK`" + ` | Request list, detail, update, atau delete berhasil. |
| ` + "`201 Created`" + ` | Data baru berhasil dibuat. |
| ` + "`400 Bad Request`" + ` | Payload/query tidak valid atau gagal validasi ` + "`go-playground/validator`" + `. |
| ` + "`401 Unauthorized`" + ` | Bearer token tidak ada, kedaluwarsa, atau sesi sudah dicabut. |
| ` + "`403 Forbidden`" + ` | Token valid tetapi user tidak memiliki permission RBAC pada cabang aktif. |
| ` + "`404 Not Found`" + ` | Data dengan ID tersebut tidak ditemukan (atau sudah di-soft-delete). |
| ` + "`409 Conflict`" + ` | Pelanggaran unique constraint (kode/SKU duplikat). |
| ` + "`429 Too Many Requests`" + ` | Rate limiter global/auth menolak request. |
| ` + "`500 Internal Server Error`" + ` | Kesalahan tak terduga pada server/database. |
`
