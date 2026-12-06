BEGIN;
ALTER TABLE hr.employee_families DROP COLUMN IF EXISTS is_emergency_contact;
ALTER TABLE hr.employee_families DROP COLUMN IF EXISTS phone;
COMMIT;
