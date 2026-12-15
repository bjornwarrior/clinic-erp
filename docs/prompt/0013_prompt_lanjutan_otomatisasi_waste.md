# Prompt Lanjutan — Penyelesaian Gate Verifikasi Otomatisasi 3 Pintu Masuk Modul `waste`

Gunakan prompt ini untuk melanjutkan eksekusi OpenCode tepat dari titik terakhir sebelum *compacting context* (**implementasi migrasi, backend 3 pintu masuk otomatis ke `waste`, dan frontend sudah selesai & build bersih** — jangan tulis ulang file migrasi, backend service/repository/handler, maupun halaman React yang sudah selesai).

---

```markdown
Lanjutkan pengerjaan tepat dari titik terakhir sebelum compacting context (**implementasi migrasi `20261216120000_waste_automated_entry_pipelines`, backend 3 pintu masuk otomatis ke `waste`, dan frontend sudah selesai & build bersih** — jangan tulis ulang file migrasi, backend service/repository/handler, maupun halaman React yang sudah selesai).

Selesaikan 5 langkah penutup berikut secara berurutan:

### 1. Tuntaskan Integration Test Go yang Tertunda
- Periksa berkas test yang sedang ditulis (`git status` / `git diff` di `backend/internal/modules/`), lalu selesaikan skenario integration test Go untuk:
  1. **Stock Opname Auto-WOF:** Hitung 3 kolom (`good_quantity`, `damaged_quantity`, `expired_quantity`) → *Adjustment* hanya terbentuk jika selisih hitung ≠ `0`; temuan rusak/kedaluwarsa otomatis membuat `WOF` berstatus `SUBMITTED` (`source_type = 'STOCK_OPNAME'`, reason `DAMAGED_IN_STORAGE` / `EXPIRED`) dengan kunci reservasi `WRITE_OFF` (mengurangi Real ATP) dan menonaktifkan batch (`is_active = false`) bila seluruh sisa batch rusak/kedaluwarsa.
  2. **Delivery POD Rusak (`INTERNAL_TRANSFER`):** Validasi wajib `damage_evidence_photo_url` saat `quantity_damaged > 0` (HTTP `400` pesan Indonesia); unit baik masuk stok tujuan, unit rusak masuk stok tujuan lalu langsung terkunci oleh `WOF` `SUBMITTED` (`source_type = 'DELIVERY_POD'`, `DAMAGED_IN_TRANSIT`, Real ATP unit rusak = `0`) beserta metadata kurir.
  3. **QC GRN *Destroy on Site* & Nota Debit Otomatis:** `POST /api/v1/purchasing/receipts/:id/destroy-on-site` dengan `settlement_scheme = 'FINANCIAL_CREDIT'` membuat `WOF` `SUBMITTED` (`deducts_inventory = false`, `QC_REJECTED_DESTROY_ON_SITE`); saat `WOF` disetujui Apoteker/HO, saldo batch tidak terpotong, entri `clinical_waste_logs` (`LOG-YYYYMM-XXXX`) otomatis tercipta, dan Nota Debit finansial (`DN-YYYYMM-XXXX`, `ISSUED_TO_VENDOR`) otomatis terbit dalam transaksi `DBTX` yang sama.
  4. **Physical Return Rejected-Quantity Guard:** Pembuatan Nota Debit fisik dari GRN menolak kuantitas yang melebihi sisa `quantity_rejected - rejected_resolved_quantity` dan memperbarui `rejected_resolved_quantity` saat valid.
  5. **Document Lineage:** Verifikasi penelusuran dua arah untuk node baru `STOCK_OPNAME`, `STOCK_OPNAME ↔ STOCK_WRITE_OFF`, `SHIPMENT ↔ STOCK_WRITE_OFF`, dan `GOODS_RECEIPT ↔ STOCK_WRITE_OFF ↔ DEBIT_NOTE & WASTE_MANIFEST`.
- Jalankan seluruh gerbang uji backend:
  ```bash
  cd backend && go build ./... && go vet ./... && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/...
  ```

### 2. Rebuild Container Docker
- Pastikan build frontend bersih dan bangun ulang container `backend` & `frontend`:
  ```bash
  cd frontend && npm run -s build
  docker compose up -d --build backend frontend
  ```

### 3. Verifikasi Playwright E2E (100% PASS & Cleanup)
- Tambahkan skenario E2E untuk ketiga jalur otomatis di atas pada suite Playwright (`frontend/e2e/waste-module.spec.ts`, `e2e/inventory-module.spec.ts`, `e2e/delivery-and-lineage.spec.ts`, `e2e/purchasing-module.spec.ts`).
- Pastikan cleanup `afterAll` hanya menghapus data uji dengan prefix test sendiri (jangan menyentuh data seed atau residu prefix lain).
- Jalankan:
  ```bash
  cd frontend && npx playwright test e2e/waste-module.spec.ts e2e/inventory-module.spec.ts e2e/delivery-and-lineage.spec.ts e2e/purchasing-module.spec.ts
  ```

### 4. Pembaruan Dokumentasi & `CONTEXT.md`
- Perbarui kelima dokumen berikut agar mencatat seluruh rincian otomatisasi 3 pintu masuk `waste` dan hasil verifikasinya:
  1. `docs/modules/waste_module_implementation.md`
  2. `docs/modules/INVENTORY_SPRINT_3_2.md`
  3. `docs/modules/delivery_module_implementation.md`
  4. `docs/modules/purchasing_module_implementation.md`
  5. `CONTEXT.md` (ringkas ≤ 80 baris pada bagian sprint terbaru, pastikan target berikutnya tetap **Sprint 4 — modul `emr` dengan integrasi otomatis `RecordClinicalWaste` ke Buku TPS limbah**).

### 5. Incremental Git Commits
- Buat commit secara bertahap dan bersih (migrasi, backend, frontend, tests & dokumentasi).
- **Penting:** Jangan sertakan file untracked milik user (`docs/prd/010_*`, `frontend/src/modules/inventory/InventoryMovementsPage.tsx`, `docs/prd/013_*`, `docs/prompt/0011_*`, `docs/prompt/0013_*`, `docs/user_stories/003_*`) ke dalam commit.
```