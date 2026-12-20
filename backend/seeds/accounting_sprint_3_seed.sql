-- =============================================================================
-- SEEDER PRD-018 — FONDASI AKUNTANSI, COA KLINIK, PERIODE & ACCOUNT MAPPINGS
-- Idempoten: seluruh INSERT memakai ON CONFLICT / NOT EXISTS / DO NOTHING.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. MASTER REFERENSI KEUANGAN (METODE BAYAR, BANK, GATEWAY, TARIF PAJAK)
-- -----------------------------------------------------------------------------
INSERT INTO master.payment_methods (code, name, method_type, is_active) VALUES
    ('CASH',          'Tunai',              'CASH',     true),
    ('BANK_TRANSFER', 'Transfer Bank',      'TRANSFER', true),
    ('QRIS',          'QRIS',               'QRIS',     true),
    ('EDC',           'Kartu Debit / EDC',  'EDC',      true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    method_type = EXCLUDED.method_type,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO master.banks (bank_code, name, swift_code, is_active) VALUES
    ('BCA',     'PT Bank Central Asia Tbk', 'CENAIDJA', true),
    ('MANDIRI', 'PT Bank Mandiri Tbk',      'BMRIIDJA', true),
    ('BRI',     'PT Bank Rakyat Indonesia', 'BRINIDJA', true)
ON CONFLICT (bank_code) DO UPDATE SET
    name = EXCLUDED.name,
    swift_code = EXCLUDED.swift_code,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO master.payment_gateways (code, name, provider_type, is_active) VALUES
    ('QRIS_NATIONAL', 'QRIS Nasional',     'QRIS', true),
    ('EDC_BCA',       'EDC Bank BCA',      'EDC',  true)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    provider_type = EXCLUDED.provider_type,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

INSERT INTO master.tax_rates (tax_code, name, rate, effective_from, is_active) VALUES
    ('PPN_11',  'PPN 11%',           11.0000, DATE '2025-01-01', true),
    ('PPH23_2', 'PPh Pasal 23 2%',    2.0000, DATE '2025-01-01', true)
ON CONFLICT (tax_code) DO UPDATE SET
    name = EXCLUDED.name,
    rate = EXCLUDED.rate,
    effective_from = EXCLUDED.effective_from,
    is_active = true;

-- -----------------------------------------------------------------------------
-- 2. BAGAN AKUN (MASTER.CHART_OF_ACCOUNTS) DASAR KLINIK
-- -----------------------------------------------------------------------------
INSERT INTO master.chart_of_accounts
    (account_code, account_name, account_type, is_posting, normal_balance,
     account_subtype, is_system_account, is_active)
VALUES
    ('1000', 'Kas Operasional',                    'ASSET',     true, 'DEBIT',  'CASH',                true, true),
    ('1001', 'Bank Operasional',                   'ASSET',     true, 'DEBIT',  'CASH_BANK',           true, true),
    ('1100', 'Persediaan Barang',                  'ASSET',     true, 'DEBIT',  'INVENTORY',           true, true),
    ('1101', 'Persediaan Produk Jadi',             'ASSET',     true, 'DEBIT',  'INVENTORY',           true, true),
    ('1102', 'Persediaan Bahan Baku',              'ASSET',     true, 'DEBIT',  'INVENTORY',           true, true),
    ('1200', 'Aset Tetap Perangkat & Alat Medis',  'ASSET',     true, 'DEBIT',  'FIXED_ASSET',         true, true),
    ('1300', 'PPN Masukan',                        'ASSET',     true, 'DEBIT',  'VAT_INPUT',           true, true),
    ('2000', 'Utang Usaha Pemasok',                'LIABILITY', true, 'CREDIT', 'AP_VENDOR',           true, true),
    ('2100', 'Jembatan Barang Diterima (GR/IR)',   'LIABILITY', true, 'CREDIT', 'CLEARING',            true, true),
    ('2110', 'Akrual Ongkos Kirim',                'LIABILITY', true, 'CREDIT', 'ACCRUAL',             true, true),
    ('2200', 'Utang PPh Pasal 23',                 'LIABILITY', true, 'CREDIT', 'TAX_PAYABLE',         true, true),
    ('2300', 'PPN Keluaran',                       'LIABILITY', true, 'CREDIT', 'VAT_OUTPUT',          true, true),
    ('3100', 'Modal Disetor',                      'EQUITY',    true, 'CREDIT', 'PAID_IN_CAPITAL',     true, true),
    ('4000', 'Pendapatan Tindakan & Penjualan',    'REVENUE',   true, 'CREDIT', 'OPERATING_REVENUE',   true, true),
    ('5000', 'Harga Pokok Penjualan',              'EXPENSE',   true, 'DEBIT',  'COGS',                true, true),
    ('5100', 'Beban Pemusnahan Persediaan',        'EXPENSE',   true, 'DEBIT',  'WRITE_OFF_EXPENSE',   true, true),
    ('5200', 'Beban Selisih Stock Opname',         'EXPENSE',   true, 'DEBIT',  'INVENTORY_VARIANCE',  true, true),
    ('5300', 'Beban Pemeliharaan Perangkat',       'EXPENSE',   true, 'DEBIT',  'OPERATING_EXPENSE',   true, true),
    ('5400', 'Beban Ongkos Kirim & Selisih',       'EXPENSE',   true, 'DEBIT',  'FREIGHT_EXPENSE',     true, true)
ON CONFLICT (account_code) DO UPDATE SET
    account_name = EXCLUDED.account_name,
    account_type = EXCLUDED.account_type,
    is_posting = EXCLUDED.is_posting,
    normal_balance = EXCLUDED.normal_balance,
    account_subtype = EXCLUDED.account_subtype,
    is_system_account = EXCLUDED.is_system_account,
    is_active = true,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. TAHUN BUKU & PERIODE BULANAN (2024–2030, seluruhnya OPEN)
-- -----------------------------------------------------------------------------
INSERT INTO accounting.fiscal_years (company_id, year_number, start_date, end_date, status)
SELECT c.id, y.year_number,
       make_date(y.year_number, 1, 1),
       make_date(y.year_number, 12, 31),
       'OPEN'
FROM master.companies c
CROSS JOIN generate_series(2024, 2030) AS y(year_number)
ON CONFLICT (company_id, year_number) DO NOTHING;

INSERT INTO accounting.accounting_periods
    (fiscal_year_id, company_id, period_month, start_date, end_date, status)
SELECT fy.id, fy.company_id, m.month_number,
       make_date(fy.year_number, m.month_number, 1),
       (make_date(fy.year_number, m.month_number, 1) + INTERVAL '1 month - 1 day')::date,
       'OPEN'
FROM accounting.fiscal_years fy
CROSS JOIN generate_series(1, 12) AS m(month_number)
ON CONFLICT (fiscal_year_id, period_month) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 4. ACCOUNT MAPPINGS DEFAULT GLOBAL (OVERRIDE SPESIFIK DITAMBAHKAN ADITIF)
-- -----------------------------------------------------------------------------
INSERT INTO accounting.account_mappings
    (company_id, mapping_key, item_type, device_type, payment_method_id,
     payment_gateway_id, bank_id, tax_rate_id, account_id, is_active, notes)
SELECT NULL, src.mapping_key, src.item_type, src.device_type,
       pm.id, pg.id, bk.id, tr.id, coa.id, true, src.notes
FROM (VALUES
    ('INVENTORY_ASSET',           NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1100', 'Persediaan umum (fallback)'),
    ('INVENTORY_ASSET',           'PRODUCT',        NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1101', 'Persediaan produk jadi'),
    ('INVENTORY_ASSET',           'INGREDIENT',     NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1102', 'Persediaan bahan baku'),
    ('INVENTORY_ASSET',           'DEVICE',         NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1200', 'Perangkat sebagai aset tetap'),
    ('FIXED_ASSET_DEVICE',        NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1200', 'Aset tetap perangkat'),
    ('GRIR_CLEARING',             NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '2100', 'Akun jembatan penerimaan barang'),
    ('VAT_INPUT',                 NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1300', 'PPN masukan'),
    ('AP_VENDOR',                 NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '2000', 'Utang usaha pemasok'),
    ('CASH_BANK',                 NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '1001', 'Kas/bank default'),
    ('CASH_BANK',                 NULL::text,       NULL::text, 'CASH',     NULL::text, NULL::text, NULL::text, '1000', 'Pembayaran tunai ke kas operasional'),
    ('FREIGHT_ACCRUAL',           NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '2110', 'Akrual ongkos kirim'),
    ('WRITE_OFF_EXPENSE',         NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '5100', 'Beban pemusnahan stok'),
    ('WHT_PAYABLE',               NULL::text,       NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '2200', 'Utang PPh Pasal 23'),
    ('DEVICE_MAINTENANCE_EXPENSE', NULL::text,      NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '5300', 'Beban pemeliharaan perangkat'),
    ('FREIGHT_EXPENSE',            NULL::text,      NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, '5400', 'Beban ongkos kirim & selisih')
) AS src(mapping_key, item_type, device_type, pm_code, pg_code, bk_code, tr_code, account_code, notes)
LEFT JOIN master.payment_methods pm ON pm.code = src.pm_code
LEFT JOIN master.payment_gateways pg ON pg.code = src.pg_code
LEFT JOIN master.banks bk ON bk.bank_code = src.bk_code
LEFT JOIN master.tax_rates tr ON tr.tax_code = src.tr_code
JOIN master.chart_of_accounts coa ON coa.account_code = src.account_code
WHERE NOT EXISTS (
    SELECT 1
    FROM accounting.account_mappings am
    WHERE am.company_id IS NULL
      AND am.mapping_key = src.mapping_key
      AND am.item_type IS NOT DISTINCT FROM src.item_type
      AND am.device_type IS NOT DISTINCT FROM src.device_type
      AND am.payment_method_id IS NOT DISTINCT FROM pm.id
      AND am.payment_gateway_id IS NOT DISTINCT FROM pg.id
      AND am.bank_id IS NOT DISTINCT FROM bk.id
      AND am.tax_rate_id IS NOT DISTINCT FROM tr.id
);

COMMIT;
