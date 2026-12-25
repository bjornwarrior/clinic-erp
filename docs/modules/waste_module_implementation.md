# Modul Limbah Medis B3 & Pemusnahan Stok (`waste`) — Dokumentasi Implementasi

> **Status:** ✅ Selesai
> **PRD Acuan:** `docs/prd/017_prd_sprint_3_4_waste_limbah_medis_b3_dan_write_off.md`
> **Tanggal Verifikasi:** 15 Desember 2026

Dokumen ini menjelaskan modul `waste` — pemusnahan stok, buku timbulan TPS, manifest pengangkutan B3 (Festronik), rekonsiliasi vial bekas, dan jejak audit — beserta integrasinya dengan `inventory`, `purchasing`, `master`, dan `supplychain`.

---

## 1. Peta Implementasi

| Lapisan | Berkas / Artefak | Keterangan |
| :--- | :--- | :--- |
| Migrasi | `backend/migrations/20261215120000_sprint_3_4_waste_module.{up,down}.sql` | Skema `waste` (8 tabel), perluasan `master.products`/`ingredients`/`vendors`, constraint `WRITE_OFF`, 14 permission + role permission |
| Seeder | `backend/seeds/waste_sprint_3_4_seed.sql` | 4 kategori KLHK, penanda vial kembali, transporter B3 berizin, 2 WOF, 4 timbulan TPS, 1 manifest, 1 rekonsiliasi (idempoten) |
| Domain | `backend/internal/modules/waste/domain/waste.go` | Row/filter/input/summary tanpa singkatan, `shopspring/decimal` untuk seluruh kuantitas |
| Repository | `repository/{write_off,clinical_log,manifest,reconciliation,audit,repository}_repository.go` | Query ber-whitelist sorting, `DBTX`, nomor otomatis WOF/LOG/MNF/REK |
| Service | `service/{write_off,clinical_log,manifest,reconciliation,audit,service}_service.go` | State machine, reservasi Real ATP, FIFO, timbulan otomatis, validasi investigasi |
| Handler | `handler/{handler,routes}.go` | 30 endpoint `/api/v1/waste/*` + registrasi permission IAM |
| Registrasi | `backend/cmd/api/main.go` | `wastehandler.RegisterRoutes(v1, dbPool, iamService)` |
| Frontend | `frontend/src/modules/waste/{api,types,format,index}.ts` | Kontrak API, tipe, format Rupiah/berat/tanggal Indonesia |
| Frontend | `StockWriteOffsPage.tsx`, `ClinicalWasteLogsPage.tsx`, `WasteManifestsPage.tsx`, `EmptyContainerReconciliationsPage.tsx`, `WasteAuditLogsPage.tsx` | Lima halaman operasional |
| Navigasi | `frontend/src/App.tsx`, `layouts/DashboardLayout.tsx` | Rute `/waste/*` dengan `ProtectedRoute` + grup sidebar **Limbah Medis & Pemusnahan** |
| Lineage | `supplychain/repository/lineage_repository.go`, `service/lineage_service.go`, `frontend/src/modules/supplychain/*` | Node `STOCK_WRITE_OFF` & `WASTE_MANIFEST`, label dan tahapan rantai |
| Fix AJAX | `purchasing/{domain,repository,service}/returnable_bill*`, `DebitNotesPage.tsx` | `GET /purchasing/bills/search-for-return` + combobox faktur pemasok |
| Test Go | `waste/service/waste_integration_test.go`, `purchasing/service/returnable_bill_integration_test.go`, `supplychain/service/waste_lineage_integration_test.go` | 6 test integrasi |
| E2E | `frontend/e2e/waste-module.spec.ts`, `frontend/e2e/purchasing-module.spec.ts` | 7 skenario limbah + 9 skenario pengadaan |

---

## 2. Model Data

```mermaid
erDiagram
    waste_categories ||--o{ stock_write_off_items : "mengklasifikasi"
    waste_categories ||--o{ clinical_waste_logs : "mengklasifikasi"
    stock_write_offs ||--o{ stock_write_off_items : "merinci batch"
    stock_write_offs ||--o{ clinical_waste_logs : "menghasilkan timbulan"
    waste_manifests ||--o{ waste_manifest_items : "mengangkut"
    clinical_waste_logs ||--o| waste_manifest_items : "diangkut melalui"
    master_products ||--o{ stock_write_off_items : "produk"
    master_ingredients ||--o{ stock_write_off_items : "bahan baku"
    inventory_item_batches ||--o{ stock_write_off_items : "batch dimusnahkan"
    inventory_stock_reservations ||--o| stock_write_off_items : "kunci Real ATP"
    master_vendors ||--o{ waste_manifests : "transporter B3"
    iam_users ||--o{ waste_audit_logs : "aktor"

    waste_categories {
        uuid id PK
        varchar category_code UK
        varchar category_name
        varchar hazard_classification
        int max_storage_days
        varchar default_unit_code
        text handling_instructions
        boolean is_active
    }
    stock_write_offs {
        uuid id PK
        varchar write_off_number UK
        int company_id FK
        int outlet_id FK
        varchar write_off_reason
        text reason_notes
        varchar status
        numeric total_cost_of_goods_sold_loss
        numeric total_estimated_weight_kilogram
        uuid requested_by_user_id FK
        uuid approved_by_user_id FK
        text rejection_reason
    }
    stock_write_off_items {
        uuid id PK
        uuid stock_write_off_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        uuid batch_id FK
        uuid waste_category_id FK
        numeric quantity_written_off
        numeric unit_cost_of_goods_sold
        numeric total_cost_of_goods_sold_loss
        numeric estimated_weight_kilogram
        uuid stock_reservation_id FK
    }
    clinical_waste_logs {
        uuid id PK
        varchar waste_log_number UK
        int company_id FK
        int outlet_id FK
        uuid waste_category_id FK
        varchar source_type
        uuid source_document_id
        varchar source_document_number
        numeric weight_kilogram
        int container_count
        varchar container_type
        varchar storage_location_code
        timestamptz generated_at
        timestamptz storage_deadline_at
        varchar status
        uuid recorded_by_user_id FK
    }
    waste_manifests {
        uuid id PK
        varchar manifest_number UK
        varchar festronik_manifest_number
        int company_id FK
        int outlet_id FK
        int transporter_vendor_id FK
        varchar vehicle_plate_number
        varchar driver_name
        varchar internal_witness_name
        timestamptz handed_over_at
        numeric total_weight_kilogram
        int total_containers
        text handover_photo_url
        varchar destruction_certificate_number
        varchar status
        uuid created_by_user_id FK
    }
    waste_manifest_items {
        uuid id PK
        uuid waste_manifest_id FK
        uuid clinical_waste_log_id FK
        numeric weight_kilogram
        int container_count
    }
    empty_container_reconciliations {
        uuid id PK
        varchar reconciliation_number UK
        int company_id FK
        int outlet_id FK
        date reconciliation_date
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        numeric expected_consumed_quantity
        numeric returned_empty_quantity
        numeric variance_quantity
        text discrepancy_notes
        uuid verified_by_user_id FK
    }
    waste_audit_logs {
        bigint id PK
        varchar entity_type
        uuid entity_id
        varchar action
        uuid actor_user_id FK
        varchar actor_name
        int outlet_id FK
        text reason
        jsonb old_values
        jsonb new_values
    }
```

### 2.1 Ringkasan 8 Tabel `waste`

| No | Tabel | Primary Key | Peran |
| :-: | :--- | :--- | :--- |
| 1 | `waste_categories` | `UUID` | Master klasifikasi limbah B3 KLHK + batas hari penyimpanan |
| 2 | `stock_write_offs` | `UUID` | Header pemusnahan `WOF-YYYYMM-XXXX` dan status persetujuan |
| 3 | `stock_write_off_items` | `UUID` | Baris batch, kategori, kuantitas, HPP kerugian, reservasi |
| 4 | `clinical_waste_logs` | `UUID` | Buku TPS `LOG-YYYYMM-XXXX` + tenggat simpan |
| 5 | `waste_manifests` | `UUID` | Manifest pengangkutan `MNF-YYYYMM-XXXX` + Festronik/sertifikat |
| 6 | `waste_manifest_items` | `UUID` | Timbulan TPS yang diangkut (satu log hanya untuk satu manifest) |
| 7 | `empty_container_reconciliations` | `UUID` | Rekonsiliasi `REK-YYYYMM-XXXX` pemakaian vs vial kosong |
| 8 | `waste_audit_logs` | `BIGINT IDENTITY` | Jejak audit dengan metadata dokumen/batch/item |

### 2.2 Perluasan Master

| Tabel | Kolom | Nilai / Kegunaan |
| :--- | :--- | :--- |
| `master.products` | `requires_empty_container_return`, `default_waste_category_code` | Menandai produk bermerek yang wajib mengembalikan vial/kemasan |
| `master.ingredients` | `requires_empty_container_return`, `default_waste_category_code` | Sama untuk bahan baku injeksi (Botox, filler, meso) |
| `master.vendors` | `is_hazardous_waste_transporter`, `environmental_license_number` | Menandai transporter berizin KLHK; nomor izin tampil di UI |

Kategori seed: `A337-1` (infeksius & benda tajam, 2 hari), `A337-2` (farmasi kedaluwarsa, 90 hari), `A337-3` (kimia & reagen, 90 hari), `B104d` (vial/kemasan bekas, 90 hari).

---

## 3. State Machine & Alur Kerja

### 3.1 Pemusnahan Stok (WOF)

```mermaid
stateDiagram-v2
    [*] --> DRAFT : Simpan Draf
    DRAFT --> SUBMITTED : Ajukan (kunci Real ATP)
    SUBMITTED --> APPROVED : Setujui (potong stok FIFO + timbulan TPS)
    SUBMITTED --> REJECTED : Tolak (alasan wajib + lepas kunci)
    DRAFT --> CANCELLED : Batalkan draf
    APPROVED --> [*]
    REJECTED --> [*]
    CANCELLED --> [*]
```

### 3.2 Timbulan TPS (LOG)

```mermaid
stateDiagram-v2
    [*] --> STORED_IN_TPS : Catat manual / otomatis dari WOF
    STORED_IN_TPS --> SCHEDULED_FOR_PICKUP : Dipilih ke manifest
    SCHEDULED_FOR_PICKUP --> HANDED_OVER : Serah terima Festronik
    HANDED_OVER --> CERTIFIED_DESTROYED : Sertifikat pemusnahan diunggah
    STORED_IN_TPS --> [*] : Hapus catatan (belum diangkut)
```

### 3.3 Manifest Pengangkutan B3 (MNF)

```mermaid
stateDiagram-v2
    [*] --> DRAFT : Pilih timbulan TPS & transporter
    DRAFT --> HANDED_OVER : Serah terima (Festronik, nopol, pengemudi, saksi, foto)
    HANDED_OVER --> CERTIFIED_DESTROYED : Unggah sertifikat pemusnahan
    DRAFT --> CANCELLED : Batalkan manifest
```

### 3.4 Eksekusi Atomik Persetujuan WOF

Dalam satu `DBTX` (`ApproveStockWriteOff`):

1. Validasi status `SUBMITTED` dan kecukupan `batch_stocks.quantity`.
2. Ubah reservasi `WRITE_OFF` menjadi `FULFILLED` agar kunci Real ATP dilepas tepat sebelum pemotongan.
3. Potong `batch_stocks.quantity` dan `product_stocks.quantity` (tidak menyentuh `available_quantity`/`initial_quantity`).
4. Konsumsi `valuation_layers` FIFO, hitung `unit_cost_of_goods_sold` dan `total_cost_of_goods_sold_loss`.
5. Tulis `stock_movements` bertipe `WASTE` (`reference_type = STOCK_WRITE_OFF`) + `stock_movement_details`.
6. Buat `clinical_waste_logs` otomatis (`source_type = STOCK_WRITE_OFF`, kategori default farmasi/B104d, `storage_deadline_at = NOW() + max_storage_days`).
7. Tulis `waste_audit_logs` dengan `document_number`, `batch_number`, `item_name`, `item_code`.

Penolakan mewajibkan alasan, mengubah reservasi menjadi `RELEASED`, dan menulis audit `REJECTED`. Pembatalan hanya berlaku untuk `DRAFT` dan melepas reservasi bila ada.

### 3.5 Lineage Dokumen

`GET /api/v1/supply-chain/lineage` dan `/lineage/search` mendukung dua tipe baru:

- `STOCK_WRITE_OFF` → hulu `GOODS_RECEIPT`/`PURCHASE_ORDER` lewat batch, hilir `WASTE_MANIFEST`.
- `WASTE_MANIFEST` → hulu seluruh `STOCK_WRITE_OFF` sumber timbulan, hilir sertifikat pemusnahan.

Tombol **Lihat Alur Dokumen** pada detail WOF/manifest membuka `/supply-chain/lineage?type=...&id=...`.

### 3.6 Rekonsiliasi Vial Bekas

`expected_consumed_quantity` dihitung dari `stock_movement_details` mutasi keluar (`SALE`, `RECIPE_DEDUCT`, `BOM_DEDUCT`, `WASTE`, `ADJUSTMENT`) pada rentang tanggal & cabang untuk item bertanda `requires_empty_container_return`. `variance_quantity = expected - returned`; bila selisih ≠ 0, `discrepancy_notes` wajib (divalidasi server dan klien).

---

## 4. Kontrak API

Seluruh endpoint berada di bawah `/api/v1/waste` dan mengembalikan `{ "data": ... }`.

| Method | Path | Permission | Keterangan |
| :--- | :--- | :--- | :--- |
| GET | `/options` | `waste:category:read` | Kategori, PT, cabang, transporter berizin, jenis kemasan, default user |
| GET | `/categories` | `waste:category:read` | Daftar kategori KLHK |
| POST | `/categories` | `waste:category:manage` | Buat kategori |
| PUT | `/categories/:id` | `waste:category:manage` | Ubah kategori |
| GET | `/write-offs` | `waste:write_off:read` | Daftar WOF + `summary` KPI (filter & sort server-side) |
| GET | `/write-offs/batches` | `waste:write_off:read` | Pencarian batch AJAX (`q`, `outlet_id`) + Real ATP + HPP satuan |
| GET | `/write-offs/:id` | `waste:write_off:read` | Detail WOF + baris batch |
| POST | `/write-offs` | `waste:write_off:create` | Buat draf |
| PUT | `/write-offs/:id` | `waste:write_off:create` | Ubah draf |
| POST | `/write-offs/:id/submit` | `waste:write_off:create` | Ajukan + reservasi `WRITE_OFF` |
| POST | `/write-offs/:id/approve` | `waste:write_off:approve` | Setujui, potong stok, FIFO, timbulan otomatis |
| POST | `/write-offs/:id/reject` | `waste:write_off:approve` | Tolak dengan `reason` wajib |
| POST | `/write-offs/:id/cancel` | `waste:write_off:create` | Batalkan draf |
| GET | `/clinical-logs` | `waste:log:read` | Buku TPS + KPI berat/tenggat |
| GET | `/clinical-logs/:id` | `waste:log:read` | Detail timbulan |
| POST | `/clinical-logs` | `waste:log:create` | Catat timbulan manual |
| PUT | `/clinical-logs/:id` | `waste:log:create` | Ubah timbulan |
| DELETE | `/clinical-logs/:id` | `waste:log:create` | Hapus timbulan (belum diangkut) |
| GET | `/manifests` | `waste:manifest:read` | Daftar manifest + KPI |
| GET | `/manifests/available-logs` | `waste:manifest:create` | Timbulan TPS siap diangkut per cabang |
| GET | `/manifests/:id` | `waste:manifest:read` | Detail manifest + item |
| POST | `/manifests` | `waste:manifest:create` | Buat draf manifest |
| POST | `/manifests/:id/handover` | `waste:manifest:handover` | Serah terima Festronik/foto wajib |
| POST | `/manifests/:id/certify` | `waste:manifest:certify` | Unggah sertifikat pemusnahan |
| POST | `/manifests/:id/cancel` | `waste:manifest:create` | Batalkan manifest |
| GET | `/reconciliations` | `waste:reconciliation:read` | Daftar rekonsiliasi + KPI |
| GET | `/reconciliations/items` | `waste:reconciliation:read` | Item bertanda wajib kembali |
| GET | `/reconciliations/expected-consumption` | `waste:reconciliation:create` | Pratinjau pemakaian seharusnya |
| GET | `/reconciliations/:id` | `waste:reconciliation:read` | Detail rekonsiliasi |
| POST | `/reconciliations` | `waste:reconciliation:create` | Simpan rekonsiliasi |
| GET | `/audit-logs` | `waste:audit:read` | Jejak audit + metadata dokumen/batch |

Endpoint pendukung: `GET /api/v1/purchasing/bills/search-for-return` (`purchasing:return:create`).

### 4.1 Parameter Daftar

Semua daftar menerima `page`, `limit`, `search`, `outlet_id`, `date_from`, `date_to`, `sort_by`, `sort_dir`, dan filter status/kategori/reason sesuai entitas. Whitelist kolom sort ditentukan di repository (tanpa interpolasi input pengguna); tanggal selalu `NULLS LAST`. Objek `summary` dihitung dengan klausa `WHERE` yang sama sehingga kartu KPI selalu sinkron dengan filter & cabang aktif.

---

## 5. RBAC

| Role | Kategori | WOF Baca | WOF Buat | WOF Setuju | TPS Baca | TPS Catat | Manifest Baca | Manifest Buat | Serah Terima | Sertifikat | Rekonsiliasi | Audit |
| :--- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| `SUPER_ADMIN` | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| `HO_MANAGER` | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| `INVENTORY_MGR` | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| `APOTEKER` | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| `BRANCH_MGR` | ✅ | ✅ | ✅ | – | ✅ | ✅ | ✅ | – | – | – | ✅ | ✅ |
| `PERAWAT` | ✅ | – | – | – | ✅ | ✅ | ✅ | – | – | – | ✅ | ✅ |
| `FINANCE_MGR` | ✅ | ✅ | – | – | – | – | – | – | – | – | – | ✅ |

Empat belas izin: `waste:category:read/manage`, `waste:write_off:read/create/approve`, `waste:log:read/create`, `waste:manifest:read/create/handover/certify`, `waste:reconciliation:read/create`, `waste:audit:read`.

---

## 6. Standar UI/UX

| Aspek | Implementasi |
| :--- | :--- |
| KPI | 4 kartu per halaman, sinkron cabang aktif + seluruh filter |
| Filter | Grid 12 kolom `lg:grid-cols-12`, `date_from`/`date_to`, **Reset Filter** sejajar |
| Sorting | Header `SortableHeader` siklus ASC → DESC → default dengan `aria-sort` |
| Modal | `Modal` purchasing, `MetaList`/`MetaItem`, footer sticky, `max-w-5xl` untuk detail |
| Konfirmasi | `ConfirmActionModal` untuk ajukan/setujui/tolak/batal/serah terima/sertifikat |
| Toast | `useToast` global, auto-dismiss 2.500 ms |
| Format | Rupiah (`Rp 10.000.000`), berat (`1,5 kg`), tanggal Indonesia (`15 Des 2026, 09:30 WIB`) |
| Larangan | Tanpa `_`, UUID mentah, atau JSON mentah; batch/dokumen selalu nomor human-readable |
| Hitung mundur | Badge hari tersisa timbulan TPS; merah bila mendekati/melewati tenggat |
| Selisih | Rekonsiliasi menyorot `expected`, `returned`, dan `variance` per satuan |

---

## 7. Hasil Pengujian

### 7.1 Backend (Go)

| Test | Cakupan | Hasil |
| :--- | :--- | :-- |
| `TestWriteOffLifecycleLocksRealATPAndConsumesFIFOValuation` | Draf → ajukan (Real ATP turun/reservasi aktif) → setujui (stok & FIFO terpotong, mutasi `WASTE`, timbulan otomatis, kerugian HPP) | ✅ PASS |
| `TestWriteOffRejectReleasesReservationAndRequiresReason` | Tolak tanpa alasan ditolak; dengan alasan status `REJECTED` + reservasi `RELEASED` | ✅ PASS |
| `TestClinicalWasteLogAndManifestStateTransitions` | Timbulan → manifest draf → serah terima → sertifikat + sinkronisasi status log | ✅ PASS |
| `TestEmptyContainerReconciliationComputesExpectedAndRequiresNotes` | Perhitungan pemakaian otomatis + validasi catatan investigasi | ✅ PASS |
| `TestSearchBillsForReturnFiltersUnpaidAndMatchesDocumentNumbers` | Pencarian faktur belum lunas, filter vendor/GRN, status 3-Way Match, sisa kredit | ✅ PASS |
| `TestWasteLineageConnectsWriteOffAndManifest` | Lineage dua arah WOF ↔ Manifest + pencarian dokumen | ✅ PASS |

Gate: `go build ./...`, `go vet ./...`, dan `go test -count=1 ./internal/modules/...` lulus (11 paket `ok`).

### 7.2 Frontend & E2E

`frontend/e2e/waste-module.spec.ts` — **7/7 PASS**:

1. KPI, rentang tanggal, reset filter, sorting seluruh kolom, bebas UUID/underscore.
2. Siklus WOF: draf batch AJAX → ajukan → setujui → timbulan otomatis → lineage.
3. Penolakan wajib alasan + kunci stok dilepas.
4. Buku TPS manual + hitung mundur batas simpan.
5. Manifest: pilih timbulan, serah terima Festronik + foto, sertifikat, lineage dua arah.
6. Rekonsiliasi: hitung otomatis, selisih disorot, catatan investigasi wajib.
7. Audit: metadata batch/dokumen + tabel **Atribut | Sebelum | Sesudah**.

`frontend/e2e/purchasing-module.spec.ts` — **9/9 PASS**, termasuk skenario combobox faktur pemasok `search-for-return` (nomor `BILL-`, invoice vendor, status 3-Way Match, sisa kredit).

`npm run -s build` lulus tanpa error TypeScript; Docker `backend` & `frontend` dibangun ulang dan seluruh endpoint live diuji HTTP 200. **Full suite Playwright 60/60 PASS** (attendance, delivery/lineage, HR, inventory, purchasing, purchasing-bills, waste) setelah penyesuaian selektor E2E lama.

---

## 8. Panduan Pengguna

### 8.1 Menyusun Pemusnahan Stok

1. Buka **Limbah Medis & Pemusnahan → Pemusnahan Stok**.
2. Klik **Buat Pemusnahan**, pilih cabang, alasan (kedaluwarsa, rusak, terkontaminasi, sisa vial, recall), dan isi catatan.
3. Cari batch pada kolom pencarian; kartu opsi menampilkan nomor batch, kedaluwarsa, **Real ATP**, dan HPP satuan. Isi kuantitas dan perkiraan berat.
4. **Simpan Draf**, lalu **Ajukan Persetujuan** — sistem mengunci stok (Real ATP turun).
5. Apoteker/HO membuka **Detail** lalu **Setujui Pemusnahan**. Stok, nilai FIFO, mutasi `WASTE`, dan timbulan TPS tercatat otomatis. Bila pengajuan keliru, gunakan **Tolak** dan isi alasan wajib.
6. Gunakan **Lihat Alur Dokumen** untuk menelusuri GRN/PO asal dan manifest pengangkut.

### 8.2 Mencatat Timbulan TPS

1. Buka **Buku TPS Limbah**, klik **Catat Timbulan**.
2. Pilih cabang, kategori KLHK, berat, jumlah & jenis kemasan, lokasi TPS, dan catatan.
3. Sistem menghitung tenggat simpan dari `max_storage_days`; badge menghitung mundur dan menandai timbulan yang mendekati batas.

### 8.3 Serah Terima & Sertifikat Manifest

1. Buka **Manifest Pengangkutan B3** → **Buat Manifest**.
2. Pilih cabang, transporter berizin (nomor izin KLHK tampil), nopol, pengemudi, saksi internal, lalu centang timbulan TPS yang diangkut.
3. Pada detail, klik **Catat Serah Terima**, isi nomor Festronik, waktu, pihak kendaraan, dan tautan foto bukti (wajib).
4. Setelah transporter menyerahkan sertifikat, klik **Unggah Sertifikat Pemusnahan** dan isi nomor + tautan dokumen. Status menjadi **Bersertifikat Dimusnahkan**.

### 8.4 Rekonsiliasi Vial Bekas

1. Buka **Rekonsiliasi Vial Bekas** → **Catat Rekonsiliasi**.
2. Pilih cabang, item wajib kembali, dan periode pemakaian; klik **Hitung Otomatis**.
3. Masukkan jumlah vial kosong yang kembali. Bila terdapat selisih, isi **Catatan investigasi** (wajib) lalu simpan.

### 8.5 Jejak Audit

Halaman **Jejak Audit Limbah** menampilkan aktor, aksi, nomor dokumen, dan nomor batch. Tombol **Buka perbandingan audit** menyajikan tabel **Atribut | Sebelum | Sesudah** dalam format manusiawi (tanpa UUID/JSON/underscore).

---

## 9. Catatan Operasional

- Nomor dokumen: `WOF-YYYYMM-XXXX`, `LOG-YYYYMM-XXXX`, `MNF-YYYYMM-XXXX`, `REK-YYYYMM-XXXX`.
- Migrasi & seeder diterapkan manual via `psql` (belum ada migration runner); keduanya idempoten dan `down.sql` reversible.
- Seluruh mutasi memakai `DBTX`; audit ditulis pada transaksi yang sama dan gagal audit menggagalkan transaksi.
- Data uji E2E dibersihkan pada `beforeAll`/`afterAll` dengan prefix unik; snapshot `product_stocks` dipulihkan setelah pengujian.
- Integrasi EMR Sprint 4 disiapkan lewat fungsi internal `RecordClinicalWaste(ctx, tx, input)`.

---

## 10. Pipa Entri Otomatis Limbah (Sprint 3.5 — Desember 2026)

Tiga peristiwa operasional kini bermuara otomatis ke `waste.stock_write_offs` tanpa input manual:

| Sumber | Pemicu | `source_type` | `deducts_inventory` | Alasan | Bentuk |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Stock Opname | Barang rusak/kedaluwarsa pada kertas kerja opname | `STOCK_OPNAME` | `true` | `DAMAGED_IN_STORAGE` / `EXPIRED` | 1 WOF per alasan, status `SUBMITTED`, batch dikarantina bila seluruh sisa rusak |
| Delivery POD | `quantity_damaged > 0` pada bukti terima transfer internal | `DELIVERY_POD` | `true` | `DAMAGED_IN_TRANSIT` | 1 WOF `SUBMITTED` di cabang tujuan, Real ATP barang rusak = 0 |
| QC GRN | Tombol **Musnahkan di Tempat** pada penerimaan barang | `GOODS_RECEIPT_REJECTION` | `false` | `QC_REJECTED_DESTROY_ON_SITE` | 1 WOF `SUBMITTED` non-stok beserta `settlement_scheme` |

### 10.1 Perubahan Skema

Migrasi idempoten/reversible `20261216120000_waste_automated_entry_pipelines.{up,down}.sql`:

- `waste.stock_write_offs`: `deducts_inventory`, `source_type`, `source_document_id`, `source_document_number`, `settlement_scheme` (`FINANCIAL_CREDIT` | `REPLACEMENT` | `INTERNAL_LOSS`), `evidence_photo_url`; constraint alasan menambah `DAMAGED_IN_TRANSIT` & `QC_REJECTED_DESTROY_ON_SITE`; indeks `(source_type, source_document_id)`.
- `waste.stock_write_off_items.batch_id` menjadi **nullable** karena barang tolak QC tidak pernah masuk stok.
- `inventory.stock_count_items`: `good_quantity`, `damaged_quantity`, `expired_quantity` (+ backfill dari `physical_qty`).
- `delivery.proof_of_deliveries.damage_evidence_photo_url`.
- `purchasing.goods_receipt_items.rejected_resolved_quantity` (+ backfill dari nota debit terbit).
- Aksi audit baru `WRITE_OFF_CREATED` & `DAMAGE_WRITE_OFF`.

```mermaid
stateDiagram-v2
    [*] --> SUBMITTED: Opname / POD / QC GRN membuat WOF otomatis
    SUBMITTED --> APPROVED: Setujui (potong stok bila deducts_inventory)
    SUBMITTED --> REJECTED: Tolak beralasan (kunci stok dilepas)
    APPROVED --> [*]: Timbulan TPS + (FINANCIAL_CREDIT) nota debit
    REJECTED --> [*]
```

### 10.2 Perilaku Persetujuan

- `deducts_inventory = true`: jalur lama — potong `batch_stocks`/`product_stocks`, konsumsi FIFO `valuation_layers`, tulis mutasi `WASTE`, catat timbulan TPS `LOG-YYYYMM-XXXX` dalam satu `DBTX`.
- `deducts_inventory = false` (musnah di tempat): **tanpa** pemotongan stok; kerugian informasional dihitung dari harga satuan dasar GRN, status tetap `APPROVED`, timbulan `LOG-YYYYMM-XXXX` tetap dibuat, dan untuk `FINANCIAL_CREDIT` sistem menerbitkan nota debit `DN-YYYYMM-XXXX` berstatus `ISSUED_TO_VENDOR` pada transaksi yang sama.
- WOF otomatis selalu lahir `SUBMITTED`; persetujuan tetap memerlukan izin `waste:write_off:approve`.

### 10.3 Keterkaitan Dokumen (Lineage)

`supplychain` menambah node `STOCK_OPNAME` serta relasi `STOCK_OPNAME ↔ STOCK_WRITE_OFF`, `SHIPMENT ↔ STOCK_WRITE_OFF`, dan `GOODS_RECEIPT ↔ STOCK_WRITE_OFF ↔ DEBIT_NOTE`/`WASTE_MANIFEST`, sehingga halaman **Alur Dokumen** dapat ditelusuri dua arah.

### 10.4 Antarmuka

- `StockWriteOffsPage` menampilkan badge sumber (`Opname Stok`, `Bukti Terima`, `Tolak QC`), penanda **Non-Stok (Tolak QC)** untuk baris tanpa batch, pratinjau foto bukti, dan skema penyelesaian; mendukung tautan dalam `?search=WOF-...`.
- Halaman opname, surat jalan, dan penerimaan barang menautkan langsung ke WOF terkait.

### 10.5 Pengujian

- Go: `TestStockOpnameDamageAndExpiryCreateWriteOff`, `TestDeliveryPodDamageCreatesWriteOff`, `TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote`, `TestDebitNoteConsumesRemainingRejectedQuantity`, `TestWasteLineageConnectsWriteOffAndManifest` — PASS.
- Playwright: `waste-module.spec.ts` 7/7, `inventory-module.spec.ts` 20/20, `delivery-and-lineage.spec.ts` 8/8, `purchasing-module.spec.ts` 10/10 — PASS.

## 11. Pensiun Perangkat & E-Waste (Gelombang 2)

Perangkat medis/operasional yang dipensiunkan atau rusak dalam perjalanan dicatat pada buku limbah B3 sebagai e-waste.

- `waste.clinical_waste_logs.source_type` menerima nilai **`DEVICE_RETIREMENT`** (migrasi `20261219120000_device_waste_source_type`), sehingga aksi **Pensiunkan** pada `/master/devices` menulis log TPS dengan jenis limbah yang dipilih pengguna, berat (kg), dan catatan.
- `waste.stock_write_off_items` menerima baris `DEVICE` dengan `device_id` (migrasi `20261220120000_device_write_off_items`). Perangkat tidak memiliki batch, sehingga WOF perangkat bersifat **non-stok** (`deducts_inventory = false`) dan tidak memotong saldo/valuasi inventori.
- Unit perangkat rusak pada POD transfer otomatis membuka WOF `DAMAGED_IN_TRANSIT`/`DELIVERY_POD` berisi baris perangkat; persetujuan WOF tetap menerbitkan timbulan TPS dan tidak mengubah status perangkat (`MAINTENANCE`).

Pengujian Go: `TestDeviceTransitDamageCreatesMaintenanceWriteOff` dan suite waste penuh — PASS.
