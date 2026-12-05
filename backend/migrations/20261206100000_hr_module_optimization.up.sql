-- =============================================================================
-- MIGRATION: HR Module Optimization, Audit Logging & Schema Alignment
-- File: 20261206100000_hr_module_optimization.up.sql
-- =============================================================================
BEGIN;

CREATE SCHEMA IF NOT EXISTS logs;

-- 1) Employees: add identity photo column (photo_url = avatar, image_url_person = formal identity photo)
ALTER TABLE hr.employees
    ADD COLUMN IF NOT EXISTS image_url_person TEXT;

-- Ensure contact columns/indexes exist (idempotent; base migration may already define them)
ALTER TABLE hr.employees ADD COLUMN IF NOT EXISTS email VARCHAR(255);
ALTER TABLE hr.employees ADD COLUMN IF NOT EXISTS phone_number VARCHAR(30);
CREATE UNIQUE INDEX IF NOT EXISTS uk_employees_email ON hr.employees(LOWER(email)) WHERE email IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_employees_phone_number ON hr.employees(phone_number) WHERE phone_number IS NOT NULL;

-- 2) Employee work experiences (idempotent; ensures index exists)
CREATE TABLE IF NOT EXISTS hr.employee_work_experiences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    company_name VARCHAR(200) NOT NULL,
    position VARCHAR(150) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_work_experience CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX IF NOT EXISTS idx_emp_work_experiences_employee
    ON hr.employee_work_experiences(employee_id, start_date DESC);

-- 3) Weekly/general employee schedule configs (all employees incl. non-practitioners)
CREATE TABLE IF NOT EXISTS hr.employee_schedule_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL REFERENCES hr.employees(id) ON DELETE CASCADE,
    outlet_id INT NOT NULL REFERENCES master.outlets(id),
    work_days_per_week SMALLINT NOT NULL DEFAULT 5 CHECK (work_days_per_week BETWEEN 1 AND 7),
    work_days SMALLINT[] NOT NULL DEFAULT '{1,2,3,4,5}', -- 0=Sun .. 6=Sat
    max_weekly_hours NUMERIC(6,2) DEFAULT 40.00 CHECK (max_weekly_hours > 0),
    default_start_time TIME,
    default_end_time TIME,
    is_flexible_shift BOOLEAN NOT NULL DEFAULT false,
    effective_from DATE NOT NULL DEFAULT CURRENT_DATE,
    effective_to DATE,
    is_active BOOLEAN NOT NULL DEFAULT true,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_emp_sched_cfg_period CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT chk_emp_sched_cfg_time CHECK (default_end_time IS NULL OR default_start_time IS NULL OR default_end_time > default_start_time),
    CONSTRAINT chk_emp_sched_cfg_days_len CHECK (cardinality(work_days) = work_days_per_week)
);
CREATE INDEX IF NOT EXISTS idx_emp_sched_cfg_employee ON hr.employee_schedule_configs(employee_id, is_active);
CREATE INDEX IF NOT EXISTS idx_emp_sched_cfg_outlet ON hr.employee_schedule_configs(outlet_id, is_active);

-- 4) Centralized HR audit logs in logs schema (idempotent align/upgrade)
CREATE TABLE IF NOT EXISTS logs.hr_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type VARCHAR(40) NOT NULL,
    entity_id VARCHAR(50) NOT NULL,
    employee_id UUID REFERENCES hr.employees(id) ON DELETE SET NULL,
    action VARCHAR(20) NOT NULL,
    actor_user_id UUID REFERENCES iam.users(id),
    actor_employee_id UUID REFERENCES hr.employees(id) ON DELETE SET NULL,
    changed_fields TEXT[],
    old_values JSONB,
    new_values JSONB,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Expand/align constraints to include new entities and actions (safe recreate)
ALTER TABLE logs.hr_audit_logs DROP CONSTRAINT IF EXISTS hr_audit_logs_entity_type_check;
ALTER TABLE logs.hr_audit_logs
    ADD CONSTRAINT hr_audit_logs_entity_type_check CHECK (entity_type IN (
        'EMPLOYEE',
        'EMPLOYEE_PERSONAL_DETAIL',
        'EMPLOYEE_ADDRESS',
        'EMPLOYEE_FAMILY',
        'EMPLOYEE_ASSIGNMENT',
        'EMPLOYEE_CONTRACT',
        'MEDICAL_PRACTITIONER_DETAIL',
        'PRACTITIONER_SCHEDULE_CONFIG',
        'EMPLOYEE_SCHEDULE_CONFIG',
        'EMPLOYEE_CERTIFICATION',
        'EMPLOYEE_EDUCATION',
        'EMPLOYEE_WORK_EXPERIENCE',
        'EMPLOYEE_SALARY',
        'EMPLOYEE_ALLOWANCE',
        'PERFORMANCE_APPRAISAL',
        'DISCIPLINARY_ACTION',
        'EMPLOYEE_TERMINATION',
        'JOB_POSITION',
        'JOB_LEVEL',
        'EMPLOYMENT_TYPE',
        'SALARY_GRADE',
        'ALLOWANCE_TYPE',
        'COMMISSION_ELIGIBILITY_RULE',
        'TERMINATION_REASON'
    ));

ALTER TABLE logs.hr_audit_logs DROP CONSTRAINT IF EXISTS hr_audit_logs_action_check;
ALTER TABLE logs.hr_audit_logs
    ADD CONSTRAINT hr_audit_logs_action_check CHECK (action IN (
        'CREATED','UPDATED','DELETED',
        'ACTIVATED','DEACTIVATED',
        'APPROVED','REJECTED','CANCELLED',
        'RENEWED','EXPIRED','TERMINATED','CLEARED'
    ));

CREATE INDEX IF NOT EXISTS idx_hr_audit_entity ON logs.hr_audit_logs(entity_type, entity_id);
CREATE INDEX IF NOT EXISTS idx_hr_audit_employee ON logs.hr_audit_logs(employee_id, created_at DESC) WHERE employee_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_hr_audit_actor_user ON logs.hr_audit_logs(actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_hr_audit_created_at ON logs.hr_audit_logs(created_at DESC);

COMMIT;
