### INSTRUKSI TAMBAHAN (UI/UX OVERRIDE UNTUK MODUL CATALOG SPRINT 1.3)

Lanjutkan pekerjaan di branch `feat/sprint-1.3-master-catalog` dengan menerapkan **arsitektur UI/UX khusus Modul Catalog** berikut agar berbeda dari halaman Master Data standar (`Bank`, `Unit`, `Country`, dll.). Pertahankan seluruh migrasi database (`master` & `logs`) dan REST API backend yang sudah dibuat, lalu sesuaikan implementasi Frontend-nya:

#### 1. Bersihkan Sidebar (`frontend/src/routes/generatedNav.ts`)
- **Jangan tampilkan tabel anak dan tabel log di sidebar.** Pastikan hanya **Entitas Induk Catalog** yang muncul di grup navigasi **Catalog**:
  - `Products` (dengan filter/tab `Retail Goods` & `Ingredients / Bahan Baku`)
  - `Treatments`
  - `Administration Fees`
  - `Packages (Bundles)`
  - `Memberships`
- Tabel anak (`catalog_prices`, `service_materials`/`treatment_materials`, `bundle_benefits`, `bundle_benefit_items`, `membership_benefits`, `membership_benefit_items`) dan tabel `logs.*` tetap memakai **API client & TypeScript types** hasil generator, namun dikelola *inline* di dalam halaman workspace induknya (routes-nya tetap boleh ada jika diperlukan untuk deep-link, tetapi tidak perlu memenuhi menu sidebar).

#### 2. Tingkatkan Catalog List Page (Halaman Daftar)
Pada halaman list entitas induk Catalog, tambahkan elemen visual khusus katalog:
- **Quick Filter Tabs / Pills:**
  - Di `Products`: tab filter cepat `Semua`, `Produk Jual (Goods)`, `Bahan Baku (Ingredients)`, dan toggle filter `Pre-Order Only`.
- **Contextual Row Badges:**
  - Tampilkan badge **`PO • {preorder_lead_time_days} Hari`** jika `is_preorder = true`.
  - Di `Treatments`: tampilkan badge versi formularium **`BOM v{bom_version}`** dan durasi **`{duration_minutes} mnt`**.
  - Kolom harga menampilkan **Regular Price** utama dan sub-teks kecil **`Floor: Rp ...`** (`bottom_price`) + indikator jumlah cabang yang memiliki *override* harga.

#### 3. Gunakan Full-Page Tabbed Workspace (Bukan Pop-up Modal)
Untuk **Create** dan **Edit** pada `Products`, `Treatments`, `Packages`, dan `Memberships`, buat halaman editor penuh (misal `/master/<entity>/new` dan `/master/<entity>/:id`) dengan struktur **4 Tab**:

1. **Tab 1 — General & Rules:**
   - Identitas dasar (SKU/Code, Nama, Kategori, Brand, Satuan/UOM, Status Aktif).
   - **Khusus Product:** Toggle `Bisa Pre-Order (is_preorder)` yang secara kondisional memunculkan input wajib `Estimasi Durasi Pre-Order (hari)`.
   - **Khusus Treatment:** Input wajib `Durasi Tindakan (menit)` dan `Masa Berlaku Default (bulan, default: 12)`.
   - **Khusus Package:** Input `Masa Berlaku Default (bulan, default: 12)`.
   - **Khusus Membership:** Input `Total Durasi (bulan)`, `Panjang Siklus (bulan)`, `Rollover Sisa Kuota`, dan `Grace Period (hari)`.

2. **Tab 2 — Pricing & Floor Price Matrix:**
   - Tabel matriks harga multi-cabang (`master.catalog_prices`):
     - Baris pertama dikunci sebagai **Harga Nasional (`Global / Default`, `outlet_id = null`)**.
     - Tombol **`+ Tambah Override Cabang`** untuk menambah baris harga khusus cabang tertentu (`outlet_id`).
   - Kolom input: `Cabang`, `Mata Uang`, `Pajak`, `Regular Price`, `Bottom Price (Floor)`, `Berlaku Mulai`, dan input `Alasan Perubahan (change_reason)` saat mengubah harga existing.
   - **Validasi UI Ketat:** Blokir submit dan tampilkan pesan error inline jika `bottom_price > regular_price`.

3. **Tab 3 — Formula / Benefit Builder (Dinamis Sesuai Entitas):**
   - **Untuk Treatments (`Service BOM`):**
     - Tabel *inline editable* bahan baku (`service_materials`): pilih `Ingredient / Product`, `Takaran Standar`, `Satuan`, toggle `Wajib (is_mandatory)`, toggle `Tagih Ekstra jika Lebih (is_billable_extra)`, dan input `Alasan Perubahan BOM` saat menyimpan perubahan agar tercatat rapi di `logs`.
   - **Untuk Packages (`3-Level Shared Quota Pool Builder`):**
     - **Level 1 (Benefit Card):** Tombol `+ Tambah Benefit Group` untuk membuat wadah kuota (Nama Benefit, `Kuota Gabungan`, `Satuan Kuota`, `Alokasi Harga per Kuota`).
     - **Level 2 (Choice Items di dalam setiap Benefit Card — Logika `OR`):** Tombol `+ Tambah Pilihan Treatment / Produk` di dalam kartu benefit tersebut, lengkap dengan input `Bobot Kuota (default: 1)` dan `Override Alokasi Harga` (opsional).
     - **Allocation Summary Bar:** Panel ringkasan di bawah builder yang menghitung otomatis `Total Nilai Alokasi Benefit` vs `Regular Price Paket` sehingga admin bisa memastikan alokasi omzet seimbang.
   - **Untuk Memberships (`Cycle Benefit Builder + Simulator`):**
     - Struktur *Nested Card Builder* yang sama dengan Package, ditambah dropdown pilihan **`Berlaku Pada Siklus`** (`Semua Bulan / Rutin Tiap Siklus` = `null`, atau `Bulan ke-1` s/d `Bulan ke-N`).
     - **Live Cycle Preview Panel:** Sisi kanan/bawah form menampilkan simulasi otomatis rincian kuota yang diterima pasien pada **Bulan 1, Bulan 2, ..., Bulan N** berdasarkan konfigurasi benefit di atas.

4. **Tab 4 — Audit History (`logs.*`):**
   - Tampilkan **Diff Timeline** kronologis (read-only) yang mengambil data dari `logs.catalog_price_histories` dan `logs.service_material_histories` (atau tabel histori formularium yang sesuai):
     - Format per item timeline: Timestamp, Nama User pengubah, Badge aksi (`CREATE` / `UPDATE` / `ADD` / `REMOVE`), perbandingan nilai lama $\rightarrow$ baru (`Regular Price`, `Bottom Price`, `BOM vX`, atau takaran bahan), serta `change_reason`.

#### 4. Standar Kualitas & Git Checkpoint Tambahan
- Gunakan komponen UI, token styling Tailwind, ikon `lucide-react`, dan pola *permission guard* yang sudah ada di repo agar tampilan konsisten dan bersih.
- Pastikan `npm run lint` dan `npm run build` di `frontend/` (serta `go build ./...` di `backend/`) berjalan tanpa error.
- Setelah seluruh UI/UX Catalog selesai dan lolos build, lakukan commit dan push ke branch aktif:
  ```bash
  git add .
  git commit -m "feat(ui): implement specialized catalog tabbed workspaces and nested builders"
  git push origin feat/sprint-1.3-master-catalog
  ```
- Sertakan detail komponen UI/UX Catalog yang dibangun ini ke dalam laporan `docs/prd/003_prd_rancangan_final_ddl_katalog_terpadu_master_logs.md`.