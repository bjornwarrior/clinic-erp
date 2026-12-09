-- HR module seed (idempotent). Safe to run multiple times.
-- Compatible with HR schema (INT master/lookup IDs, UUID core/transaction IDs). Upserts by natural keys/codes/fixed UUIDs.
BEGIN;

-- Ensure baseline master lookups exist (idempotent by code)
INSERT INTO hr.job_levels (code, name, level_order, is_active)
VALUES
  ('LVL-JR','Junior / Associate',1,true),
  ('LVL-SR','Senior Specialist',2,true),
  ('LVL-LEAD','Team Lead / Spv',3,true)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, level_order=EXCLUDED.level_order, is_active=EXCLUDED.is_active, updated_at=NOW();

INSERT INTO hr.job_positions (code, name, department_id, job_category, is_active)
VALUES
  ('POS-DOC','Aesthetic Doctor & Dermatologist',NULL,'MEDICAL',true),
  ('POS-THR','Aesthetician / Beauty Therapist',NULL,'MEDICAL',true),
  ('POS-NRS','Aesthetic Clinical Nurse',NULL,'MEDICAL',true),
  ('POS-BC','Beauty Consultant (Sales)',NULL,'OPERATIONAL',true),
  ('POS-CSH','Front Office & Cashier',NULL,'OPERATIONAL',true)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, job_category=EXCLUDED.job_category, is_active=EXCLUDED.is_active, updated_at=NOW();

INSERT INTO hr.employment_types (code, name, is_contract_based, is_active)
VALUES
  ('PKWTT','Karyawan Tetap (PKWTT)',false,true),
  ('PKWT','Karyawan Kontrak Waktu Tertentu',true,true),
  ('PROBATION','Masa Percobaan (3 Bulan)',true,true)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, is_contract_based=EXCLUDED.is_contract_based, is_active=EXCLUDED.is_active;

INSERT INTO hr.termination_reasons (code, name, reason_category, is_active)
VALUES
  ('RESIGN_PERSONAL','Pengunduran Diri Atas Kemauan Sendiri','RESIGNATION',true),
  ('CONTRACT_END','Berakhirnya Masa Kontrak PKWT','TERMINATION',true),
  ('MUTUAL_AGREE','Kesepakatan Bersama (PB)','OTHER',true)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, reason_category=EXCLUDED.reason_category, is_active=EXCLUDED.is_active;

INSERT INTO hr.allowance_types (code, name, allowance_category, is_taxable, is_active)
VALUES
  ('ALW-MAKAN','Tunjangan Uang Makan Harian','FIXED',false,true),
  ('ALW-TRANSPORT','Tunjangan Transport Lintas Cabang','FIXED',false,true),
  ('ALW-PROFESI','Tunjangan Lisensi Profesi Medis','FIXED',true,true)
ON CONFLICT (code) DO UPDATE SET name=EXCLUDED.name, allowance_category=EXCLUDED.allowance_category, is_taxable=EXCLUDED.is_taxable, is_active=EXCLUDED.is_active, updated_at=NOW();

-- Salary grades / commission rules by code
UPDATE hr.salary_grades sg SET position_id=p.id, job_level_id=jl.id, min_salary=15000000, max_salary=30000000, is_active=true, updated_at=NOW()
FROM hr.job_positions p, hr.job_levels jl WHERE sg.code='SG-DOC-SR' AND p.code='POS-DOC' AND jl.code='LVL-SR';
INSERT INTO hr.salary_grades (code, position_id, job_level_id, min_salary, max_salary, currency_id, is_active)
SELECT 'SG-DOC-SR', p.id, jl.id, 15000000, 30000000, NULL, true
FROM hr.job_positions p, hr.job_levels jl
WHERE p.code='POS-DOC' AND jl.code='LVL-SR' AND NOT EXISTS (SELECT 1 FROM hr.salary_grades WHERE code='SG-DOC-SR');

UPDATE hr.salary_grades sg SET position_id=p.id, job_level_id=jl.id, min_salary=5000000, max_salary=9000000, is_active=true, updated_at=NOW()
FROM hr.job_positions p, hr.job_levels jl WHERE sg.code='SG-NRS-JR' AND p.code='POS-NRS' AND jl.code='LVL-JR';
INSERT INTO hr.salary_grades (code, position_id, job_level_id, min_salary, max_salary, currency_id, is_active)
SELECT 'SG-NRS-JR', p.id, jl.id, 5000000, 9000000, NULL, true
FROM hr.job_positions p, hr.job_levels jl
WHERE p.code='POS-NRS' AND jl.code='LVL-JR' AND NOT EXISTS (SELECT 1 FROM hr.salary_grades WHERE code='SG-NRS-JR');

UPDATE hr.commission_eligibility_rules r SET name='Doctor Commission Seed', role_type='DOCTOR', position_id=p.id, min_tenure_months=3, min_target_amount=0, is_active=true, updated_at=NOW()
FROM hr.job_positions p WHERE r.code='DOC-COMM-SEED' AND p.code='POS-DOC';
INSERT INTO hr.commission_eligibility_rules (code, name, role_type, position_id, min_tenure_months, min_target_amount, is_active)
SELECT 'DOC-COMM-SEED','Doctor Commission Seed','DOCTOR', p.id, 3, 0, true
FROM hr.job_positions p WHERE p.code='POS-DOC' AND NOT EXISTS (SELECT 1 FROM hr.commission_eligibility_rules WHERE code='DOC-COMM-SEED');

DO $$
DECLARE
  v_company_id INT;
  v_outlet1 INT;
  v_outlet2 INT;
  v_pos_doc INT; v_pos_nrs INT; v_pos_thr INT; v_pos_csh INT; v_pos_bc INT;
  v_lvl_jr INT; v_lvl_sr INT; v_lvl_lead INT;
  v_emp_pkwtt INT; v_emp_pkwt INT; v_emp_prob INT;
  v_reason_resign INT; v_reason_end INT;
  v_alw_makan INT; v_alw_transport INT;
  v_grade_doc INT; v_grade_nrs INT;
BEGIN
  SELECT id INTO v_company_id FROM master.companies ORDER BY id LIMIT 1;
  IF v_company_id IS NULL THEN v_company_id := 1; END IF;
  SELECT id INTO v_outlet1 FROM master.outlets ORDER BY id LIMIT 1;
  SELECT id INTO v_outlet2 FROM master.outlets ORDER BY id OFFSET 1 LIMIT 1;
  IF v_outlet1 IS NULL THEN v_outlet1 := 1; END IF;
  IF v_outlet2 IS NULL THEN v_outlet2 := v_outlet1; END IF;

  SELECT id INTO v_pos_doc FROM hr.job_positions WHERE code='POS-DOC';
  SELECT id INTO v_pos_nrs FROM hr.job_positions WHERE code='POS-NRS';
  SELECT id INTO v_pos_thr FROM hr.job_positions WHERE code='POS-THR';
  SELECT id INTO v_pos_csh FROM hr.job_positions WHERE code='POS-CSH';
  SELECT id INTO v_pos_bc  FROM hr.job_positions WHERE code='POS-BC';
  SELECT id INTO v_lvl_jr FROM hr.job_levels WHERE code='LVL-JR';
  SELECT id INTO v_lvl_sr FROM hr.job_levels WHERE code='LVL-SR';
  SELECT id INTO v_lvl_lead FROM hr.job_levels WHERE code='LVL-LEAD';
  SELECT id INTO v_emp_pkwtt FROM hr.employment_types WHERE code='PKWTT';
  SELECT id INTO v_emp_pkwt FROM hr.employment_types WHERE code='PKWT';
  SELECT id INTO v_emp_prob FROM hr.employment_types WHERE code='PROBATION';
  SELECT id INTO v_reason_resign FROM hr.termination_reasons WHERE code='RESIGN_PERSONAL';
  SELECT id INTO v_reason_end FROM hr.termination_reasons WHERE code='CONTRACT_END';
  SELECT id INTO v_alw_makan FROM hr.allowance_types WHERE code='ALW-MAKAN';
  SELECT id INTO v_alw_transport FROM hr.allowance_types WHERE code='ALW-TRANSPORT';
  SELECT id INTO v_grade_doc FROM hr.salary_grades WHERE code='SG-DOC-SR';
  SELECT id INTO v_grade_nrs FROM hr.salary_grades WHERE code='SG-NRS-JR';

  INSERT INTO hr.employees (id, employee_number, user_id, company_id, home_outlet_id, full_name, legal_name, nickname, email, phone_number, birth_date, gender, marital_status, photo_url, image_url_person, employment_status, joined_at, resigned_at, is_active)
  VALUES
    ('11111111-1111-1111-1111-111111111111','EMP-SEED-001',NULL,v_company_id,v_outlet1,'Dr. Andi Pratama','Andi Pratama','Andi','andi.pratama@example.com','081200000001','1988-01-10','MALE','MARRIED',NULL,NULL,'ACTIVE','2024-01-01',NULL,true),
    ('22222222-2222-2222-2222-222222222222','EMP-SEED-002',NULL,v_company_id,v_outlet1,'Siti Rahmawati','Siti Rahmawati','Siti','siti.rahma@example.com','081200000002','1992-05-12','FEMALE','SINGLE',NULL,NULL,'ACTIVE','2024-03-01',NULL,true),
    ('33333333-3333-3333-3333-333333333333','EMP-SEED-003',NULL,v_company_id,v_outlet2,'Budi Santoso','Budi Santoso','Budi','budi.santoso@example.com','081200000003','1990-08-20','MALE','MARRIED',NULL,NULL,'PROBATION','2025-12-01',NULL,true),
    ('44444444-4444-4444-4444-444444444444','EMP-SEED-004',NULL,v_company_id,v_outlet1,'Rina Lestari','Rina Lestari','Rina','rina.lestari@example.com','081200000004','1995-02-14','FEMALE','SINGLE',NULL,NULL,'ON_LEAVE','2023-07-01',NULL,true),
    ('55555555-5555-5555-5555-555555555555','EMP-SEED-005',NULL,v_company_id,v_outlet2,'Dewi Kartika','Dewi Kartika','Dewi','dewi.kartika@example.com','081200000005','1985-11-03','FEMALE','MARRIED',NULL,NULL,'RESIGNED','2022-01-15','2026-01-31',false),
    ('66666666-6666-6666-6666-666666666666','EMP-SEED-006',NULL,v_company_id,v_outlet1,'Agus Firmansyah','Agus Firmansyah','Agus','agus.firmansyah@example.com','081200000006','1987-09-09','MALE','MARRIED',NULL,NULL,'TERMINATED','2021-06-01','2026-02-28',false)
  ON CONFLICT (id) DO UPDATE SET
    employee_number=EXCLUDED.employee_number, company_id=EXCLUDED.company_id, home_outlet_id=EXCLUDED.home_outlet_id,
    full_name=EXCLUDED.full_name, legal_name=EXCLUDED.legal_name, nickname=EXCLUDED.nickname,
    email=EXCLUDED.email, phone_number=EXCLUDED.phone_number, birth_date=EXCLUDED.birth_date, gender=EXCLUDED.gender,
    marital_status=EXCLUDED.marital_status, photo_url=EXCLUDED.photo_url, image_url_person=EXCLUDED.image_url_person,
    employment_status=EXCLUDED.employment_status, joined_at=EXCLUDED.joined_at, resigned_at=EXCLUDED.resigned_at,
    is_active=EXCLUDED.is_active, updated_at=NOW();

  INSERT INTO hr.employee_personal_details (id, employee_id, nik, npwp, bpjs_kesehatan_no, bpjs_ketenagakerjaan_no, bank_id, bank_account_number, bank_account_name, emergency_contact_name, emergency_contact_phone)
  VALUES
    ('a1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111','3171000000000001','12.345.678.9-012.000','0001112221','9001112221',NULL,'1234567890','ANDI PRATAMA','Rina Pratama','081299900001'),
    ('a2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222','3171000000000002','12.345.678.9-012.001','0001112222','9001112222',NULL,'1234567891','SITI RAHMAWATI','Budi Rahman','081299900002'),
    ('a3333333-3333-3333-3333-333333333333','33333333-3333-3333-3333-333333333333','3171000000000003',NULL,'0001112223','9001112223',NULL,'1234567892','BUDI SANTOSO','Ani Santoso','081299900003'),
    ('a4444444-4444-4444-4444-444444444444','44444444-4444-4444-4444-444444444444','3171000000000004',NULL,'0001112224','9001112224',NULL,'1234567893','RINA LESTARI','Dedi Lestari','081299900004'),
    ('a5555555-5555-5555-5555-555555555555','55555555-5555-5555-5555-555555555555','3171000000000005',NULL,'0001112225','9001112225',NULL,'1234567894','DEWI KARTIKA','Eko Kartika','081299900005'),
    ('a6666666-6666-6666-6666-666666666666','66666666-6666-6666-6666-666666666666','3171000000000006',NULL,'0001112226','9001112226',NULL,'1234567895','AGUS FIRMANSYAH','Wati Agus','081299900006')
  ON CONFLICT (employee_id) DO UPDATE SET
    nik=EXCLUDED.nik,npwp=EXCLUDED.npwp,bpjs_kesehatan_no=EXCLUDED.bpjs_kesehatan_no,bpjs_ketenagakerjaan_no=EXCLUDED.bpjs_ketenagakerjaan_no,
    bank_id=EXCLUDED.bank_id,bank_account_number=EXCLUDED.bank_account_number,bank_account_name=EXCLUDED.bank_account_name,
    emergency_contact_name=EXCLUDED.emergency_contact_name,emergency_contact_phone=EXCLUDED.emergency_contact_phone,updated_at=NOW();

  INSERT INTO hr.employee_addresses (id, employee_id, address_type, region_id, address, postal_code, is_primary)
  VALUES
    ('b1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111','DOMICILE',NULL,'Jl. Melati No. 1 Jakarta','10110',true),
    ('b2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222','DOMICILE',NULL,'Jl. Mawar No. 2 Jakarta','10120',true),
    ('b3333333-3333-3333-3333-333333333333','33333333-3333-3333-3333-333333333333','DOMICILE',NULL,'Jl. Kenanga No. 3 Depok','16411',true),
    ('b4444444-4444-4444-4444-444444444444','44444444-4444-4444-4444-444444444444','DOMICILE',NULL,'Jl. Anggrek No. 4 Bekasi','17111',true),
    ('b5555555-5555-5555-5555-555555555555','55555555-5555-5555-5555-555555555555','DOMICILE',NULL,'Jl. Flamboyan No. 5 Bogor','16111',true),
    ('b6666666-6666-6666-6666-666666666666','66666666-6666-6666-6666-666666666666','DOMICILE',NULL,'Jl. Cempaka No. 6 Tangerang','15111',true)
  ON CONFLICT (id) DO UPDATE SET address_type=EXCLUDED.address_type,region_id=EXCLUDED.region_id,address=EXCLUDED.address,postal_code=EXCLUDED.postal_code,is_primary=EXCLUDED.is_primary,updated_at=NOW();

  INSERT INTO hr.employee_families (id, employee_id, relation, full_name, birth_date, nik, is_tax_dependent)
  VALUES
    ('c1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111','SPOUSE','Rina Pratama','1990-04-01',NULL,true),
    ('c2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222','PARENT','Ibu Siti','1968-01-01',NULL,false),
    ('c3333333-3333-3333-3333-333333333333','33333333-3333-3333-3333-333333333333','SPOUSE','Ani Santoso','1991-07-07',NULL,true)
  ON CONFLICT (id) DO UPDATE SET relation=EXCLUDED.relation,full_name=EXCLUDED.full_name,birth_date=EXCLUDED.birth_date,nik=EXCLUDED.nik,is_tax_dependent=EXCLUDED.is_tax_dependent,updated_at=NOW();

  INSERT INTO hr.employee_assignments (id, employee_id, outlet_id, position_id, job_level_id, is_primary, effective_from, effective_to, is_active)
  VALUES
    ('d1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111',v_outlet1,v_pos_doc,v_lvl_sr,true,'2024-01-01',NULL,true),
    ('d1111111-1111-1111-1111-222222222222','11111111-1111-1111-1111-111111111111',v_outlet2,v_pos_doc,v_lvl_sr,false,'2024-06-01',NULL,true),
    ('d2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222',v_outlet1,v_pos_nrs,v_lvl_jr,true,'2024-03-01',NULL,true),
    ('d3333333-3333-3333-3333-333333333333','33333333-3333-3333-3333-333333333333',v_outlet2,v_pos_thr,v_lvl_jr,true,'2025-12-01',NULL,true),
    ('d4444444-4444-4444-4444-444444444444','44444444-4444-4444-4444-444444444444',v_outlet1,v_pos_csh,v_lvl_jr,true,'2023-07-01',NULL,true),
    ('d5555555-5555-5555-5555-555555555555','55555555-5555-5555-5555-555555555555',v_outlet2,v_pos_bc,v_lvl_lead,true,'2022-01-15','2026-01-31',false),
    ('d6666666-6666-6666-6666-666666666666','66666666-6666-6666-6666-666666666666',v_outlet1,v_pos_bc,v_lvl_jr,true,'2021-06-01','2026-02-28',false)
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,outlet_id=EXCLUDED.outlet_id,position_id=EXCLUDED.position_id,job_level_id=EXCLUDED.job_level_id,is_primary=EXCLUDED.is_primary,effective_from=EXCLUDED.effective_from,effective_to=EXCLUDED.effective_to,is_active=EXCLUDED.is_active,updated_at=NOW();

  INSERT INTO hr.employee_contracts (id, employee_id, employment_type_id, contract_number, start_date, end_date, renewal_count, status, document_url)
  VALUES
    ('e1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111',v_emp_pkwtt,'CTR-SEED-001','2024-01-01',NULL,0,'ACTIVE',NULL),
    ('e2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222',v_emp_pkwtt,'CTR-SEED-002','2024-03-01',NULL,0,'ACTIVE',NULL),
    ('e3333333-3333-3333-3333-333333333333','33333333-3333-3333-3333-333333333333',v_emp_prob,'CTR-SEED-003','2025-12-01','2026-06-01',0,'ACTIVE',NULL),
    ('e4444444-4444-4444-4444-444444444444','44444444-4444-4444-4444-444444444444',v_emp_pkwt,'CTR-SEED-004','2023-07-01','2026-07-01',1,'ACTIVE',NULL),
    ('e5555555-5555-5555-5555-555555555555','55555555-5555-5555-5555-555555555555',v_emp_pkwtt,'CTR-SEED-005','2022-01-15','2026-01-31',0,'EXPIRED',NULL),
    ('e6666666-6666-6666-6666-666666666666','66666666-6666-6666-6666-666666666666',v_emp_pkwt,'CTR-SEED-006','2021-06-01','2026-02-28',0,'TERMINATED',NULL)
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,employment_type_id=EXCLUDED.employment_type_id,contract_number=EXCLUDED.contract_number,start_date=EXCLUDED.start_date,end_date=EXCLUDED.end_date,renewal_count=EXCLUDED.renewal_count,status=EXCLUDED.status,document_url=EXCLUDED.document_url,updated_at=NOW();

  INSERT INTO hr.employee_work_experiences (id, employee_id, company_name, position, start_date, end_date, description)
  VALUES
    ('f1111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111','Klinik Sehat','Dokter Umum','2018-01-01','2023-12-31','Praktik umum'),
    ('f2222222-2222-2222-2222-222222222222','22222222-2222-2222-2222-222222222222','RS Harapan','Perawat','2019-01-01','2024-02-28','Rawat jalan')
  ON CONFLICT (id) DO UPDATE SET company_name=EXCLUDED.company_name,position=EXCLUDED.position,start_date=EXCLUDED.start_date,end_date=EXCLUDED.end_date,description=EXCLUDED.description,updated_at=NOW();

  INSERT INTO hr.employee_schedule_configs (id, employee_id, outlet_id, work_days_per_week, work_days, max_weekly_hours, default_start_time, default_end_time, is_flexible_shift, effective_from, effective_to, is_active, notes)
  VALUES
    ('a1b2c3d4-1111-4111-8111-111111111111','11111111-1111-1111-1111-111111111111',v_outlet1,5,ARRAY[1,2,3,4,5]::smallint[],40,'08:00','17:00',false,'2024-01-01',NULL,true,'Jadwal dokter utama'),
    ('a1b2c3d4-2222-4222-8222-222222222222','22222222-2222-2222-2222-222222222222',v_outlet1,5,ARRAY[1,2,3,4,5]::smallint[],40,'08:00','17:00',false,'2024-03-01',NULL,true,'Jadwal perawat')
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,outlet_id=EXCLUDED.outlet_id,work_days_per_week=EXCLUDED.work_days_per_week,work_days=EXCLUDED.work_days,max_weekly_hours=EXCLUDED.max_weekly_hours,default_start_time=EXCLUDED.default_start_time,default_end_time=EXCLUDED.default_end_time,is_flexible_shift=EXCLUDED.is_flexible_shift,effective_from=EXCLUDED.effective_from,effective_to=EXCLUDED.effective_to,is_active=EXCLUDED.is_active,notes=EXCLUDED.notes,updated_at=NOW();

  INSERT INTO hr.medical_practitioner_details (id, employee_id, str_number, str_expiry_date, sip_number, sip_expiry_date, is_doctor, is_therapist)
  VALUES ('a1b2c3d4-3333-4333-8333-333333333333','11111111-1111-1111-1111-111111111111','STR-SEED-001','2028-12-31','SIP-SEED-001','2027-12-31',true,false)
  ON CONFLICT (employee_id) DO UPDATE SET str_number=EXCLUDED.str_number,str_expiry_date=EXCLUDED.str_expiry_date,sip_number=EXCLUDED.sip_number,sip_expiry_date=EXCLUDED.sip_expiry_date,is_doctor=EXCLUDED.is_doctor,is_therapist=EXCLUDED.is_therapist,updated_at=NOW();

  INSERT INTO hr.practitioner_schedules_config (id, employee_id, outlet_id, max_daily_slots, max_weekly_hours, day_of_week, start_time, end_time, is_active)
  VALUES ('a1b2c3d4-4444-4444-8444-444444444444','11111111-1111-1111-1111-111111111111',v_outlet1,12,40,1,'08:00','12:00',true)
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,outlet_id=EXCLUDED.outlet_id,max_daily_slots=EXCLUDED.max_daily_slots,max_weekly_hours=EXCLUDED.max_weekly_hours,day_of_week=EXCLUDED.day_of_week,start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_active=EXCLUDED.is_active,updated_at=NOW();

  INSERT INTO hr.employee_certifications (id, employee_id, certificate_name, issuer, certificate_number, issued_at, expiry_date, document_url)
  VALUES ('a1b2c3d4-5555-4555-8555-555555555555','11111111-1111-1111-1111-111111111111','ACLS','IDI','CERT-001','2024-01-01','2027-01-01',NULL)
  ON CONFLICT (id) DO UPDATE SET certificate_name=EXCLUDED.certificate_name,issuer=EXCLUDED.issuer,certificate_number=EXCLUDED.certificate_number,issued_at=EXCLUDED.issued_at,expiry_date=EXCLUDED.expiry_date,document_url=EXCLUDED.document_url,updated_at=NOW();

  INSERT INTO hr.employee_educations (id, employee_id, institution_name, degree, major, start_year, end_year, is_graduated)
  VALUES ('a1b2c3d4-6666-4666-8666-666666666666','11111111-1111-1111-1111-111111111111','Universitas Indonesia','S.Ked','Kedokteran',2006,2012,true)
  ON CONFLICT (id) DO UPDATE SET institution_name=EXCLUDED.institution_name,degree=EXCLUDED.degree,major=EXCLUDED.major,start_year=EXCLUDED.start_year,end_year=EXCLUDED.end_year,is_graduated=EXCLUDED.is_graduated;

  -- keep one active salary per employee (partial unique index uk_emp_salaries_active)
  UPDATE hr.employee_salaries SET is_active=false, updated_at=NOW()
  WHERE employee_id IN ('11111111-1111-1111-1111-111111111111','22222222-2222-2222-2222-222222222222','33333333-3333-3333-3333-333333333333')
    AND id NOT IN ('a1b2c3d4-7777-4777-8777-777777777771','a1b2c3d4-7777-4777-8777-777777777772','a1b2c3d4-7777-4777-8777-777777777773')
    AND is_active=true;
  INSERT INTO hr.employee_salaries (id, employee_id, salary_grade_id, basic_salary, currency_id, effective_from, effective_to, is_active)
  VALUES
    ('a1b2c3d4-7777-4777-8777-777777777771','11111111-1111-1111-1111-111111111111',v_grade_doc,20000000,NULL,'2024-01-01',NULL,true),
    ('a1b2c3d4-7777-4777-8777-777777777772','22222222-2222-2222-2222-222222222222',v_grade_nrs,8000000,NULL,'2024-03-01',NULL,true),
    ('a1b2c3d4-7777-4777-8777-777777777773','33333333-3333-3333-3333-333333333333',v_grade_nrs,7000000,NULL,'2025-12-01',NULL,true)
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,salary_grade_id=EXCLUDED.salary_grade_id,basic_salary=EXCLUDED.basic_salary,currency_id=EXCLUDED.currency_id,effective_from=EXCLUDED.effective_from,effective_to=EXCLUDED.effective_to,is_active=EXCLUDED.is_active,updated_at=NOW();

  INSERT INTO hr.employee_allowances (id, employee_id, allowance_type_id, amount, currency_id, effective_from, effective_to, is_active)
  VALUES
    ('a1b2c3d4-8888-4888-8888-888888888881','11111111-1111-1111-1111-111111111111',v_alw_makan,750000,NULL,'2024-01-01',NULL,true),
    ('a1b2c3d4-8888-4888-8888-888888888882','22222222-2222-2222-2222-222222222222',v_alw_transport,500000,NULL,'2024-03-01',NULL,true)
  ON CONFLICT (id) DO UPDATE SET employee_id=EXCLUDED.employee_id,allowance_type_id=EXCLUDED.allowance_type_id,amount=EXCLUDED.amount,currency_id=EXCLUDED.currency_id,effective_from=EXCLUDED.effective_from,effective_to=EXCLUDED.effective_to,is_active=EXCLUDED.is_active,updated_at=NOW();

  INSERT INTO hr.performance_appraisals (id, employee_id, reviewer_employee_id, appraisal_period, score, rating, notes, reviewed_at)
  VALUES ('a1b2c3d4-9999-4999-8999-999999999991','22222222-2222-2222-2222-222222222222','11111111-1111-1111-1111-111111111111','2025-H2',90.00,'A','Kinerja sangat baik',NOW())
  ON CONFLICT (id) DO UPDATE SET reviewer_employee_id=EXCLUDED.reviewer_employee_id,appraisal_period=EXCLUDED.appraisal_period,score=EXCLUDED.score,rating=EXCLUDED.rating,notes=EXCLUDED.notes,reviewed_at=EXCLUDED.reviewed_at;

  INSERT INTO hr.disciplinary_actions (id, employee_id, action_type, reason, action_date, issued_by_employee_id, document_url)
  VALUES ('a1b2c3d4-aaaa-4aaa-8aaa-aaaaaaaaaaa1','66666666-6666-6666-6666-666666666666','SP1','Pelanggaran prosedur','2025-12-01','11111111-1111-1111-1111-111111111111',NULL)
  ON CONFLICT (id) DO UPDATE SET action_type=EXCLUDED.action_type,reason=EXCLUDED.reason,action_date=EXCLUDED.action_date,issued_by_employee_id=EXCLUDED.issued_by_employee_id,document_url=EXCLUDED.document_url;

  INSERT INTO hr.employee_terminations (id, employee_id, termination_reason_id, termination_date, last_working_date, severance_amount, handover_notes, exit_clearance_status)
  VALUES
    ('a1b2c3d4-bbbb-4bbb-8bbb-bbbbbbbbbbb1','55555555-5555-5555-5555-555555555555',v_reason_resign,'2026-01-31','2026-01-31',0,'Handover selesai','CLEARED'),
    ('a1b2c3d4-bbbb-4bbb-8bbb-bbbbbbbbbbb2','66666666-6666-6666-6666-666666666666',v_reason_end,'2026-02-28','2026-02-28',0,'Kontrak berakhir','CLEARED')
  ON CONFLICT (employee_id) DO UPDATE SET termination_reason_id=EXCLUDED.termination_reason_id,termination_date=EXCLUDED.termination_date,last_working_date=EXCLUDED.last_working_date,severance_amount=EXCLUDED.severance_amount,handover_notes=EXCLUDED.handover_notes,exit_clearance_status=EXCLUDED.exit_clearance_status,updated_at=NOW();
END $$;

INSERT INTO logs.hr_audit_logs (entity_type, entity_id, employee_id, action, actor_user_id, changed_fields, old_values, new_values, reason)
SELECT 'EMPLOYEE','11111111-1111-1111-1111-111111111111','11111111-1111-1111-1111-111111111111','CREATED',NULL,ARRAY['full_name','employment_status'],NULL,'{"full_name":"Dr. Andi Pratama","employment_status":"ACTIVE"}'::jsonb,'initial seed by seed-script'
WHERE NOT EXISTS (SELECT 1 FROM logs.hr_audit_logs WHERE entity_type='EMPLOYEE' AND entity_id='11111111-1111-1111-1111-111111111111' AND action='CREATED' AND reason='initial seed by seed-script');

INSERT INTO logs.hr_audit_logs (entity_type, entity_id, employee_id, action, actor_user_id, changed_fields, old_values, new_values, reason)
SELECT 'EMPLOYEE_SCHEDULE_CONFIG','a1b2c3d4-1111-4111-8111-111111111111','11111111-1111-1111-1111-111111111111','CREATED',NULL,ARRAY['work_days_per_week','work_days'],NULL,'{"work_days_per_week":5,"work_days":[1,2,3,4,5]}'::jsonb,'initial seed by seed-script'
WHERE NOT EXISTS (SELECT 1 FROM logs.hr_audit_logs WHERE entity_type='EMPLOYEE_SCHEDULE_CONFIG' AND entity_id='a1b2c3d4-1111-4111-8111-111111111111' AND action='CREATED' AND reason='initial seed by seed-script');

COMMIT;
