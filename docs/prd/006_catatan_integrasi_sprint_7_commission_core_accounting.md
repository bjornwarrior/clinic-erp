# Spesifikasi Integrasi Lanjutan Sprint 7: Commission & Core Accounting

| Metadata Dokumen | Detail |
| :--- | :--- |
| **Kode Dokumen** | `PRD-007` (Addendum untuk `PRD-005 v2.1`) |
| **Fase Target** | **Sprint 7** (Dynamic Commission & Core Accounting) |
| **Modul Terhubung** | `hr`, `attendance`, `payroll`, `taxation` $\leftrightarrow$ `commission`, `accounting` |
| **Tujuan Utama** | Menyambungkan mesin komisi & buku besar akuntansi ke fondasi SDM/Payroll/Pajak tanpa merombak skema database |

---

## 1. Arsitektur Jembatan Integrasi (Sprint 2 $\leftrightarrow$ Sprint 7)

Bagian ini mendefinisikan titik sambung (*integration touchpoints*), pengaktifan *foreign key* yang ditunda pada migrasi `20261204220000`, serta aturan bisnis kritis yang wajib diterapkan ketika pengembangan memasuki **Sprint 7 (Dynamic Commission & Core Accounting)** agar tidak terjadi perombakan ulang pada skema `hr`, `attendance`, `payroll`, dan `taxation`.

```mermaid
flowchart LR
    classDef s2 fill:#fef3c7,stroke:#d97706,stroke-width:1.5px,color:#78350f;
    classDef s7 fill:#dbeafe,stroke:#2563eb,stroke-width:1.5px,color:#1e3a8a;

    subgraph S2["FONDASI SPRINT 2 (SUDAH AKTIF)"]
        HR["schema: hr<br/>• commission_eligibility_rules<br/>• disciplinary_actions (SP1-SP3)<br/>• employee_terminations"]:::s2
        ATT["schema: attendance<br/>• work_schedules (outlet_id riil)<br/>• monthly_attendance_summaries"]:::s2
        PAY["schema: payroll<br/>• payroll_runs (journal_entry_id)<br/>• payroll_items (commission_run_id)<br/>• payroll_component_lines"]:::s2
        TAX["schema: taxation<br/>• withholding_tax_transactions<br/>• tax_return_submissions"]:::s2
    end

    subgraph S7["PENGEMBANGAN SPRINT 7"]
        COM["schema: commission<br/>• commission_runs<br/>• commission_results"]:::s7
        ACC["schema: accounting<br/>• journal_entries<br/>• journal_lines (per Cost Center)"]:::s7
    end

    HR -->|1. Validasi Masa Kerja, SP & Kelayakan| COM
    ATT -->|2. Outlet Pelaksana Tindakan| COM
    COM -->|3. Inject commission_amount & Run ID| PAY
    PAY -->|4. Auto-Jurnal Beban Gaji, BPJS & Utang PPh 21| ACC
    TAX -->|5. Rekonsiliasi Utang Pajak & BPN| ACC
```

---

## 2. Rincian Titik Pengembangan Lanjutan di Sprint 7

| Modul / Skema Terkait | Area Pengembangan di Sprint 7 | Spesifikasi Teknis & Perilaku Sistem |
| :--- | :--- | :--- |
| **`hr` $\rightarrow$ `commission`** | **Engine Validasi Kelayakan Komisi** | Sebelum `commission.commission_runs` menghitung nominal komisi per staf, sistem wajib membaca `hr.commission_eligibility_rules` untuk memeriksa masa kerja minimum (`joined_at`), pencapaian target minimum, serta status sanksi aktif pada `hr.disciplinary_actions` (misal penahanan komisi jika sedang dalam masa `SUSPENSION` atau `SP3` sesuai kebijakan klinik). |
| **`commission` $\rightarrow$ `payroll`** | **Injeksi Otomatis Komponen `COMMISSION`** | Saat `Payroll Run` dijalankan, mesin kalkulasi menarik data dari `commission.commission_runs` berstatus `APPROVED` yang belum diklaim (`is_posted_to_payroll = false`), mengisi `payroll.payroll_items.commission_run_id` & `commission_amount`, serta menulis baris baru pada `payroll.payroll_component_lines` (`source_type = 'COMMISSION_RUN'`). |
| **`payroll` $\rightarrow$ `accounting`** | **Auto-Posting Jurnal Majemuk Penggajian** | Ketika `payroll.payroll_runs` berubah status menjadi `APPROVED` (atau `PAID`), sistem otomatis membuat *Compound Journal Entry* pada `accounting.journal_entries` dan menyimpan ID-nya ke `payroll.payroll_runs.journal_entry_id`:<br>• **Debit:** Beban Gaji Pokok, Beban Tunjangan, Beban Lembur, Beban Komisi, & Beban BPJS Perusahaan (dipecah per `outlet_id` / *cost center*).<br>• **Kredit:** Utang Gaji (*Accrued Salaries*), Utang PPh 21, Utang BPJS (porsi karyawan + perusahaan), & Piutang Kasbon Karyawan (`payroll_advances`). |
| **`taxation` $\rightarrow$ `accounting`** | **Sinkronisasi Buku Besar Pajak & BPN** | Rekonsiliasi otomatis antara saldo `taxation.withholding_tax_transactions` (`PPh21` dari `PAYROLL_RUN`) dengan akun *Utang PPh 21* di COA, serta pembalikan saldo utang pajak saat nomor BPN dicatat pada `taxation.tax_payments`. |

---

## 3. Alur Penyelesaian Gaji, Komisi & Jurnal Akuntansi (Sprint 7)

```mermaid
sequenceDiagram
    autonumber
    participant HR as Schema: hr & attendance
    participant COM as Schema: commission
    participant PAY as Schema: payroll
    participant TAX as Schema: taxation
    participant ACC as Schema: accounting

    COM->>HR: Cek Eligibility Rules, SP Aktif & Outlet Praktik Riil
    HR-->>COM: Validasi Lolos & Cost Center Cabang Pelaksana
    COM->>COM: Finalisasi & Approve commission_runs (Periode N-1)

    PAY->>COM: Tarik Komisi APPROVED yang Belum Diklaim
    PAY->>PAY: Hitung Gross (Termasuk Komisi), PPh 21 TER & BPJS (Non-Komisi)
    PAY->>PAY: Approve Payroll Run (Periode N)

    PAY->>ACC: Auto-Post Compound Journal Entry (Per Outlet Cost Center)
    ACC-->>PAY: Kembalikan journal_entry_id
    PAY->>TAX: Generate Bukti Potong PPh 21 (withholding_tax_transactions)
    TAX->>ACC: Rekonsiliasi Utang PPh 21 & Pelunasan BPN
```

---

## 4. Aturan Bisnis & Edge Cases Kritis (Wajib Dijaga)

1. **Dukungan *Period Offset* (Komisi Bulan N-1 pada Gaji Bulan N):**
   * Perhitungan komisi tindakan klinik sering kali tutup buku setelah tanggal 1 bulan berikutnya. Mesin Payroll **tidak boleh** memaksa `commission_runs.period_code == payroll_periods.period_code`, melainkan menarik `commission_run` yang berstatus `APPROVED` dan belum pernah ditautkan ke `payroll_items` mana pun (menjamin *1-to-1 idempotency* per karyawan).
2. **Isolasi Basis Perhitungan PPh 21 vs BPJS:**
   * Komponen `COMMISSION` wajib dikonfigurasi dengan `is_taxable = true` dan `is_bpjs_subject = false` pada `payroll.payroll_components`. Komisi menambah Penghasilan Bruto untuk menentukan tarif efektif **PPh 21 (TER)**, namun tidak mengubah dasar upah pemotongan iuran BPJS Kesehatan maupun BPJS Ketenagakerjaan.
3. **Alokasi Beban Komisi Lintas Cabang (*Multi-Outlet Cost Center*):**
   * Jika dokter atau terapis menjalani *floating shift* di Cabang B (`attendance.work_schedules.outlet_id = Cabang B`), maka beban gaji pokok tetap dibebankan ke `home_outlet_id` (Cabang A), sedangkan **beban komisi tindakan** harus dialokasikan ke *cost center* Cabang B pada `accounting.journal_lines`.
4. **Penyelesaian Komisi Karyawan *Offboarding* (`RESIGNED` / `TERMINATED`):**
   * Karyawan yang sudah keluar (`hr.employee_terminations`) tetap berhak atas komisi dari tindakan yang dieksekusi sebelum `last_working_date`. Sistem wajib mendukung pembuatan *Off-Cycle Payroll Run* khusus untuk memproses pencairan komisi final sekaligus menerbitkan bukti potong PPh 21 masa terakhirnya.

---

## 5. Patch Migrasi Database Saat Masuk Sprint 7

Setelah tabel `accounting.journal_entries` dan `commission.commission_runs` selesai dibuat pada migrasi awal Sprint 7, jalankan skrip pengikatan *Foreign Key* dan penjaga idempotensi berikut:

```sql
-- =============================================================================
-- SPRINT 7 PATCH: BINDING PAYROLL TO COMMISSION & CORE ACCOUNTING
-- =============================================================================
BEGIN;

-- 1. Aktifkan Foreign Key dari Payroll ke Core Accounting
ALTER TABLE payroll.payroll_runs
    ADD CONSTRAINT fk_payroll_runs_journal_entry
    FOREIGN KEY (journal_entry_id) REFERENCES accounting.journal_entries(id);

-- 2. Aktifkan Foreign Key dari Payroll Items ke Commission Runs
ALTER TABLE payroll.payroll_items
    ADD CONSTRAINT fk_payroll_items_commission_run
    FOREIGN KEY (commission_run_id) REFERENCES commission.commission_runs(id);

-- 3. Guard Idempotensi: Cegah 1 commission_run ditarik 2x untuk karyawan yang sama
CREATE UNIQUE INDEX uk_payroll_items_commission_claim
    ON payroll.payroll_items(employee_id, commission_run_id)
    WHERE commission_run_id IS NOT NULL;

COMMIT;
```