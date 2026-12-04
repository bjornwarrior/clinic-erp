// Command gen-clean menghapus seluruh artefak hasil backend/gen untuk tabel tertentu
// (modul Go, modul React, dokumentasi Markdown), memperbarui ulang registry/routes/nav,
// mencatat file SQL rollback migration, serta opsional mengeksekusinya ke PostgreSQL.
//
// Usage (jalankan dari folder backend/):
//
//	go run ./gen-clean -schema=master -table=tax_rates -exec-db
//	go run ./gen-clean -schema=master -table=bundle_items,catalog_prices -dry-run
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

type TargetMeta struct {
	Schema       string
	Table        string
	Singular     string
	PackageName  string
	PermResource string
	EntityName   string
	RouteSegment string
}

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

func main() {
	schema := flag.String("schema", "master", "Nama schema PostgreSQL (contoh: master)")
	table := flag.String("table", "", "Nama tabel PostgreSQL (bisa dipisah koma, contoh: product_brands,units)")
	pkgOverride := flag.String("pkg", "", "Override nama package Go jika saat generate memakai -pkg")
	resOverride := flag.String("resource", "", "Override nama resource permission jika saat generate memakai -resource")
	backendDir := flag.String("backend", ".", "Path root folder backend")
	frontendRoot := flag.String("frontend-src", "../frontend/src", "Path folder src frontend")
	docsRoot := flag.String("docs", "../docs", "Path folder docs")
	migrationDir := flag.String("migrations", "./migrations", "Folder output file SQL rollback migration")
	execDB := flag.Bool("exec-db", false, "Eksekusi langsung kode SQL rollback ke PostgreSQL menggunakan DATABASE_URL")
	dryRun := flag.Bool("dry-run", false, "Simulasi tanpa menghapus file, menulis migrasi, atau eksekusi DB")
	flag.Parse()

	if strings.TrimSpace(*table) == "" {
		fmt.Println("Error: flag -table wajib diisi. Contoh: go run ./gen-clean -schema=master -table=tax_rates -exec-db")
		os.Exit(1)
	}

	var dsn string
	if *execDB {
		_ = godotenv.Load(filepath.Join(*backendDir, ".env"), filepath.Join(*backendDir, "..", ".env"))
		dsn = os.Getenv("DATABASE_URL")
		if dsn == "" {
			fmt.Println("Error: DATABASE_URL tidak ditemukan di environment maupun file .env")
			os.Exit(1)
		}
		if strings.Contains(dsn, "@postgres:") {
			dsn = strings.Replace(dsn, "@postgres:", "@localhost:", 1)
		}
	}

	modPath, err := readGoModulePath(filepath.Join(*backendDir, "go.mod"))
	if err != nil {
		fmt.Printf("Error membaca go.mod (pastikan perintah dijalankan dari folder backend/): %v\n", err)
		os.Exit(1)
	}

	cleanSchema := strings.TrimSpace(*schema)
	excludedPkgs := make(map[string]bool)

	for _, rawTbl := range strings.Split(*table, ",") {
		tbl := strings.TrimSpace(rawTbl)
		if tbl == "" {
			continue
		}

		meta := buildTargetMeta(cleanSchema, tbl, *pkgOverride, *resOverride)
		excludedPkgs[meta.PackageName] = true

		fmt.Printf("\n====================================================\n")
		fmt.Printf("ROLLBACK GENERATOR: %s.%s (pkg: %s | Entity: %s)\n", meta.Schema, meta.Table, meta.PackageName, meta.EntityName)
		if *dryRun {
			fmt.Println("[MODE DRY-RUN: Simulasi tanpa mengubah file atau database]")
		}
		fmt.Printf("====================================================\n")

		// 1. Hapus folder modul Backend: internal/modules/<schema>/<package>
		backendModDir := filepath.Join(*backendDir, "internal", "modules", meta.Schema, meta.PackageName)
		removeDirIfExists(backendModDir, *dryRun)

		// 2. Hapus folder modul Frontend: ../frontend/src/modules/<schema>/<package>
		frontendModDir := filepath.Join(*frontendRoot, "modules", meta.Schema, meta.PackageName)
		removeDirIfExists(frontendModDir, *dryRun)

		// 3. Hapus dokumentasi API: ../docs/<schema>/<table>.md
		docFile := filepath.Join(*docsRoot, meta.Schema, meta.Table+".md")
		removeFileIfExists(docFile, *dryRun)

		// 4. Catat file SQL Rollback Migration (+ eksekusi DB jika -exec-db aktif)
		sqlContent := writeRollbackMigration(*migrationDir, meta, *dryRun)
		if *execDB {
			if *dryRun {
				fmt.Printf("  [DRY-RUN DB]   Eksekusi SQL rollback %s.%s dilewati\n", meta.Schema, meta.Table)
			} else if err := executeRollbackSQL(dsn, sqlContent); err != nil {
				fmt.Printf("  [ERROR DB]     Gagal eksekusi rollback %s.%s: %v\n", meta.Schema, meta.Table, err)
				os.Exit(1)
			} else {
				fmt.Printf("  [EXECUTED DB]  Tabel %s.%s & permission terkait berhasil dihapus dari PostgreSQL\n", meta.Schema, meta.Table)
			}
		}
	}

	fmt.Printf("\n[SYNC] Memperbarui registry backend & routing/nav frontend...\n")
	if err := rebuildBackendRegistry(*backendDir, modPath, cleanSchema, excludedPkgs, *dryRun); err != nil {
		fmt.Printf("Error memperbarui backend registry: %v\n", err)
		os.Exit(1)
	}
	if err := rebuildFrontendRouting(*frontendRoot, cleanSchema, excludedPkgs, *dryRun); err != nil {
		fmt.Printf("Error memperbarui frontend routing/nav: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nSelesai! Jalankan `go build ./...` di backend dan `npm run lint && npm run build` di frontend untuk verifikasi.")
}

func executeRollbackSQL(dsn, sqlContent string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("koneksi PostgreSQL gagal: %w", err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, sqlContent); err != nil {
		return fmt.Errorf("eksekusi query rollback gagal: %w", err)
	}

	return tx.Commit(ctx)
}

func buildTargetMeta(schema, table, pkgOverride, resOverride string) TargetMeta {
	singular := singularize(table)
	pkg := strings.ReplaceAll(singular, "_", "")
	if strings.TrimSpace(pkgOverride) != "" {
		pkg = strings.ToLower(strings.TrimSpace(pkgOverride))
	}

	permRes := singular
	if strings.TrimSpace(resOverride) != "" {
		permRes = strings.ToLower(strings.TrimSpace(resOverride))
	}

	return TargetMeta{
		Schema:       schema,
		Table:        table,
		Singular:     singular,
		PackageName:  pkg,
		PermResource: permRes,
		EntityName:   toPascalCase(singular),
		RouteSegment: strings.ReplaceAll(table, "_", "-"),
	}
}

// =============================================================================
// 1. REBUILD BACKEND REGISTRY (internal/modules/<schema>/generated_registry.go)
// =============================================================================

func rebuildBackendRegistry(backendDir, modPath, schema string, excludedPkgs map[string]bool, dryRun bool) error {
	schemaModRoot := filepath.Join(backendDir, "internal", "modules", schema)
	registryPath := filepath.Join(schemaModRoot, "generated_registry.go")

	metas, err := scanModuleMeta(schemaModRoot, excludedPkgs)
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

	raw := fmt.Sprintf(`// Code generated by backend/gen. DO NOT EDIT.
package %s

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"%s/internal/modules/iam"
%s)

// RegisterGeneratedRoutes mounts every generated master-data module under /api/v1.
func RegisterGeneratedRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware) {
%s}

// GeneratedResources exposes generated permission metadata so IAM can merge it
// into PermissionRegistry during startup (Filament Shield matrix).
func GeneratedResources() []iam.ResourceDef {
	return []iam.ResourceDef{
%s	}
}

func init() {
	iam.RegisterGeneratedResources(GeneratedResources())
}
`, schema, modPath, imports.String(), routeCalls.String(), resourceCalls.String())

	formatted, err := format.Source([]byte(raw))
	if err != nil {
		return fmt.Errorf("gofmt gagal pada %s: %w", registryPath, err)
	}

	fmt.Printf("  [UPDATED] %s (tersisa %d modul)\n", registryPath, len(metas))
	if dryRun {
		return nil
	}
	if err := os.MkdirAll(schemaModRoot, 0o755); err != nil {
		return err
	}
	return os.WriteFile(registryPath, formatted, 0o644)
}

// =============================================================================
// 2. REBUILD FRONTEND ROUTES & NAV (generatedRoutes.tsx & generatedNav.ts)
// =============================================================================

func rebuildFrontendRouting(frontendRoot, schema string, excludedPkgs map[string]bool, dryRun bool) error {
	metas, err := scanModuleMeta(filepath.Join(frontendRoot, "modules", schema), excludedPkgs)
	if err != nil {
		return err
	}

	routesDir := filepath.Join(frontendRoot, "routes")
	routesPath := filepath.Join(routesDir, "generatedRoutes.tsx")
	navPath := filepath.Join(routesDir, "generatedNav.ts")

	var routeImports strings.Builder
	var routeEntries strings.Builder
	for _, m := range metas {
		fmt.Fprintf(&routeImports, "import { %sListPage } from '../modules/%s/%s/ListPage'\n", m.Entity, m.Schema, m.Package)
		fmt.Fprintf(&routeEntries, "  {\n    path: '/%s/%s',\n    permission: '%s',\n    element: <%sListPage />,\n  },\n", m.Schema, m.Route, m.Permission, m.Entity)
	}

	routesContent := fmt.Sprintf(`// Code generated by backend/gen. DO NOT EDIT.
import type { ReactNode } from 'react'
%s
export interface GeneratedRouteDef {
  path: string
  permission: string
  element: ReactNode
}

export const generatedRoutes: GeneratedRouteDef[] = [
%s]
`, routeImports.String(), routeEntries.String())

	iconSet := make(map[string]bool)
	var navEntries strings.Builder
	for _, m := range metas {
		icon := m.Icon
		if icon == "" {
			icon = "Boxes"
		}
		iconSet[icon] = true
		group := m.NavGroup
		if group == "" {
			group = "Master Data"
		}
		fmt.Fprintf(&navEntries, "  {\n    to: '/%s/%s',\n    label: %q,\n    permission: '%s',\n    icon: %s,\n    group: %q,\n  },\n", m.Schema, m.Route, m.Label, m.Permission, icon, group)
	}

	icons := make([]string, 0, len(iconSet))
	for icon := range iconSet {
		icons = append(icons, icon)
	}
	sort.Strings(icons)

	iconImportLine := "import type { LucideIcon } from 'lucide-react'"
	if len(icons) > 0 {
		iconImportLine = fmt.Sprintf("import { %s } from 'lucide-react'\nimport type { LucideIcon } from 'lucide-react'", strings.Join(icons, ", "))
	}

	navContent := fmt.Sprintf(`// Code generated by backend/gen. DO NOT EDIT.
%s

export interface GeneratedNavItem {
  to: string
  label: string
  permission: string
  icon: LucideIcon
  group: string
}

export const generatedMasterNav: GeneratedNavItem[] = [
%s]
`, iconImportLine, navEntries.String())

	fmt.Printf("  [UPDATED] %s (tersisa %d route)\n", routesPath, len(metas))
	fmt.Printf("  [UPDATED] %s (tersisa %d item navigasi)\n", navPath, len(metas))

	if dryRun {
		return nil
	}
	if err := os.MkdirAll(routesDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(routesPath, []byte(routesContent), 0o644); err != nil {
		return err
	}
	return os.WriteFile(navPath, []byte(navContent), 0o644)
}

func scanModuleMeta(root string, excludedPkgs map[string]bool) ([]moduleMeta, error) {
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
		dirName := entry.Name()
		if excludedPkgs[dirName] {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, dirName, "meta.json"))
		if err != nil {
			continue
		}
		var meta moduleMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			continue
		}
		if meta.Package == "" {
			meta.Package = dirName
		}
		if excludedPkgs[meta.Package] {
			continue
		}
		metas = append(metas, meta)
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].Table < metas[j].Table })
	return metas, nil
}

// =============================================================================
// 3. PENCATATAN & PEMBUATAN KODE MIGRASI ROLLBACK (SQL)
// =============================================================================

func writeRollbackMigration(migrationDir string, m TargetMeta, dryRun bool) string {
	timestamp := time.Now().Format("20060102150405")
	fileName := fmt.Sprintf("%s_rollback_%s_%s.sql", timestamp, m.Schema, m.Table)
	fullPath := filepath.Join(migrationDir, fileName)

	sqlContent := fmt.Sprintf(`-- =============================================================================
-- ROLLBACK MIGRATION: %s.%s
-- Generated at : %s
-- Purpose      : Menghapus tabel, trigger/fungsi audit terkait, serta membersihkan
--                registrasi permission IAM bawaan hasil backend/gen.
-- =============================================================================

-- +goose Up
-- +goose StatementBegin

-- 1. Hapus Trigger & Fungsi Audit Trail (jika ada)
DROP TRIGGER IF EXISTS trg_%s_history ON %s.%s;
DROP FUNCTION IF EXISTS %s.fn_log_%s_change() CASCADE;

-- 2. Hapus Tabel Utama beserta relasi dependent (CASCADE)
DROP TABLE IF EXISTS %s.%s CASCADE;

-- 3. Bersihkan Permission IAM di database (jika tabel iam.permissions tersedia)
DO $$
BEGIN
    IF to_regclass('iam.role_permissions') IS NOT NULL AND to_regclass('iam.permissions') IS NOT NULL THEN
        DELETE FROM iam.role_permissions
        WHERE permission_id IN (
            SELECT id FROM iam.permissions
            WHERE code LIKE '%s:%s:%%'
        );
    END IF;

    IF to_regclass('iam.permissions') IS NOT NULL THEN
        DELETE FROM iam.permissions
        WHERE code LIKE '%s:%s:%%';
    END IF;
END $$;

-- +goose StatementEnd
`,
		m.Schema, m.Table,
		time.Now().Format(time.RFC3339),
		m.Table, m.Schema, m.Table,
		m.Schema, m.Singular,
		m.Schema, m.Table,
		m.Schema, m.PermResource,
		m.Schema, m.PermResource,
	)

	fmt.Printf("  [MIGRATION]    %s\n", fullPath)
	if dryRun {
		return sqlContent
	}

	_ = os.MkdirAll(migrationDir, 0o755)
	if err := os.WriteFile(fullPath, []byte(sqlContent), 0o644); err != nil {
		fmt.Printf("  [ERROR] Gagal menulis file migrasi: %v\n", err)
		return sqlContent
	}

	logPath := filepath.Join(migrationDir, "rollback_history.log")
	entry := fmt.Sprintf("[%s] ROLLBACK %s.%s (pkg=%s) -> %s\n",
		time.Now().Format("2006-01-02 15:04:05"), m.Schema, m.Table, m.PackageName, fileName)
	if f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(entry)
		_ = f.Close()
	}

	return sqlContent
}

// =============================================================================
// HELPER FILESYSTEM & PENAMAAN (SINKRON 100% DENGAN backend/gen/main.go)
// =============================================================================

func removeDirIfExists(path string, dryRun bool) {
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		fmt.Printf("  [DELETED DIR]  %s\n", path)
		if !dryRun {
			_ = os.RemoveAll(path)
		}
	}
}

func removeFileIfExists(path string, dryRun bool) {
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		fmt.Printf("  [DELETED FILE] %s\n", path)
		if !dryRun {
			_ = os.Remove(path)
		}
	}
}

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