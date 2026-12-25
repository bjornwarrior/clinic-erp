package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/docrevoke"
)

// RegisterRoutes wires all HR endpoints under /api/v1. Attendance lives in its own package.
func RegisterRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware, revokers ...docrevoke.Revoker) {
	empRepo := repository.NewEmployeeRepository(db)
	medRepo := repository.NewMedicalRepository(db)
	schedRepo := repository.NewScheduleRepository(db)
	auditRepo := repository.NewAuditRepository(db)
	workExpRepo := repository.NewWorkExperienceRepository(db)
	empSchedRepo := repository.NewEmployeeScheduleConfigRepository(db)

	auditWriter := service.NewAuditService(db)
	empSvc := service.NewEmployeeService(empRepo, medRepo, auditWriter).WithExtras(workExpRepo, empSchedRepo)
	if len(revokers) > 0 && revokers[0] != nil {
		empSvc.SetDocumentRevoker(revokers[0])
	}
	medSvc := service.NewMedicalService(medRepo, empRepo, schedRepo).WithAudit(auditWriter)
	auditSvc := service.NewAuditQueryService(auditRepo)
	workExpSvc := service.NewWorkExperienceService(workExpRepo, auditWriter)
	empSchedSvc := service.NewEmployeeScheduleConfigService(empSchedRepo, auditWriter)

	empH := NewEmployeeHandler(empSvc)
	medH := NewMedicalHandler(medSvc)
	auditH := NewAuditHandler(auditSvc)
	workExpH := NewWorkExperienceHandler(workExpSvc)
	empSchedH := NewEmployeeScheduleConfigHandler(empSchedSvc)

	// -------------------------------------------------------------------------
	// HR MODULE (/api/v1/hr)
	// -------------------------------------------------------------------------
	hrG := v1.Group("/hr", mw.Authenticate)

	// Employees, PII, Addresses, Families, Assignments, Contracts, Appraisal, Disciplinary, Offboarding
	hrG.GET("/employees", empH.ListEmployees, mw.RequirePermission("hr:employee:read"))
	hrG.POST("/employees", empH.CreateEmployee, mw.RequirePermission("hr:employee:create"))
	hrG.GET("/employees/:id", empH.GetEmployeeProfile, mw.RequirePermission("hr:employee:read"))
	hrG.PUT("/employees/:id", empH.UpdateEmployee, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/uploads/photo", empH.UploadHRPhoto, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/employees/:id/photo", empH.UploadEmployeePhoto, mw.RequirePermission("hr:employee:update"))

	// Employees, PII, Addresses, Families, Assignments, Contracts, Appraisal, Disciplinary, Offboarding
	hrG.GET("/employees", empH.ListEmployees, mw.RequirePermission("hr:employee:read"))
	hrG.GET("/employees/summary", empH.GetEmployeeSummary, mw.RequirePermission("hr:employee:read"))
	hrG.POST("/employees", empH.CreateEmployee, mw.RequirePermission("hr:employee:create"))
	hrG.GET("/employees/:id", empH.GetEmployeeProfile, mw.RequirePermission("hr:employee:read"))

	hrG.PUT("/employees/:id/personal-details", empH.UpsertPersonalDetail, mw.RequirePermission("hr:pii:update"))
	hrG.POST("/employees/:id/addresses", empH.CreateAddress, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/addresses/:addressId", empH.UpdateAddress, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/addresses/:addressId", empH.DeleteAddress, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/employees/:id/families", empH.CreateFamily, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/families/:familyId", empH.UpdateFamily, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/families/:familyId", empH.DeleteFamily, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/employees/:id/assignments", empH.CreateAssignment, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/assignments/:assignmentId", empH.UpdateAssignment, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/assignments/:assignmentId", empH.DeleteAssignment, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/employees/:id/contracts", empH.CreateContract, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/contracts/:contractId", empH.UpdateContract, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/contracts/:contractId", empH.DeleteContract, mw.RequirePermission("hr:employee:update"))
	hrG.GET("/contracts", empH.ListContracts, mw.RequirePermission("hr:employee:read"))

	hrG.POST("/employees/:id/salaries", empH.CreateEmployeeSalary, mw.RequirePermission("hr:compensation:update"))
	hrG.PUT("/employees/:id/salaries/:salaryId", empH.UpdateEmployeeSalary, mw.RequirePermission("hr:compensation:update"))
	hrG.DELETE("/employees/:id/salaries/:salaryId", empH.DeleteEmployeeSalary, mw.RequirePermission("hr:compensation:update"))
	hrG.POST("/employees/:id/allowances", empH.CreateEmployeeAllowance, mw.RequirePermission("hr:compensation:update"))
	hrG.PUT("/employees/:id/allowances/:allowanceId", empH.UpdateEmployeeAllowance, mw.RequirePermission("hr:compensation:update"))
	hrG.DELETE("/employees/:id/allowances/:allowanceId", empH.DeleteEmployeeAllowance, mw.RequirePermission("hr:compensation:update"))
	hrG.POST("/employees/:id/appraisals", empH.CreateAppraisal, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/appraisals/:appraisalId", empH.UpdateAppraisal, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/appraisals/:appraisalId", empH.DeleteAppraisal, mw.RequirePermission("hr:employee:update"))
	hrG.POST("/employees/:id/disciplinary-actions", empH.CreateDisciplinaryAction, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/disciplinary-actions/:actionId", empH.UpdateDisciplinaryAction, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/disciplinary-actions/:actionId", empH.DeleteDisciplinaryAction, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/termination", empH.UpsertTermination, mw.RequirePermission("hr:employee:offboard"))
	hrG.DELETE("/employees/:id/termination", empH.DeleteTermination, mw.RequirePermission("hr:employee:offboard"))

	// Organization Structure & Compensation Masters
	hrG.GET("/job-positions", empH.ListJobPositions, mw.RequirePermission("hr:organization:read"))
	hrG.POST("/job-positions", empH.CreateJobPosition, mw.RequirePermission("hr:organization:manage"))
	hrG.PUT("/job-positions/:id", empH.UpdateJobPosition, mw.RequirePermission("hr:organization:manage"))
	hrG.DELETE("/job-positions/:id", empH.DeactivateJobPosition, mw.RequirePermission("hr:organization:manage"))
	hrG.GET("/job-levels", empH.ListJobLevels, mw.RequirePermission("hr:organization:read"))
	hrG.POST("/job-levels", empH.CreateJobLevel, mw.RequirePermission("hr:organization:manage"))
	hrG.PUT("/job-levels/:id", empH.UpdateJobLevel, mw.RequirePermission("hr:organization:manage"))
	hrG.DELETE("/job-levels/:id", empH.DeactivateJobLevel, mw.RequirePermission("hr:organization:manage"))
	hrG.GET("/employment-types", empH.ListEmploymentTypes, mw.RequirePermission("hr:organization:read"))
	hrG.POST("/employment-types", empH.CreateEmploymentType, mw.RequirePermission("hr:organization:manage"))
	hrG.PUT("/employment-types/:id", empH.UpdateEmploymentType, mw.RequirePermission("hr:organization:manage"))
	hrG.DELETE("/employment-types/:id", empH.DeactivateEmploymentType, mw.RequirePermission("hr:organization:manage"))
	hrG.GET("/termination-reasons", empH.ListTerminationReasons, mw.RequirePermission("hr:organization:read"))
	hrG.POST("/termination-reasons", empH.CreateTerminationReason, mw.RequirePermission("hr:organization:manage"))
	hrG.PUT("/termination-reasons/:id", empH.UpdateTerminationReason, mw.RequirePermission("hr:organization:manage"))
	hrG.DELETE("/termination-reasons/:id", empH.DeactivateTerminationReason, mw.RequirePermission("hr:organization:manage"))

	hrG.GET("/salary-grades", empH.ListSalaryGrades, mw.RequirePermission("hr:compensation:read"))
	hrG.POST("/salary-grades", empH.CreateSalaryGrade, mw.RequirePermission("hr:compensation:update"))
	hrG.PUT("/salary-grades/:id", empH.UpdateSalaryGrade, mw.RequirePermission("hr:compensation:update"))
	hrG.DELETE("/salary-grades/:id", empH.DeactivateSalaryGrade, mw.RequirePermission("hr:compensation:update"))
	hrG.GET("/allowance-types", empH.ListAllowanceTypes, mw.RequirePermission("hr:compensation:read"))
	hrG.POST("/allowance-types", empH.CreateAllowanceType, mw.RequirePermission("hr:compensation:update"))
	hrG.PUT("/allowance-types/:id", empH.UpdateAllowanceType, mw.RequirePermission("hr:compensation:update"))
	hrG.DELETE("/allowance-types/:id", empH.DeactivateAllowanceType, mw.RequirePermission("hr:compensation:update"))
	hrG.GET("/commission-rules", empH.ListCommissionRules, mw.RequirePermission("hr:compensation:read"))
	hrG.POST("/commission-rules", empH.CreateCommissionRule, mw.RequirePermission("hr:compensation:update"))
	hrG.PUT("/commission-rules/:id", empH.UpdateCommissionRule, mw.RequirePermission("hr:compensation:update"))
	hrG.DELETE("/commission-rules/:id", empH.DeactivateCommissionRule, mw.RequirePermission("hr:compensation:update"))

	// Medical Compliance (STR/SIP, Schedule Capacity, Certifications, Educations, Booking Eligibility)
	hrG.GET("/medical-practitioners", medH.ListMedicalDetails, mw.RequirePermission("hr:medical:read"))
	hrG.PUT("/employees/:id/medical-details", medH.UpsertMedicalDetail, mw.RequirePermission("hr:medical:update"))
	hrG.DELETE("/employees/:id/medical-details", medH.DeleteMedicalDetail, mw.RequirePermission("hr:medical:update"))
	hrG.GET("/medical-practitioners/:id/eligibility", medH.CheckPractitionerEligibility, mw.RequirePermission("hr:medical:read"))
	hrG.GET("/practitioner-schedule-configs", medH.ListScheduleConfigs, mw.RequirePermission("hr:medical:read"))
	hrG.POST("/practitioner-schedule-configs", medH.CreateScheduleConfig, mw.RequirePermission("hr:medical:update"))
	hrG.DELETE("/practitioner-schedule-configs/:configId", medH.DeleteScheduleConfig, mw.RequirePermission("hr:medical:update"))
	hrG.POST("/employees/:id/certifications", medH.CreateCertification, mw.RequirePermission("hr:medical:update"))
	hrG.PUT("/employees/:id/certifications/:certId", medH.UpdateCertification, mw.RequirePermission("hr:medical:update"))
	hrG.DELETE("/employees/:id/certifications/:certId", medH.DeleteCertification, mw.RequirePermission("hr:medical:update"))
	hrG.POST("/employees/:id/educations", medH.CreateEducation, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/educations/:eduId", medH.UpdateEducation, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/educations/:eduId", medH.DeleteEducation, mw.RequirePermission("hr:employee:update"))

	// Work experiences
	hrG.GET("/employees/:id/work-experiences", workExpH.List, mw.RequirePermission("hr:employee:read"))
	hrG.POST("/employees/:id/work-experiences", workExpH.Create, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employees/:id/work-experiences/:workExperienceId", workExpH.Update, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employees/:id/work-experiences/:workExperienceId", workExpH.Delete, mw.RequirePermission("hr:employee:update"))

	// Employee weekly/general schedule configs
	hrG.GET("/employee-schedule-configs", empSchedH.List, mw.RequirePermission("hr:employee:read"))
	hrG.POST("/employee-schedule-configs", empSchedH.Create, mw.RequirePermission("hr:employee:update"))
	hrG.PUT("/employee-schedule-configs/:configId", empSchedH.Update, mw.RequirePermission("hr:employee:update"))
	hrG.DELETE("/employee-schedule-configs/:configId", empSchedH.Delete, mw.RequirePermission("hr:employee:update"))

	// Audit logs
	hrG.GET("/audit-logs", auditH.List, mw.RequirePermission("hr:employee:read"))
	hrG.GET("/employees/:id/audit-logs", auditH.ListByEmployee, mw.RequirePermission("hr:employee:read"))

}
