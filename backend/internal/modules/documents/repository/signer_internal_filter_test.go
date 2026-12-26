package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
)

func TestSearchSignersAndUserLookupsExcludeExternalAccounts(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEST_DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("DATABASE_URL belum di-set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	var companyID, outletID int
	if err := tx.QueryRow(ctx, `SELECT company_id, id FROM master.outlets WHERE is_active = TRUE ORDER BY id LIMIT 1`).Scan(&companyID, &outletID); err != nil {
		t.Fatalf("resolve company/outlet: %v", err)
	}

	var extUserID, intUserID, extEmpID, intEmpID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO iam.users (username, email, password_hash, full_name, user_type, external_party_type, external_party_ref)
		VALUES ($1, $2, 'x', $3, 'EXTERNAL', 'VENDOR', 'VND-TEST')
		RETURNING id::text
	`, "ext.signer."+suffix, "ext.signer."+suffix+"@uji.local", "Penanda Eksternal "+suffix).Scan(&extUserID); err != nil {
		t.Fatalf("insert external user: %v", err)
	}
	// Even with an internal role assigned accidentally at DB level, external must stay excluded.
	if _, err := tx.Exec(ctx, `INSERT INTO iam.user_roles (user_id, role_id) SELECT $1::uuid, id FROM iam.roles WHERE code='HR_MGR'`, extUserID); err != nil {
		t.Fatalf("assign HR role to external direct DB: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name, is_active)
		VALUES ($1, $2::uuid, $3, $4, $5, TRUE)
		RETURNING id::text
	`, "EMP-EXT-"+suffix, extUserID, companyID, outletID, "Penanda Eksternal "+suffix).Scan(&extEmpID); err != nil {
		t.Fatalf("insert external linked employee: %v", err)
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO iam.users (username, email, password_hash, full_name, user_type)
		VALUES ($1, $2, 'x', $3, 'INTERNAL')
		RETURNING id::text
	`, "int.signer."+suffix, "int.signer."+suffix+"@uji.local", "Penanda Internal "+suffix).Scan(&intUserID); err != nil {
		t.Fatalf("insert internal user: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name, is_active)
		VALUES ($1, $2::uuid, $3, $4, $5, TRUE)
		RETURNING id::text
	`, "EMP-INT-"+suffix, intUserID, companyID, outletID, "Penanda Internal "+suffix).Scan(&intEmpID); err != nil {
		t.Fatalf("insert internal linked employee: %v", err)
	}

	repo := New(pool)

	// Search by external account email must not find any employee.
	extByEmail, total, err := repo.SearchSigners(ctx, tx, domain.SignerSearchFilter{
		Query: "ext.signer." + suffix, CompanyID: companyID, OutletID: outletID, Limit: 20,
	})
	if err != nil {
		t.Fatalf("SearchSigners external email: %v", err)
	}
	if total != 0 || len(extByEmail) != 0 {
		t.Fatalf("external account email must not contaminate signer search: total=%d rows=%+v", total, extByEmail)
	}

	// Employee row linked to an external user still must not be treated as having an ERP account.
	extRows, total, err := repo.SearchSigners(ctx, tx, domain.SignerSearchFilter{
		Query: "Penanda Eksternal " + suffix, CompanyID: companyID, OutletID: outletID, Limit: 20,
	})
	if err != nil {
		t.Fatalf("SearchSigners external employee: %v", err)
	}
	if total != 1 || len(extRows) != 1 {
		t.Fatalf("expected 1 employee row for external-linked name, total=%d rows=%+v", total, extRows)
	}
	if extRows[0].EmployeeID != extEmpID || extRows[0].UserID != nil || extRows[0].HasERPAccount {
		t.Fatalf("external-linked row must hide ERP account relation: %+v", extRows[0])
	}

	// Internal linked employee remains searchable with account relation.
	intRows, total, err := repo.SearchSigners(ctx, tx, domain.SignerSearchFilter{
		Query: "Penanda Internal " + suffix, CompanyID: companyID, OutletID: outletID, Limit: 20,
	})
	if err != nil {
		t.Fatalf("SearchSigners internal employee: %v", err)
	}
	if total != 1 || len(intRows) != 1 || intRows[0].EmployeeID != intEmpID || intRows[0].UserID == nil || *intRows[0].UserID != intUserID || !intRows[0].HasERPAccount {
		t.Fatalf("internal-linked row should expose ERP account: total=%d rows=%+v", total, intRows)
	}

	if _, err := repo.GetSignerUserByID(ctx, tx, extUserID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSignerUserByID external error = %v, want ErrNotFound", err)
	}
	if got, err := repo.GetSignerUserByID(ctx, tx, intUserID); err != nil || got == nil || got.UserID == nil || *got.UserID != intUserID {
		t.Fatalf("GetSignerUserByID internal = %+v err=%v", got, err)
	}
	if _, err := repo.GetUserDisplayName(ctx, tx, extUserID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUserDisplayName external error = %v, want ErrNotFound", err)
	}
	if name, err := repo.GetUserDisplayName(ctx, tx, intUserID); err != nil || name != "Penanda Internal "+suffix {
		t.Fatalf("GetUserDisplayName internal = %q err=%v", name, err)
	}
}
