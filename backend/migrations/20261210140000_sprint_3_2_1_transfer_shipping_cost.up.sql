-- =============================================================================
-- Sprint 3.2.1 — Biaya Ongkos Kirim pada Pengiriman Transfer
--
-- Menambah kolom `shipping_cost` pada tabel pengiriman transfer. Nilainya
-- dibebankan otomatis sebagai landed cost ke HPP cabang tujuan saat barang
-- diterima (dihitung di Go service layer, bukan trigger).
--
-- Idempoten: aman dijalankan berulang kali.
-- =============================================================================

BEGIN;

ALTER TABLE inventory.stock_transfer_shipments
    ADD COLUMN IF NOT EXISTS shipping_cost NUMERIC(18,4) NOT NULL DEFAULT 0 CHECK (shipping_cost >= 0);

COMMENT ON COLUMN inventory.stock_transfer_shipments.shipping_cost IS
    'Biaya ongkos kirim pengiriman transfer; dibebankan sebagai landed cost ke HPP cabang tujuan saat penerimaan.';

COMMIT;
