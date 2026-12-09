BEGIN;
ALTER TABLE hr.employee_families ADD COLUMN IF NOT EXISTS phone VARCHAR(30);
ALTER TABLE hr.employee_families ADD COLUMN IF NOT EXISTS is_emergency_contact BOOLEAN NOT NULL DEFAULT false;
COMMIT;
