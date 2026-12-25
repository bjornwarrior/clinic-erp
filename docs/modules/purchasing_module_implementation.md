# Modul Pengadaan & Penerimaan Barang (`purchasing`) — Dokumentasi Implementasi

> **Status:** ✅ Selesai (MVP-1, MVP-2, MVP-3, dan penyempurnaan UI/UX)
> **PRD Acuan:** `docs/prd/015_prd_015_modul_pengadaan_penerimaan_barang_purchasing.md`
> **Tanggal Verifikasi:** 12 Desember 2026

Dokumen ini menjadi rujukan tunggal implementasi modul `purchasing`: peta kode, model data, alur status, integrasi atomik ke `inventory`, kontrak REST API, standar antarmuka, hasil pengujian, dan panduan operasional singkat.

---

## 1. Peta Implementasi

| Lapisan | Berkas / Artefak | Keterangan | Status |
| :--- | :--- | :--- | :--- |
| Migrasi | `backend/migrations/20261211120000_purchasing_module.{up,down}.sql` | 11 tabel `purchasing`, permission `purchasing:*`, dimensi fisik item | ✅ |
| Migrasi | `backend/migrations/20261211130000_purchasing_debit_note_movement.{up,down}.sql` | Nilai `PURCHASE_RETURN` pada `inventory.stock_movements` | ✅ |
| Seeder | `backend/seeds/purchasing_seed.sql` | 2 PT, 6 departemen, 3 vendor, 3 kurir, 6 PR, 5 PO, 3 GRN, 3 faktur, 2 nota debit, sinkronisasi stok, 35+ audit | ✅ |
| Domain | `domain/purchase_request.go`, `purchase_order.go`, `goods_receipt.go`, `vendor_bill.go`, `three_way_match.go`, `debit_note.go`, `audit_log.go` | DTO input/filter/row tanpa singkatan | ✅ |
| Repository | `repository/purchase_request_repository.go`, `purchase_order_repository.go`, `goods_receipt_repository.go`, `vendor_bill_repository.go`, `debit_note_repository.go`, `audit_log_repository.go` | Query + whitelist sorting + `DBTX` | ✅ |
| Service | `service/purchase_request_service.go`, `purchase_order_service.go`, `goods_receipt_service.go`, `vendor_bill_service.go`, `debit_note_service.go`, `service.go` | Aturan bisnis, state machine, alokasi ongkir, anti-backdate, audit atomik | ✅ |
| Handler | `handler/purchase_request_handler.go`, `purchase_order_handler.go`, `goods_receipt_handler.go`, `vendor_bill_handler.go`, `debit_note_handler.go`, `audit_log_handler.go`, `routes.go` | Validasi request + pemetaan error HTTP | ✅ |
| Integrasi | `inventory` (batch, `batch_stocks`, `product_stocks`, `stock_movements`, `valuation_layers`) | Posting GRN & retur dalam satu transaksi | ✅ |
| Frontend – halaman | `PurchaseRequestsPage.tsx`, `PurchaseOrdersPage.tsx`, `GoodsReceiptsPage.tsx`, `VendorBillsPage.tsx`, `DebitNotesPage.tsx`, `PurchasingAuditLogsPage.tsx` | 6 halaman `/purchasing/*` | ✅ |
| Frontend – komponen | `components.tsx`, `components/ConfirmActionModal.tsx`, `components/ToastNotification.tsx` | Modal sticky, definisi list, konfirmasi aksi, toast 2,5 detik | ✅ |
| Frontend – utilitas | `types.ts`, `api.ts`, `format.ts` | Tipe, klien REST, label & format Indonesia (`todayISO`, Rupiah, tanggal) | ✅ |
| E2E | `frontend/e2e/purchasing-module.spec.ts` | 5 skenario penuh MVP-1 → MVP-3 + UX polish | ✅ PASS |
| Test integrasi | `backend/internal/modules/purchasing/service/purchasing_integration_test.go`, `debit_note_service_test.go` | 6 test (termasuk sub-test 4 metode alokasi) | ✅ PASS |

### 1.1 Komponen UX yang Dipakai Ulang

| Komponen | Lokasi | Fungsi |
| :--- | :--- | :--- |
| `Modal` | `components.tsx` | Dialog `role="dialog"` + `aria-modal`, header/footer sticky, body scroll, varian lebar `max-w-3xl` s/d `max-w-6xl` |
| `MetaList` / `MetaItem` | `components.tsx` | Header ringkas `grid-cols-2 sm:grid-cols-4` bergaris atas-bawah; label kecil muted di atas nilai tebal |
| `ConfirmActionModal` | `components/ConfirmActionModal.tsx` | Konfirmasi aksi krusial dengan penjelasan dampak, alasan wajib, indikator loading |
| `PurchasingToastProvider` / `usePurchasingToast` | `components/ToastNotification.tsx` | Toast melayang kanan atas, auto-dismiss **2.500 ms**, tombol tutup manual |
| `Pagination`, `SortableHeader` | `components.tsx`, `inventory/SortableHeader.tsx` | Navigasi halaman & sorting server-side ASC → DESC → default |

---

## 2. Model Data & Skema `purchasing`

### 2.1 ERD

```mermaid
erDiagram
    purchase_requests ||--o{ purchase_request_items : "memiliki"
    purchase_requests ||--o{ purchase_orders : "dikonversi"
    purchase_orders ||--o{ purchase_order_items : "memiliki"
    purchase_orders ||--o{ goods_receipts : "diterima via"
    goods_receipts ||--o{ goods_receipt_items : "memiliki"
    purchase_orders ||--o{ vendor_bills : "ditagih"
    vendor_bills ||--|| three_way_matches : "dievaluasi"
    goods_receipts ||--o{ debit_notes : "menghasilkan retur"
    vendor_bills ||--o{ debit_notes : "dikreditkan"
    debit_notes ||--o{ debit_note_items : "memiliki"

    purchase_requests {
        uuid id PK
        varchar purchase_request_number
        uuid requested_by_user_id
        int requesting_department_id FK
        int destination_outlet_id FK
        int buyer_company_id FK
        varchar purpose
        varchar urgency
        varchar priority
        date expected_delivery_date
        varchar status
    }
    purchase_request_items {
        uuid id PK
        uuid purchase_request_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        numeric quantity_requested
        numeric quantity_ordered
    }
    purchase_orders {
        uuid id PK
        varchar purchase_order_number
        int vendor_id FK
        int buyer_company_id FK
        int destination_outlet_id FK
        uuid purchase_request_id FK
        numeric subtotal_amount
        numeric discount_amount
        numeric tax_amount
        numeric total_amount
        varchar status
    }
    purchase_order_items {
        uuid id PK
        uuid purchase_order_id FK
        uuid purchase_request_item_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        numeric quantity_ordered
        numeric quantity_received
        numeric unit_price
        numeric discount_amount
        numeric tax_amount
    }
    goods_receipts {
        uuid id PK
        varchar goods_receipt_number
        uuid purchase_order_id FK
        int receiver_company_id FK
        int destination_outlet_id FK
        int courier_id FK
        numeric shipping_cost
        varchar cost_allocation_method
        timestamp received_at
        varchar status
    }
    goods_receipt_items {
        uuid id PK
        uuid goods_receipt_id FK
        uuid purchase_order_item_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        numeric quantity_received
        numeric quantity_accepted
        numeric quantity_rejected
        uuid batch_id FK
        varchar batch_number
        date expiry_date
        jsonb serial_numbers
    }
    vendor_bills {
        uuid id PK
        varchar vendor_bill_number
        varchar vendor_invoice_number
        uuid purchase_order_id FK
        int vendor_id FK
        int buyer_company_id FK
        date bill_date
        date due_date
        numeric subtotal_amount
        numeric tax_amount
        numeric shipping_fee_amount
        numeric total_amount
        numeric credited_amount
        varchar payment_status
    }
    three_way_matches {
        uuid id PK
        uuid vendor_bill_id FK
        uuid purchase_order_id FK
        uuid goods_receipt_id FK
        boolean is_quantity_matched
        boolean is_price_matched
        boolean is_tax_matched
        varchar match_status
        numeric quantity_variance
        text discrepancy_notes
        uuid verified_by_user_id
    }
    debit_notes {
        uuid id PK
        varchar debit_note_number
        int vendor_id FK
        int buyer_company_id FK
        int outlet_id FK
        uuid goods_receipt_id FK
        uuid vendor_bill_id FK
        varchar return_reason
        varchar status
        numeric total_amount
        numeric tax_amount
    }
    debit_note_items {
        uuid id PK
        uuid debit_note_id FK
        varchar item_type
        int product_id FK
        int ingredient_id FK
        int unit_id FK
        uuid batch_id FK
        numeric quantity_returned
        numeric unit_price
        numeric subtotal_amount
    }
```

### 2.2 Ringkasan 11 Tabel

| No | Tabel | Primary Key | Peran |
| :-: | :--- | :--- | :--- |
| 1 | `purchase_requests` | `UUID` | Dokumen permintaan cabang + jejak persetujuan dua tingkat |
| 2 | `purchase_request_items` | `UUID` | Baris item `PRODUCT`/`INGREDIENT`, satuan, kuantitas diminta & sudah dipesan |
| 3 | `purchase_orders` | `UUID` | Pesanan resmi ke vendor (langsung atau konversi PR) |
| 4 | `purchase_order_items` | `UUID` | Harga, diskon, pajak per baris, dan akumulasi kuantitas diterima |
| 5 | `goods_receipts` | `UUID` | Dokumen penerimaan, kurir, resi, ongkir, metode alokasi, status |
| 6 | `goods_receipt_items` | `UUID` | QC per baris (diterima/disetujui/ditolak), batch, kedaluwarsa, nomor seri |
| 7 | `vendor_bills` | `UUID` | Faktur pemasok, jatuh tempo, nilai tagihan, dan nilai yang telah dikreditkan |
| 8 | `three_way_matches` | `UUID` | Hasil perbandingan PO vs GRN vs faktur + catatan selisih |
| 9 | `debit_notes` | `UUID` | Nota debit/retur pembelian dan status konfirmasi vendor |
| 10 | `debit_note_items` | `UUID` | Baris retur, batch yang dipotong, kuantitas, dan nilai retur |
| 11 | `purchasing_audit_logs` | `BIGINT IDENTITY` | Jejak audit terpusat (`old_values`/`new_values` JSONB) |

### 2.3 Aturan Hybrid ID

- **Master/lookup (`master.*`) → `INT`:** `vendors`, `companies`, `outlets`, `departments`, `products`, `ingredients`, `units`, `couriers`.
- **Transaksional (`purchasing.*`, `inventory.*`) → `UUID`:** seluruh dokumen dan baris item.
- **Audit (`purchasing.purchasing_audit_logs`, `logs.*`) → `BIGINT GENERATED ALWAYS AS IDENTITY`.**
- Seluruh nama tabel/kolom ditulis penuh tanpa singkatan (`purchase_order_number`, bukan `po_no`; `quantity_received`, bukan `qty_rcv`).

---

## 3. Alur Kerja & State Machine

### 3.1 Alur End-to-End

```mermaid
flowchart LR
    PR["Purchase Request\n(Cabang / Departemen)"] -->|Persetujuan L1 & L2| PO["Purchase Order\n(ke Vendor Resmi)"]
    DIRECT["PO Langsung\n(Procurement Pusat)"] --> PO
    PO -->|Kirim ke Pemasok| GRN["Goods Receipt\n(QC, Batch, ED, Ongkir)"]
    GRN -->|Posting Atomik| INV["Inventory\n(Batch FEFO, Saldo, HPP)"]
    PO --> BILL["Vendor Bill"]
    GRN --> TWM["Three-Way Matching\n(PO vs GRN vs Faktur)"]
    BILL --> TWM
    GRN -->|Barang Rusak / Salah| DN["Debit Note"]
    DN -->|Posting Atomik| INV
    DN -->|Persetujuan Vendor| BILL
```

### 3.2 Purchase Request

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SUBMITTED : Ajukan Persetujuan
    SUBMITTED --> APPROVED : Lolos Level 1 & Level 2
    SUBMITTED --> REJECTED : Tolak (alasan wajib)
    APPROVED --> PARTIALLY_ORDERED : Sebagian item dikonversi
    PARTIALLY_ORDERED --> ORDERED : Seluruh item dikonversi
    APPROVED --> ORDERED : Seluruh item dikonversi
    DRAFT --> CANCELLED : Batalkan
    SUBMITTED --> CANCELLED : Batalkan
```

Aturan kunci:
- **Anti-backdate:** `expected_delivery_date` tidak boleh lebih awal dari hari ini. Ditolak `400` dengan pesan *"tanggal perlu tiba tidak boleh lebih awal dari hari ini"*; frontend juga memasang `min` tanggal lokal dan validasi klien.
- **Ubah item hanya pada `DRAFT`:** tombol **Ubah** selalu mengambil `GET /purchasing/requests/:id` terlebih dahulu agar `items[]` lengkap (bukan objek baris daftar), lalu memetakan label item, satuan terpilih, dan kuantitas ke form.
- Menolak/membatalkan wajib melalui `ConfirmActionModal`; penolakan mewajibkan alasan.

### 3.3 Purchase Order

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SUBMITTED : Ajukan PO
    SUBMITTED --> APPROVED : Setujui PO
    APPROVED --> PARTIALLY_RECEIVED : GRN parsial
    PARTIALLY_RECEIVED --> RECEIVED : Seluruh kuantitas diterima
    APPROVED --> RECEIVED : GRN penuh
    RECEIVED --> CLOSED : Tagihan & retur selesai
    DRAFT --> CANCELLED : Batalkan (alasan)
    SUBMITTED --> CANCELLED : Batalkan (alasan)
```

### 3.4 Goods Receipt (GRN)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> RECEIVED : Posting Penerimaan
    RECEIVED --> INSPECTED : Verifikasi QC selesai
    RECEIVED --> RETURNED_PARTIAL : Sebagian diretur
    DRAFT --> CANCELLED : Batalkan Draf
```

- Posting hanya boleh sekali; menghitung konversi satuan beli → satuan dasar, membuat batch, menambah saldo, menulis mutasi `PURCHASE_RECEIPT`, dan lapisan valuasi dalam **satu `DBTX`**.
- Frontend menampilkan konfirmasi dampak: saldo cabang bertambah dan HPP diperbarui sebelum posting dijalankan.
- Draf dapat dibatalkan melalui `POST /receipts/:id/cancel` (audit `CANCELLED`).

### 3.5 Vendor Bill & Three-Way Matching

```mermaid
stateDiagram-v2
    [*] --> PENDING : Faktur dicatat
    PENDING --> MATCHED : Kuantitas, harga, pajak sesuai
    PENDING --> DISCREPANCY : Ada selisih
    DISCREPANCY --> MATCHED : Cocokkan Ulang
    DISCREPANCY --> DISCREPANCY : Cocokkan Ulang (tetap selisih)
    DISCREPANCY --> FORCE_APPROVED : Setujui Selisih (catatan wajib)
```

Status pembayaran: `UNPAID → PARTIALLY_PAID → PAID`, atau `CANCELLED`. Nilai `credited_amount` naik saat nota debit disetujui vendor; saat utang nol status menjadi `PAID`.

### 3.6 Debit Note

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> ISSUED_TO_VENDOR : Terbitkan ke Vendor
    ISSUED_TO_VENDOR --> ACCEPTED_BY_VENDOR : Konfirmasi Persetujuan Vendor
    ACCEPTED_BY_VENDOR --> REFUNDED : Dana retur diterima
    DRAFT --> CANCELLED : Batalkan
```

Saat **Terbitkan ke Vendor**: `batch_stocks.quantity`, `product_stocks`, dan konsumsi FIFO `valuation_layers` dipotong; mutasi `PURCHASE_RETURN` ditulis; GRN ditandai `RETURNED_PARTIAL`. Saat **Persetujuan Vendor**: `vendor_bills.credited_amount` bertambah (maksimum nilai faktur) dan status pembayaran disesuaikan. Keduanya atomik bersama audit.

---

## 4. Integrasi Atomik ke `inventory`

### 4.1 Posting GRN

Dalam satu transaksi `DBTX`:

1. Validasi status PO dan sisa kuantitas yang boleh diterima.
2. Konversi kuantitas satuan beli → satuan dasar memakai `conversion_factor` dari `master` (contoh `1 Box = 12 Tube`).
3. Buat/perbarui `inventory.item_batches` (nomor batch, kedaluwarsa, dimensi fisik).
4. Tambah `inventory.batch_stocks` per cabang (termasuk `initial_quantity` untuk delta positif).
5. Tambah `inventory.product_stocks` (agregat per item/cabang).
6. Tulis `inventory.stock_movements` + detail (`PURCHASE_RECEIPT`) dengan `source_document_id` = GRN.
7. Tulis `inventory.valuation_layers` (FIFO) dengan HPP per satuan dasar + alokasi ongkir.
8. Perbarui `purchase_order_items.quantity_received` dan status PO.
9. Tulis `purchasing_audit_logs` dengan `document_number`, `batch_number`, `item_name`, `item_code`.

Jika salah satu langkah gagal, seluruh transaksi di-*rollback*.

### 4.2 Empat Metode Alokasi Ongkos Kirim

| Metode | Bobot Dasar | Rumus Porsi | Catatan |
| :--- | :--- | :--- | :--- |
| `BY_VOLUME` | `volume_cubic_centimeter × qty dasar` | bobot item ÷ total bobot | Untuk barang ringan bervolume besar |
| `BY_WEIGHT` | `weight_gram × qty dasar` | bobot item ÷ total bobot | Metode default operasional klinik |
| `BY_QUANTITY` | `qty dasar` | qty item ÷ total qty | Paling sederhana, cocok barang sejenis |
| `BY_VALUE` | `nilai barang diterima` | nilai item ÷ total nilai | Beban ongkir proporsional nilai |

- Perhitungan memakai `shopspring/decimal` presisi 4 desimal; alokasi terakhir menyerap sisa pembulatan agar total tepat sama dengan `shipping_cost`.
- Pratinjau live di modal GRN menampilkan porsi (%), alokasi Rupiah, dan estimasi kenaikan HPP per satuan dasar sebelum posting.
- Jika dimensi/berat item kosong, UI menampilkan peringatan dan backend menolak metode yang membutuhkan dimensi tersebut.

---

## 5. Kontrak REST API & RBAC

Base: `/api/v1/purchasing` — seluruh endpoint memerlukan `Authorization: Bearer <access_token>`.

### 5.1 Endpoint

| Method | Path | Permission | Fungsi |
| :--- | :--- | :--- | :--- |
| GET | `/options` | `purchasing:request:read` | Dropdown vendor, PT, departemen, outlet, unit, kurir |
| GET | `/requests` | `purchasing:request:read` | Daftar PR + `summary` KPI sinkron filter |
| GET | `/requests/approved` | `purchasing:order:create` | PR siap dikonversi ke PO |
| GET | `/requests/:id` | `purchasing:request:read` | Detail PR termasuk `items[]` |
| POST | `/requests` | `purchasing:request:create` | Buat draf PR (validasi anti-backdate) |
| PUT | `/requests/:id` | `purchasing:request:create` | Ubah draf PR |
| POST | `/requests/:id/submit` | `purchasing:request:create` | Ajukan persetujuan |
| POST | `/requests/:id/approve-level-1` | `purchasing:request:approve_l1` | Setujui Level 1 |
| POST | `/requests/:id/approve-level-2` | `purchasing:request:approve_l2` | Setujui Final |
| POST | `/requests/:id/reject` | `purchasing:request:approve_l1` | Tolak (alasan wajib) |
| POST | `/requests/:id/cancel` | `purchasing:request:create` | Batalkan |
| GET | `/orders` | `purchasing:order:read` | Daftar PO + `summary` |
| GET | `/orders/available` | `purchasing:receipt:create` | PO yang masih dapat diterima |
| GET | `/orders/:id` | `purchasing:order:read` | Detail PO |
| POST | `/orders` | `purchasing:order:create` | Buat PO langsung/konversi |
| PUT | `/orders/:id` | `purchasing:order:create` | Ubah draf PO |
| POST | `/orders/:id/submit` | `purchasing:order:create` | Ajukan PO |
| POST | `/orders/:id/approve` | `purchasing:order:approve` | Setujui PO |
| POST | `/orders/:id/cancel` | `purchasing:order:approve` | Batalkan PO |
| POST | `/orders/:id/close` | `purchasing:order:approve` | Tutup PO |
| GET | `/receipts` | `purchasing:receipt:read` | Daftar GRN + `summary` |
| GET | `/receipts/:id` | `purchasing:receipt:read` | Detail GRN |
| POST | `/receipts/preview-allocation` | `purchasing:receipt:create` | Pratinjau alokasi ongkir |
| POST | `/receipts` | `purchasing:receipt:create` | Simpan draf GRN |
| POST | `/receipts/:id/post` | `purchasing:receipt:post` | Posting atomik ke inventory |
| POST | `/receipts/:id/cancel` | `purchasing:receipt:create` | Batalkan draf GRN |
| GET | `/bills` | `purchasing:bill:read` | Daftar faktur + `summary` |
| GET | `/bills/options` | `purchasing:bill:create` | PO yang dapat ditagih |
| GET | `/bills/:id` | `purchasing:bill:read` | Detail faktur + perbandingan 3-way |
| POST | `/bills` | `purchasing:bill:create` | Catat faktur & jalankan matching |
| POST | `/bills/:id/rematch` | `purchasing:bill:create` | Cocokkan ulang |
| POST | `/bills/:id/force-approve` | `purchasing:bill:force_approve` | Setujui selisih (catatan wajib) |
| GET | `/returns` | `purchasing:return:read` | Daftar nota debit + `summary` |
| GET | `/returns/:id` | `purchasing:return:read` | Detail nota debit |
| POST | `/returns` | `purchasing:return:create` | Buat draf retur |
| POST | `/returns/:id/issue` | `purchasing:return:approve` | Terbitkan & potong stok |
| POST | `/returns/:id/accept` | `purchasing:return:approve` | Konfirmasi persetujuan vendor |
| GET | `/audit-logs` | `purchasing:audit:read` | Jejak audit human-readable |

### 5.2 Matriks RBAC

| Role | PR | PO | GRN | Faktur & 3-Way | Nota Debit | Audit |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| `SUPER_ADMIN` / `HO_MANAGER` | Semua | Semua | Semua | Semua | Semua | Baca |
| `PROCUREMENT_MGR` | Baca + Approve L2 | Semua | Baca | Baca | Semua | Baca |
| `FINANCE_MGR` | Baca | Baca + Approve | Baca | Semua + Force Approve | Baca + Accept | Baca |
| `APOTEKER` / `INVENTORY_MGR` | Buat + Approve L1 | Baca | Buat + Post | Baca | Buat + Issue | Baca |
| `BRANCH_MGR` | Buat + Approve L1 | Baca | Buat + Post | Baca | Buat | Baca |

Frontend menyembunyikan tombol aksi memakai `<PermissionGuard permission="...">`; backend tetap menegakkan permission yang sama.

---

## 6. Standar Antarmuka & UX

### 6.1 Prinsip Umum

- **Bahasa Indonesia baku**; tidak ada `_`, UUID mentah, atau dump JSON di layar.
- Semua nilai uang memakai `formatRupiah` (`Rp 10.000.000`), tanggal `07 Des 2026`, dan status berupa badge berwarna semantik.
- `activeOutletId` langsung dipakai pada render pertama filter dan disinkronkan lewat `useEffect`.

### 6.2 Modal Detail Bersih

- Tanpa kartu `border rounded-xl p-3` per atribut. Header memakai `MetaList` (`grid-cols-2 sm:grid-cols-4 gap-x-6 gap-y-2.5 py-3 border-y`).
- Nomor dokumen menjadi judul modal; badge status menempel inline di sebelahnya.
- Tabel item memiliki `<tfoot>` rata kanan untuk Subtotal, Pajak, Ongkir, dan Total.
- Modal multi-kolom memakai `max-w-5xl` (faktur & nota debit) dan `max-w-6xl` (form retur), sehingga tabel perbandingan **Pesanan PO | Penerimaan GRN | Faktur Vendor | Selisih** tidak terpotong di desktop.
- Header dan footer sticky; hanya isi yang scroll.

### 6.3 Konfirmasi Aksi Krusial

`ConfirmActionModal` wajib sebelum:

| Halaman | Aksi | Catatan |
| :--- | :--- | :--- |
| PR | Ajukan, Setujui L1, Setujui Final, Tolak, Batalkan | Tolak mewajibkan alasan |
| PO | Ajukan, Setujui, Batalkan, Tutup | Pembatalan mewajibkan alasan |
| GRN | Posting, Batalkan Draf | Posting menjelaskan dampak stok & HPP |
| Faktur | Cocokkan Ulang, Setujui Selisih | Force approve mewajibkan catatan |
| Nota Debit | Terbitkan ke Vendor, Konfirmasi Persetujuan | Menjelaskan pemotongan batch & utang |

### 6.4 Toast 2,5 Detik

- Posisi `fixed top-5 right-5 z-[100]`, varian sukses (emerald) dan gagal (rose).
- Auto-dismiss **2.500 ms**, dapat ditutup manual lewat tombol `×`.
- Semua umpan balik mutasi memakai toast; `Alert` hanya untuk kegagalan memuat data dan peringatan kontekstual (dimensi GRN, pratinjau alokasi, alasan penolakan PR).

### 6.5 Filter, KPI, dan Sorting

- Grid filter `grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end`, tombol **Reset Filter** sejajar tanpa overflow.
- Semua halaman transaksional memiliki **Dari Tanggal** dan **Sampai Tanggal** serta pencarian dengan debounce 300 ms.
- KPI `summary` dihitung backend dengan klausa `WHERE` yang sama dengan daftar (cabang aktif + seluruh filter).
- Sorting server-side pada semua kolom dengan whitelist repository, `NULLS LAST` untuk tanggal, dan indikator `aria-sort`.

---

## 7. Pengujian & Verifikasi

### 7.1 Perintah Wajib

```bash
cd /home/farras/project-erp/backend
go build ./... && go vet ./...
DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" \
  go test -v ./internal/modules/purchasing/...

cd /home/farras/project-erp/frontend
npm run -s build
npx playwright test e2e/purchasing-module.spec.ts
```

### 7.2 Hasil

| Gate | Hasil |
| :--- | :--- |
| `go build ./...` | ✅ PASS |
| `go vet ./...` | ✅ PASS |
| `go test -v ./internal/modules/purchasing/...` | ✅ 6 test PASS (`TestDebitNoteIssueAndAccept`, `TestPurchasingRequestOrderConversion`, `TestPurchasingMultiUnitReceiptPosting`, `TestCostAllocationMethodsPrecise` 4 sub-test, `TestThreeWayMatchingMatched`, `TestThreeWayMatchingDiscrepancyRematchForceApprove`) |
| `npm run -s build` | ✅ PASS (0 error TypeScript) |
| `npx playwright test e2e/purchasing-module.spec.ts` | ✅ 5/5 PASS |

### 7.3 Cakupan Skenario E2E

1. **Skenario 1:** PR → persetujuan L1 & L2 → konversi PO → setujui PO.
2. **Skenario 2:** GRN dengan batch baru, tanggal kedaluwarsa, dan alokasi ongkir `BY_WEIGHT`; verifikasi batch/HPP di inventory.
3. **Skenario 3:** Faktur sesuai, faktur selisih, rematch, dan persetujuan paksa bercatatan melalui konfirmasi.
4. **Skenario 4:** Nota debit memotong batch, konfirmasi vendor memotong tagihan, audit human-readable tanpa UUID/underscore.
5. **Skenario 5:** Ubah item PR (detail lengkap dimuat lebih dulu), larangan tanggal mundur (klien & server), konfirmasi aksi, dan toast hilang otomatis ≤ 2,5 detik.

Data uji dibersihkan melalui `afterAll` (batch `E2E-DN-%`, PR berlabel `Permintaan E2E%`, faktur `INV-E2E-%`, serta seluruh dokumen turunannya).

### 7.4 Audit Kepatuhan UI

- 0 karakter `_` pada label/tabel/audit (kamus label + `humanizeCode`/`auditKeyLabel`).
- 0 UUID mentah pada tabel dan audit; identitas dokumen ditampilkan sebagai nomor dokumen, nama item, dan nama batch.
- 0 dump JSON; audit menampilkan tabel **Atribut | Sebelum | Sesudah** dengan format Rupiah, tanggal Indonesia, dan badge status.

---

## 8. Panduan Operasional Singkat

### 8.1 Staf Cabang / Kepala Cabang

1. Buka **Pengadaan → Permintaan Pembelian**, klik **Buat Permintaan**.
2. Pilih departemen, PT pembeli, tujuan, urgensi, dan tanggal perlu tiba (tidak boleh tanggal lampau).
3. Cari item lewat kolom pencarian, pilih satuan dan kuantitas, lalu **Simpan**.
4. Klik **Ajukan** pada baris draf dan setujui konfirmasi. Pantau status sampai **Disetujui**.

### 8.2 Tim Pengadaan (Procurement)

1. Buka **Pesanan Pembelian**; buat PO langsung atau konversi dari PR yang disetujui.
2. Lengkapi vendor, harga, diskon, pajak, dan termin pembayaran; **Ajukan PO** lalu setujui.
3. Kirim PO ke vendor dan pantau status penerimaan.

### 8.3 Staf Gudang

1. Buka **Penerimaan Barang** dan buat draf dari PO yang tersedia.
2. Isi kuantitas diterima/ditolak, nomor batch, tanggal kedaluwarsa, nomor seri (bila ada), serta ongkir dan metode alokasi.
3. Periksa pratinjau alokasi ongkir dan estimasi kenaikan HPP.
4. Klik **Posting Penerimaan Barang** dan konfirmasi; stok cabang serta HPP langsung diperbarui. Draf yang salah dapat dibatalkan dengan **Batalkan Draf**.

### 8.4 Tim Finance

1. Buka **Faktur Pemasok**, pilih PO yang telah diterima, dan catat nomor faktur vendor, tanggal, jatuh tempo, pajak, serta ongkir.
2. Tinjau status **Three-Way Match**. Bila selisih, gunakan **Cocokkan Ulang**; bila selisih disepakati, gunakan **Setujui Selisih** dengan catatan wajib.
3. Pantau KPI **Belum Lunas**, **Selisih**, dan **Jatuh Tempo ≤ 7 Hari**.
4. Untuk retur, buka **Nota Debit & Retur**, terbitkan dokumen, lalu catat **Konfirmasi Persetujuan Vendor** agar utang faktur terpotong.

### 8.5 Penelusuran Audit

Buka **Pengadaan → Jejak Audit Pengadaan**. Gunakan filter cabang, entitas, aksi, rentang tanggal, atau pencarian nomor dokumen/batch/item. Klik kartu untuk melihat perbandingan **Sebelum → Sesudah** dalam format manusiawi.

---

## 9. Sprint 3.3 — Diskon Vendor, Item Request, FIFO Auto-Draft & Lineage

> **Status:** ✅ Selesai dan tervalidasi (13 Desember 2026)

### 9.1 Artefak Baru

| Lapisan | Artefak | Keterangan |
| :--- | :--- | :--- |
| Migrasi | `20261213120000_delivery_item_request_lineage.{up,down}.sql` | `vendor_discount_rules`, `purchase_order_applied_discounts`, kolom diskon/termin PO, tautan PR↔PO, keterkaitan transfer |
| Migrasi | `20261213130000_extend_inventory_audit_entity_types.{up,down}.sql` | Entitas/aksi audit `ITEM_REQUEST`, `ITEM_REQUEST_FULFILLMENT`, `AUTO_DRAFTED` |
| Seeder | `backend/seeds/delivery_item_request_seed.sql` | 4 permintaan barang, 3 surat jalan, 5 aturan diskon |
| Domain | `purchasing/domain/discount.go` | `VendorDiscountRuleRow/Input`, opsi, ringkasan |
| Repository | `purchasing/repository/discount_repository.go`, `item_request_link_repository.go` | CRUD aturan, diskon terterap, kebutuhan IR tertunda |
| Service | `purchasing/service/discount_service.go`, `auto_draft_service.go` | Normalisasi aturan, audit atomik, FIFO auto-draft |
| Handler | `purchasing/handler/discount_handler.go`, routes | 5 endpoint diskon |
| Frontend | `purchasing/VendorDiscountsPage.tsx` | `/purchasing/discounts` |
| Frontend | `inventory/ItemRequestsPage.tsx`, `ItemRequestTriagePage.tsx` | `/inventory/item-requests`, `/inventory/item-requests/triage` |
| Frontend | `supplychain/LineagePage.tsx`, `LineageLinkButton.tsx` | `/supply-chain/lineage` + tombol pintas |

### 9.2 Mesin Harga PO

`validateAndPricePurchaseOrder` kini:

1. Memuat aturan aktif vendor (`valid_from <= CURRENT_DATE <= valid_until`).
2. Menerapkan `ITEM_LINE_DISCOUNT` dan `MINIMUM_QUANTITY_TIER` per baris, memilih diskon paling menguntungkan bila beberapa aturan cocok.
3. Menghitung `MINIMUM_ORDER_AMOUNT` dari subtotal bersih lalu mendistribusikannya proporsional **BY_VALUE** ke baris (sisa pembulatan ke baris terakhir) agar `base_unit_cost` GRN dan HPP ikut turun.
4. Menyimpan `EARLY_PAYMENT_TERM` sebagai informasi termin (`normal_payment_term_days`, `discount_payment_term_days`, `early_payment_discount_percentage`) tanpa mengubah total PO.
5. Menulis `purchasing.purchase_order_applied_discounts` untuk kategori 1–3 (audit rinci per aturan).

**Auto-draft FIFO & reprioritas:** posting GRN gudang pusat membentuk draf `inventory.stock_transfers` per permintaan barang cabang, mengunci stok pusat lewat `inventory.stock_reservations` (`TRANSFER`/`TRANSFER`, kedaluwarsa 48 jam), lalu menyediakan panel **Distribusi Alokasi Otomatis** pada detail penerimaan. Panel tersebut memanggil `GET /purchasing/orders/:id/auto-draft-distribution` dan `POST /purchasing/orders/:id/auto-draft-distribution/reprioritize` (`inventory:transfer:approve`) untuk menggeser prioritas cabang; total stok terkunci tetap, kuota dihitung ulang FIFO, draf kosong dihapus, dan audit tercatat pada PO serta transfer.

### 9.3 Endpoint Baru

| Metode | Path | Permission |
| :--- | :--- | :--- |
| GET | `/purchasing/discounts` | `purchasing:discount:read` |
| GET | `/purchasing/discounts/options` | `purchasing:discount:read` |
| GET | `/purchasing/discounts/:id` | `purchasing:discount:read` |
| POST | `/purchasing/discounts` | `purchasing:discount:create` |
| PUT | `/purchasing/discounts/:id` | `purchasing:discount:create` |
| POST | `/purchasing/discounts/:id/toggle` | `purchasing:discount:toggle` |

### 9.4 Test & E2E Tambahan

| Jenis | Nama | Fokus |
| :--- | :--- | :--- |
| Integrasi | `TestPurchaseOrderDiscountCategoriesAndCostOfGoodsSold` | 4 kategori, total diskon, HPP setelah diskon, termin cepat |
| Integrasi | `TestFifoAutoDraftTransferOnPartialCentralReceipt` | GRN parsial → draf transfer FIFO + reservasi stok pusat + pemenuhan + persetujuan tanpa kunci ganda |
| Integrasi | `TestAutoDraftDistributionReprioritization` | Reprioritas dua cabang: kuota 4/1 → 5/0, draf kosong terhapus, reservasi dan status IR menyesuaikan |
| E2E | `Aturan Diskon Vendor Pengadaan — Empat Kategori` (di `purchasing-module.spec.ts`) | Label 4 kategori, buat aturan termin, detail, nonaktifkan, toast 2,5 detik |
| E2E | `Skenario 2b — panel distribusi alokasi otomatis` (di `purchasing-module.spec.ts`) | Panel tampil pada detail GRN terposting beserta pesan panduan saat belum ada draf |

Seeder, dokumentasi delivery, dan rangkuman lintas modul tersedia di `docs/modules/delivery_module_implementation.md` serta `docs/modules/purchasing_and_delivery_implementation.md`.

## 10. Penyempurnaan Alur Rantai Pasok (Desember 2026)

### 10.1 Sumber Acuan & Multi-Gudang Pusat
- `master.outlets.is_central_warehouse` kini boleh bernilai `true` pada lebih dari satu cabang (mis. Jabodetabek dan Batam).
- Kolom baru `master.outlets.default_source_outlet_id` (INT, nullable) menentukan cabang sumber acuan tiap cabang peminta. Jika kosong, sistem memakai gudang pusat aktif pertama sebagai fallback.
- Halaman Triage menampilkan **Cabang Sumber Acuan** dengan gudang pusat di grup teratas, diikuti cabang lain, dan otomatis memilih `default_source_outlet_id` milik cabang peminta.

### 10.2 Tujuan Permintaan Barang & Anti-Backdate
- Enum `purpose` diselaraskan pada tiga lapisan: `CHECK` database, validasi Go, dan dropdown React:
  `OUTLET_REPLENISHMENT`, `CLINICAL_SERVICE`, `URGENT_SHORTAGE`, `CAMPAIGN_EVENT`, `OTHER`.
- `needed_by_date` tidak boleh lebih awal dari hari ini. Frontend memasang `min={todayISO()}` dan backend menolak `Create`/`Update`/`Submit` dengan pesan **“Tanggal perlu tiba tidak boleh lebih awal dari hari ini.”**

### 10.3 Siklus Status Berbasis Pengiriman Fisik
| Status | Warna | Makna |
| :--- | :--- | :--- |
| `PROCESSING` | Amber | Baris sudah ditriage ke PR/Transfer, belum ada pengiriman fisik. |
| `PARTIALLY_FULFILLED` | Oranye | `0 < quantity_delivered < quantity_requested`. |
| `FULFILLED` | Emerald | `quantity_delivered >= quantity_requested` untuk seluruh baris. |

`inventory.item_request_items.quantity_delivered NUMERIC(18,4) NOT NULL DEFAULT 0` diperbarui otomatis saat transfer berstatus `COMPLETED`/`DELIVERED` melalui `SyncItemRequestDeliveriesForTransfer`, lalu status IR dihitung ulang dalam transaksi yang sama.

### 10.4 Tautan M:N & Triage Massal
Dua tabel penghubung baru merekam alokasi secara presisi:
- `inventory.item_request_purchase_request_links` (`item_request_item_id`, `purchase_request_item_id`, `quantity`, `status`).
- `inventory.item_request_transfer_links` (`item_request_item_id`, `stock_transfer_item_id`, `quantity`, `status`).

Status tautan: `ACTIVE`, `REJECTED`, `CANCELLED`, `FULFILLED`. Endpoint triage massal:
- `POST /api/v1/inventory/item-requests/bulk/purchase-request` — satu PR gabungan untuk banyak baris IR.
- `POST /api/v1/inventory/item-requests/bulk/transfer` — satu Stock Transfer per cabang peminta, sumber otomatis dari `default_source_outlet_id`.
- `GET /api/v1/inventory/item-requests/convertible-lines` — baris IR yang masih memiliki sisa kuantitas.

UI Triage memakai checkbox multi-pilih (`useState<string[]>`), lalu menampilkan modal gabungan PR (tujuan default gudang pusat) atau modal transfer yang menjelaskan pengelompokan per cabang.

### 10.5 Mode Permintaan Pembelian
Halaman `/purchasing/requests` memiliki pemilih mode **Buat Manual** dan **Konversi dari Item Request**. Mode konversi menampilkan baris sisa IR yang dapat dicentang, merekam tautan saat PR dibuat, dan menampilkan kolom **Sumber Item Request** berisi badge `IR-YYYYMM-XXXX` atau badge netral **Permintaan Langsung**.

### 10.6 Rollback Atomik PR/Transfer
`RejectPurchaseRequest`, `CancelPurchaseRequest`, `RejectTransfer`, dan `CancelTransfer` menjalankan langkah berikut pada `DBTX` yang sama:
1. Menandai tautan menjadi `REJECTED`/`CANCELLED`.
2. Mengurangi `quantity_purchased`/`quantity_transferred` pada baris IR.
3. Menghitung ulang status IR (kembali ke `APPROVED` bila tidak ada alokasi/deliveri lain).
4. Menulis audit pada entitas dokumen dan permintaan barang.

```mermaid
sequenceDiagram
    actor Purchasing
    participant API as Purchasing API
    participant DB as PostgreSQL (DBTX)
    Purchasing->>API: POST /purchase-requests/:id/reject
    API->>DB: UPDATE link SET status='REJECTED'
    API->>DB: quantity_purchased -= alokasi
    API->>DB: recalculate IR status
    API->>DB: INSERT audit REJECTED
    DB-->>API: COMMIT
    API-->>Purchasing: 200 Permintaan ditolak
```

### 10.7 Hasil Pengujian
- `TestBulkTriageCombinedPurchaseRequestRollback` — dua IR → satu PR, lalu penolakan dan pembatalan mengembalikan status IR ke `APPROVED`.
- `TestBulkTriageTransfersGroupedPerOutletAndRollback` — dua cabang → dua transfer, penolakan/pembatalan hanya memengaruhi IR terkait.
- Gate: `go build ./...`, `go vet ./...`, `go test ./internal/modules/...`, dan `npm run -s build` lulus.

## 11. Pemulihan Daftar PR Disetujui & Audit Trail PO (Desember 2026)

### 11.1 Akar Masalah HTTP 500 `GET /purchasing/requests/approved`
Query pemilih konversi PR→PO memilih kolom nomor Item Request sumber
(`ARRAY(...)`) tetapi `rows.Scan` tidak menyediakan tujuan untuk kolom tersebut.
pgx menolak hasil dengan *number of field descriptions must equal number of
destinations*, sehingga endpoint mengembalikan **500** untuk semua PR — baik
manual maupun hasil triage. Perbaikan:

1. `purchaseRequestItems` tetap memakai `LEFT JOIN master.products` /
   `master.ingredients` sehingga baris `PRODUCT` maupun `INGREDIENT` aman
   dipindai (`*int` untuk FK opsional).
2. `ApprovedPurchaseRequests` memindai `row.SourceItemRequestNumbers` dan hanya
   mengembalikan PR `APPROVED`/`PARTIALLY_ORDERED` yang masih memiliki baris
   dengan `quantity_ordered < quantity_requested`.
3. Nomor IR sumber diambil dari dua jalur: tautan M:N
   `inventory.item_request_purchase_request_links` (status `ACTIVE`/`FULFILLED`)
   dan kolom langsung `purchase_requests.item_request_id`.

```mermaid
sequenceDiagram
    participant UI as Modal Konversi PR
    participant API as GET /purchasing/requests/approved
    participant DB as PostgreSQL
    UI->>API: outlet scope
    API->>DB: SELECT header + items + ARRAY(nomor IR)
    DB-->>API: rows (kolom nullable aman)
    API-->>UI: 200 items[] + source_item_request_numbers
```

### 11.2 Audit Trail & Metadata Daftar PO
`GET /purchasing/orders` (daftar, detail, dan opsi penerimaan) kini mengembalikan:

| Kelompok | Field |
| --- | --- |
| Pembuatan | `created_at`, `created_by_name`, `item_count`, `purchase_request_numbers`, `item_request_numbers` |
| Pengajuan | `submitted_at`, `submitted_by_name` (fallback audit `SUBMITTED`/`SUBMIT` bila header belum menyimpan) |
| Persetujuan | `approved_at`, `approved_by_name` |
| Pembatalan | `cancelled_at`, `rejected_reason` |
| Finansial | `payment_terms`, `order_discount_amount`, `order_discount_percentage`, `early_payment_discount_percentage` |

Whitelist `sort_by` ditambah `submitted_at`, `approved_at`, `cancelled_at`,
`created_by_name`, dan `approved_by_name`. Kolom tanggal memakai `NULLS LAST`
melalui `sortedClause`. Tabel `/purchasing/orders` menampilkan kolom **Nomor PO
& Sumber**, **Pemasok & PT Pembeli**, **Cabang Tujuan**, **Ringkasan Nilai**,
**Dibuat**, **Diajukan**, **Disetujui**, serta aksi kontekstual — seluruh label
Bahasa Indonesia tanpa underscore, UUID, atau JSON mentah.

### 11.3 Hasil Pengujian
- `TestApprovedPurchaseRequestsReadsManualAndTriageRows` — PR manual + tautan IR
  triage mengembalikan 200, `items[]` lengkap, dan nomor IR sumber.
- `TestPurchaseOrderListExposesAuditTrail` — `created_by_name`, `submitted_at`,
  `submitted_by_name`, `approved_at`, `approved_by_name`, `item_count`, dan
  `purchase_request_numbers` terisi; sorting `created_at`/`submitted_at`/`approved_at` lulus.
- `TestPurchaseOrderSortChronologyIsDescending` — memastikan `NULLS LAST` + urutan menurun.
- Playwright `purchasing-module.spec.ts` **7/7 PASS**, termasuk modal konversi PR
  tanpa 500, kolom **Dibuat**/**Diajukan**/**Disetujui**, dan siklus sorting.

## 12. Combobox Dokumen AJAX & Anti-Dobel Ongkir (Desember 2026)

### 12.1 Endpoint Opsi Dokumen

| Endpoint | Pencarian (`q`) | Metadata hasil |
| --- | --- | --- |
| `GET /purchasing/orders/available?q=...&limit=15` | nomor PO, vendor, cabang tujuan, nomor PR | `status_label`, `item_count`, `total_amount`, `linked_shipments[]` (`DELIVERED`: `items[]` dengan `quantity_received`, `quantity_damaged`), `has_delivery_freight`, `delivery_freight_total` |
| `GET /purchasing/bills/options?q=...&limit=15` | nomor PO, vendor, cabang tujuan, nomor GRN | `item_count`, `total_amount`, `grn_count`, `payment_terms`, `received_value`, `expected_tax` |
| `GET /purchasing/receipts/returnable?q=...&limit=15` | nomor GRN, PO, vendor, cabang | `item_count`, `total_amount`, `received_at`, `status_label`, vendor/outlet, `vendor_bill_id` |

`GET /purchasing/receipts/:id` menambahkan `available_batch_quantity` per item
sehingga batas retur memakai sisa stok batch riil di cabang.

### 12.2 Validasi Anti-Dobel Ongkos Kirim

`POST /purchasing/receipts` dan `POST /purchasing/receipts/:id/post` memanggil
`CheckPurchaseOrderDeliveryFreight`. Bila terdapat surat jalan non-batal untuk PO
yang sama dengan total `freight_costs > 0`, maka `shipping_cost > 0` pada GRN
ditolak **HTTP 400** dengan pesan Bahasa Indonesia:

> *"Ongkos kirim sudah tercatat pada modul pengiriman … Input ongkos kirim GRN dikunci ke Rp 0 agar HPP tidak terbebani ganda."*

Frontend menyamakan perilaku ini: field **Ongkos Kirim** dinonaktifkan pada
nilai `0` dan menampilkan banner berisi nomor surat jalan terkait.

### 12.3 Integrasi Form

- **Buat Penerimaan Barang** (`GoodsReceiptsPage.tsx`): combobox PO AJAX →
  `/purchasing/orders/available`; mendukung query `purchase_order_id` dan
  `shipment_id` (auto-buka modal saat datang dari tautan POD), prefill kuantitas
  diterima/baik/ditolak dari POD beserta alasan barang rusak, dan kunci ongkir.
- **Catat Faktur Pemasok** (`VendorBillsPage.tsx`): combobox PO AJAX →
  `/purchasing/bills/options`; otomatis mengisi vendor, PT pembayar, jatuh tempo
  sesuai termin, nilai diterima, estimasi pajak, dan tabel item PO.
- **Buat Nota Debit & Retur** (`DebitNotesPage.tsx`): combobox GRN AJAX →
  `/purchasing/receipts/returnable`; otomatis memilih faktur PO terkait, vendor,
  cabang, dan baris batch retur dengan kuantitas maksimum sisa stok. Kolom
  **Faktur Pemasok** memakai combobox AJAX `search-for-return` (lihat §13).
- **Pesanan Pembelian** (`PurchaseOrdersPage.tsx`): modal detail menampilkan
  **Surat Jalan Terkait** dan tombol **Lanjut Buat Penerimaan Barang (GRN)** untuk
  setiap surat jalan berstatus `DELIVERED`.

### 12.4 Hasil Pengujian

- `TestPurchaseOrderDocumentOptionsPODPrefillAndFreightGuard` PASS — pencarian PO
  via nomor PO/pemasok/cabang/PR, metadata POD & ongkir, penolakan ongkir ganda.
- `TestBillingOptionsAndReturnableGRNSearch` PASS — opsi faktur via nomor GRN,
  metadata tagihan, pencarian GRN layak retur + kuantitas batch tersedia.
- Playwright `purchasing-module.spec.ts` **9/9 PASS** — termasuk alur
  `PO → Surat Jalan POD → Lanjut GRN` dengan ongkir terkunci dan validasi
  combobox pada tiga form (GRN, Faktur Pemasok, Nota Debit).

## 13. AJAX Faktur Pemasok untuk Nota Debit & Retur (Sprint 3.4)

### 13.1 Latar Belakang
Form **Buat Nota Debit & Retur** sebelumnya memakai `<select>` statis yang hanya
memuat faktur terkait satu PO sehingga pengguna tidak dapat mencari faktur
belum lunas berdasarkan nomor invoice, nomor PO, atau nama vendor, serta tidak
melihat sisa nilai yang masih dapat dikreditkan.

### 13.2 Backend
- **Endpoint:** `GET /api/v1/purchasing/bills/search-for-return`
- **Permission:** `purchasing:return:create`
- **Query:** `q` (opsional), `vendor_id` (opsional), `goods_receipt_id` (opsional, harus UUID), `limit` (default 15).
- **Berkas:** `domain/returnable_bill.go`, `repository/returnable_bill_repository.go`, `service/returnable_bill_service.go`, `handler/handler.go`, `handler/routes.go`.
- **Filter wajib:** `payment_status NOT IN ('PAID', 'CANCELLED')` dan `total_amount > credited_amount`.
- **Pencarian `q`:** nomor faktur `BILL-...`, nomor invoice vendor, nomor PO, dan nama vendor (case-insensitive).
- **Filter relasi:** `vendor_id` mencocokkan `vendor_bills.vendor_id`; `goods_receipt_id` memfilter melalui `EXISTS` pada `purchasing.three_way_matches`.
- **Respons per baris:** `bill_id`, `vendor_bill_number`, `vendor_invoice_number`, `vendor_name`, `purchase_order_number`, `bill_date`, `due_date`, `total_amount`, `credited_amount`, `remaining_creditable_amount`, `match_status`, `match_status_label`, `goods_receipt_id`, `goods_receipt_number`.

| `match_status` | Label |
| :--- | :--- |
| `MATCHED` | Cocok |
| `DISCREPANCY` | Selisih |
| `PENDING` | Menunggu |
| `FORCE_APPROVED` | Disetujui Paksa |

### 13.3 Frontend
`DebitNotesPage.tsx` mengganti `<select>` statis **Faktur Pemasok (Opsional / Untuk Kredit Tagihan)**
dengan `DebouncedDocumentSelect` (debounce 300 ms):

- Saat pengguna memilih GRN dari combobox `returnable`, form otomatis memanggil
  `searchBillsForReturn` dengan filter vendor + GRN lalu memilih faktur yang
  cocok (`vendor_bill_id` pada GRN atau kandidat pertama).
- Opsi menampilkan nomor `BILL-...`, nomor invoice vendor, status 3-Way Match,
  dan **Sisa kredit** (`Rp ...`).
- `aria-label` combobox: `Cari faktur pemasok yang dapat dikreditkan`; test id:
  `debit-note-bill-select`.
- Parameter kosong tidak dikirim; pemilihan ulang faktur memperbarui
  `vendor_bill_id` pada payload nota debit.

### 13.4 Hasil Pengujian
- `TestSearchBillsForReturnFiltersUnpaidAndMatchesDocumentNumbers` PASS —
  pencarian nomor invoice, filter vendor/GRN, `remaining_creditable_amount`,
  label status, serta pengecualian faktur `PAID` dan faktur yang sudah
  dikreditkan penuh.
- Playwright `frontend/e2e/purchasing-module.spec.ts` **9/9 PASS** — skenario
  *Combobox AJAX Faktur Pemasok dan Nota Debit mengisi metadata otomatis*
  memverifikasi respons endpoint dan tampilan combobox (nomor `BILL-`, invoice
  vendor, `Selisih`/`Cocok`, sisa kredit) di modal nota debit.

---

## 14. QC GRN — Musnahkan di Tempat & Nota Debit Otomatis (Sprint 3.5 — Desember 2026)

Penerimaan barang dengan kuantitas ditolak kini dapat langsung dimusnahkan di lokasi tanpa pernah masuk stok:

- Endpoint `POST /api/v1/purchasing/receipts/:id/destroy-on-site` (izin `purchasing:receipt:update` **atau** `waste:write_off:create`) menerima `settlement_scheme` (`FINANCIAL_CREDIT` | `REPLACEMENT` | `INTERNAL_LOSS`), `evidence_photo_url` (wajib), `notes`, dan `items[]`.
- Validasi: setiap `quantity_to_destroy` ≤ `quantity_rejected − rejected_resolved_quantity`. Dalam satu `DBTX`, `rejected_resolved_quantity` dinaikkan dan WOF dibuat dengan `deducts_inventory = false`, `source_type = 'GOODS_RECEIPT_REJECTION'`, alasan `QC_REJECTED_DESTROY_ON_SITE`, status `SUBMITTED`, tanpa `batch_id`.
- Harga satuan dasar dari GRN dipakai sebagai nilai kerugian informasional. Saat WOF disetujui dan skema `FINANCIAL_CREDIT`, nota debit `DN-YYYYMM-XXXX` diterbitkan otomatis (`ISSUED_TO_VENDOR`) pada transaksi yang sama.
- Retur fisik dari GRN juga memakai kuota yang sama: `consumeRejectedQuantities` menolak sisa baris non-batch bila kuota `quantity_rejected` sudah habis, sehingga musnah-di-tempat dan nota debit tidak dapat melebihi barang yang benar-benar ditolak.
- Migrasi menambah `purchasing.goods_receipt_items.rejected_resolved_quantity` + backfill dari nota debit terbit.
- UI `/purchasing/receipts`: banner peringatan **sisa barang ditolak**, tombol **Musnahkan di Tempat**, modal berisi skema penyelesaian, foto bukti, kuantitas per baris, dan catatan; setelah sukses muncul toast serta badge **Pemusnahan di Tempat Terkait** berisi tautan `WOF-...`.

Pengujian: `TestDestroyOnSiteCreatesNonStockWriteOffAndDebitNote`, `TestDebitNoteConsumesRemainingRejectedQuantity` (Go) dan skenario Playwright `QC menolak barang lalu memusnahkan di tempat dan menerbitkan nota debit otomatis` — PASS.

## 15. Pengadaan Perangkat (DEVICE) End-to-End (Gelombang 2)

Baris **DEVICE** kini mengalir penuh dari Item Request hingga faktur pemasok dan alur dokumen. Metadata perangkat (`device_type`, `device_name`, `device_brand`, `device_model`, `reference_device_id`) disimpan pada item PR, PO, GRN, dan nota debit; kolom tersebut `NULL` untuk baris `PRODUCT`/`INGREDIENT` sehingga perilaku lama tidak berubah.

```mermaid
flowchart LR
    IR[IR DEVICE] --> T[Triage]
    T -->|transit| TR[Transfer unit]
    T -->|pengadaan| PR[PR DEVICE]
    PR --> PO[PO DEVICE]
    PO --> GRN[GRN + nomor seri per unit]
    GRN --> D[master.devices<br/>DEV-YYYYMM-XXXX]
    GRN --> VB[Faktur Pemasok<br/>3-way match]
    D --> LIN[Alur Dokumen 8 tahap]
    VB --> LIN
```

- **PR → PO:** metadata perangkat diteruskan apa adanya; PO tetap menyimpan `purchase_request_item_id` untuk penelusuran.
- **GRN:** untuk `DEVICE`, `PostGoodsReceipt` mewajibkan `len(device_units) == quantity_accepted` (bilangan bulat), nomor seri unik di dalam penerimaan dan terhadap registri, lalu **tidak** menyentuh batch, saldo, atau valuasi. Setiap unit dicatat sebagai `master.devices` dengan kode `DEV-YYYYMM-XXXX`, status `AVAILABLE`, metadata pabrikan/ruangan/garansi, `acquisition_cost` = harga satuan bersih PO + porsi ongkir GRN, serta tautan `item_request_id`/`purchase_order_id`/`goods_receipt_id`. Daftar id disimpan pada `goods_receipt_items.created_device_ids`.
- **Faktur Pemasok:** three-way match membandingkan kuantitas/nilai PO ↔ GRN ↔ faktur untuk baris perangkat melalui fallback identitas `DEVICE` (tanpa `product_id`/`ingredient_id`).
- **Alur Dokumen:** baris matriks perangkat menampilkan kode `DEV-...`, daftar nomor seri, dan label **Perangkat** pada seluruh delapan tahap.

Pengujian Go: `TestDeviceProcurementGrantsRegisteredUnits` (IR → PR → PO → GRN 2 unit → registri perangkat → faktur MATCHED → lineage) — PASS.

## 16. Form Pengadaan Perangkat DEVICE (PR, Konversi PR→PO, PO Langsung)

Gelombang 2 lanjutan menutup celah form: sebelumnya baris DEVICE hanya bisa dibuat lewat API/triage, sehingga pengguna yang membuat PR atau PO langsung dari UI tidak dapat mengisi spesifikasi perangkat. Kini form PR dan PO memiliki jalur perangkat penuh.

### 16.1 Form PR — Baris Perangkat
- Tombol **Tambah Perangkat** menambahkan baris `kind = 'device'` terpisah dari baris barang, ditandai badge **Perangkat / Alat Klinik**; baris perangkat dapat dihapus lewat ikon tempat sampah (minimal satu baris tetap ada).
- Field baris perangkat: **Spesifikasi Acuan** (opsional, memuat `GET /master/devices` dan menyalin `device_type`/`device_name`/`device_brand`/`device_model`), **Jenis Perangkat** (`MEDICAL`, `POS`, `EDC`, `SCANNER`, `RFID`, `PRINTER`, `OTHER`), **Nama Perangkat** (wajib), **Jumlah** (bilangan bulat ≥ 1), **Merek**, **Model**, dan **Catatan Baris**.
- Satuan perangkat dikunci ke unit dasar `PCS` yang diambil dari `GET /purchasing/options` (`units[].code = 'PCS'`); teks bantuan menampilkan nama satuan aktual (`Pieces`) dan menegaskan kuantitas dalam unit utuh.
- Payload `items[]` mengirim `item_type = 'DEVICE'`, `reference_device_id`, `device_type`, `device_name`, `device_brand`, `device_model`, `quantity_requested`, dan `unit_id` PCS. Validasi klien menolak nama kosong atau jumlah < 1 sebelum request dikirim.

### 16.2 Konversi PR → PO
- `CreatePurchaseOrder` kini me-resolve baris PR (`purchase_request_item_id`) **sebelum** `normalizeDeviceMetadata`, sehingga metadata perangkat yang tidak diketik ulang pada modal konversi diwarisi dari PR (nama, merek, model, jenis, unit acuan).
- Modal konversi menampilkan pratinjau baris perangkat: label **Metadata disalin dari permintaan pembelian**, nama perangkat, **Merek ...**, **Model ...**, dan input **Harga perangkat baris N** (harga tetap diisi saat PO karena PR tidak menyimpan harga).
- Baris hasil konversi tetap menyimpan `purchase_request_item_id` untuk lineage dan three-way matching.

### 16.3 PO Langsung
- Mode **Pesanan Langsung** menyediakan **Tambah Perangkat** dengan pemilih **Spesifikasi Acuan** (`GET /master/devices`), jenis, nama wajib, merek, model, **Kuantitas perangkat** (bilangan bulat), dan **Harga perangkat**.
- Satuan perangkat otomatis PCS; label `aria-label` per baris (`Jenis perangkat baris N`, `Nama perangkat baris N`, `Kuantitas perangkat baris N`, `Harga perangkat baris N`) menjaga form tetap dapat diuji dan diakses.
- `normalizeDeviceMetadata` memvalidasi nama perangkat tidak kosong untuk setiap baris `DEVICE` dan mengabaikan metadata perangkat pada baris `PRODUCT`/`INGREDIENT` sehingga perilaku lama tidak berubah.

### 16.4 Pengujian
- Go: `TestDevicePurchaseRequestToOrderInheritsSpecification`, `TestDeviceDirectPurchaseOrderStoresSpecification` — PASS (termasuk penolakan nama perangkat kosong).
- Playwright `purchasing-module.spec.ts` grup **Form Pengadaan Perangkat — PR dan PO**: PR perangkat dari form UI → konversi PO menyalin spesifikasi (dicek langsung di `purchasing.purchase_order_items`), dan PO langsung menyimpan 2 unit perangkat — PASS.

## 17. Faktur Ekspedisi Mandiri & Pembatalan Faktur (Finalisasi Sprint 3 — Des 2026)

Migrasi `20261226120000_sprint_3_accounting_freight_bills` menambahkan `bill_type` (`GOODS`/`FREIGHT`) pada `purchasing.vendor_bills` dan tabel `purchasing.vendor_bill_shipments` untuk klaim penagihan surat jalan (unik satu klaim aktif per surat jalan).

### 17.1 API Baru & Perubahan
| Method | Endpoint | Izin | Keterangan |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/purchasing/bills` | `purchasing:bill:create` | Menerima `bill_type` dan `shipment_ids[]` untuk `FREIGHT`; `GOODS` memisahkan ongkos kirim ke `2110`/`5400` dan membuat klaim surat jalan |
| `POST` | `/api/v1/purchasing/bills/:id/cancel` | `purchasing:bill:create` | Wajib `reason`; membalik jurnal, merilis klaim, melepas biaya kirim, status `CANCELLED` |
| `GET` | `/api/v1/purchasing/bills` | `purchasing:bill:read` | Filter `bill_type`, pencarian mencakup nomor surat jalan, `match_status = FREIGHT` untuk faktur ekspedisi |
| `GET` | `/api/v1/delivery/shipments` | `delivery:shipment:read` | `unbilled_freight=true` untuk surat jalan eksternal belum ditagih; field `billing_status`, `billing_status_label`, `freight_bill_id`, `freight_bill_number` |

Validasi `FREIGHT`: menolak armada `INTERNAL`, surat jalan yang sudah ditagih/diklaim, dan lintas PT pembayar (`422`); PT pembeli/cabang diambil dari surat jalan; PPN opsional. Alokasi nilai tagih per surat jalan proporsional terhadap akrual `2110` (sisa pembulatan di surat jalan terakhir).

### 17.2 UI `/purchasing/bills`
- Filter **Jenis Faktur** (`Semua`, `Faktur Barang`, `Faktur Ekspedisi`) dan badge jenis pada daftar/detail.
- Modal **Catat Faktur** memiliki pemilih dua kartu `Faktur Barang (GOODS)` / `Faktur Ekspedisi (FREIGHT)`. Mode ekspedisi memakai `DebouncedVendorSelect`, multi-pilih surat jalan via `DebouncedDocumentSelect`, pratinjau akrual `2110`, selisih `5400`, PPN, dan total.
- Prefill dari halaman pengiriman melalui query `?create_freight_shipment_id=<id>`.
- Detail faktur ekspedisi menampilkan tabel surat jalan (akrual, nilai ditagih, selisih), ringkasan nilai, riwayat pembayaran, panel jurnal, serta tombol **Batalkan Faktur** beralasan (`ConfirmActionModal`).

### 17.3 Pengujian
- Go: `TestGoodsVendorBillShippingUsesFreightAccrualAndClaims`, `TestFreightVendorBillMultiShipmentCancelAndRebill` — PASS.
- Live HTTP/Playwright `[UJI-ACC-FIX]`: faktur ekspedisi multi-surat jalan + PPN + pelunasan, pembatalan + reversal + rilis klaim + terbit ulang, penolakan armada internal `422`, RBAC `INVENTORY_MGR` `403`, prefill dan pratinjau modal — PASS.
