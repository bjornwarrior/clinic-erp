# Hasil Uji E2E Dua Skenario Perbaikan Triage Permintaan Barang (IR)

- **Tanggal uji:** 24 Desember 2026
- **Branch:** `feat/sprint-3-accounting-write-path`
- **Lingkungan:** Docker Compose lokal (`erp_postgres`, `erp_backend` :8080, `erp_frontend` :5173)
- **Akun uji:** `superadmin` (seluruh RBAC terpenuhi)
- **Data uji utama:** `[UJI-IR-TRIAGE-S1]` → `IR-202612-0117`; `[UJI-IR-TRIAGE-S2]` → `IR-202612-0118`
- **Rentang waktu eksekusi Playwright:** ±35,3 detik (3 test lulus)

---

## 1. Ringkasan Eksekutif

Perbaikan bug **Triage Permintaan Barang (IR) macet** telah diverifikasi dengan dua skenario live end-to-end melalui API nyata dan pemeriksaan UI Playwright di `/inventory/item-requests/triage` (Cabang 15 — Glory Clinic Kemang):

| Skenario | Alur | Hasil |
|---|---|---|
| **Skenario 1** | IR 10 unit → PR 10 → PO → Surat Jalan → GRN 10 baik → Faktur Pemasok `GOODS` + pembayaran | **LULUS** — IR menjadi `FULFILLED` tepat setelah GRN diposting, keluar dari antrean triage, stok naik **+10** (tidak dobel saat faktur/pembayaran), 3 jurnal seimbang |
| **Skenario 2** | IR 10 unit → Transfer 5 (4 baik + 1 rusak + bukti foto → WOF) → PR/PO/GRN/Faktur 5 → penggantian 1 defisit transit | **LULUS** — semantik hibrida `IT: 5 · PR: 5`, defisit transit `+1`, line tetap dipantau hingga pengganti 1 diterima; stok akhir **+10** (bukan +11), jurnal WOF & transfer seimbang |
| **Rekonsiliasi akhir** | `v_trial_balance`, `v_balance_sheet`, `v_income_statement`, keseimbangan jurnal, keutuhan data historis | **LULUS** — selisih `0,0000`, 0 jurnal tidak seimbang, historis utuh |

Tidak ada inversi mutasi historis: `JE-202612-0110..0115`, `IR-202612-0090`, `WOF-202612-0920`, serta data `[UJI-ACC-*]`/`[UJI-QA-FIX]` tetap utuh. Baris lama yang belum tersinkron tetap dihitung melalui **query derivatif** tanpa mutasi diam-diam.

### Diagram Siklus Status IR (`irflow.RecalculateStatus`)

```mermaid
stateDiagram-v2
    [*] --> APPROVED: IR Disetujui
    APPROVED --> PROCESSING: Alokasi IT / PR dibuat (kapasitas berkurang)
    PROCESSING --> PARTIALLY_FULFILLED: Sebagian diterima baik / ada defisit rusak
    PARTIALLY_FULFILLED --> PROCESSING: Alokasi lanjutan / pengganti defisit
    PROCESSING --> FULFILLED: Diterima Baik = Diminta (GRN POST / Transfer Selesai)
    PARTIALLY_FULFILLED --> FULFILLED: Defisit terpenuhi (Diterima Baik = Diminta)
    FULFILLED --> [*]: Keluar dari antrean Triage aktif
```

---

## 2. Akar Masalah & Temuan Historis

### 2.1 Akar masalah teknis

1. **Rumus ganda yang saling bertentangan:**
   - Daftar triage lama menghitung `Diproses` hanya dari `quantity_transferred` (kanal transfer), mengabaikan alokasi pembelian (`quantity_purchased`).
   - Query bulk triage memakai `quantity_requested - quantity_transferred - quantity_purchased` untuk sisa, sedangkan detail item memakai rumus lain.
   - Akibatnya baris yang dialokasikan lewat PR tampak "belum diproses" atau sebaliknya, dan kapasitas alokasi tidak konsisten.
2. **Sinkronisasi penerimaan tidak atomik:** `PostGoodsReceipt` memperbarui status PO, tetapi **tidak** menyinkronkan `quantity_accepted` ke `inventory.item_request_items.quantity_delivered` maupun menghitung ulang status IR di dalam transaksi `DBTX` yang sama. IR yang seluruh barangnya sudah diterima dapat tertahan di `PARTIALLY_FULFILLED`/antrean triage.
3. **Defisit transit tidak terwakili:** selisih rusak/ditolak (transfer rusak atau QC GRN) tidak memiliki ekspresi terpusat untuk `Diterima Baik`, `Rusak/Ditolak`, `Sisa Kebutuhan Riil`, kapasitas penggantian, dan defisit transit (`+1 Defisit Transit`).
4. **UI belum informatif:** belum menampilkan pemisahan `IT: x · PR: y`, sisa kebutuhan riil, badge tahap pengadaan (`Menunggu PR` s.d. `Selesai`), tautan dokumen (`PR/PO/GRN/BILL/TRF`), serta penguncian aksi `Proses` saat kapasitas 0.
5. **Tidak ada rekalkulasi status terpusat** setelah transfer diterima/dibatalkan atau GRN diposting, sehingga status siklus hidup IR mudah basi.

### 2.2 Temuan data historis `IR-202612-0090` (tidak diubah)

Saat investigasi, `IR-202612-0090` berstatus `PARTIALLY_FULFILLED` dan menjadi contoh nyata data lama yang tertahan:

| Baris | Diminta | Transfer (IT) | Pembelian (PR) | Diterima (kolom lama) |
|---|---:|---:|---:|---:|
| PRODUCT — Eudora Hyalu-C Radiance Serum 30ml | 10 | 2 | 10 | 0 |
| PRODUCT — Racikan Serum Vitamin C 10% | 10 | 0 | 10 | 0 |
| INGREDIENT — Aesthetic Disposable Syringe 1cc 30G | 10 | 5 | 5 | 4 |

Baris di atas memiliki alokasi tetapi kolom `quantity_delivered` historis belum mencerminkan penerimaan fisik/GRN. Perbaikan **tidak** mengubah baris lama; antrean triage kini membaca kondisi nyata lewat ekspresi turunan terpusat, sehingga data historis tetap aman dan dapat dikoreksi melalui alur bisnis normal.

---

## 3. Ringkasan Perbaikan & File Terdampak

- **Modul bersama baru `backend/internal/shared/irflow/irflow.go`**: memusatkan ekspresi SQL turunan (`DeliveredGoodExpr`, `DamagedRejectedExpr`, `CapacityExpr`, `RealRemainingExpr`, `DeficitExpr`, daftar nomor dokumen PR/PO/GRN/Bill/Transfer) dan rekalkulasi status IR (`RecalculateStatus`).
- **Repository inventory** (`item_request_repository.go`, `item_request_bulk_repository.go`): memakai ekspresi `irflow` untuk baris triage, filter baris aktif, ringkasan KPI, dan kapasitas; field baru `quantity_deficit`, `procurement_stage`, `quantity_good`, `quantity_damaged`, `sisa_kebutuhan`, serta daftar nomor dokumen.
- **Sinkronisasi purchasing** (`item_request_link_repository.go`, `purchase_request_repository.go`, `goods_receipt_service.go`): `SyncItemRequestDeliveriesForGoodsReceipt` menambah `quantity_delivered` sebesar `quantity_accepted` lalu menghitung ulang status IR di transaksi yang sama sebelum auto-draft transfer; `RefreshItemRequestStatus` memakai rumus `irflow`.
- **UI triage** (`frontend/src/modules/inventory/ItemRequestTriagePage.tsx`, `types.ts`): pemisahan `Diproses x · IT: a · PR: b`, `Belum Diproses`, `Diterima Baik`, `Rusak/Ditolak`, `Sisa Kebutuhan Riil`, badge tahap (`Menunggu PR`, `PR Diajukan`, `PO Aktif`, `GRN Sebagian`, `Faktur Tercatat`, `Defisit Transit`, `Selesai`), tautan dokumen, dan penonaktifan `Proses` saat kapasitas 0.
- **Pengujian:** unit/integration test (`item_request_repository_test.go`, `item_request_integration_test.go`, `auto_draft*_integration_test.go`, baru: `ir_triage_flow_integration_test.go`) dan E2E sementara Playwright dua skenario (dihapus setelah bukti diambil).

Total file kode terdampak: 11 file diubah + 2 modul/berkas uji baru (`irflow/`, `ir_triage_flow_integration_test.go`), ditambah laporan ini dan `CONTEXT.md`.

---

## 4. Skenario 1 — IR 10 unit → PR → PO → Surat Jalan → GRN → Faktur Pemasok

Konteks: produk 28 `PRD-SERUM-VITC` (BOTTLE) untuk Cabang 15; stok awal cabang 15 = **46** unit. Seluruh angka di bawah berasal dari respons API live dan asersi DB.

### Diagram Alur Skenario 1 (Pengadaan Penuh)

```mermaid
flowchart LR
    IR["IR-202612-0117<br/>Diminta: 10 | Stok: 46"] --> PR["PR-20261224-979377<br/>Diproses PR: 10 | Sisa: 10"]
    PR --> PO["PO-202612-0223<br/>Status: PO Aktif"]
    PO --> SHP["SHP-202612-0033<br/>Surat Jalan Dikirim"]
    SHP --> GRN["GRN-202612-0046<br/>10 Baik | Stok: 56 (+10)<br/>JE-0227: Rp 1.000.000"]
    GRN --> BILL["BILL-202612-0073<br/>Faktur GOODS | Stok: 56<br/>JE-0228: Rp 1.000.000"]
    BILL --> BP["BP-202612-0019<br/>Pembayaran | Stok: 56<br/>JE-0229: Rp 1.000.000"]
```

### Tabel Tahap demi Tahap Skenario 1

| Tahap | No. Dokumen | Diminta | IT | PR/PO | Total Diproses | Belum Diproses | Diterima Baik | Rusak/Ditolak | Sisa Kebutuhan | Status IR | Stok Cabang 15 | Tampil di Triage? |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|---:|---|
| Setelah IR disetujui | `IR-202612-0117` | 10 | 0 | 0 | 0 | 10 | 0 | 0 | 10 | `APPROVED` | 46 | Ya — `Menunggu PR` |
| Setelah PR dibuat | `PR-20261224-979377` | 10 | 0 | 10 | 10 | 0 | 0 | 0 | 10 | `PROCESSING` | 46 | Ya — `PR Diajukan`, tautan PR, `Proses` terkunci |
| Setelah PO disetujui | `PO-202612-0223` | 10 | 0 | 10 | 10 | 0 | 0 | 0 | 10 | `PROCESSING` | 46 | Ya — `PO Aktif` |
| Setelah Surat Jalan dikirim | `SHP-202612-0033` | 10 | 0 | 10 | 10 | 0 | 0 | 0 | 10 | `PROCESSING` | 46 | Ya — `PO Aktif` |
| Setelah GRN 10 baik diposting | `GRN-202612-0046` | 10 | 0 | 10 | 10 | 0 | 10 | 0 | 0 | `FULFILLED` | **56** | **Tidak** — keluar antrean (`SELESAI`) |
| Setelah Faktur `GOODS` + pembayaran | `BILL-202612-0073` / `BP-202612-0019` | 10 | 0 | 10 | 10 | 0 | 10 | 0 | 0 | `FULFILLED` | **56** | **Tidak** — keluar antrean (`SELESAI`) |

Catatan: `PR/PO` pada tabel adalah kuantitas alokasi pengadaan (`quantity_purchased`). Stok cabang 15 naik **+10** tepat pada posting GRN; faktur dan pembayaran tidak menambah stok lagi.

---

## 5. Skenario 2 — Transfer 5 (4 baik, 1 rusak + WOF) + PR 5 + Penggantian 1 Defisit Transit

Konteks: produk 27 `PRD-SUN-SPF50` (TUBE) untuk Cabang 15; stok awal cabang 15 = **52** unit. Sumber transfer: Cabang 14 — Glory Clinic Pusat Sudirman.

### Diagram Alur Skenario 2 (Hibrida IT + PR + Defisit Transit)

```mermaid
flowchart TB
    IR2["IR-202612-0118<br/>Diminta: 10 | Stok Awal: 52"]

    subgraph IT_PATH["Jalur Transfer Internal (IT: 5)"]
        T1["TRF-20261224-012727 (5 unit)<br/>Terima: 4 Baik + 1 Rusak<br/>JE-0230: Rp 54.166,6665"]
        WOF["WOF-202612-0924 (1 rusak)<br/>APPROVED | Stok: 56 (+4 neto)<br/>JE-0231: Rp 10.833,3333"]
        T1 --> WOF
    end

    subgraph PR_PATH["Jalur Pengadaan Sisa (PR: 5)"]
        PR2["PR-20261224-046778 (5 unit)"] --> PO2["PO-202612-0224 (5 unit)"]
        PO2 --> GRN2["GRN-202612-0047 (5 baik)<br/>Stok: 61 (+9 total)<br/>JE-0232: Rp 380.000"]
        GRN2 --> BILL2["BILL-202612-0074 / BP-202612-0020<br/>Faktur & Bayar | Stok: 61<br/>JE-0233 & JE-0234: Rp 400.000"]
    end

    subgraph DEFICIT_PATH["Penggantian +1 Defisit Transit"]
        T2["TRF-20261224-517745 (1 unit)<br/>Diterima Baik | Stok: 62 (+10)<br/>JE-0235: Rp 10.833,3333"]
    end

    IR2 --> T1
    IR2 --> PR2
    WOF -->|"Defisit +1<br/>(Sisa: 6 → 1)"| T2
    BILL2 -->|"Sisa: 1<br/>(+1 Defisit)"| T2
    T2 --> DONE["IR FULFILLED<br/>Diterima Baik: 10 | Sisa: 0<br/>Keluar dari Triage"]
```

### Tabel Tahap demi Tahap Skenario 2

| Tahap | No. Dokumen | Diminta | IT | PR/PO | Total Diproses | Belum Diproses | Diterima Baik | Rusak/Ditolak | Sisa Kebutuhan | Status IR | Stok Cabang 15 | Tampil di Triage? |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|---:|---|
| Setelah alokasi Transfer 5 | `TRF-20261224-012727` | 10 | 5 | 0 | 5 | 5 | 0 | 0 | 10 | `PROCESSING` | 52 | Ya — `Menunggu PR` / alokasi transfer 5 |
| Setelah Transfer diterima 4 baik + 1 rusak | `TRF-20261224-012727` + bukti foto | 10 | 5 | 0 | 5 | 5 | 4 | 1 | 6 | `PARTIALLY_FULFILLED` | 57 | Ya — `Defisit Transit`, `+1 Defisit Transit`, `Proses` aktif |
| Setelah WOF disetujui | `WOF-202612-0924` | 10 | 5 | 0 | 5 | 5 | 4 | 1 | 6 | `PARTIALLY_FULFILLED` | 56 | Ya — `Defisit Transit` |
| Setelah PR sisa 5 dibuat | `PR-20261224-046778` | 10 | 5 | 5 | 10 | 0 | 4 | 1 | 6 | `PARTIALLY_FULFILLED` | 56 | Ya — `Defisit Transit`, total 10, `Proses` aktif |
| Setelah PO 5 disetujui | `PO-202612-0224` | 10 | 5 | 5 | 10 | 0 | 4 | 1 | 6 | `PARTIALLY_FULFILLED` | 56 | Ya — `Defisit Transit` |
| Setelah GRN 5 baik diposting | `GRN-202612-0047` (`SHP-202612-0034`) | 10 | 5 | 5 | 10 | 0 | 9 | 1 | 1 | `PARTIALLY_FULFILLED` | 61 | Ya — `Defisit Transit`, `+1 Defisit Transit` |
| Setelah Faktur `GOODS` + pembayaran | `BILL-202612-0074` / `BP-202612-0020` | 10 | 5 | 5 | 10 | 0 | 9 | 1 | 1 | `PARTIALLY_FULFILLED` | 61 | Ya — `Defisit Transit`, seluruh dokumen tertaut |
| Setelah alokasi pengganti 1 (transfer) | `TRF-20261224-517745` | 10 | 6 | 5 | 11 | 0 | 9 | 1 | 1 | `PARTIALLY_FULFILLED` | 61 | Ya — `Faktur Tercatat`, kapasitas 0 |
| Setelah pengganti 1 baik diterima | `TRF-20261224-517745` | 10 | 6 | 5 | 11 | 0 | 10 | 1 | 0 | `FULFILLED` | **62** | **Tidak** — keluar antrean (`SELESAI`) |

Catatan: `Total Diproses = IT + PR = 11` setelah penggantian 1 karena mencakup alokasi pengganti atas defisit transit, sedangkan `Diminta` tetap 10; `Sisa Kebutuhan` dihitung dari `Diminta − Diterima Baik`. Selama defisit 1 belum diganti, baris **tetap dipantau** dengan `+1 Defisit Transit`. Penggantian hanya diizinkan sebesar kapasitas defisit (1), bukan 6.

### 5.1 Persiapan valuasi untuk jurnal WOF

Batch seed produk 27 di gudang pusat memiliki lapisan valuasi HPP `0`, sehingga WOF rusak transit akan bernilai nol dan (sesuai aturan akuntansi) tidak membentuk jurnal bernilai. Untuk memastikan jurnal `WRITE_OFF_APPROVE` teruji dengan nilai nyata, dilakukan transfer internal persiapan `TRF-20261224-101879` (38 unit produk 27 dari outlet 14 → outlet 1) sehingga lapisan HPP nol habis. Transfer ini tidak menyentuh stok outlet 15 dan tidak memengaruhi angka skenario di atas. Setelah persiapan, HPP transfer yang dipakai adalah `10.833,3333`/unit.

---

## 6. Rekonsiliasi Stok, WOF, dan Jurnal

### Diagram Urutan Sinkronisasi Atomik (`DBTX`)

```mermaid
sequenceDiagram
    actor User as Pengguna / QA
    participant UI as Triage UI
    participant API as Backend (Echo)
    participant DB as PostgreSQL (DBTX)

    User->>UI: Post GRN (10 unit baik)
    UI->>API: POST /purchasing/receipts/:id/post
    API->>DB: BEGIN TX
    DB-->>DB: Tambah stok fisik (+10) & valuasi
    DB-->>DB: Tulis jurnal GRN_POST (seimbang)
    DB-->>DB: SyncItemRequestDeliveriesForGoodsReceipt (+10)
    DB-->>DB: irflow.RecalculateStatus → FULFILLED
    API->>DB: COMMIT TX
    API-->>UI: 200 OK (GRN RECEIVED)
    UI->>API: GET /inventory/item-requests/triage
    API-->>UI: Baris IR-202612-0117 keluar dari antrean aktif
```

### 6.1 Stok fisik

| Skenario | Produk | Outlet | Sebelum | Sesudah | Delta | Rincian |
|---|---|---|---:|---:|---:|---|
| S1 | 28 `PRD-SERUM-VITC` | 15 Kemang | 46 | 56 | **+10** | GRN +10; faktur & pembayaran 0 |
| S2 | 27 `PRD-SUN-SPF50` | 15 Kemang | 52 | 62 | **+10** | Transfer 5 masuk (+5) → WOF (−1) → neto +4; GRN 5 (+5); faktur 0; pengganti 1 (+1) |

- Setelah GRN + faktur S2 (sebelum penggantian), stok = **61** yaitu **+9** dari awal — membuktikan faktur tidak menambah stok dan kerusakan 1 unit tidak dihitung sebagai stok baik.
- Bukti foto kerusakan tersimpan di `/uploads/evidence/evidence_a73901580b357b7396a74d33d2bf10b4.png` (68 byte PNG valid, ter-mount pada `storage/uploads/evidence/`).

### 6.2 WOF

| Dokumen | Status | Alasan | `deducts_inventory` | Total Kerugian | Bukti Foto |
|---|---|---|---|---:|---|
| `WOF-202612-0924` | `APPROVED` | `DAMAGED_IN_TRANSIT` | `true` | `10.833,3333` | `/uploads/evidence/evidence_a73901580b357b7396a74d33d2bf10b4.png` |

WOF dibuat otomatis berstatus `SUBMITTED` saat penerimaan transfer dengan barang rusak, lalu disetujui: stok fisik berkurang 1, log limbah klinis harian (`STORED_IN_TPS`) bertambah, dan jurnal `WRITE_OFF_APPROVE` terbentuk. Total kerugian `10.833,3333` = 1 unit × HPP lapisan positif.

### 6.3 Jurnal (seluruhnya `POSTED`, Debit = Kredit)

| Skenario | No. Jurnal | Event | Nilai (Rp) | Sumber |
|---|---|---|---:|---|
| S1 | `JE-202612-0227` | `GRN_POST` | 1.000.000,0000 | `GRN-202612-0046` |
| S1 | `JE-202612-0228` | `VENDOR_BILL_POST` | 1.000.000,0000 | `BILL-202612-0073` |
| S1 | `JE-202612-0229` | `VENDOR_BILL_PAYMENT` | 1.000.000,0000 | `BP-202612-0019` |
| S2 | `JE-202612-0230` | `STOCK_TRANSFER_COMPLETE` | 54.166,6665 | `TRF-20261224-012727` (5 × 10.833,3333) |
| S2 | `JE-202612-0231` | `WRITE_OFF_APPROVE` | 10.833,3333 | `WOF-202612-0924` |
| S2 | `JE-202612-0232` | `GRN_POST` | 380.000,0000 | `GRN-202612-0047` (5 unit × harga neto PO setelah diskon 20.000) |
| S2 | `JE-202612-0233` | `VENDOR_BILL_POST` | 400.000,0000 | `BILL-202612-0074` |
| S2 | `JE-202612-0234` | `VENDOR_BILL_PAYMENT` | 400.000,0000 | `BP-202612-0020` |
| S2 | `JE-202612-0235` | `STOCK_TRANSFER_COMPLETE` | 10.833,3333 | `TRF-20261224-517745` (pengganti 1) |

### 6.4 View akuntansi & keseimbangan buku (kondisi akhir)

> Angka di bawah adalah kondisi akhir basis data lokal setelah seluruh perintah gate dijalankan (termasuk artefak uji integrasi Go yang menambah 3 jurnal uji pada `JE-202612-0236..0238`; data historis dan data kedua skenario tidak berubah).

| Pemeriksaan | Nilai | Status |
|---|---|---:|
| `v_trial_balance` total debit | Rp 712.524.053,3327 | — |
| `v_trial_balance` total kredit | Rp 712.524.053,3327 | selisih **0,0000** |
| `v_balance_sheet` (company 1) — ASSET | Rp 11.867.960,4001 | — |
| `v_balance_sheet` (company 1) — LIABILITY | Rp 12.801.710,4000 | EQUITY Rp 0 |
| `v_income_statement` (company 1) — REVENUE / EXPENSE | Rp 0 / Rp 933.749,9999 | — |
| Persamaan `ASSET + EXPENSE = LIABILITY + EQUITY + REVENUE` | Rp 12.801.710,4000 = Rp 12.801.710,4000 | selisih **0,0000** |
| Jurnal `POSTED` tidak seimbang (`debit <> kredit`) | 0 baris | Lulus |

### 6.5 Keutuhan data historis

| Data historis | Kondisi akhir |
|---|---|
| `JE-202612-0110..0115` | 6 jurnal `POSTED`, seluruhnya seimbang (`FREIGHT_ALLOCATE` 10.000; `STOCK_TRANSFER_COMPLETE` 100.000; `VENDOR_BILL_POST` 11.000; dua `VENDOR_BILL_PAYMENT` 5.500; `GRN_POST` 158.280) — tidak berubah |
| `IR-202612-0090` | Tetap `PARTIALLY_FULFILLED`, `updated_at` `2026-12-21 16:15:53.029649+07` — tidak dimutasi |
| `WOF-202612-0920` | Tetap `SUBMITTED` — tidak disentuh |
| Hitungan data `[UJI-ACC-*]`/`[UJI-QA-FIX]` | PO 31, PR 30, GRN 25 — tidak berubah |

---

## 7. Verifikasi Gate & Catatan Minor

### 7.1 Gate verifikasi (semua PASS)

| Gate | Perintah | Hasil |
|---|---|---|
| Backend build & vet | `cd backend && go build ./... && go vet ./...` | PASS |
| Backend test | `DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/... ./internal/shared/evidence` | PASS (semua paket `ok`, termasuk `internal/shared/evidence`) |
| Frontend type-check & build | `cd frontend && npx tsc -b && npm run -s build` | PASS (Vite production build sukses) |
| Kontainer | Docker Compose `erp_postgres`, `erp_backend`, `erp_frontend` berjalan | PASS |
| E2E Playwright | 2 skenario live + rekonsiliasi dibuka di browser | 3 passed (35,3 dtk) |

### 7.2 Validasi UI

- Baris triage menampilkan label Bahasa Indonesia tanpa underscore, tanpa UUID mentah, tanpa dump JSON.
- Pemisahan `Diproses x · IT: a · PR: b`, `Belum Diproses`, `Diterima Baik`, `Rusak/Ditolak`, `Sisa Kebutuhan Riil`, badge tahap, dan tautan dokumen terverifikasi lewat Playwright pada setiap tahap kunci.
- Tombol `Proses` nonaktif dengan label `Menunggu Dokumen` saat kapasitas alokasi 0 (S1 setelah PR: `Diproses 10 · IT: 0 · PR: 10`, kapasitas 0), dan aktif saat ada kapasitas (S2 defisit transit).

### 7.3 Catatan minor

1. Status detail GRN setelah `/post` adalah `RECEIVED` (bukan `POSTED`); jurnal `GRN_POST` tetap terbentuk dan seimbang.
2. Endpoint detail IR `GET /inventory/item-requests/:id` memakai nama field `remaining_quantity`, sedangkan baris triage memakai `quantity_remaining`; keduanya konsisten bernilai `1` sebelum alokasi pengganti S2.
3. `PO-202612-0224` memiliki diskon baris `20.000` sehingga subtotal PO/GRN `380.000`, sementara faktur pemasok dibuat `400.000` dan tetap dapat dicatat/dibayar penuh (`PAID`). Ini perilaku modul purchasing, bukan bagian perbaikan triage IR.
4. Data uji `[UJI-IR-TRIAGE-*]` sengaja dipertahankan di DB lokal sesuai instruksi (termasuk `IR-202612-0117`, `IR-202612-0118`, dokumen turunannya, dan bukti foto). Spesifikasi Playwright sementara, screenshot, `test-results/`, dan `playwright-report/` telah dibersihkan.