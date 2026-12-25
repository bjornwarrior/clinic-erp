-- =============================================================================
-- Seeder Idempoten : Modul Dokumen Digital (PRD-019 Fase 1A)
-- Mengisi 12 jenis dokumen Supply Chain & Accounting beserta template bawaan
-- sistem (is_system = TRUE, scope Global, read-only Opsi A) dan slot tanda
-- tangan default. Aman dijalankan berulang kali.
-- =============================================================================

BEGIN;

-- -----------------------------------------------------------------------------
-- 1. Permission registry untuk master template dokumen
-- -----------------------------------------------------------------------------
INSERT INTO iam.permissions (code, module, resource, action, name, description)
VALUES
    ('documents:template:read', 'documents', 'template', 'read',
     'Lihat Master Template Dokumen', 'Melihat daftar jenis dan template dokumen digital'),
    ('documents:template:manage', 'documents', 'template', 'manage',
     'Kelola Master Template Dokumen', 'Membuat, menduplikasi, mengubah, dan menghapus template dokumen kustom')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('SUPER_ADMIN', 'FINANCE_MGR', 'PROCUREMENT_MGR', 'INVENTORY_MGR', 'HO_MANAGER')
  AND p.code IN ('documents:template:read', 'documents:template:manage')
ON CONFLICT DO NOTHING;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN ('BRANCH_MGR', 'APOTEKER')
  AND p.code = 'documents:template:read'
ON CONFLICT DO NOTHING;

-- -----------------------------------------------------------------------------
-- 2. Registry 12 jenis dokumen Supply Chain & Accounting (Sprint 3)
-- -----------------------------------------------------------------------------
INSERT INTO documents.document_types
    (code, name, module, required_permission, default_render_mode,
     is_public_verifiable, public_masking_policy, available_placeholders,
     available_columns, supports_copy_text, is_system, is_active)
VALUES
(
    'ITEM_REQUEST', 'Permintaan Barang Cabang', 'inventory', 'inventory:item_request:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Pihak Terkait"},{"key":"notes","label":"Catatan"},{"key":"requester_name","label":"Nama Pemohon"},{"key":"department_name","label":"Departemen"},{"key":"purpose","label":"Tujuan Permintaan"},{"key":"urgency","label":"Urgensi"},{"key":"needed_by_date","label":"Dibutuhkan Tanggal"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"quantity_requested","label":"Diminta"},{"key":"quantity_transferred","label":"Ditransfer"},{"key":"quantity_purchased","label":"Dibeli"},{"key":"quantity_delivered","label":"Diterima"},{"key":"unit","label":"Satuan"},{"key":"notes","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'STOCK_TRANSFER', 'Surat Transfer / Item Transit', 'inventory', 'inventory:transfer:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Pihak Terkait"},{"key":"notes","label":"Catatan"},{"key":"source_outlet_name","label":"Cabang Asal"},{"key":"target_outlet_name","label":"Cabang Tujuan"},{"key":"courier_name","label":"Nama Kurir"},{"key":"tracking_number","label":"Nomor Resi"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"batch_number","label":"Batch"},{"key":"quantity_requested","label":"Diminta"},{"key":"quantity_sent","label":"Dikirim"},{"key":"quantity_received","label":"Diterima"},{"key":"quantity_damaged","label":"Rusak"},{"key":"unit","label":"Satuan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'PURCHASE_REQUEST', 'Permintaan Pembelian (PR)', 'purchasing', 'purchasing:request:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Pihak Terkait"},{"key":"notes","label":"Catatan"},{"key":"requester_name","label":"Nama Pengaju"},{"key":"department_name","label":"Departemen"},{"key":"purpose","label":"Tujuan"},{"key":"urgency","label":"Urgensi"},{"key":"expected_delivery_date","label":"Perkiraan Pengiriman"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"quantity_requested","label":"Diminta"},{"key":"quantity_ordered","label":"Dipesan"},{"key":"unit","label":"Satuan"},{"key":"notes","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'PURCHASE_ORDER', 'Pesanan Pembelian (PO)', 'purchasing', 'purchasing:order:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"vendor_address","label":"Alamat Vendor"},{"key":"vendor_phone","label":"Telepon Vendor"},{"key":"vendor_email","label":"Email Vendor"},{"key":"purchase_request_number","label":"Nomor PR"},{"key":"payment_terms","label":"Termin Pembayaran"},{"key":"expected_delivery_date","label":"Perkiraan Pengiriman"},{"key":"subtotal_amount","label":"Subtotal"},{"key":"discount_amount","label":"Diskon"},{"key":"tax_amount","label":"Pajak"},{"key":"total_amount","label":"Total"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"quantity_ordered","label":"Qty"},{"key":"unit","label":"Satuan"},{"key":"unit_price","label":"Harga Satuan"},{"key":"discount_amount","label":"Diskon"},{"key":"tax_amount","label":"Pajak"},{"key":"subtotal_amount","label":"Subtotal"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'GOODS_RECEIPT', 'Bukti Penerimaan Barang (GRN)', 'purchasing', 'purchasing:receipt:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"purchase_order_number","label":"Nomor PO"},{"key":"courier_name","label":"Nama Kurir"},{"key":"tracking_number","label":"Nomor Resi"},{"key":"received_by_name","label":"Diterima Oleh"},{"key":"received_at","label":"Waktu Terima"},{"key":"shipping_cost","label":"Ongkos Kirim"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"batch_number","label":"Batch"},{"key":"expiry_date","label":"Kedaluwarsa"},{"key":"quantity_ordered","label":"Dipesan"},{"key":"quantity_received","label":"Diterima"},{"key":"quantity_accepted","label":"Diterima Baik"},{"key":"quantity_rejected","label":"Ditolak"},{"key":"unit","label":"Satuan"},{"key":"rejection_reason","label":"Alasan Tolak"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'VENDOR_BILL_GOODS', 'Faktur Pemasok (Barang)', 'purchasing', 'purchasing:bill:read',
    'SNAPSHOT', TRUE, 'VENDOR_BILL_SUMMARY',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"vendor_invoice_number","label":"No Invoice Vendor"},{"key":"purchase_order_number","label":"Nomor PO"},{"key":"bill_date","label":"Tanggal Faktur"},{"key":"due_date","label":"Jatuh Tempo"},{"key":"subtotal_amount","label":"Subtotal"},{"key":"tax_amount","label":"Pajak"},{"key":"shipping_fee_amount","label":"Ongkos Kirim"},{"key":"total_amount","label":"Total"},{"key":"paid_amount","label":"Dibayar"},{"key":"remaining_amount","label":"Sisa Tagihan"},{"key":"payment_status","label":"Status Pembayaran"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"quantity","label":"Qty"},{"key":"unit","label":"Satuan"},{"key":"unit_price","label":"Harga Satuan"},{"key":"discount_amount","label":"Diskon"},{"key":"tax_amount","label":"Pajak"},{"key":"subtotal_amount","label":"Subtotal"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'VENDOR_BILL_FREIGHT', 'Faktur Jasa Ekspedisi', 'purchasing', 'purchasing:bill:read',
    'SNAPSHOT', TRUE, 'VENDOR_BILL_SUMMARY',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"vendor_invoice_number","label":"No Invoice Vendor"},{"key":"total_amount","label":"Total"},{"key":"paid_amount","label":"Dibayar"},{"key":"remaining_amount","label":"Sisa Tagihan"},{"key":"payment_status","label":"Status Pembayaran"},{"key":"shipment_numbers","label":"Daftar Pengiriman"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"shipment_number","label":"No Pengiriman"},{"key":"reference_number","label":"Referensi"},{"key":"courier_name","label":"Kurir"},{"key":"accrued_amount","label":"Akrual"},{"key":"billed_amount","label":"Ditagihkan"},{"key":"variance_amount","label":"Selisih"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'VENDOR_BILL_PAYMENT', 'Bukti Pembayaran Faktur (BP)', 'purchasing', 'purchasing:bill:read',
    'SNAPSHOT', TRUE, 'VENDOR_BILL_SUMMARY',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"vendor_bill_number","label":"Nomor Faktur"},{"key":"payment_date","label":"Tanggal Bayar"},{"key":"amount","label":"Jumlah Dibayar"},{"key":"payment_method","label":"Metode Pembayaran"},{"key":"bank_name","label":"Bank"},{"key":"reference_number","label":"No Referensi"}]'::jsonb,
    '[]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'DEBIT_NOTE', 'Nota Debit / Retur Pembelian', 'purchasing', 'purchasing:return:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Nama Vendor"},{"key":"notes","label":"Catatan"},{"key":"vendor_name","label":"Nama Vendor"},{"key":"goods_receipt_number","label":"Nomor GRN"},{"key":"vendor_bill_number","label":"Nomor Faktur"},{"key":"return_reason","label":"Alasan Retur"},{"key":"subtotal_amount","label":"Subtotal"},{"key":"tax_amount","label":"Pajak"},{"key":"total_amount","label":"Total"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"batch_number","label":"Batch"},{"key":"quantity_returned","label":"Qty Retur"},{"key":"unit","label":"Satuan"},{"key":"unit_price","label":"Harga Satuan"},{"key":"subtotal_amount","label":"Subtotal"},{"key":"notes","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'DELIVERY_SHIPMENT', 'Surat Jalan Pengiriman', 'delivery', 'delivery:shipment:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Penerima"},{"key":"notes","label":"Catatan"},{"key":"courier_name","label":"Kurir"},{"key":"driver_name","label":"Pengemudi"},{"key":"vehicle_plate_number","label":"Plat Kendaraan"},{"key":"tracking_number","label":"Nomor Resi"},{"key":"source_outlet_name","label":"Cabang Asal"},{"key":"target_outlet_name","label":"Cabang Tujuan"},{"key":"destination_address","label":"Alamat Tujuan"},{"key":"destination_city","label":"Kota Tujuan"},{"key":"shipped_at","label":"Waktu Kirim"},{"key":"delivered_at","label":"Waktu Terima"},{"key":"total_weight_gram","label":"Total Berat (gram)"},{"key":"total_packages","label":"Total Paket"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"quantity_shipped","label":"Dikirim"},{"key":"quantity_received","label":"Diterima"},{"key":"quantity_damaged","label":"Rusak"},{"key":"unit","label":"Satuan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'STOCK_WRITE_OFF', 'Berita Acara Pemusnahan Stok', 'waste', 'waste:write_off:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Pihak Terkait"},{"key":"notes","label":"Catatan"},{"key":"write_off_reason","label":"Alasan Pemusnahan"},{"key":"reason_notes","label":"Uraian Alasan"},{"key":"requester_name","label":"Nama Pelapor"},{"key":"approver_name","label":"Nama Penyetuju"},{"key":"approved_at","label":"Tanggal Persetujuan"},{"key":"total_loss","label":"Total Nilai Kerugian"},{"key":"total_weight","label":"Total Estimasi Berat"},{"key":"evidence_photo_url","label":"Foto Bukti"},{"key":"total_items","label":"Jumlah Item"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Barang"},{"key":"batch_number","label":"Batch"},{"key":"quantity_written_off","label":"Qty Musnah"},{"key":"unit","label":"Satuan"},{"key":"unit_cost","label":"Nilai Satuan"},{"key":"total_cost","label":"Total Kerugian"},{"key":"estimated_weight_kg","label":"Berat (kg)"},{"key":"notes","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'JOURNAL_ENTRY', 'Bukti Jurnal Umum (JE)', 'accounting', 'accounting:journal:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"counterparty_name","label":"Pihak Terkait"},{"key":"notes","label":"Catatan"},{"key":"description","label":"Deskripsi Jurnal"},{"key":"source_document_number","label":"Nomor Dokumen Sumber"},{"key":"event_type","label":"Jenis Peristiwa"},{"key":"transaction_date","label":"Tanggal Transaksi"},{"key":"posting_date","label":"Tanggal Posting"},{"key":"total_debit","label":"Total Debit"},{"key":"total_credit","label":"Total Kredit"},{"key":"total_lines","label":"Jumlah Baris"}]'::jsonb,
    '[{"key":"account_code","label":"Kode Akun"},{"key":"account_name","label":"Nama Akun"},{"key":"memo","label":"Keterangan"},{"key":"debit_amount","label":"Debit"},{"key":"credit_amount","label":"Kredit"}]'::jsonb,
    TRUE, TRUE, TRUE
)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    module = EXCLUDED.module,
    required_permission = EXCLUDED.required_permission,
    default_render_mode = EXCLUDED.default_render_mode,
    is_public_verifiable = EXCLUDED.is_public_verifiable,
    public_masking_policy = EXCLUDED.public_masking_policy,
    available_placeholders = EXCLUDED.available_placeholders,
    available_columns = EXCLUDED.available_columns,
    supports_copy_text = EXCLUDED.supports_copy_text,
    is_system = TRUE,
    is_active = TRUE,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 3. Template bawaan sistem (is_system = TRUE, Global, read-only Opsi A)
-- -----------------------------------------------------------------------------
INSERT INTO documents.document_templates
    (document_type_id, company_id, outlet_id, template_code, name, version,
     header_text, title_template, subtitle_template, body_intro_text, body_closing_text,
     is_need_consent, consent_title, consent_text, footer_text, end_note_text,
     is_need_sign, is_system, is_default, is_active)
SELECT dt.id, NULL, NULL, 'SYS-' || dt.code, dt.name, 1,
       E'{{company_name}}\n{{outlet_address}}',
       v.title_template, v.subtitle_template, v.body_intro_text, v.body_closing_text,
       v.is_need_consent, v.consent_title, v.consent_text,
       'Dokumen ini diterbitkan secara elektronik oleh {{company_name}} dan sah tanpa tanda tangan basah.',
       v.end_note_text, TRUE, TRUE, TRUE, TRUE
FROM documents.document_types dt
JOIN (VALUES
    ('ITEM_REQUEST', 'Permintaan Barang Cabang', 'Nomor: {{document_number}}',
     'Dengan hormat, berikut kami sampaikan permintaan barang untuk kebutuhan operasional cabang {{outlet_name}}.',
     'Demikian permintaan ini kami sampaikan untuk dapat diproses lebih lanjut.',
     FALSE, NULL, NULL, 'Dokumen internal — mohon diproses sesuai prosedur gudang.'),
    ('STOCK_TRANSFER', 'Surat Transfer / Item Transit', 'Nomor: {{document_number}}',
     'Dokumen ini merupakan bukti perpindahan barang dari {{source_outlet_name}} menuju {{target_outlet_name}}.',
     'Barang telah diperiksa dan dicatat sesuai kondisi fisik saat serah terima.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi keaslian dokumen transfer ini.'),
    ('PURCHASE_REQUEST', 'Permintaan Pembelian (PR)', 'Nomor: {{document_number}}',
     'Berikut kami ajukan permintaan pembelian untuk kebutuhan {{outlet_name}}.',
     'Mohon persetujuan dan tindak lanjut dari tim pengadaan.',
     FALSE, NULL, NULL, 'Dokumen internal — mohon ditindaklanjuti oleh tim pengadaan.'),
    ('PURCHASE_ORDER', 'Pesanan Pembelian (PO)', 'Nomor: {{document_number}}',
     'Kepada {{vendor_name}}, mohon menyiapkan pesanan berikut sesuai spesifikasi dan jadwal pengiriman yang disepakati.',
     'Harga di atas sudah termasuk ketentuan pajak sesuai dokumen. Mohon konfirmasi penerimaan pesanan.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi keaslian pesanan pembelian ini.'),
    ('GOODS_RECEIPT', 'Bukti Penerimaan Barang (GRN)', 'Nomor: {{document_number}}',
     'Barang berikut telah diterima di {{outlet_name}} berdasarkan Pesanan Pembelian {{purchase_order_number}} dari {{vendor_name}}.',
     'Barang telah diperiksa kualitas dan kuantitasnya oleh petugas penerima.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi keaslian bukti penerimaan barang ini.'),
    ('VENDOR_BILL_GOODS', 'Faktur Pemasok (Barang)', 'Nomor: {{document_number}} — Invoice Vendor: {{vendor_invoice_number}}',
     'Faktur ini diterbitkan untuk tagihan barang dari {{vendor_name}} berdasarkan Pesanan Pembelian {{purchase_order_number}}.',
     'Pembayaran dilakukan sesuai termin dan tanggal jatuh tempo yang tercantum.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi ringkasan faktur pemasok ini.'),
    ('VENDOR_BILL_FREIGHT', 'Faktur Jasa Ekspedisi', 'Nomor: {{document_number}} — Invoice Vendor: {{vendor_invoice_number}}',
     'Faktur ini diterbitkan untuk tagihan jasa pengiriman dari {{vendor_name}}.',
     'Rincian pengiriman tercantum pada tabel di bawah dan telah diverifikasi oleh tim keuangan.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi ringkasan faktur ekspedisi ini.'),
    ('VENDOR_BILL_PAYMENT', 'Bukti Pembayaran Faktur', 'Nomor: {{document_number}}',
     'Bukti pembayaran ini mencatat pembayaran kepada {{vendor_name}} untuk faktur {{vendor_bill_number}}.',
     'Pembayaran telah dicatat pada sistem dan menjadi bukti sah bagi kedua belah pihak.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi ringkasan bukti pembayaran ini.'),
    ('DEBIT_NOTE', 'Nota Debit / Retur Pembelian', 'Nomor: {{document_number}}',
     'Nota debit ini diterbitkan kepada {{vendor_name}} atas pengembalian barang sesuai alasan: {{return_reason}}.',
     'Nilai retur akan diperhitungkan sebagai pengurang kewajiban pembayaran.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi keaslian nota debit ini.'),
    ('DELIVERY_SHIPMENT', 'Surat Jalan Pengiriman', 'Nomor: {{document_number}}',
     'Barang berikut dikirim dari {{source_outlet_name}} menuju {{target_outlet_name}} dengan layanan {{courier_name}}.',
     'Penerima wajib memeriksa kondisi barang dan menandatangani surat jalan ini.',
     FALSE, NULL, NULL, 'Pindai QR Code untuk memverifikasi keaslian surat jalan ini.'),
    ('STOCK_WRITE_OFF', 'Berita Acara Pemusnahan Stok', 'Nomor: {{document_number}}',
     'Berita acara ini mencatat pemusnahan stok di {{outlet_name}} dengan alasan {{write_off_reason}}.',
     'Stok yang dimusnahkan telah diverifikasi oleh saksi dan disetujui oleh penanggung jawab.',
     TRUE, 'Pernyataan Persetujuan Pemusnahan',
     'Saya menyatakan barang yang dimusnahkan telah diperiksa, tidak layak digunakan, dan dicatat sesuai prosedur klinik.',
     'Pindai QR Code untuk memverifikasi keaslian berita acara pemusnahan ini.'),
    ('JOURNAL_ENTRY', 'Bukti Jurnal Umum', 'Nomor: {{document_number}}',
     'Bukti jurnal ini mencatat transaksi {{event_type}} pada tanggal {{transaction_date}}.',
     'Jurnal telah diposting dan seimbang antara total debit dan kredit.',
     FALSE, NULL, NULL, 'Dokumen akuntansi internal — hanya untuk pengguna berwenang.')
) AS v(code, title_template, subtitle_template, body_intro_text, body_closing_text,
       is_need_consent, consent_title, consent_text, end_note_text) ON v.code = dt.code
WHERE dt.code IN (
    'ITEM_REQUEST', 'STOCK_TRANSFER', 'PURCHASE_REQUEST', 'PURCHASE_ORDER',
    'GOODS_RECEIPT', 'VENDOR_BILL_GOODS', 'VENDOR_BILL_FREIGHT', 'VENDOR_BILL_PAYMENT',
    'DEBIT_NOTE', 'DELIVERY_SHIPMENT', 'STOCK_WRITE_OFF', 'JOURNAL_ENTRY'
)
ON CONFLICT (document_type_id) WHERE is_system = TRUE DO UPDATE SET
    template_code = EXCLUDED.template_code,
    name = EXCLUDED.name,
    version = EXCLUDED.version,
    header_text = EXCLUDED.header_text,
    title_template = EXCLUDED.title_template,
    subtitle_template = EXCLUDED.subtitle_template,
    body_intro_text = EXCLUDED.body_intro_text,
    body_closing_text = EXCLUDED.body_closing_text,
    is_need_consent = EXCLUDED.is_need_consent,
    consent_title = EXCLUDED.consent_title,
    consent_text = EXCLUDED.consent_text,
    footer_text = EXCLUDED.footer_text,
    end_note_text = EXCLUDED.end_note_text,
    is_need_sign = EXCLUDED.is_need_sign,
    is_system = TRUE,
    is_active = TRUE,
    updated_at = CURRENT_TIMESTAMP;

-- -----------------------------------------------------------------------------
-- 4. Slot tanda tangan default seluruh template sistem
-- -----------------------------------------------------------------------------
WITH sig(code, slot_key, label, role_hint, signer_source, is_required, sort_order) AS (
    VALUES
    ('ITEM_REQUEST', 'pemohon', 'Pemohon', 'Kepala Cabang / Staf Pemohon', 'CREATOR', TRUE, 1),
    ('ITEM_REQUEST', 'kepala_cabang', 'Kepala Cabang', 'Kepala Cabang', 'APPROVER', TRUE, 2),
    ('ITEM_REQUEST', 'gudang', 'Gudang', 'Petugas Gudang', 'MANUAL', FALSE, 3),

    ('STOCK_TRANSFER', 'gudang_asal', 'Gudang Asal', 'Petugas Gudang Asal', 'CREATOR', TRUE, 1),
    ('STOCK_TRANSFER', 'kurir', 'Kurir', 'Kurir / Pengemudi', 'COURIER', TRUE, 2),
    ('STOCK_TRANSFER', 'penerima_tujuan', 'Penerima Tujuan', 'Petugas Cabang Tujuan', 'RECEIVER', TRUE, 3),

    ('PURCHASE_REQUEST', 'pengaju', 'Pengaju', 'Staf / Kepala Cabang', 'CREATOR', TRUE, 1),
    ('PURCHASE_REQUEST', 'penyetuju', 'Penyetuju', 'Manajer Pengadaan / Keuangan', 'APPROVER', TRUE, 2),

    ('PURCHASE_ORDER', 'purchasing', 'Purchasing', 'Staf Pengadaan', 'CREATOR', TRUE, 1),
    ('PURCHASE_ORDER', 'manajer', 'Manajer / Finance', 'Manajer Pengadaan / Keuangan', 'APPROVER', TRUE, 2),
    ('PURCHASE_ORDER', 'konfirmasi_vendor', 'Konfirmasi Vendor', 'Perwakilan Vendor', 'VENDOR', FALSE, 3),

    ('GOODS_RECEIPT', 'kurir_vendor', 'Kurir / Vendor', 'Kurir / Perwakilan Vendor', 'COURIER', TRUE, 1),
    ('GOODS_RECEIPT', 'petugas_qc', 'Petugas QC', 'Petugas Penerimaan / QC', 'RECEIVER', TRUE, 2),
    ('GOODS_RECEIPT', 'kepala_gudang', 'Kepala Gudang', 'Kepala Gudang', 'APPROVER', TRUE, 3),

    ('VENDOR_BILL_GOODS', 'admin_keuangan', 'Admin Keuangan', 'Staf Keuangan', 'CREATOR', TRUE, 1),
    ('VENDOR_BILL_GOODS', 'manajer_keuangan', 'Manajer Keuangan', 'Manajer Keuangan', 'APPROVER', TRUE, 2),

    ('VENDOR_BILL_FREIGHT', 'admin_keuangan', 'Admin Keuangan', 'Staf Keuangan', 'CREATOR', TRUE, 1),
    ('VENDOR_BILL_FREIGHT', 'manajer_keuangan', 'Manajer Keuangan', 'Manajer Keuangan', 'APPROVER', TRUE, 2),

    ('VENDOR_BILL_PAYMENT', 'kasir_finance', 'Kasir / Finance', 'Staf Keuangan', 'CREATOR', TRUE, 1),
    ('VENDOR_BILL_PAYMENT', 'verifikator', 'Verifikator', 'Manajer Keuangan', 'APPROVER', TRUE, 2),

    ('DEBIT_NOTE', 'purchasing', 'Purchasing', 'Staf Pengadaan', 'CREATOR', TRUE, 1),
    ('DEBIT_NOTE', 'finance', 'Finance', 'Manajer Keuangan', 'APPROVER', TRUE, 2),
    ('DEBIT_NOTE', 'persetujuan_vendor', 'Persetujuan Vendor', 'Perwakilan Vendor', 'VENDOR', FALSE, 3),

    ('DELIVERY_SHIPMENT', 'pengirim', 'Pengirim', 'Petugas Gudang / Pengirim', 'CREATOR', TRUE, 1),
    ('DELIVERY_SHIPMENT', 'kurir', 'Kurir', 'Kurir / Pengemudi', 'COURIER', TRUE, 2),
    ('DELIVERY_SHIPMENT', 'penerima', 'Penerima', 'Penerima Barang', 'RECEIVER', TRUE, 3),

    ('STOCK_WRITE_OFF', 'pelapor', 'Pelapor', 'Petugas Pelapor', 'CREATOR', TRUE, 1),
    ('STOCK_WRITE_OFF', 'saksi', 'Saksi / Apoteker', 'Saksi / Apoteker Penanggung Jawab', 'WITNESS', TRUE, 2),
    ('STOCK_WRITE_OFF', 'penyetuju', 'Penyetuju', 'Kepala Cabang / Manajer', 'APPROVER', TRUE, 3),

    ('JOURNAL_ENTRY', 'penyusun', 'Penyusun', 'Staf Akuntansi', 'CREATOR', TRUE, 1),
    ('JOURNAL_ENTRY', 'pemeriksa', 'Pemeriksa Keuangan', 'Manajer Keuangan', 'APPROVER', TRUE, 2)
)
INSERT INTO documents.template_signatories
    (template_id, slot_key, label, role_hint, signer_source, is_required, sort_order)
SELECT t.id, s.slot_key, s.label, s.role_hint, s.signer_source, s.is_required, s.sort_order
FROM sig s
JOIN documents.document_types dt ON dt.code = s.code
JOIN documents.document_templates t ON t.document_type_id = dt.id AND t.is_system = TRUE
ON CONFLICT (template_id, slot_key) DO UPDATE SET
    label = EXCLUDED.label,
    role_hint = EXCLUDED.role_hint,
    signer_source = EXCLUDED.signer_source,
    is_required = EXCLUDED.is_required,
    sort_order = EXCLUDED.sort_order;

-- =============================================================================
-- 5. PRD-019 Fase 1B: 10 jenis dokumen Master Katalog, Attendance & HR
-- =============================================================================

-- Permission tambahan untuk akses dokumen HR milik sendiri & pembacaan katalog
INSERT INTO iam.permissions (code, module, resource, action, name, description)
VALUES
    ('hr:self:read', 'hr', 'self', 'read',
     'Lihat Dokumen HR Milik Sendiri', 'Melihat dokumen HR milik karyawan yang terhubung dengan akun pengguna'),
    ('documents:signature:manage', 'documents', 'signature', 'manage',
     'Kelola Tanda Tangan Dokumen HR', 'Mencatat status tanda tangan atau penolakan tanda tangan pada dokumen HR')
ON CONFLICT (code) DO UPDATE SET
    module = EXCLUDED.module,
    resource = EXCLUDED.resource,
    action = EXCLUDED.action,
    name = EXCLUDED.name,
    description = EXCLUDED.description;

-- Semua role aktif memperoleh hr:self:read (dokumen tetap dibatasi kepemilikan baris)
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE p.code = 'hr:self:read'
ON CONFLICT DO NOTHING;

-- HR_MGR / HO_MANAGER / BRANCH_MGR / FINANCE_MGR: akses operasional HR & katalog
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN (
    'hr:employee:read', 'hr:employee:update', 'hr:employee:offboard', 'hr:pii:read',
    'hr:medical:read', 'hr:organization:read', 'hr:compensation:read',
    'documents:template:read', 'documents:template:manage', 'documents:signature:manage',
    'master:product:read', 'master:treatment:read', 'master:package:read',
    'master:membership:read', 'master:catalog_price:read'
)
WHERE r.code IN ('HR_MGR', 'HO_MANAGER', 'SUPER_ADMIN')
ON CONFLICT DO NOTHING;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN (
    'hr:employee:read', 'documents:signature:manage',
    'master:product:read', 'master:treatment:read', 'master:package:read',
    'master:membership:read', 'master:catalog_price:read'
)
WHERE r.code IN ('BRANCH_MGR')
ON CONFLICT DO NOTHING;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN (
    'documents:signature:manage',
    'master:product:read', 'master:treatment:read', 'master:package:read',
    'master:membership:read', 'master:catalog_price:read'
)
WHERE r.code IN ('FINANCE_MGR')
ON CONFLICT DO NOTHING;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN (
    'master:product:read', 'master:treatment:read', 'master:package:read',
    'master:membership:read', 'master:catalog_price:read'
)
WHERE r.code IN ('INVENTORY_MGR')
ON CONFLICT DO NOTHING;

INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
JOIN iam.permissions p ON p.code IN ('master:product:read', 'master:treatment:read', 'master:package:read', 'master:membership:read')
WHERE r.code IN ('PROCUREMENT_MGR')
ON CONFLICT DO NOTHING;

-- Registry 10 jenis dokumen Fase 1B
INSERT INTO documents.document_types
    (code, name, module, required_permission, default_render_mode,
     is_public_verifiable, public_masking_policy, available_placeholders,
     available_columns, supports_copy_text, is_system, is_active)
VALUES
(
    'CATALOG_SKU_SHEET', 'Lembar Detail SKU, Bahan Pakai & Harga', 'master', 'master:product:read',
    'LIVE', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"item_type","label":"Jenis Item"},{"key":"item_code","label":"Kode Item"},{"key":"item_name","label":"Nama Item"},{"key":"category_name","label":"Kategori"},{"key":"unit_name","label":"Satuan"},{"key":"description","label":"Deskripsi"},{"key":"photo_url","label":"Foto Produk"},{"key":"bom_count","label":"Jumlah Bahan Pakai"},{"key":"regular_price","label":"Harga Jual"},{"key":"bottom_price","label":"Harga Batas Bawah"},{"key":"cost_amount","label":"Harga Pokok (HPP)"},{"key":"margin_amount","label":"Margin"},{"key":"margin_percent","label":"Persentase Margin"}]'::jsonb,
    '[{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Item"},{"key":"category_name","label":"Kategori"},{"key":"unit_name","label":"Satuan"},{"key":"regular_price","label":"Harga Jual","align":"right"},{"key":"bottom_price","label":"Harga Batas Bawah","align":"right"},{"key":"cost_amount","label":"Harga Pokok (HPP)","align":"right"},{"key":"margin_amount","label":"Margin","align":"right"},{"key":"bom_item_name","label":"Bahan Pakai"},{"key":"bom_quantity","label":"Kuantitas","align":"right"},{"key":"bom_unit","label":"Satuan Bahan"},{"key":"bom_wastage","label":"Susut (%)","align":"right"},{"key":"bom_unit_cost","label":"Biaya Satuan","align":"right"},{"key":"bom_line_cost","label":"Total Biaya","align":"right"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'CATALOG_PRICE_LIST', 'Daftar Harga & Ringkasan Katalog SKU', 'master', 'master:catalog_price:read',
    'LIVE', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"scope_label","label":"Cakupan Daftar Harga"},{"key":"category_filter","label":"Filter Kategori"},{"key":"total_items","label":"Jumlah Item"},{"key":"generated_at","label":"Waktu Dibuat"}]'::jsonb,
    '[{"key":"item_type","label":"Jenis Item"},{"key":"item_code","label":"Kode"},{"key":"item_name","label":"Nama Item"},{"key":"category_name","label":"Kategori"},{"key":"outlet_name","label":"Cabang"},{"key":"regular_price","label":"Harga Jual","align":"right"},{"key":"bottom_price","label":"Harga Batas Bawah","align":"right"},{"key":"cost_amount","label":"Harga Pokok (HPP)","align":"right"},{"key":"margin_amount","label":"Margin","align":"right"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'LEAVE_REQUEST', 'Formulir Pengajuan Cuti & Izin', 'attendance', 'attendance:self:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"leave_number","label":"Nomor Pengajuan Cuti"},{"key":"leave_type_name","label":"Jenis Cuti"},{"key":"start_date","label":"Tanggal Mulai"},{"key":"end_date","label":"Tanggal Selesai"},{"key":"days_requested","label":"Jumlah Hari"},{"key":"reason","label":"Alasan Pengajuan"},{"key":"approver_name","label":"Nama Penyetuju"},{"key":"decision_note","label":"Catatan Keputusan"}]'::jsonb,
    '[{"key":"decision_date","label":"Tanggal Keputusan"},{"key":"approver_name","label":"Penyetuju"},{"key":"decision","label":"Keputusan"},{"key":"note","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'ATTENDANCE_PERMIT', 'Formulir Izin Terlambat & Pulang Cepat', 'attendance', 'attendance:self:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"permit_number","label":"Nomor Pengajuan Izin"},{"key":"permit_type_label","label":"Jenis Izin"},{"key":"work_date","label":"Tanggal Kerja"},{"key":"permitted_time","label":"Jam Batas Izin"},{"key":"approved_minutes","label":"Menit Disetujui"},{"key":"reason","label":"Alasan Pengajuan"},{"key":"approver_name","label":"Nama Penyetuju"},{"key":"decision_note","label":"Catatan Keputusan"}]'::jsonb,
    '[{"key":"decision_date","label":"Tanggal Keputusan"},{"key":"approver_name","label":"Penyetuju"},{"key":"decision","label":"Keputusan"},{"key":"note","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'EMPLOYEE_PROFILE', 'Profil & Biodata Karyawan', 'hr', 'hr:self:read',
    'LIVE', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"job_level_name","label":"Level Jabatan"},{"key":"employment_status","label":"Status Kepegawaian"},{"key":"joined_at","label":"Tanggal Bergabung"},{"key":"email","label":"Email"},{"key":"phone_number","label":"Nomor Telepon"},{"key":"nik","label":"NIK"},{"key":"npwp","label":"NPWP"},{"key":"bpjs_kesehatan_no","label":"BPJS Kesehatan"},{"key":"bpjs_ketenagakerjaan_no","label":"BPJS Ketenagakerjaan"},{"key":"bank_account_name","label":"Nama Rekening"},{"key":"bank_account_number","label":"Nomor Rekening"},{"key":"str_number","label":"Nomor STR"},{"key":"str_expiry_date","label":"Masa Berlaku STR"},{"key":"sip_number","label":"Nomor SIP"},{"key":"sip_expiry_date","label":"Masa Berlaku SIP"},{"key":"photo_url","label":"Foto Karyawan"},{"key":"tenure_years","label":"Masa Kerja"}]'::jsonb,
    '[{"key":"outlet_name","label":"Cabang"},{"key":"position_name","label":"Jabatan"},{"key":"job_level_name","label":"Level Jabatan"},{"key":"assignment_type","label":"Jenis Penempatan"},{"key":"effective_from","label":"Mulai Efektif"},{"key":"effective_to","label":"Selesai Efektif"},{"key":"assignment_status","label":"Status"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'EMPLOYEE_APPRAISAL', 'Formulir Evaluasi Kinerja (Appraisal)', 'hr', 'hr:self:read',
    'SNAPSHOT', FALSE, 'NONE',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"appraisal_period","label":"Periode Evaluasi"},{"key":"score","label":"Skor Evaluasi"},{"key":"rating","label":"Predikat"},{"key":"reviewer_name","label":"Nama Penilai"},{"key":"reviewed_at","label":"Tanggal Evaluasi"},{"key":"evaluation_notes","label":"Catatan Evaluasi"}]'::jsonb,
    '[{"key":"indicator","label":"Indikator Penilaian"},{"key":"score","label":"Skor","align":"right"},{"key":"rating","label":"Predikat"},{"key":"notes","label":"Catatan"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'DISCIPLINARY_LETTER', 'Surat Disipliner / Peringatan', 'hr', 'hr:self:read',
    'SNAPSHOT', TRUE, 'MINIMAL_LETTER',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"action_type_label","label":"Jenis Surat Peringatan"},{"key":"action_date","label":"Tanggal Surat"},{"key":"reason","label":"Uraian Pelanggaran"},{"key":"issuer_name","label":"Nama Penerbit"}]'::jsonb,
    '[]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'OFFBOARDING_CLEARANCE', 'Berita Acara Exit Clearance & Serah Terima', 'hr', 'hr:self:read',
    'SNAPSHOT', TRUE, 'MINIMAL_LETTER',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"termination_date","label":"Tanggal Terminasi"},{"key":"last_working_date","label":"Hari Kerja Terakhir"},{"key":"exit_clearance_status","label":"Status Clearance"},{"key":"handover_notes","label":"Catatan Serah Terima"},{"key":"reason_name","label":"Alasan Pengakhiran"}]'::jsonb,
    '[{"key":"item","label":"Item Serah Terima"},{"key":"status","label":"Status"},{"key":"notes","label":"Catatan"},{"key":"verifier","label":"Pemeriksa"}]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'TERMINATION_LETTER', 'Surat Pemutusan Hubungan Kerja / Resign', 'hr', 'hr:self:read',
    'SNAPSHOT', TRUE, 'MINIMAL_LETTER',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"termination_date","label":"Tanggal Terminasi"},{"key":"last_working_date","label":"Hari Kerja Terakhir"},{"key":"reason_name","label":"Alasan Pengakhiran"},{"key":"reason_category_label","label":"Kategori Alasan"},{"key":"handover_notes","label":"Catatan Serah Terima"},{"key":"severance_amount","label":"Nominal Kompensasi"}]'::jsonb,
    '[]'::jsonb,
    TRUE, TRUE, TRUE
),
(
    'EXPERIENCE_CERTIFICATE', 'Surat Keterangan Kerja / Paklaring', 'hr', 'hr:self:read',
    'SNAPSHOT', TRUE, 'STANDARD',
    '[{"key":"document_number","label":"Nomor Dokumen"},{"key":"document_date","label":"Tanggal Dokumen"},{"key":"document_date_long","label":"Tanggal (Panjang)"},{"key":"status","label":"Status"},{"key":"company_name","label":"Nama Perusahaan"},{"key":"company_legal_name","label":"Nama Legal Perusahaan"},{"key":"company_address","label":"Alamat Perusahaan"},{"key":"outlet_name","label":"Nama Cabang"},{"key":"outlet_address","label":"Alamat Cabang"},{"key":"notes","label":"Catatan"},{"key":"employee_name","label":"Nama Karyawan"},{"key":"employee_number","label":"Nomor Karyawan"},{"key":"position_name","label":"Jabatan"},{"key":"joined_at","label":"Tanggal Bergabung"},{"key":"last_working_date","label":"Hari Kerja Terakhir"},{"key":"tenure_text","label":"Masa Kerja"}]'::jsonb,
    '[]'::jsonb,
    TRUE, TRUE, TRUE
)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    module = EXCLUDED.module,
    required_permission = EXCLUDED.required_permission,
    default_render_mode = EXCLUDED.default_render_mode,
    is_public_verifiable = EXCLUDED.is_public_verifiable,
    public_masking_policy = EXCLUDED.public_masking_policy,
    available_placeholders = EXCLUDED.available_placeholders,
    available_columns = EXCLUDED.available_columns,
    supports_copy_text = EXCLUDED.supports_copy_text,
    is_system = TRUE,
    is_active = TRUE,
    updated_at = CURRENT_TIMESTAMP;

-- Template bawaan sistem untuk 10 jenis dokumen Fase 1B
INSERT INTO documents.document_templates
    (document_type_id, company_id, outlet_id, template_code, name, version,
     header_text, title_template, subtitle_template, body_intro_text, body_closing_text,
     is_need_consent, consent_title, consent_text, footer_text, end_note_text,
     is_need_sign, layout_config, columns_config, is_system, is_default, is_active)
SELECT dt.id, NULL, NULL, 'SYS-' || dt.code, dt.name, 1,
       E'{{company_name}}\n{{outlet_address}}',
       v.title_template, v.subtitle_template, v.body_intro_text, v.body_closing_text,
       v.is_need_consent, v.consent_title, v.consent_text,
       'Dokumen ini diterbitkan secara elektronik oleh {{company_name}} dan sah tanpa tanda tangan basah.',
       v.end_note_text, v.is_need_sign, v.layout_config::jsonb, dt.available_columns,
       TRUE, TRUE, TRUE
FROM documents.document_types dt
JOIN (VALUES
    ('CATALOG_SKU_SHEET', 'Lembar Detail SKU, Bahan Pakai & Harga', 'Nomor: {{document_number}} — {{item_type}} {{item_code}}',
     'Lembar ini memuat identitas SKU, bahan pakai atau resep, serta informasi harga jual untuk {{item_name}} pada kategori {{category_name}}.',
     'Informasi harga dan bahan pakai dapat berubah sesuai kebijakan katalog yang berlaku.',
     FALSE, NULL, NULL, FALSE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Dokumen internal katalog — rincian harga khusus hanya tersedia bagi peran berwenang.'),
    ('CATALOG_PRICE_LIST', 'Daftar Harga & Ringkasan Katalog SKU', 'Cakupan: {{scope_label}} — {{document_date_long}}',
     'Daftar harga berikut merangkum katalog SKU untuk cakupan {{scope_label}} pada kategori {{category_filter}}.',
     'Daftar harga ini berlaku sampai dengan perubahan resmi berikutnya dari manajemen katalog.',
     FALSE, NULL, NULL, FALSE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Dokumen internal katalog — rincian harga khusus hanya tersedia bagi peran berwenang.'),
    ('LEAVE_REQUEST', 'Formulir Pengajuan Cuti & Izin', 'Nomor: {{document_number}}',
     'Yang bertanda tangan di bawah ini, {{employee_name}} ({{employee_number}}), mengajukan permohonan {{leave_type_name}} selama {{days_requested}} hari dari tanggal {{start_date}} sampai dengan {{end_date}} dengan alasan {{reason}}.',
     'Demikian permohonan ini disampaikan. Atas perhatian dan persetujuan Bapak/Ibu, kami ucapkan terima kasih.',
     FALSE, NULL, NULL, TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Formulir cuti internal — status persetujuan mengikuti riwayat persetujuan pada sistem kehadiran.'),
    ('ATTENDANCE_PERMIT', 'Formulir Izin Terlambat & Pulang Cepat', 'Nomor: {{document_number}}',
     'Yang bertanda tangan di bawah ini, {{employee_name}} ({{employee_number}}), mengajukan izin {{permit_type_label}} pada tanggal {{work_date}} dengan batas waktu pukul {{permitted_time}} karena {{reason}}.',
     'Demikian formulir izin ini disampaikan untuk dapat dipertimbangkan dan disetujui sesuai ketentuan kehadiran.',
     FALSE, NULL, NULL, TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Formulir izin waktu internal — keputusan mengikuti persetujuan atasan atau kepala cabang.'),
    ('EMPLOYEE_PROFILE', 'Profil & Biodata Karyawan', 'Nomor: {{document_number}} — {{employee_number}}',
     'Dokumen ini merangkum profil, penempatan, kontrak, dan kepatuhan praktik klinis karyawan {{employee_name}}.',
     'Data pribadi pada dokumen ini bersifat rahasia dan hanya boleh diakses sesuai hak kepemilikan serta kewenangan pengguna.',
     FALSE, NULL, NULL, FALSE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Dokumen profil karyawan bersifat internal dan memuat data pribadi yang dilindungi.'),
    ('EMPLOYEE_APPRAISAL', 'Formulir Evaluasi Kinerja (Appraisal)', 'Nomor: {{document_number}} — Periode {{appraisal_period}}',
     'Formulir evaluasi kinerja ini disusun untuk {{employee_name}} ({{employee_number}}) pada periode {{appraisal_period}} dengan penilai {{reviewer_name}}.',
     'Hasil evaluasi ini menjadi dasar pengembangan kompetensi dan penilaian kinerja berikutnya.',
     TRUE, 'Pernyataan Persetujuan Evaluasi Kinerja',
     'Saya telah membaca dan memahami hasil evaluasi kinerja yang disampaikan oleh penilai dan bersedia menindaklanjuti catatan perbaikan yang diberikan.',
     TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":false,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Formulir evaluasi kinerja internal — memuat persetujuan karyawan yang dinilai.'),
    ('DISCIPLINARY_LETTER', 'Surat Disipliner / Peringatan', 'Nomor: {{document_number}}',
     'Yang bertanda tangan di bawah ini, {{issuer_name}}, dengan ini menyampaikan surat peringatan {{action_type_label}} kepada {{employee_name}} ({{employee_number}}) sebagai berikut: {{reason}}',
     'Surat ini diterbitkan sebagai pembinaan disiplin kerja. Perbaikan sikap dan kinerja diharapkan dilakukan sesuai ketentuan perusahaan.',
     FALSE, NULL, NULL, TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":true,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Pindai QR Code untuk memverifikasi keaslian surat resmi ini.'),
    ('OFFBOARDING_CLEARANCE', 'Berita Acara Exit Clearance & Serah Terima', 'Nomor: {{document_number}}',
     'Berita acara ini mencatat proses exit clearance dan serah terima tugas serta aset milik {{employee_name}} ({{employee_number}}) dengan status {{exit_clearance_status}}.',
     'Berita acara ini menjadi bukti penyelesaian kewajiban serah terima sebelum hari kerja terakhir.',
     TRUE, 'Pernyataan Persetujuan Exit Clearance',
     'Saya menyatakan seluruh aset, dokumen, dan tanggung jawab pekerjaan telah diserahterimakan serta menyetujui catatan clearance yang tercantum.',
     TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":true,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Pindai QR Code untuk memverifikasi keaslian berita acara exit clearance ini.'),
    ('TERMINATION_LETTER', 'Surat Pemutusan Hubungan Kerja / Resign', 'Nomor: {{document_number}}',
     'Yang bertanda tangan di bawah ini, Manajemen {{company_name}}, dengan ini menyampaikan pemberitahuan pengakhiran hubungan kerja terhadap {{employee_name}} ({{employee_number}}) dengan alasan {{reason_name}}.',
     'Hak dan kewajiban kedua belah pihak diselesaikan sesuai ketentuan perundang-undangan dan kebijakan perusahaan yang berlaku.',
     FALSE, NULL, NULL, TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":true,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Pindai QR Code untuk memverifikasi keaslian surat resmi ini.'),
    ('EXPERIENCE_CERTIFICATE', 'Surat Keterangan Kerja / Paklaring', 'Nomor: {{document_number}}',
     'Yang bertanda tangan di bawah ini, Manajemen {{company_name}}, menerangkan bahwa {{employee_name}} ({{employee_number}}) telah bekerja di perusahaan kami sejak {{joined_at}} sampai dengan {{last_working_date}} dengan masa kerja {{tenure_text}}.',
     'Surat keterangan ini dibuat untuk keperluan sebagaimana mestinya. Demikian surat ini diterbitkan dengan sebenar-benarnya.',
     FALSE, NULL, NULL, TRUE,
     '{"paper_size":"A4","orientation":"portrait","margin_mm":{"top":12,"right":12,"bottom":12,"left":12},"show_logo":true,"show_company_header":true,"show_qr_verification":true,"show_page_number":true,"show_printed_meta":true,"show_copy_watermark":true}',
     'Pindai QR Code untuk memverifikasi keaslian surat keterangan kerja ini.')
) AS v(code, title_template, subtitle_template, body_intro_text, body_closing_text,
       is_need_consent, consent_title, consent_text, is_need_sign, layout_config, end_note_text) ON v.code = dt.code
WHERE dt.code IN (
    'CATALOG_SKU_SHEET', 'CATALOG_PRICE_LIST', 'LEAVE_REQUEST', 'ATTENDANCE_PERMIT',
    'EMPLOYEE_PROFILE', 'EMPLOYEE_APPRAISAL', 'DISCIPLINARY_LETTER',
    'OFFBOARDING_CLEARANCE', 'TERMINATION_LETTER', 'EXPERIENCE_CERTIFICATE'
)
ON CONFLICT (document_type_id) WHERE is_system = TRUE DO UPDATE SET
    template_code = EXCLUDED.template_code,
    name = EXCLUDED.name,
    version = EXCLUDED.version,
    header_text = EXCLUDED.header_text,
    title_template = EXCLUDED.title_template,
    subtitle_template = EXCLUDED.subtitle_template,
    body_intro_text = EXCLUDED.body_intro_text,
    body_closing_text = EXCLUDED.body_closing_text,
    is_need_consent = EXCLUDED.is_need_consent,
    consent_title = EXCLUDED.consent_title,
    consent_text = EXCLUDED.consent_text,
    footer_text = EXCLUDED.footer_text,
    end_note_text = EXCLUDED.end_note_text,
    is_need_sign = EXCLUDED.is_need_sign,
    layout_config = EXCLUDED.layout_config,
    columns_config = EXCLUDED.columns_config,
    is_system = TRUE,
    is_active = TRUE,
    updated_at = CURRENT_TIMESTAMP;

-- Slot tanda tangan default 10 template sistem Fase 1B
WITH sig(code, slot_key, label, role_hint, signer_source, is_required, sort_order) AS (
    VALUES
    ('LEAVE_REQUEST', 'karyawan', 'Karyawan', 'Karyawan Pengaju', 'EMPLOYEE', TRUE, 1),
    ('LEAVE_REQUEST', 'atasan', 'Atasan', 'Atasan Langsung', 'SUPERVISOR', TRUE, 2),
    ('LEAVE_REQUEST', 'hrd', 'HRD', 'HRD / Manajemen', 'HRD', TRUE, 3),

    ('ATTENDANCE_PERMIT', 'karyawan', 'Karyawan', 'Karyawan Pengaju', 'EMPLOYEE', TRUE, 1),
    ('ATTENDANCE_PERMIT', 'atasan', 'Atasan / Kepala Cabang', 'Atasan Langsung / Kepala Cabang', 'SUPERVISOR', TRUE, 2),

    ('EMPLOYEE_APPRAISAL', 'karyawan', 'Karyawan', 'Karyawan yang Dinilai', 'EMPLOYEE', TRUE, 1),
    ('EMPLOYEE_APPRAISAL', 'penilai', 'Penilai', 'Atasan / Penilai Kinerja', 'SUPERVISOR', TRUE, 2),
    ('EMPLOYEE_APPRAISAL', 'hrd', 'HRD', 'HRD / Manajemen', 'HRD', TRUE, 3),

    ('DISCIPLINARY_LETTER', 'hrd', 'HRD', 'HRD / Penerbit Surat', 'HRD', TRUE, 1),
    ('DISCIPLINARY_LETTER', 'saksi', 'Saksi', 'Saksi Perusahaan', 'WITNESS', FALSE, 2),
    ('DISCIPLINARY_LETTER', 'karyawan', 'Karyawan', 'Karyawan Penerima Surat', 'EMPLOYEE', TRUE, 3),

    ('OFFBOARDING_CLEARANCE', 'karyawan', 'Karyawan', 'Karyawan yang Mengakhiri Hubungan Kerja', 'EMPLOYEE', TRUE, 1),
    ('OFFBOARDING_CLEARANCE', 'atasan_it_gudang', 'Atasan / IT / Gudang', 'Atasan, IT, atau Petugas Gudang', 'SUPERVISOR', TRUE, 2),
    ('OFFBOARDING_CLEARANCE', 'hrd', 'HRD', 'HRD / Manajemen', 'HRD', TRUE, 3),

    ('TERMINATION_LETTER', 'manajemen_hrd', 'Manajemen / HRD', 'Manajemen atau HRD', 'HRD', TRUE, 1),
    ('TERMINATION_LETTER', 'karyawan', 'Karyawan', 'Karyawan yang Bersangkutan', 'EMPLOYEE', TRUE, 2),

    ('EXPERIENCE_CERTIFICATE', 'manajemen_hrd', 'Manajemen / HRD', 'Manajemen atau HRD', 'HRD', TRUE, 1)
)
INSERT INTO documents.template_signatories
    (template_id, slot_key, label, role_hint, signer_source, is_required, sort_order)
SELECT t.id, s.slot_key, s.label, s.role_hint, s.signer_source, s.is_required, s.sort_order
FROM sig s
JOIN documents.document_types dt ON dt.code = s.code
JOIN documents.document_templates t ON t.document_type_id = dt.id AND t.is_system = TRUE
ON CONFLICT (template_id, slot_key) DO UPDATE SET
    label = EXCLUDED.label,
    role_hint = EXCLUDED.role_hint,
    signer_source = EXCLUDED.signer_source,
    is_required = EXCLUDED.is_required,
    sort_order = EXCLUDED.sort_order;

COMMIT;
