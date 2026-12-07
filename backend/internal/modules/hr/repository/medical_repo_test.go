package repository

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

func testRepositoryPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL/DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("db connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("db unavailable: %v", err)
	}
	return pool
}

// TestListMedicalDetailsSearchAndStatus verifies the server-side search/filter
// used by the /hr/medical-compliance page: name, NIP, STR, SIP, and license
// status must all be applied inside SQL, not in the browser.
func TestListMedicalDetailsSearchAndStatus(t *testing.T) {
	pool := testRepositoryPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	var employeeID, fullName, employeeNumber string
	if err := tx.QueryRow(ctx, `
		SELECT e.id::text, e.full_name, e.employee_number
		FROM hr.employees e
		LEFT JOIN hr.medical_practitioner_details m ON m.employee_id = e.id
		WHERE m.employee_id IS NULL
		ORDER BY e.id
		LIMIT 1
	`).Scan(&employeeID, &fullName, &employeeNumber); err != nil {
		t.Skipf("no employee without medical detail available: %v", err)
	}

	unique := time.Now().UnixNano()
	strNumber := fmt.Sprintf("IT-STR-%d", unique)
	sipNumber := fmt.Sprintf("IT-SIP-%d", unique)
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.medical_practitioner_details
			(employee_id, str_number, str_expiry_date, sip_number, sip_expiry_date, is_doctor, is_therapist)
		VALUES ($1::uuid, $2, DATE '2030-12-31', $3, DATE '2029-12-31', true, false)
	`, employeeID, strNumber, sipNumber); err != nil {
		t.Fatalf("insert medical detail: %v", err)
	}

	repo := NewMedicalRepository(pool)

	assertOne := func(filter domain.MedicalComplianceFilter, label string) {
		t.Helper()
		items, err := repo.listMedicalDetails(ctx, tx, filter)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(items) != 1 || items[0].EmployeeID != employeeID {
			t.Fatalf("%s: expected the test practitioner, got %+v", label, items)
		}
	}
	assertNone := func(filter domain.MedicalComplianceFilter, label string) {
		t.Helper()
		items, err := repo.listMedicalDetails(ctx, tx, filter)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(items) != 0 {
			t.Fatalf("%s: expected no rows, got %+v", label, items)
		}
	}

	assertOne(domain.MedicalComplianceFilter{Search: strNumber, Status: "VALID"}, "search STR + VALID")
	assertOne(domain.MedicalComplianceFilter{Search: sipNumber, Status: "ACTIVE"}, "search SIP + ACTIVE alias")
	assertOne(domain.MedicalComplianceFilter{Search: fullName, Status: "VALID"}, "search full name")
	assertOne(domain.MedicalComplianceFilter{Search: employeeNumber, Status: "VALID"}, "search employee number")
	assertNone(domain.MedicalComplianceFilter{Search: strNumber, Status: "EXPIRED"}, "search STR + EXPIRED")
	assertNone(domain.MedicalComplianceFilter{Search: strNumber, Status: "MISSING"}, "search STR + MISSING")

	if _, err := tx.Exec(ctx, `UPDATE hr.medical_practitioner_details SET sip_number = NULL WHERE employee_id = $1::uuid`, employeeID); err != nil {
		t.Fatalf("clear SIP: %v", err)
	}
	assertOne(domain.MedicalComplianceFilter{Search: strNumber, Status: "MISSING"}, "search STR + MISSING after clearing SIP")
	assertNone(domain.MedicalComplianceFilter{Search: strNumber, Status: "VALID"}, "search STR + VALID after clearing SIP")
}
