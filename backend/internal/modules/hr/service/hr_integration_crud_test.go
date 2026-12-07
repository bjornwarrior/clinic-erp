package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

// TestHRIntegration_CRUDSameTxReads exercises the real repositories inside a
// single transaction. Every Create/Update must resolve and return the row while
// the transaction is still open (the previous bug read via the pool and either
// returned nil/not-found or produced a 500 on res.ID).
func TestHRIntegration_CRUDSameTxReads(t *testing.T) {
	pool := testDB(t)
	ctx, tx := beginTx(t, pool)

	repo := repository.NewEmployeeRepository(pool)
	medRepo := repository.NewMedicalRepository(pool)
	schedRepo := repository.NewEmployeeScheduleConfigRepository(pool)

	companyID := mustQueryVal[int](t, ctx, tx, `SELECT id FROM master.companies ORDER BY id LIMIT 1`)
	outletID := mustQueryVal[int](t, ctx, tx, `SELECT id FROM master.outlets ORDER BY id LIMIT 1`)
	empTypeID := mustQueryVal[int](t, ctx, tx, `SELECT id FROM hr.employment_types WHERE is_active=true ORDER BY id LIMIT 1`)
	allowanceTypeID := mustQueryVal[int](t, ctx, tx, `SELECT id FROM hr.allowance_types WHERE is_active=true ORDER BY id LIMIT 1`)
	reasonID := mustQueryVal[int](t, ctx, tx, `SELECT id FROM hr.termination_reasons WHERE reason_category='RESIGNATION' ORDER BY id LIMIT 1`)
	reasonName := mustQueryVal[string](t, ctx, tx, `SELECT name FROM hr.termination_reasons WHERE id=$1`, reasonID)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	short := suffix
	if len(short) > 9 {
		short = short[len(short)-9:]
	}

	// --- Employee create + update (same-tx read) ---
	emp, err := repo.CreateEmployee(ctx, tx, domain.UpsertEmployeeRequest{
		EmployeeNumber:   "IT-" + suffix,
		CompanyID:        companyID,
		HomeOutletID:     &outletID,
		FullName:         "Integration Test Employee",
		Email:            strPtr("it-" + suffix + "@example.com"),
		EmploymentStatus: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateEmployee: %v", err)
	}
	if emp == nil || emp.ID == "" || emp.CompanyName == nil {
		t.Fatalf("CreateEmployee did not return joined row: %+v", emp)
	}
	updatedEmp, err := repo.UpdateEmployee(ctx, tx, emp.ID, domain.UpsertEmployeeRequest{
		EmployeeNumber:   emp.EmployeeNumber,
		CompanyID:        companyID,
		HomeOutletID:     &outletID,
		FullName:         "Integration Test Employee Updated",
		Email:            emp.Email,
		EmploymentStatus: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("UpdateEmployee: %v", err)
	}
	if updatedEmp == nil || updatedEmp.FullName != "Integration Test Employee Updated" {
		t.Fatalf("UpdateEmployee did not return updated row: %+v", updatedEmp)
	}

	// --- Photo upload persists URL in same tx ---
	photoURL := "/uploads/hr/photos/it-" + suffix + ".png"
	photoEmp, err := repo.UpdateEmployeePhoto(ctx, tx, emp.ID, "avatar", photoURL)
	if err != nil {
		t.Fatalf("UpdateEmployeePhoto: %v", err)
	}
	if photoEmp == nil || photoEmp.PhotoURL == nil || *photoEmp.PhotoURL != photoURL {
		t.Fatalf("UpdateEmployeePhoto did not return fresh row: %+v", photoEmp)
	}

	// --- Contract create + update ---
	contractNumber := "CT-" + suffix
	contract, err := repo.CreateContract(ctx, tx, emp.ID, domain.UpsertContractRequest{
		EmploymentTypeID: empTypeID,
		ContractNumber:   &contractNumber,
		StartDate:        "2026-01-01",
		Status:           "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
	if contract == nil || contract.EmploymentTypeName == nil {
		t.Fatalf("CreateContract did not return joined row: %+v", contract)
	}
	updatedContract, err := repo.UpdateContract(ctx, tx, emp.ID, contract.ID, domain.UpsertContractRequest{
		EmploymentTypeID: empTypeID,
		ContractNumber:   &contractNumber,
		StartDate:        "2026-01-01",
		EndDate:          strPtr("2026-12-31"),
		Status:           "ACTIVE",
	})
	if err != nil {
		t.Fatalf("UpdateContract: %v", err)
	}
	if updatedContract == nil || updatedContract.EndDate == nil {
		t.Fatalf("UpdateContract did not return updated row: %+v", updatedContract)
	}

	// --- Allowance create + update ---
	allowance, err := repo.CreateEmployeeAllowance(ctx, tx, emp.ID, domain.UpsertEmployeeAllowanceRequest{
		AllowanceTypeID: allowanceTypeID,
		Amount:          decimal.NewFromInt(250000),
		EffectiveFrom:   "2026-01-01",
	})
	if err != nil {
		t.Fatalf("CreateEmployeeAllowance: %v", err)
	}
	if allowance == nil || allowance.AllowanceTypeName == nil {
		t.Fatalf("CreateEmployeeAllowance did not return joined row: %+v", allowance)
	}
	updatedAllowance, err := repo.UpdateEmployeeAllowance(ctx, tx, emp.ID, allowance.ID, domain.UpsertEmployeeAllowanceRequest{
		AllowanceTypeID: allowanceTypeID,
		Amount:          decimal.NewFromInt(300000),
		EffectiveFrom:   "2026-01-01",
	})
	if err != nil {
		t.Fatalf("UpdateEmployeeAllowance: %v", err)
	}
	if updatedAllowance == nil || !updatedAllowance.Amount.Equal(decimal.NewFromInt(300000)) {
		t.Fatalf("UpdateEmployeeAllowance did not return updated row: %+v", updatedAllowance)
	}

	// --- Appraisal create + update (rating follows DB check constraint) ---
	appraisal, err := repo.CreateAppraisal(ctx, tx, emp.ID, domain.CreateAppraisalRequest{
		AppraisalPeriod: "2026-H1",
		Score:           decimalPtr(decimal.NewFromInt(88)),
		Rating:          strPtr("OUTSTANDING"),
	})
	if err != nil {
		t.Fatalf("CreateAppraisal: %v", err)
	}
	if appraisal == nil || appraisal.Rating == nil || *appraisal.Rating != "OUTSTANDING" {
		t.Fatalf("CreateAppraisal did not return fresh row: %+v", appraisal)
	}
	updatedAppraisal, err := repo.UpdateAppraisal(ctx, tx, emp.ID, appraisal.ID, domain.CreateAppraisalRequest{
		AppraisalPeriod: "2026-H1",
		Score:           decimalPtr(decimal.NewFromInt(92)),
		Rating:          strPtr("GOOD"),
	})
	if err != nil {
		t.Fatalf("UpdateAppraisal: %v", err)
	}
	if updatedAppraisal == nil || updatedAppraisal.Rating == nil || *updatedAppraisal.Rating != "GOOD" {
		t.Fatalf("UpdateAppraisal did not return updated row: %+v", updatedAppraisal)
	}

	// --- Disciplinary create + update ---
	disciplinary, err := repo.CreateDisciplinaryAction(ctx, tx, emp.ID, domain.CreateDisciplinaryRequest{
		ActionType: "SP1",
		Reason:     "Integration test warning",
		ActionDate: "2026-02-01",
	})
	if err != nil {
		t.Fatalf("CreateDisciplinaryAction: %v", err)
	}
	if disciplinary == nil || disciplinary.ActionType != "SP1" {
		t.Fatalf("CreateDisciplinaryAction did not return fresh row: %+v", disciplinary)
	}
	updatedDisciplinary, err := repo.UpdateDisciplinaryAction(ctx, tx, emp.ID, disciplinary.ID, domain.CreateDisciplinaryRequest{
		ActionType: "SP2",
		Reason:     "Integration test warning escalated",
		ActionDate: "2026-02-02",
	})
	if err != nil {
		t.Fatalf("UpdateDisciplinaryAction: %v", err)
	}
	if updatedDisciplinary == nil || updatedDisciplinary.ActionType != "SP2" {
		t.Fatalf("UpdateDisciplinaryAction did not return updated row: %+v", updatedDisciplinary)
	}

	// --- Weekly schedule create + update ---
	schedule, err := schedRepo.Create(ctx, tx, domain.UpsertEmployeeScheduleConfigRequest{
		EmployeeID:      emp.ID,
		OutletID:        outletID,
		WorkDaysPerWeek: 5,
		WorkDays:        []int16{1, 2, 3, 4, 5},
		EffectiveFrom:   "2026-01-01",
		IsActive:        boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create schedule: %v", err)
	}
	if schedule == nil || schedule.OutletName == nil {
		t.Fatalf("Create schedule did not return joined row: %+v", schedule)
	}
	updatedSchedule, err := schedRepo.Update(ctx, tx, schedule.ID, domain.UpsertEmployeeScheduleConfigRequest{
		EmployeeID:      emp.ID,
		OutletID:        outletID,
		WorkDaysPerWeek: 4,
		WorkDays:        []int16{1, 2, 3, 4},
		EffectiveFrom:   "2026-01-01",
		IsActive:        boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Update schedule: %v", err)
	}
	if updatedSchedule == nil || updatedSchedule.WorkDaysPerWeek != 4 {
		t.Fatalf("Update schedule did not return updated row: %+v", updatedSchedule)
	}

	// --- STR/SIP upsert read-back in same tx ---
	medical, err := medRepo.UpsertMedicalDetail(ctx, tx, emp.ID, domain.UpsertMedicalDetailRequest{
		STRNumber:     strPtr("STR-IT-" + suffix),
		STRExpiryDate: strPtr("2028-12-31"),
		SIPNumber:     strPtr("SIP-IT-" + suffix),
		SIPExpiryDate: strPtr("2027-12-31"),
		IsDoctor:      true,
	})
	if err != nil {
		t.Fatalf("UpsertMedicalDetail: %v", err)
	}
	if medical == nil || medical.STRNumber == nil || *medical.STRNumber != "STR-IT-"+suffix {
		t.Fatalf("UpsertMedicalDetail did not read back STR: %+v", medical)
	}
	updatedMedical, err := medRepo.UpsertMedicalDetail(ctx, tx, emp.ID, domain.UpsertMedicalDetailRequest{
		STRNumber:     strPtr("STR-IT-" + suffix),
		STRExpiryDate: strPtr("2029-12-31"),
		SIPNumber:     strPtr("SIP-IT-NEW-" + suffix),
		SIPExpiryDate: strPtr("2028-12-31"),
		IsDoctor:      true,
	})
	if err != nil {
		t.Fatalf("UpsertMedicalDetail (update): %v", err)
	}
	if updatedMedical == nil || updatedMedical.SIPNumber == nil || *updatedMedical.SIPNumber != "SIP-IT-NEW-"+suffix {
		t.Fatalf("UpsertMedicalDetail did not read back updated SIP: %+v", updatedMedical)
	}

	// --- Offboarding (INT reason id) + employee status update in same tx ---
	termination, err := repo.UpsertTermination(ctx, tx, emp.ID, domain.UpsertTerminationRequest{
		TerminationReasonID: reasonID,
		TerminationDate:     "2026-03-01",
		LastWorkingDate:     "2026-03-31",
		SeveranceAmount:     decimal.NewFromInt(1000000),
		ExitClearanceStatus: "CLEARED",
	})
	if err != nil {
		t.Fatalf("UpsertTermination: %v", err)
	}
	if termination == nil || termination.ReasonName == nil || *termination.ReasonName != reasonName {
		t.Fatalf("UpsertTermination did not return joined row: %+v", termination)
	}
	empStatus := mustQueryVal[string](t, ctx, tx, `SELECT employment_status FROM hr.employees WHERE id=$1::uuid`, emp.ID)
	if empStatus != "RESIGNED" {
		t.Fatalf("expected employee status RESIGNED after CLEARED resignation, got %s", empStatus)
	}

	// --- Audit log written in the same tx is visible before commit ---
	mustExec(t, ctx, tx, `INSERT INTO logs.hr_audit_logs (entity_type, entity_id, employee_id, action)
		VALUES ('EMPLOYEE',$1,$2::uuid,'CREATED')`, emp.ID, emp.ID)
	auditCount := mustQueryVal[int](t, ctx, tx, `SELECT COUNT(*) FROM logs.hr_audit_logs WHERE employee_id=$1::uuid AND entity_type='EMPLOYEE'`, emp.ID)
	if auditCount < 1 {
		t.Fatalf("expected same-tx audit row, got %d", auditCount)
	}

	// --- Master HR create + update (same-tx reads) ---
	masterPos, err := repo.CreateJobPosition(ctx, tx, domain.UpsertJobPositionRequest{
		Code: "IT-POS-" + short, Name: "Integration Position", JobCategory: "OPERATIONAL",
	})
	if err != nil {
		t.Fatalf("CreateJobPosition: %v", err)
	}
	if masterPos == nil || masterPos.Code == "" {
		t.Fatalf("CreateJobPosition did not return fresh row: %+v", masterPos)
	}
	if _, err := repo.UpdateJobPosition(ctx, tx, masterPos.ID, domain.UpsertJobPositionRequest{
		Code: masterPos.Code, Name: "Integration Position Updated", JobCategory: "OPERATIONAL",
	}); err != nil {
		t.Fatalf("UpdateJobPosition: %v", err)
	}

	masterLevel, err := repo.CreateJobLevel(ctx, tx, domain.UpsertJobLevelRequest{
		Code: "IT-LVL-" + short, Name: "Integration Level", LevelOrder: 99,
	})
	if err != nil {
		t.Fatalf("CreateJobLevel: %v", err)
	}
	if masterLevel == nil || masterLevel.ID == 0 {
		t.Fatalf("CreateJobLevel did not return fresh row: %+v", masterLevel)
	}

	grade, err := repo.CreateSalaryGrade(ctx, tx, domain.UpsertSalaryGradeRequest{
		Code:       "IT-SG-" + short,
		PositionID: &masterPos.ID,
		JobLevelID: &masterLevel.ID,
		MinSalary:  decimal.NewFromInt(1000000),
		MaxSalary:  decimal.NewFromInt(2000000),
	})
	if err != nil {
		t.Fatalf("CreateSalaryGrade: %v", err)
	}
	if grade == nil || grade.PositionName == nil || grade.JobLevelName == nil {
		t.Fatalf("CreateSalaryGrade did not return joined row: %+v", grade)
	}
	updatedGrade, err := repo.UpdateSalaryGrade(ctx, tx, grade.ID, domain.UpsertSalaryGradeRequest{
		Code:       grade.Code,
		PositionID: &masterPos.ID,
		JobLevelID: &masterLevel.ID,
		MinSalary:  decimal.NewFromInt(1500000),
		MaxSalary:  decimal.NewFromInt(2500000),
	})
	if err != nil {
		t.Fatalf("UpdateSalaryGrade: %v", err)
	}
	if updatedGrade == nil || !updatedGrade.MinSalary.Equal(decimal.NewFromInt(1500000)) {
		t.Fatalf("UpdateSalaryGrade did not return updated row: %+v", updatedGrade)
	}

	commRule, err := repo.CreateCommissionRule(ctx, tx, domain.UpsertCommissionRuleRequest{
		Code:            "IT-COMM-" + short,
		Name:            "Integration Commission Rule",
		RoleType:        "BC",
		PositionID:      &masterPos.ID,
		MinTenureMonths: 3,
		MinTargetAmount: decimal.NewFromInt(500000),
	})
	if err != nil {
		t.Fatalf("CreateCommissionRule: %v", err)
	}
	if commRule == nil || commRule.PositionName == nil {
		t.Fatalf("CreateCommissionRule did not return joined row: %+v", commRule)
	}
	updatedCommRule, err := repo.UpdateCommissionRule(ctx, tx, commRule.ID, domain.UpsertCommissionRuleRequest{
		Code:            commRule.Code,
		Name:            commRule.Name,
		RoleType:        "OM",
		PositionID:      &masterPos.ID,
		MinTenureMonths: 6,
		MinTargetAmount: decimal.NewFromInt(750000),
	})
	if err != nil {
		t.Fatalf("UpdateCommissionRule: %v", err)
	}
	if updatedCommRule == nil || updatedCommRule.RoleType != "OM" {
		t.Fatalf("UpdateCommissionRule did not return updated row: %+v", updatedCommRule)
	}

	termReason, err := repo.CreateTerminationReason(ctx, tx, domain.UpsertTerminationReasonRequest{
		Code: "IT-TR-" + short, Name: "Integration Reason", ReasonCategory: "OTHER",
	})
	if err != nil {
		t.Fatalf("CreateTerminationReason: %v", err)
	}
	if termReason == nil || termReason.ID == 0 {
		t.Fatalf("CreateTerminationReason did not return fresh row: %+v", termReason)
	}
	updatedReason, err := repo.UpdateTerminationReason(ctx, tx, termReason.ID, domain.UpsertTerminationReasonRequest{
		Code: termReason.Code, Name: "Integration Reason Updated", ReasonCategory: "MUTUAL",
	})
	if err != nil {
		t.Fatalf("UpdateTerminationReason: %v", err)
	}
	if updatedReason == nil || updatedReason.Name != "Integration Reason Updated" {
		t.Fatalf("UpdateTerminationReason did not return updated row: %+v", updatedReason)
	}
}

func boolPtr(b bool) *bool                          { return &b }
func decimalPtr(d decimal.Decimal) *decimal.Decimal { return &d }

// TestHRIntegration_MasterServiceWithAudit verifies that the reported Master HR
// flows work end to end through the service layer: the mutation and its audit
// row commit in the same transaction, and the returned entity is the fresh row.
func TestHRIntegration_MasterServiceWithAudit(t *testing.T) {
	pool := testDB(t)
	ctx := context.Background()
	repo := repository.NewEmployeeRepository(pool)
	svc := NewEmployeeService(repo, repository.NewMedicalRepository(pool), NewAuditService(pool))

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	if len(suffix) > 9 {
		suffix = suffix[len(suffix)-9:]
	}

	// Termination reason: create + edit (PUT) used to fail because the table has no updated_at.
	reason, err := svc.CreateTerminationReason(ctx, domain.UpsertTerminationReasonRequest{
		Code: "IT-SRV-TR-" + suffix, Name: "Service Reason", ReasonCategory: "OTHER",
	})
	if err != nil {
		t.Fatalf("service CreateTerminationReason: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM logs.hr_audit_logs WHERE entity_type='TERMINATION_REASON' AND entity_id=$1`, fmt.Sprint(reason.ID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM hr.termination_reasons WHERE id=$1`, reason.ID)
	})
	updatedReason, err := svc.UpdateTerminationReason(ctx, reason.ID, domain.UpsertTerminationReasonRequest{
		Code: reason.Code, Name: "Service Reason Updated", ReasonCategory: "MUTUAL",
	})
	if err != nil {
		t.Fatalf("service UpdateTerminationReason: %v", err)
	}
	if updatedReason == nil || updatedReason.Name != "Service Reason Updated" {
		t.Fatalf("service UpdateTerminationReason returned stale row: %+v", updatedReason)
	}

	// Commission rule: create used to 500 because role_type SALES violates the DB check.
	comm, err := svc.CreateCommissionRule(ctx, domain.UpsertCommissionRuleRequest{
		Code: "IT-SRV-COMM-" + suffix, Name: "Service Commission", RoleType: "BC",
		MinTenureMonths: 1, MinTargetAmount: decimal.NewFromInt(100000),
	})
	if err != nil {
		t.Fatalf("service CreateCommissionRule: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM logs.hr_audit_logs WHERE entity_type='COMMISSION_ELIGIBILITY_RULE' AND entity_id=$1`, fmt.Sprint(comm.ID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM hr.commission_eligibility_rules WHERE id=$1`, comm.ID)
	})
	updatedComm, err := svc.UpdateCommissionRule(ctx, comm.ID, domain.UpsertCommissionRuleRequest{
		Code: comm.Code, Name: comm.Name, RoleType: "OM", MinTenureMonths: 2, MinTargetAmount: decimal.NewFromInt(200000),
	})
	if err != nil {
		t.Fatalf("service UpdateCommissionRule: %v", err)
	}
	if updatedComm == nil || updatedComm.RoleType != "OM" {
		t.Fatalf("service UpdateCommissionRule returned stale row: %+v", updatedComm)
	}

	// Salary grade: create/update must return position/level names while still inside the tx.
	grade, err := svc.CreateSalaryGrade(ctx, domain.UpsertSalaryGradeRequest{
		Code: "IT-SRV-SG-" + suffix, MinSalary: decimal.NewFromInt(1000000), MaxSalary: decimal.NewFromInt(2000000),
	})
	if err != nil {
		t.Fatalf("service CreateSalaryGrade: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM logs.hr_audit_logs WHERE entity_type='SALARY_GRADE' AND entity_id=$1`, fmt.Sprint(grade.ID))
		_, _ = pool.Exec(context.Background(), `DELETE FROM hr.salary_grades WHERE id=$1`, grade.ID)
	})
	updatedGrade, err := svc.UpdateSalaryGrade(ctx, grade.ID, domain.UpsertSalaryGradeRequest{
		Code: grade.Code, MinSalary: decimal.NewFromInt(1500000), MaxSalary: decimal.NewFromInt(2500000),
	})
	if err != nil {
		t.Fatalf("service UpdateSalaryGrade: %v", err)
	}
	if updatedGrade == nil || !updatedGrade.MinSalary.Equal(decimal.NewFromInt(1500000)) {
		t.Fatalf("service UpdateSalaryGrade returned stale row: %+v", updatedGrade)
	}

	// Audit rows must be committed alongside each master mutation.
	for entityType, entityID := range map[string]string{
		"TERMINATION_REASON":          fmt.Sprint(reason.ID),
		"COMMISSION_ELIGIBILITY_RULE": fmt.Sprint(comm.ID),
		"SALARY_GRADE":                fmt.Sprint(grade.ID),
	} {
		var count int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM logs.hr_audit_logs WHERE entity_type=$1 AND entity_id=$2`, entityType, entityID).Scan(&count); err != nil {
			t.Fatalf("count audit %s: %v", entityType, err)
		}
		if count < 2 {
			t.Fatalf("expected CREATED+UPDATED audit rows for %s, got %d", entityType, count)
		}
	}
}
