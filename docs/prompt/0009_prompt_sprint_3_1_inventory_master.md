Kerjakan implementasi **Sprint 3.1 SAJA** (jangan kerjakan Sprint 3.2 terlebih dahulu) berdasarkan PRD di:
`docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md`

### ATURAN WAJIB SEBELUM & SELAMA EKSEKUSI
1. **Baca Konteks Inti Terlebih Dahulu:**
   - Baca `./CONTEXT.md`, `./MEMORY.md`, `./DESIGN.md` (atau panduan desain UI proyek), dan `docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md`.
   - Ikuti seluruh konvensi arsitektur di `MEMORY.md`: Hybrid ID (`master.outlets.id` & `master.units.id` = `INT`, core = `UUID`, audit = `BIGINT IDENTITY`), referensi user ke `iam.users(id)`, aritmatika `NUMERIC(18,4)` / `shopspring/decimal`, FEFO di Go Service Layer (tanpa Stored Procedure), dan audit trail atomik dalam transaksi `DBTX` yang sama.
2. **Checkpoint Bertahap (WAJIB SETIAP SELESAI 1 FASE):**
   - Jangan menunggu seluruh sprint selesai untuk menyimpan progres. Setiap kali **1 Fase** di bawah ini selesai dan lulus verifikasi:
     a. Centang (`[x]`) sub-tugas terkait di `docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md`.
     b. Perbarui `./CONTEXT.md` (jaga tetap **<= 80 baris**) dengan status fase selesai dan langkah persis berikutnya.
     c. Lakukan `git add` & `git commit` bertahap yang bersih.

---

### URUTAN EKSEKUSI SPRINT 3.1 (KERJAKAN BERURUTAN)

#### FASE 1: Database Migration (Schema `inventory`, Update `master` & `logs`, RBAC Permissions)
1. Buat dan jalankan file migrasi SQL yang idempoten untuk:
   - Membuat skema `inventory` beserta seluruh 19 tabelnya (pastikan `inventory.item_batches` dibuat paling awal sebelum tabel yang me-referensi `batch_id`, dan sesuaikan FK `master.couriers(id)` dengan tipe kolom `id` aktual di `master.couriers`).
   - Menambahkan kolom `is_sellable BOOLEAN NOT NULL DEFAULT true` pada `master.products` (terpisah dari `is_active`).
   - Memperluas `master.treatment_ingredients` agar mendukung `item_type` (`'INGREDIENT'` | `'PRODUCT'`) dengan `ingredient_id` nullable dan `product_id UUID REFERENCES master.products(id)` beserta partial unique indexes.
   - Membuat tabel audit trail `logs.product_recipe_histories` untuk mencatat perubahan versi formula resep produk.
   - Menambahkan seed RBAC permissions untuk modul `inventory` (mis. `inventory.stocks.view`, `inventory.stocks.manage`, `inventory.batches.view`, `inventory.batches.manage`, `inventory.movements.view`, `inventory.movements.create`, `inventory.recipes.manage`) dan mengaitkannya ke role `SUPER_ADMIN` / `HO_MANAGER`.
2. Verifikasi skema di PostgreSQL (`\dt inventory.*`, `\d master.products`, `\d master.treatment_ingredients`) dan pastikan tidak ada error migrasi.
3. **[CHECKPOINT FASE 1]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 2: Backend Implementation (Go + Echo) — Khusus Ruang Lingkup Sprint 3.1
1. **Penyempurnaan Modul `master`:**
   - Tambahkan dukungan field `is_sellable` pada DTO, repository, service, dan handler `master.products` (termasuk filter daftar produk berdasarkan `is_sellable` dan tipe `RECIPE`/`RECIPES`).
   - Implementasikan endpoint & service **Prescription / Recipes (BOM)** pada `master.products` (khusus produk bertipe `RECIPE` / `RECIPES` dengan flag racikan aktif): CRUD formula & item bahan (`master.ingredients`), auto-increment versi resep, serta pencatatan atomik ke `logs.product_recipe_histories` + endpoint riwayat auditnya.
   - Perbarui endpoint & service **Formulations (BOM)** pada `master.treatments` (`master.treatment_ingredients`) agar menerima `item_type = 'INGREDIENT'` maupun `item_type = 'PRODUCT'` (produk/racikan yang dijual) dan mencatatnya di audit log treatment.
2. **Modul Baru `inventory` (Sprint 3.1 Core):**
   - **Stocks & Opening Balance:** Endpoint daftar saldo stok per outlet & rak (`product_stocks` — mendukung `PRODUCT` dan `INGREDIENT`), filter *Low Stock* (`available_quantity <= reorder_point`), update `reorder_point`, dan endpoint **Input Saldo Awal (*Opening Balance*)** yang atomik (membuat/update `item_batches`, `batch_stocks`, `product_stocks`, `valuation_layers`, `stock_movements`, dan `inventory.inventory_audit_logs` dalam 1 transaksi `DBTX`).
   - **Batches & Near-Expiry + FEFO Engine:** Endpoint daftar batch per outlet, radar kedaluwarsa (`expired`, `<= 30 hari`, `<= 60 hari`, `<= 90 hari`), toggle status aktif/karantina batch (`is_active`), serta helper reusable **FEFO Stock Deduction Engine** di service layer (memotong `batch_stocks` berdasarkan `expiry_date ASC` dan menolak batch yang sudah kedaluwarsa/nonaktif).
   - **Stock Movements (Kartu Stok & Mutasi Manual):** Endpoint riwayat kartu stok & detail mutasi (`stock_movements` + `stock_movement_details`), serta endpoint **Mutasi Stok Manual** (`ADJUSTMENT` / `WASTE` / `RETURN_IN`) dengan `X-Idempotency-Key`, pemotongan FEFO otomatis saat mutasi keluar, dan pencatatan ke `inventory.inventory_audit_logs`.
3. Terapkan middleware JWT + RBAC Multi-Outlet isolation di semua route baru.
4. Jalankan `go build ./...` dan `go test ./...` sampai seluruh unit/integration test lulus 100%.
5. **[CHECKPOINT FASE 2]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 3: Seeder Data Inventory & Pembuatan Akun + Role Khusus Inventory
1. Buat skrip/command seeder yang idempoten (bisa dijalankan ulang tanpa duplikasi) untuk:
   - Membuat **Role khusus Inventory** (misalnya `INVENTORY_MANAGER` / `INVENTORY_STAFF`) dengan hak akses penuh ke fitur `inventory` dan akses baca katalog `master` (`products`, `ingredients`, `treatments`, `outlets`, `units`, `vendors`).
   - Membuat **Akun User khusus Inventory** di `iam.users` (beserta relasi `hr.employees` / `hr.employee_outlets` jika diwajibkan oleh sistem auth proyek) dan catat kredensial loginnya untuk keperluan testing & dokumentasi.
   - Mengisi data awal realistis pada `master` & `inventory` lintas cabang:
     - Minimal 2–3 produk bertipe `RECIPE` (`is_sellable = true`) lengkap dengan formula resep (`inventory.recipes` & `recipe_items`) dan minimal 1 riwayat perubahan versi resep di `logs.product_recipe_histories`.
     - Minimal 2 treatment di `master.treatments` yang BOM-nya menggunakan kombinasi `INGREDIENT` dan `PRODUCT` (`is_sellable = true`).
     - Saldo awal stok (`Opening Balance`) untuk minimal 10 item (`PRODUCT` & `INGREDIENT`) dengan variasi batch: batch normal, batch *near-expiry* (< 30 hari & < 60 hari), item *low stock* (`available_quantity <= reorder_point`), serta beberapa riwayat mutasi di kartu stok.
2. Jalankan seeder tersebut dan verifikasi datanya masuk dengan bersih ke database.
3. **[CHECKPOINT FASE 3]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 4: Frontend Implementation (React + TypeScript) — Sprint 3.1 UI
1. Pastikan seluruh komponen mengikuti `DESIGN.md` (palet warna, tipografi, dark/light mode tokens, layout kompak & responsif, serta format audit log human-readable Bahasa Indonesia tanpa UUID/JSON mentah).
2. **Update Halaman Master Catalog:**
   - `/master/products` & `/master/products/new` & `/master/products/:id`:
     - Tambahkan toggle/status **`is_sellable` (Dapat Dijual ke Customer)** terpisah dari status aktif (`is_active`), serta filter cepat **"Produk Racikan (`RECIPE`)"** di daftar produk.
     - Tambahkan tab **`Prescription / Recipes (BOM)`** yang otomatis muncul saat tipe produk adalah `RECIPE`/`RECIPES` dan atribut racikan aktif, lengkap dengan form komposisi bahan baku (`wastage_percent`), indikator versi resep, dan **panel Audit Trail perubahan resep** (menyerupai tab BOM & audit trail pada halaman Treatments).
     - Pastikan **TIDAK** menambahkan menu Recipes terpisah di sidebar Inventory.
   - `/master/treatments/new` & `/master/treatments/:id`:
     - Perbarui tab **`Formulations (BOM)`** agar pengguna dapat memilih tipe item (**Bahan Baku (`INGREDIENT`)** atau **Produk / Racikan (`PRODUCT`)**), menampilkan badge pembeda yang jelas, dan mencatat audit perubahannya.
3. **Halaman Baru Modul Inventory (Sprint 3.1):**
   - `/inventory/stocks`: **Saldo Stok & Command Center** (KPI cards total SKU, stok menipis, nilai stok; filter outlet, tipe item, lokasi rak, & status *Low Stock*; serta modal/drawer **Input Saldo Awal / Opening Balance** dan edit *Reorder Point*).
   - `/inventory/batches`: **Batch & Kedaluwarsa** (Filter radar *Expired*, *<= 30 Hari*, *<= 60 Hari*, *<= 90 Hari*, status karantina/aktif batch, dan detail sisa stok per batch).
   - `/inventory/movements`: **Kartu Stok & Mutasi** (Filter tanggal, outlet, jenis mutasi, item; modal detail rincian batch & HPP; serta form **Mutasi Stok Manual** masuk/keluar).
   - Daftarkan menu navigasi **Inventory** di sidebar sesuai hak akses RBAC.
4. Jalankan `npm run -s build` (dan linter/typecheck proyek) hingga bebas dari error TypeScript/Vite.
5. **[CHECKPOINT FASE 4]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 5: Integration, Playwright E2E Testing & Pengisian Data Uji Nyata
1. Jalankan backend & frontend server, lalu buat dan eksekusi suite **Playwright E2E Test** untuk Sprint 3.1 yang menguji alur nyata dari browser:
   - Login menggunakan **akun khusus Inventory** yang dibuat di Fase 3 dan pastikan menu Inventory & akses Master Catalog tampil sesuai hak aksesnya.
   - Buka `/master/products`, filter produk racikan, buat/ubah formula pada tab `Prescription / Recipes (BOM)`, dan verifikasi versi resep naik serta catatan muncul rapi di Audit Trail.
   - Buka `/master/treatments`, tambahkan item bertipe `PRODUCT` ke tab `Formulations (BOM)`, simpan, dan verifikasi tersimpan dengan benar.
   - Buka `/inventory/stocks`, input **Saldo Awal (Opening Balance)** baru melalui UI, dan verifikasi saldo bertambah.
   - Buka `/inventory/batches`, verifikasi filter *Near-Expiry* menampilkan batch mendekati kedaluwarsa dengan akurat.
   - Buka `/inventory/movements`, lakukan **Mutasi Stok Manual (Keluar)** melalui UI untuk item dengan 2 batch berbeda tanggal kedaluwarsa, dan verifikasi **FEFO** otomatis memotong batch dengan `expiry_date` terdekat terlebih dahulu serta tercatat di Kartu Stok.
2. Pastikan seluruh test Playwright E2E lulus (`PASS` 100%) dan data transaksi hasil uji tersebut tersimpan rapi di database sebagai data demo/operasional.
3. **[CHECKPOINT FASE 5]** Update checklist PRD, update `./CONTEXT.md`, dan `git commit`.

#### FASE 6: Dokumentasi Lengkap & Penutupan Sprint 3.1
1. Buat dokumentasi teknis & operasional Sprint 3.1 di `docs/modules/INVENTORY_SPRINT_3_1.md` yang mencakup:
   - Ringkasan arsitektur skema `inventory` (19 tabel) dan integrasinya dengan `master.products` (`is_sellable`, Recipes BOM) & `master.treatments` (BOM Product).
   - Daftar lengkap endpoint API Sprint 3.1 beserta contoh payload & respons.
   - Daftar kredensial **Akun & Role Khusus Inventory** hasil seeder beserta matriks hak akses RBAC-nya.
   - Panduan alur penggunaan UI & hasil verifikasi Playwright E2E.
2. Perbarui `./MEMORY.md` jika ada aturan atau temuan teknis baru selama Sprint 3.1.
3. Pastikan seluruh item Sprint 3.1 di `docs/prd/010_prd_sprint_3_1_modul_inventory_penyempurnaan_master_catalog_bom.md` sudah tercentang `[x]`, perbarui `./CONTEXT.md` (maks. 80 baris) dengan status **Sprint 3.1 SELESAI ✅** dan target berikutnya **Sprint 3.2**, lalu lakukan `git commit` final.