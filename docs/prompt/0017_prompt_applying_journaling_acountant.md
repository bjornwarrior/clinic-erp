Kamu bertugas mengeksekusi finalisasi Sprint 3 Glory Clinic ERP berdasarkan PRD:
`/home/farras/project-erp/docs/prd/018_prd_finalisasi_sprint_3_accounting_write_path_dan_vendor_payments.md`

---

### 1. Bacaan Wajib Sebelum Menulis Kode
Sebelum membuat branch atau mengubah satu baris kode pun, baca dan patuhi seluruh isi dokumen berikut secara berurutan:
1. `AGENTS.md` (konvensi arsitektur, alur migrasi, testing, Docker, RBAC, dan aturan repo)
2. `DESIGN.md` (termasuk standar **AJAX Search Select Option**, tampilan *closed state* 1 baris `DebouncedMasterSelect` / `DebouncedDocumentSelect`, grid anti-blowout, Bahasa Indonesia baku, 0 underscore, 0 UUID mentah, 0 JSON mentah, Global Toast `2500ms`, `ConfirmActionModal`, TanStack Query)
3. `CONTEXT.md` (status checkpoint proyek saat ini)
4. `/home/farras/project-erp/docs/prd/018_prd_finalisasi_sprint_3_accounting_write_path_dan_vendor_payments.md` (acuan utama DDL, alur bisnis, integrasi modul, RBAC, dan batasan scope)

Jika terdapat perbedaan antara istilah di prompt ini dengan detail spesifik di `AGENTS.md` atau PRD `018` (misalnya nomor migrasi terbaru, nama tabel/kolom exact, atau slug role IAM untuk Finance dan Super Admin), **ikuti hasil inspeksi repositori & PRD `018`**, dan catat penyesuaiannya di `CONTEXT.md`. Pastikan nama tabel COA mengikuti skema existing di database (**`master.chart_of_accounts`**).

---

### 2. Aturan Git, Branch Baru, GitHub Tracking & `CONTEXT.md` (Wajib)
Perjalanan implementasi ini panjang—disiplin *checkpointing* wajib dijaga agar mudah di-review dan dilanjutkan lintas sesi:

1. **Buat Branch Baru:**
   - Periksa `git status`, `git branch -a`, dan `git remote -v`. Pastikan working tree bersih sebelum membuat branch (jika ada perubahan belum ter-commit, laporkan dulu dan jangan ditimpa).
   - Buat dan pindah ke branch baru dari branch utama aktif (mis. `feat/sprint-3-accounting-write-path`).
   - **Dilarang commit atau push langsung ke `main`/`master`.**

2. **Tracking di GitHub:**
   - Periksa ketersediaan dan autentikasi GitHub CLI (`gh auth status`).
   - Jika `gh` aktif dan terautentikasi:
     - Buat **Tracking Issue** (atau setelah commit pertama, buka **Draft Pull Request** ke branch utama) berjudul `feat: finalisasi Sprint 3 — accounting write path, vendor payments, dan detail jurnal` berisi *checklist* Checkpoint 0–6.
     - Setelah setiap checkpoint selesai dan di-push, perbarui centang checklist dan tambahkan komentar singkat berisi ringkasan perubahan, commit hash, dan hasil verifikasi.
   - Jika `gh` tidak tersedia / belum terautentikasi:
     - Tetap lakukan `git push -u origin <nama-branch>` pada setiap checkpoint (bila remote tersedia) dan catat progres checklist di `CONTEXT.md` serta ringkasan akhir.

3. **Disiplin Commit & Update `CONTEXT.md` Setiap Checkpoint:**
   - **Wajib `update CONTEXT.md` di setiap akhir checkpoint** sebelum melakukan commit checkpoint tersebut. Catat:
     - Nama branch & link Issue/Draft PR (jika ada)
     - Status checklist Checkpoint 0–6 (selesai / sedang dikerjakan / tertunda)
     - File migrasi, endpoint API, modul Go, dan halaman UI yang berubah
     - Hash commit checkpoint sebelumnya & hasil verifikasi (build/test)
     - Catatan keputusan teknis, deviasi kecil dari PRD (bila ada), atau risiko untuk checkpoint berikutnya
   - Commit secara atomik per checkpoint dengan format **Conventional Commits** yang jelas, lalu **push ke remote** setiap kali sebuah checkpoint selesai dan lolos verifikasi minimumnya.
   - **Jangan auto-merge PR** dan jangan melakukan `git push --force`.

---

### 3. Batasan Scope & Guardrails Teknis
- **Fokus *Write-First* + Detail Jurnal + DB `VIEW`s:**
  - **JANGAN** membangun dashboard UI penuh untuk modul Akuntansi (Buku Besar, Neraca Saldo, Laba Rugi, Neraca, tutup buku UI, atau rekonsiliasi bank) pada fase ini.
  - Cukup bangun: (a) skema `accounting` + update `master.chart_of_accounts`, (b) fitur **pembayaran faktur vendor** & pembaruan penuh `/purchasing/bills`, (c) integrasi *auto-journaling* pada modul Sprint 3 sesuai PRD `018`, (d) komponen detail jurnal yang muncul saat membuka **Detail** dokumen referensi (**hanya dapat dilihat oleh Finance dan Super Admin**), serta (e) **`VIEW` PostgreSQL** untuk Buku Besar, Neraca Saldo, dan Laporan Keuangan beserta dokumentasi cara membaca/query-nya.
- **Standar Database & Go:**
  - Hybrid ID (`master.* = INT`, transaksi = `UUID`, audit = `BIGINT GENERATED ALWAYS AS IDENTITY`).
  - Presisi uang `NUMERIC(18,4)` di SQL dan `shopspring/decimal` di Go.
  - Atomisitas **`DBTX`**: transaksi operasional dan penulisan jurnal wajib berada dalam 1 transaksi DB yang sama; jika `account_mappings` tidak ditemukan atau jurnal tidak seimbang (`SUM(debit) != SUM(credit)`), lakukan **rollback**.
  - Immutability jurnal: jurnal yang sudah `POSTED` **tidak boleh** di-`UPDATE` nominalnya atau di-`DELETE`; koreksi/void menggunakan jurnal **`REVERSAL`** (jurnal asli tetap `status = 'POSTED'` dengan `is_reversed = TRUE` agar `VIEW` saldo akurat) lengkap dengan guardrail *idempotency* & anti *double-reversal*.
  - Penjaga periode: validasi `posting_date` berada pada `accounting_periods` berstatus `OPEN`.
  - Pastikan query resolusi `account_mappings` memeriksa `master.chart_of_accounts.is_posting = TRUE` dan `is_active = TRUE`, dengan bobot `company_id` tertinggi untuk konsep *override*.
- **RBAC Ketat (Backend & Frontend):**
  - Endpoint pembacaan jurnal berdasarkan referensi dokumen wajib menolak role selain **Finance** dan **Super Admin** dengan HTTP `403`.
  - Di UI, bagian/tab/panel jurnal pada halaman Detail hanya dirender untuk **Finance** dan **Super Admin** (jangan sekadar disembunyikan via CSS).
- **Zero Regression:** Jangan merusak alur existing untuk item `PRODUCT`, `INGREDIENT`, maupun `DEVICE` di Inventory, Triage, Purchasing, Delivery, dan Waste.

---

### 4. Rencana Eksekusi Berbasis Checkpoint

#### Checkpoint 0 — Audit Repositori, Branch & Persiapan Tracking
- Baca `AGENTS.md`, `DESIGN.md`, `CONTEXT.md`, dan PRD `018`.
- Cek `git status`, `git branch -a`, `git remote -v`, `gh auth status`.
- Buat branch `feat/sprint-3-accounting-write-path`.
- Audit repo aktual:
  - Nomor & format migrasi database terakhir.
  - Struktur aktual `master.chart_of_accounts`, `master.payment_methods`, `master.payment_gateways`, `master.banks`, `master.tax_rates`, `master.companies`, `master.outlets`, `master.vendors`, `master.devices`.
  - Nama role & middleware RBAC aktual untuk **Finance** dan **Super Admin**.
  - Handler/service/halaman existing untuk: `purchasing/bills`, `purchasing/debit-notes`, `purchasing/receipts` (GRN), `purchasing/orders` (PO), `delivery` (alokasi ongkir & shipment), `inventory` (item transit / transfer), `waste` (pemusnahan stok & limbah), dan *document lineage* / alur dokumen.
- Buat Tracking Issue di GitHub (jika `gh` aktif).
- Update `CONTEXT.md` dengan hasil audit & checklist Checkpoint 0–6.
- Commit: `docs(context): audit awal repositori dan rencana checkpoint PRD-018`, lalu push.

#### Checkpoint 1 — Migrasi Database, Seed Awal & DB `VIEW`s
- Buat migrasi database baru (ikuti urutan & pola up/down repo):
  - `ALTER TABLE master.chart_of_accounts` (`normal_balance`, `account_subtype`, `is_system_account`) + backfill `normal_balance` + constraint.
  - Buat skema `accounting` sesuai PRD `018`: `fiscal_years`, `accounting_periods`, `account_mappings`, `journal_entries`, `journal_entry_lines`, `accounting_audit_logs` beserta seluruh composite FK, `CHECK`, unique index idempotency & anti double-reversal, dan indeks performa.
  - Seed awal (idempoten) untuk `master.chart_of_accounts` (bila belum lengkap), `fiscal_years`, `accounting_periods`, serta default `accounting.account_mappings` yang selaras dengan seluruh event di PRD `018`.
  - Buat PostgreSQL **`VIEW`s** sesuai PRD `018` untuk: **Buku Besar (`v_general_ledger`)**, **Neraca Saldo (`v_trial_balance`)**, dan **Laporan Keuangan** (Laba Rugi & Neraca). Pastikan `running_balance` dan filter `status = 'POSTED'` konsisten dengan mekanisme reversal (`is_reversed = TRUE`).
- Terapkan migrasi pada database lokal dan uji idempotensi (serta uji rollback/up bila standar repo memintanya).
- Update `CONTEXT.md` (catat nomor migrasi, nama tabel/view, dan akun/mapping hasil seed).
- Commit: `feat(db,accounting): migrasi skema accounting, update COA, seed mapping, dan database views`, lalu push & update tracking GitHub.
- Jika `gh` aktif dan belum ada Draft PR, buka **Draft PR** sekarang agar seluruh checkpoint berikutnya otomatis tercatat di PR.

#### Checkpoint 2 — Backend Core Module `accounting` (Write Engine & RBAC Read API)
- Bangun modul backend `accounting` (sesuai struktur arsitektur repo) berisi:
  - Repository & service untuk resolusi periode aktif (`OPEN`).
  - `resolveAccount` dengan query bobot prioritas *override* (`company_id` bobot tertinggi → dimensi spesifik → fallback global), menolak jika tidak ada mapping atau akun bukan `is_posting`.
  - `PostJournal(ctx, dbtx, input)` dan `ReverseJournal(ctx, dbtx, input)` yang atomik, tervalidasi `shopspring/decimal`, menulis header `DRAFT` → lines → update `POSTED` → `accounting_audit_logs`.
  - Endpoint `GET` untuk mengambil jurnal berdasarkan referensi dokumen (`source_document_type`, `source_document_id`) dan detail jurnal beserta rincian baris akun (`account_code`, `account_name`, `account_type`, `debit_amount`, `credit_amount`, dimensi terkait) — **terlindungi RBAC hanya untuk Finance dan Super Admin**.
  - Endpoint pendukung konfigurasi/baca sebatas yang diminta PRD `018` (jangan over-build modul UI akuntansi penuh).
- Tambahkan unit/integration test untuk: keseimbangan Debit/Kredit, `resolveAccount` override, `OPEN` vs `CLOSED` period guard, idempotency anti double-journaling, anti double-reversal, dan RBAC `403` untuk non-Finance/non-Super-Admin.
- Jalankan `go build ./... && go vet ./...` dan test modul `accounting`.
- Update `CONTEXT.md`.
- Commit: `feat(accounting): core service PostJournal, ReverseJournal, resolveAccount, dan API detail jurnal`, lalu push & update tracking GitHub.

#### Checkpoint 3 — Fitur Pembayaran Faktur Vendor (`/purchasing/bills`) & Pembaruan Supply Chain
- Implementasikan backend & migrasi (jika ada tabel/kolom pembayaran faktur vendor baru di PRD `018`):
  - Pencatatan pembayaran faktur vendor (mendukung pelunasan bertahap / penuh sesuai PRD `018`, pemilihan metode pembayaran, gateway/bank bila relevan, tanggal bayar/posting, nomor referensi).
  - Perhitungan & transisi status pelunasan faktur vendor (belum dibayar / dibayar sebagian / lunas, sisa tagihan akurat, anti overpayment).
  - Void/pembatalan pembayaran yang atomik memicu `ReverseJournal`.
  - Sambungkan relasi pembayaran vendor dan tautan referensi jurnal ke alur **Supply Chain / Document Lineage** sesuai PRD `018`.
- Hubungkan `PostJournal` ke pembuatan/pengesahan faktur vendor dan pencatatan pembayaran faktur vendor di dalam `DBTX` yang sama.
- Tambahkan integration test untuk siklus Bill → Partial Payment → Full Payment → Overpayment rejected → Void/Reversal.
- Update `CONTEXT.md`.
- Commit: `feat(purchasing,accounting): fitur pembayaran faktur vendor, status pelunasan, dan update lineage`, lalu push & update tracking GitHub.

#### Checkpoint 4 — Integrasi Auto-Journaling ke Seluruh Modul Sprint 3
Sambungkan pemanggilan `PostJournal` (dan `ReverseJournal` pada jalur void/batal bila berlaku) di dalam `DBTX` yang sama sesuai matriks event pada PRD `018` untuk:
1. **GRN / Goods Receipts** (`PRODUCT`, `INGREDIENT`, dan `DEVICE` sesuai mapping).
2. **Purchase Order (PO)** *(hanya jika PRD `018` menetapkan ada event akuntansi/DP/komitmen; jika tidak, dokumentasikan tegas bahwa PO tidak menerbitkan jurnal finansial dan jangan mengarang jurnal).*
3. **Nota Debit / Retur Pembelian** (`Debit Notes`).
4. **Alokasi Ongkir / Landed Cost** (`delivery`).
5. **Pemusnahan Stok & Waste** (`write-off` / `waste`).
6. **Item Transit / Transfer Antar-Cabang** (`inventory` — ikuti perlakuan exact di PRD `018`).
- Pastikan seluruh panggilan mematuhi `source_module`, `source_document_type`, `source_document_id`, `source_document_number`, `event_type`, dan `outlet_id` per baris.
- Perbarui integration test seluruh modul terkait untuk memverifikasi keberadaan jurnal, keseimbangan Debit=Kredit, dan akurasi akun hasil mapping.
- Jalankan:
  ```bash
  cd backend && go build ./... && go vet ./... && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/...
  ```

(sesuaikan DATABASE_URL jika berbeda di AGENTS.md / .env lokal).

Update CONTEXT.md.

Commit: feat(purchasing,delivery,inventory,waste): integrasi auto-journaling atomik lintas modul Sprint 3, lalu push & update tracking GitHub.

Checkpoint 5 — Frontend /purchasing/bills, Panel Detail Jurnal (RBAC) & Update Supply Chain
Perbarui penuh halaman /purchasing/bills sesuai PRD 018 & DESIGN.md:

Status pelunasan, sisa tagihan, riwayat pembayaran, form pencatatan pembayaran vendor, serta aksi void pembayaran (pakai ConfirmActionModal dan Global Toast 2500ms).

Terapkan AJAX Search Select Option (DebouncedMasterSelect / DebouncedDocumentSelect dengan tampilan closed state 1 baris rapi dan grid anti-blowout) untuk pilihan data master bervolume besar (Vendor, Cabang, dokumen referensi, dll.).

Bangun komponen reusable Detail Jurnal (mis. panel/tab/bagian "Jurnal Akuntansi Terkait"):

Menampilkan header jurnal (nomor jurnal, tanggal transaksi/posting, tipe entri, status & penanda dibalik bila ada, total Debit & Kredit) serta tabel baris akun (Kode Akun, Nama Akun, Cabang, Debit, Kredit, Catatan) dalam Bahasa Indonesia baku tanpa UUID/JSON/underscore mentah.

Pasang komponen ini pada tampilan Detail setiap dokumen referensi Sprint 3 yang relevan: Faktur Vendor, Pembayaran Vendor, Nota Debit/Retur, GRN, PO (bila ada event jurnal di PRD 018), Alokasi Ongkir/Shipment, Pemusnahan Stok/Waste, dan Item Transit.

RBAC UI ketat: hanya tampilkan & fetch endpoint jurnal bila user memiliki role Finance atau Super Admin.

Perbarui tampilan Supply Chain / Alur Dokumen (Lineage) sesuai PRD 018.

Jalankan verifikasi frontend:

Bash
cd frontend && npx tsc -b && npm run -s build
Update CONTEXT.md.

Commit: feat(ui,purchasing,accounting): update halaman bills, pembayaran vendor, dan panel detail jurnal RBAC, lalu push & update tracking GitHub.

Checkpoint 6 — Dokumentasi DB VIEWs, Docker Rebuild, Playwright E2E & Penutupan
Buat/lengkapi dokumentasi penggunaan dan pembacaan database VIEWs (v_general_ledger, v_trial_balance, serta view Laporan Keuangan) sesuai lokasi docs di repo/PRD 018, lengkap dengan:

Contoh query SQL siap pakai per PT, per cabang, dan per periode.

Penjelasan aturan normal_balance dan mekanisme is_reversed = TRUE.

Peringatan teknis tentang penghitungan opening_balance sebelum start_date saat memfilter rentang tanggal di Buku Besar.

Rebuild container dan pastikan sehat:

Bash
docker compose up -d --build backend frontend
Jalankan regresi penuh backend + frontend + Playwright E2E:

Perbarui/tambah E2E test untuk: pembayaran faktur vendor di /purchasing/bills, tampilan detail jurnal untuk user Finance / Super Admin, penolakan/penyembunyian detail jurnal untuk user non-Finance (selain Super Admin), dan regresi Sprint 3 (purchasing, inventory, delivery, waste).

Jalankan seluruh suite E2E relevan (e2e/purchasing-module.spec.ts, e2e/inventory-module.spec.ts, e2e/delivery-and-lineage.spec.ts, plus spec baru jika dibuat).

Pastikan tidak ada sisa file sampah, debug log, atau secret yang ter-commit.

Update final CONTEXT.md (status Sprint 3 final, daftar migrasi, tabel/view, endpoint, hasil tes, dan catatan kesiapan menuju Sprint 4).

Commit: docs(accounting): dokumentasi view laporan keuangan, E2E test, dan finalisasi CONTEXT Sprint 3, lalu push & perbarui checklist di Issue/Draft PR GitHub (biarkan PR berstatus siap review / jangan auto-merge).

5. Format Laporan Singkat Setelah Setiap Checkpoint
Setelah menyelesaikan tiap checkpoint, laporkan ringkas:

Checkpoint & commit hash + status push / link GitHub Issue atau Draft PR

Perubahan utama yang sudah dikerjakan (singkat per poin)

Hasil command verifikasi (pass/fail)

Status pembaruan CONTEXT.md dan checkpoint berikutnya


Catatan kecil: kalau Anda sudah punya nama branch tertentu atau repo GitHub yang memakai alur **Issue number spesifik**, cukup tambahkan baris `Tautkan ke Issue #<nomor>` di bagian **Aturan Git** sebelum menjalankan prompt ini.