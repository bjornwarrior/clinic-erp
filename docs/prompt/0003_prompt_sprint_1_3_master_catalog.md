Kamu adalah Senior Fullstack Software Engineer (Go, PostgreSQL 15+, React TypeScript) yang bertugas mengeksekusi implementasi **Sprint 1.3 — Master Catalog** secara end-to-end berdasarkan dokumen PRD yang sudah dikunci.

### 1. Konteks & Single Source of Truth
- **Branch Git Aktif:** Pastikan kamu bekerja di branch `feat/sprint-1.3-master-catalog` (jangan pernah commit langsung ke `main`).
- **Dokumen Spesifikasi Utama:** Baca dan ikuti seluruh spesifikasi di `docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md` secara ketat, termasuk:
  - Skema `master` & `logs` menggunakan `INT GENERATED ALWAYS AS IDENTITY` untuk Primary Key.
  - Seluruh entitas tema **Catalog**: Products (termasuk konfigurasi Pre-Order `is_preorder` & `preorder_lead_time_days`), Ingredients/Bahan Baku, Treatments/Services (termasuk `duration_minutes`, `validity_months`, `bom_version`, dan formularium bahan standar), Administration Fees, Packages/Bundles (3-level Shared Quota Pool: `bundles` -> `bundle_benefits` -> `bundle_benefit_items` + `validity_months`), Memberships (`membership_plans`, `membership_benefits` dengan `cycle_number` & `quota_per_cycle`, `membership_benefit_items`), serta `master.catalog_prices` (`regular_price`, `bottom_price`, tanpa kolom statis `hpp_cost`).
  - Seluruh tabel audit trail (`*_histories`) dan fungsi/trigger PostgreSQL otomatis berada di skema `logs`.
- **Arsitektur Generator Repo:**
  - Gunakan `backend/gen/main.go` untuk men-generate modul CRUD Backend (`backend/internal/modules/<schema>/<pkg>`) dan Frontend (`frontend/src/modules/<schema>/<pkg>`).
  - Jika ada tabel/modul lama dari draft sebelumnya yang bentrok atau perlu diganti sesuai PRD final, gunakan `backend/gen-clean/main.go` (`-schema=... -table=...`) agar registry, route, dan navigasi tetap bersih.

---

### 2. Instruksi Eksekusi Bertahap & Git Progress Tracking

Kerjakan tugas ini secara berurutan dalam **4 Fase**, dan **WAJIB melakukan `git add`, `git commit`, dan `git push origin feat/sprint-1.3-master-catalog` di setiap akhir fase** sebagai checkpoint progress:

#### Fase 1: Database Migration (`schema: master` & `schema: logs`)
1. Periksa struktur folder `backend/migrations/` dan buat file migrasi SQL baru (misal `backend/migrations/<timestamp>_sprint_1_3_master_catalog.sql`) sesuai seluruh DDL pada `docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md`.
2. Pastikan urutan eksekusi DDL memperhatikan dependensi Foreign Key, Check Constraints (seperti `bottom_price <= regular_price`, validasi target `item_type`, validasi `preorder_lead_time_days`), Unique Partial Indexes, serta Trigger Audit Trail di schema `logs`.
3. Jalankan migrasi ke PostgreSQL lokal (gunakan `DATABASE_URL` dari `.env`) dan verifikasi seluruh tabel, index, serta trigger terbuat tanpa error (lakukan uji insert/update kecil pada `catalog_prices` dan formularium treatment untuk memastikan trigger di schema `logs` bekerja otomatis, lalu bersihkan data uji).
4. **Git Checkpoint 1:**
   ```bash
   git add backend/migrations/
   git commit -m "feat(db): add sprint 1.3 master catalog and audit log migrations"
   git push origin feat/sprint-1.3-master-catalog
   ```

#### Fase 2: Update Code Generator & Generate Modul Backend + Frontend
1. Periksa `backend/gen/main.go`:
   - Pastikan pemetaan `navGroupFor`, `resourceLabelFor`, dan `iconForTable` sudah mengelompokkan seluruh tabel baru Sprint 1.3 ke dalam grup navigasi **Catalog** (atau **Catalog & Services**) dengan label dan ikon `lucide-react` yang sesuai.
   - Pastikan generator menangani relasi Foreign Key nullable (seperti `outlet_id`, `product_id`, `service_id`, `bundle_id`, `membership_plan_id`) serta kolom `NUMERIC`, `BOOLEAN`, dan `TIMESTAMPTZ` dengan validasi yang aman.
2. Jalankan `go run ./gen` untuk seluruh tabel baru Sprint 1.3 (dan regenerasi tabel yang mengalami penambahan kolom seperti `products` / `services` dengan flag `-force`).
3. Verifikasi `backend/internal/modules/master/generated_registry.go`, `backend/internal/modules/logs/generated_registry.go` (jika di-generate), `frontend/src/routes/generatedRoutes.tsx`, dan `frontend/src/routes/generatedNav.ts`.
4. **Git Checkpoint 2:**
   ```bash
   git add backend/ frontend/ docs/
   git commit -m "feat(gen): generate CRUD modules and navigation for sprint 1.3 catalog"
   git push origin feat/sprint-1.3-master-catalog
   ```

#### Fase 3: Verifikasi Kompilasi, Linting & Penyesuaian Bisnis Kritis
1. Jalankan kompilasi Backend:
   ```bash
   cd backend && go build ./... && go vet ./...
   ```
2. Jalankan linting dan build Frontend:
   ```bash
   cd frontend && npm run lint && npm run build
   ```
3. Perbaiki setiap error TypeScript, import ikon yang belum terdaftar, atau tipe data DTO/handler jika ditemukan sampai kedua build keluar dengan status sukses (`exit code 0`).
4. Pastikan file sensitif (`.env`, credentials) tidak ikut ter-stage di Git.
5. **Git Checkpoint 3:**
   ```bash
   git add .
   git commit -m "fix(catalog): resolve build and lint issues for sprint 1.3 modules"
   git push origin feat/sprint-1.3-master-catalog
   ```
   *(Lewati commit ke-3 jika tidak ada perubahan tambahan setelah Fase 2.)*

#### Fase 4: Dokumentasi Hasil Implementasi
1. Buat laporan hasil pengerjaan lengkap di `docs/catalog/sprint_1_3_implementation_report.md` yang mencakup:
   - Ringkasan tabel & trigger database yang berhasil dimigrasi (`master` & `logs`).
   - Daftar endpoint REST API Backend (`/api/v1/master/...` dan `/api/v1/logs/...`) beserta permission IAM yang terdaftar.
   - Daftar halaman UI Frontend & struktur menu sidebar yang dihasilkan.
   - Bukti/hasil verifikasi trigger audit log (`catalog_price_histories` & histori formularium) serta status `go build` & `npm run build`.
   - Daftar hash `git commit` yang telah di-push pada branch `feat/sprint-1.3-master-catalog`.
2. **Git Checkpoint 4 (Final):**
   ```bash
   git add docs/catalog/sprint_1_3_implementation_report.md
   git commit -m "docs(sprint-1.3): add master catalog implementation report"
   git push origin feat/sprint-1.3-master-catalog
   ```

---

### 3. Aturan Penting
- Jangan ubah struktur arsitektur inti yang sudah berjalan di luar cakupan Sprint 1.3.
- Jika menemukan ambiguitas kecil pada nama kolom atau relasi, rujuk kembali ke `docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md` dan catat keputusannya di `docs/catalog/sprint_1_3_implementation_report.md`.
- Di akhir sesi, tampilkan ringkasan singkat hasil eksekusi seluruh fase beserta output `git log -n 5 --oneline`.