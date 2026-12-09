-- Convert 7 HR master/lookup tables from UUID PKs to INT IDENTITY PKs and remap FKs.
-- Safe/idempotent-ish: only converts columns that are currently uuid.
BEGIN;

DO $$
DECLARE
  r RECORD;
BEGIN
  -- Only run if master IDs are still UUID
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema='hr' AND table_name='job_levels' AND column_name='id' AND data_type='uuid'
  ) THEN

    -- Drop FKs referencing the 7 master tables
    FOR r IN
      SELECT tc.table_schema, tc.table_name, tc.constraint_name
      FROM information_schema.table_constraints tc
      JOIN information_schema.constraint_column_usage ccu ON ccu.constraint_name=tc.constraint_name
      WHERE tc.constraint_type='FOREIGN KEY' AND ccu.table_schema='hr'
        AND ccu.table_name IN ('job_positions','job_levels','employment_types','salary_grades','allowance_types','commission_eligibility_rules','termination_reasons')
    LOOP
      EXECUTE format('ALTER TABLE %I.%I DROP CONSTRAINT %I', r.table_schema, r.table_name, r.constraint_name);
    END LOOP;

    -- Mapping tables
    CREATE TEMP TABLE map_job_levels(old_id uuid, new_id int);
    CREATE TEMP TABLE map_job_positions(old_id uuid, new_id int);
    CREATE TEMP TABLE map_employment_types(old_id uuid, new_id int);
    CREATE TEMP TABLE map_salary_grades(old_id uuid, new_id int);
    CREATE TEMP TABLE map_allowance_types(old_id uuid, new_id int);
    CREATE TEMP TABLE map_commission_rules(old_id uuid, new_id int);
    CREATE TEMP TABLE map_termination_reasons(old_id uuid, new_id int);

    -- job_levels
    ALTER TABLE hr.job_levels ADD COLUMN new_id INT;
    INSERT INTO map_job_levels(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY level_order, created_at, code)::int FROM hr.job_levels;
    UPDATE hr.job_levels t SET new_id=m.new_id FROM map_job_levels m WHERE t.id=m.old_id;
    ALTER TABLE hr.job_levels ALTER COLUMN new_id SET NOT NULL;
    -- remap dependent FKs
    ALTER TABLE hr.employee_assignments ADD COLUMN job_level_id_int INT;
    UPDATE hr.employee_assignments e SET job_level_id_int=m.new_id FROM map_job_levels m WHERE e.job_level_id=m.old_id;
    ALTER TABLE hr.salary_grades ADD COLUMN job_level_id_int INT;
    UPDATE hr.salary_grades s SET job_level_id_int=m.new_id FROM map_job_levels m WHERE s.job_level_id=m.old_id;
    -- swap job_levels PK
    ALTER TABLE hr.job_levels DROP CONSTRAINT job_levels_pkey;
    ALTER TABLE hr.job_levels DROP COLUMN id;
    ALTER TABLE hr.job_levels RENAME COLUMN new_id TO id;
    ALTER TABLE hr.job_levels ADD PRIMARY KEY (id);
    ALTER TABLE hr.job_levels ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.job_levels','id'), COALESCE((SELECT MAX(id) FROM hr.job_levels),1));

    -- job_positions
    ALTER TABLE hr.job_positions ADD COLUMN new_id INT;
    INSERT INTO map_job_positions(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.job_positions;
    UPDATE hr.job_positions t SET new_id=m.new_id FROM map_job_positions m WHERE t.id=m.old_id;
    ALTER TABLE hr.job_positions ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.employee_assignments ADD COLUMN position_id_int INT;
    UPDATE hr.employee_assignments e SET position_id_int=m.new_id FROM map_job_positions m WHERE e.position_id=m.old_id;
    ALTER TABLE hr.salary_grades ADD COLUMN position_id_int INT;
    UPDATE hr.salary_grades s SET position_id_int=m.new_id FROM map_job_positions m WHERE s.position_id=m.old_id;
    ALTER TABLE hr.commission_eligibility_rules ADD COLUMN position_id_int INT;
    UPDATE hr.commission_eligibility_rules c SET position_id_int=m.new_id FROM map_job_positions m WHERE c.position_id=m.old_id;
    ALTER TABLE hr.job_positions DROP CONSTRAINT job_positions_pkey;
    ALTER TABLE hr.job_positions DROP COLUMN id;
    ALTER TABLE hr.job_positions RENAME COLUMN new_id TO id;
    ALTER TABLE hr.job_positions ADD PRIMARY KEY (id);
    ALTER TABLE hr.job_positions ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.job_positions','id'), COALESCE((SELECT MAX(id) FROM hr.job_positions),1));

    -- employment_types
    ALTER TABLE hr.employment_types ADD COLUMN new_id INT;
    INSERT INTO map_employment_types(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.employment_types;
    UPDATE hr.employment_types t SET new_id=m.new_id FROM map_employment_types m WHERE t.id=m.old_id;
    ALTER TABLE hr.employment_types ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.employee_contracts ADD COLUMN employment_type_id_int INT;
    UPDATE hr.employee_contracts e SET employment_type_id_int=m.new_id FROM map_employment_types m WHERE e.employment_type_id=m.old_id;
    ALTER TABLE hr.employment_types DROP CONSTRAINT employment_types_pkey;
    ALTER TABLE hr.employment_types DROP COLUMN id;
    ALTER TABLE hr.employment_types RENAME COLUMN new_id TO id;
    ALTER TABLE hr.employment_types ADD PRIMARY KEY (id);
    ALTER TABLE hr.employment_types ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.employment_types','id'), COALESCE((SELECT MAX(id) FROM hr.employment_types),1));

    -- salary_grades
    ALTER TABLE hr.salary_grades ADD COLUMN new_id INT;
    INSERT INTO map_salary_grades(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.salary_grades;
    UPDATE hr.salary_grades t SET new_id=m.new_id FROM map_salary_grades m WHERE t.id=m.old_id;
    ALTER TABLE hr.salary_grades ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.employee_salaries ADD COLUMN salary_grade_id_int INT;
    UPDATE hr.employee_salaries e SET salary_grade_id_int=m.new_id FROM map_salary_grades m WHERE e.salary_grade_id=m.old_id;
    ALTER TABLE hr.salary_grades DROP CONSTRAINT salary_grades_pkey;
    ALTER TABLE hr.salary_grades DROP COLUMN id;
    ALTER TABLE hr.salary_grades RENAME COLUMN new_id TO id;
    ALTER TABLE hr.salary_grades ADD PRIMARY KEY (id);
    ALTER TABLE hr.salary_grades ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.salary_grades','id'), COALESCE((SELECT MAX(id) FROM hr.salary_grades),1));

    -- allowance_types
    ALTER TABLE hr.allowance_types ADD COLUMN new_id INT;
    INSERT INTO map_allowance_types(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.allowance_types;
    UPDATE hr.allowance_types t SET new_id=m.new_id FROM map_allowance_types m WHERE t.id=m.old_id;
    ALTER TABLE hr.allowance_types ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.employee_allowances ADD COLUMN allowance_type_id_int INT;
    UPDATE hr.employee_allowances e SET allowance_type_id_int=m.new_id FROM map_allowance_types m WHERE e.allowance_type_id=m.old_id;
    ALTER TABLE hr.allowance_types DROP CONSTRAINT allowance_types_pkey;
    ALTER TABLE hr.allowance_types DROP COLUMN id;
    ALTER TABLE hr.allowance_types RENAME COLUMN new_id TO id;
    ALTER TABLE hr.allowance_types ADD PRIMARY KEY (id);
    ALTER TABLE hr.allowance_types ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.allowance_types','id'), COALESCE((SELECT MAX(id) FROM hr.allowance_types),1));

    -- commission_eligibility_rules
    ALTER TABLE hr.commission_eligibility_rules ADD COLUMN new_id INT;
    INSERT INTO map_commission_rules(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.commission_eligibility_rules;
    UPDATE hr.commission_eligibility_rules t SET new_id=m.new_id FROM map_commission_rules m WHERE t.id=m.old_id;
    ALTER TABLE hr.commission_eligibility_rules ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.commission_eligibility_rules DROP CONSTRAINT commission_eligibility_rules_pkey;
    ALTER TABLE hr.commission_eligibility_rules DROP COLUMN id;
    ALTER TABLE hr.commission_eligibility_rules RENAME COLUMN new_id TO id;
    ALTER TABLE hr.commission_eligibility_rules ADD PRIMARY KEY (id);
    ALTER TABLE hr.commission_eligibility_rules ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.commission_eligibility_rules','id'), COALESCE((SELECT MAX(id) FROM hr.commission_eligibility_rules),1));

    -- termination_reasons
    ALTER TABLE hr.termination_reasons ADD COLUMN new_id INT;
    INSERT INTO map_termination_reasons(old_id,new_id)
      SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, code)::int FROM hr.termination_reasons;
    UPDATE hr.termination_reasons t SET new_id=m.new_id FROM map_termination_reasons m WHERE t.id=m.old_id;
    ALTER TABLE hr.termination_reasons ALTER COLUMN new_id SET NOT NULL;
    ALTER TABLE hr.employee_terminations ADD COLUMN termination_reason_id_int INT;
    UPDATE hr.employee_terminations e SET termination_reason_id_int=m.new_id FROM map_termination_reasons m WHERE e.termination_reason_id=m.old_id;
    ALTER TABLE hr.termination_reasons DROP CONSTRAINT termination_reasons_pkey;
    ALTER TABLE hr.termination_reasons DROP COLUMN id;
    ALTER TABLE hr.termination_reasons RENAME COLUMN new_id TO id;
    ALTER TABLE hr.termination_reasons ADD PRIMARY KEY (id);
    ALTER TABLE hr.termination_reasons ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY;
    PERFORM setval(pg_get_serial_sequence('hr.termination_reasons','id'), COALESCE((SELECT MAX(id) FROM hr.termination_reasons),1));

    -- Swap FK columns in dependent tables
    -- employee_assignments
    ALTER TABLE hr.employee_assignments DROP COLUMN position_id;
    ALTER TABLE hr.employee_assignments RENAME COLUMN position_id_int TO position_id;
    ALTER TABLE hr.employee_assignments ALTER COLUMN position_id SET NOT NULL;
    ALTER TABLE hr.employee_assignments DROP COLUMN job_level_id;
    ALTER TABLE hr.employee_assignments RENAME COLUMN job_level_id_int TO job_level_id;

    -- salary_grades
    ALTER TABLE hr.salary_grades DROP COLUMN position_id;
    ALTER TABLE hr.salary_grades RENAME COLUMN position_id_int TO position_id;
    ALTER TABLE hr.salary_grades DROP COLUMN job_level_id;
    ALTER TABLE hr.salary_grades RENAME COLUMN job_level_id_int TO job_level_id;

    -- commission_eligibility_rules
    ALTER TABLE hr.commission_eligibility_rules DROP COLUMN position_id;
    ALTER TABLE hr.commission_eligibility_rules RENAME COLUMN position_id_int TO position_id;

    -- employee_contracts
    ALTER TABLE hr.employee_contracts DROP COLUMN employment_type_id;
    ALTER TABLE hr.employee_contracts RENAME COLUMN employment_type_id_int TO employment_type_id;
    ALTER TABLE hr.employee_contracts ALTER COLUMN employment_type_id SET NOT NULL;

    -- employee_salaries
    ALTER TABLE hr.employee_salaries DROP COLUMN salary_grade_id;
    ALTER TABLE hr.employee_salaries RENAME COLUMN salary_grade_id_int TO salary_grade_id;

    -- employee_allowances
    ALTER TABLE hr.employee_allowances DROP COLUMN allowance_type_id;
    ALTER TABLE hr.employee_allowances RENAME COLUMN allowance_type_id_int TO allowance_type_id;
    ALTER TABLE hr.employee_allowances ALTER COLUMN allowance_type_id SET NOT NULL;

    -- employee_terminations
    ALTER TABLE hr.employee_terminations DROP COLUMN termination_reason_id;
    ALTER TABLE hr.employee_terminations RENAME COLUMN termination_reason_id_int TO termination_reason_id;
    ALTER TABLE hr.employee_terminations ALTER COLUMN termination_reason_id SET NOT NULL;

    -- Recreate FKs
    ALTER TABLE hr.employee_assignments ADD CONSTRAINT employee_assignments_position_id_fkey FOREIGN KEY (position_id) REFERENCES hr.job_positions(id);
    ALTER TABLE hr.employee_assignments ADD CONSTRAINT employee_assignments_job_level_id_fkey FOREIGN KEY (job_level_id) REFERENCES hr.job_levels(id);
    ALTER TABLE hr.salary_grades ADD CONSTRAINT salary_grades_position_id_fkey FOREIGN KEY (position_id) REFERENCES hr.job_positions(id);
    ALTER TABLE hr.salary_grades ADD CONSTRAINT salary_grades_job_level_id_fkey FOREIGN KEY (job_level_id) REFERENCES hr.job_levels(id);
    ALTER TABLE hr.commission_eligibility_rules ADD CONSTRAINT commission_eligibility_rules_position_id_fkey FOREIGN KEY (position_id) REFERENCES hr.job_positions(id);
    ALTER TABLE hr.employee_contracts ADD CONSTRAINT employee_contracts_employment_type_id_fkey FOREIGN KEY (employment_type_id) REFERENCES hr.employment_types(id);
    ALTER TABLE hr.employee_salaries ADD CONSTRAINT employee_salaries_salary_grade_id_fkey FOREIGN KEY (salary_grade_id) REFERENCES hr.salary_grades(id);
    ALTER TABLE hr.employee_allowances ADD CONSTRAINT employee_allowances_allowance_type_id_fkey FOREIGN KEY (allowance_type_id) REFERENCES hr.allowance_types(id);
    ALTER TABLE hr.employee_terminations ADD CONSTRAINT employee_terminations_termination_reason_id_fkey FOREIGN KEY (termination_reason_id) REFERENCES hr.termination_reasons(id);

    -- helpful indexes (idempotent)
    CREATE INDEX IF NOT EXISTS idx_employee_assignments_position ON hr.employee_assignments(position_id);
    CREATE INDEX IF NOT EXISTS idx_employee_assignments_job_level ON hr.employee_assignments(job_level_id);
  END IF;
END $$;

COMMIT;
