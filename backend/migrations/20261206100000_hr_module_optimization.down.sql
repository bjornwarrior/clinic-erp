-- Rollback: HR Module Optimization, Audit Logging & Schema Alignment
BEGIN;

DROP INDEX IF EXISTS idx_hr_audit_created_at;
DROP INDEX IF EXISTS idx_hr_audit_actor_user;
DROP INDEX IF EXISTS idx_hr_audit_employee;
DROP INDEX IF EXISTS idx_hr_audit_entity;

DROP TABLE IF EXISTS hr.employee_schedule_configs;
DROP INDEX IF EXISTS idx_emp_work_experiences_employee;
DROP TABLE IF EXISTS hr.employee_work_experiences;

ALTER TABLE hr.employees DROP COLUMN IF EXISTS image_url_person;

-- Note: logs.hr_audit_logs and added employee contact columns are intentionally retained
-- if they pre-existed; this rollback only removes objects introduced by this migration.

COMMIT;
