Perbarui standar antarmuka pada **`DESIGN.md`** dan terapkan **AJAX Search Select Option (debounce 300 ms)** secara menyeluruh pada setiap pemilihan data master bervolume besar—termasuk **Perangkat (`master.devices`)**, **Vendor/Pemasok (`master.vendors`)**, **Kurir/Armada (`master.couriers`)**, dan **Cabang/Outlet (`master.outlets`)**—di seluruh **field form (Buat/Ubah)** maupun **grid filter daftar** pada fitur **Item Request (`IR`)**, **Meja Triage HO**, **Item Transit (`IT` / Transfer Antar-Cabang)**, **Mutasi Stok (`Movements`)**, **Purchasing (`PR`, `PO`, `GRN`, `Faktur`, `Nota Debit`, `Diskon`)**, dan **Delivery (`Shipments`)** di **Glory Clinic ERP**.

Patuhi seluruh standar proyek: **`DESIGN.md`**, Hybrid ID (`master.* = INT`, transaksi = `UUID`, audit = `BIGINT IDENTITY`), penamaan lengkap tanpa singkatan, atomisitas `DBTX`, TanStack Query, Global Toast Service (`2500ms`), `ConfirmActionModal`, serta UI Bahasa Indonesia baku (**0 underscore**, **0 UUID mentah**, **0 JSON mentah**). **Jangan ubah alur bisnis existing untuk item `PRODUCT` dan `INGREDIENT`.**

---

### Bagian 1: Pembaruan `DESIGN.md` — Standar AJAX Search Select Option
Tambahkan bagian standar resmi di **`DESIGN.md`** berjudul **"Pemilihan Data Master: AJAX Search Select Option vs Static Select"**:
1. **Klasifikasi Wajib Berdasarkan Volume Pertumbuhan Data:**
   - **High-Cardinality Master Data (Wajib AJAX Search Select Option di Form & Filter):**
     - `master.devices` (Perangkat / Alat Medis & Operasional — setiap unit ber-nomor seri adalah baris tersendiri)
     - `master.vendors` (Vendor / Pemasok)
     - `master.couriers` (Kurir / Armada Internal & Eksternal)
     - `master.outlets` (Cabang / Gudang Pusat)
     - `master.products` (Produk) & `master.ingredients` (Bahan Baku)
     - Modul mendatang: `customer_accounts` (Pasien) & `hr.employees` (Karyawan / Praktisi)
     - **Larangan:** Dilarang memuat seluruh baris tabel master tersebut ke elemen `<select>` HTML statis.
   - **Low-Cardinality Lookup / Enum Statis (Boleh `<select>` Biasa):**
     - Data referensi kecil dengan jumlah tetap (< 30 baris): `master.companies` (PT internal klinik), `master.units` (Satuan), `master.departments` (Departemen), `master.waste_types`, `master.waste_container_types`, serta enum status/metode alokasi/urgensi/jenis perangkat (`MEDICAL`, `POS`, `EDC`, `SCANNER`, `RFID`, `PRINTER`, `OTHER`).
2. **Standar Perilaku UX Komponen AJAX Search Select:**
   - **Debounce 300 ms** setelah pengguna berhenti mengetik.
   - **Initial Quick List:** Saat fokus/klik dengan kotak pencarian kosong (`search = ""`), otomatis memuat **15 data aktif teratas/terbaru** agar pengguna bisa langsung memilih tanpa menebak kata kunci.
   - **Tampilan Kartu Opsi Dua Baris & Badge:**
     - **Perangkat (`DEVICE`):** Baris 1 = `device_name` + badge jenis perangkat (`Alat Medis`, `Kasir`, dll.) + badge status (`Tersedia`, `Maintenance`, dll.); Baris 2 = kode monospace `DEV-YYYYMM-XXXX`, merek/model, `SN: <serial_number>`, serta cabang/ruangan saat ini.
     - **Vendor:** Nama pemasok + kode vendor + kota/kontak.
     - **Kurir:** Nama kurir + badge `Armada Internal` / `Kurir Eksternal` + nomor polisi & nama pengemudi (bila internal).
     - **Cabang:** Nama cabang + kode cabang + kota + badge `Gudang Pusat` (bila pusat).
   - **Hidrasi Label Edit/Prefill & Mode Filter:**
     - Pada **Form Field**: mendukung `required`, tombol hapus pilihan (`×`), dan hidrasi otomatis label item terpilih saat mode **Ubah / Edit** atau **Prefill URL** (meskipun ID terpilih berada di luar 15 baris awal).
     - Pada **Filter Daftar**: menampilkan placeholder `"Semua Perangkat"` / `"Semua Cabang"` / `"Semua Vendor"` / `"Semua Kurir"`, tombol hapus pilihan (`×`), dan ikut ter-reset saat tombol **Reset Filter** diklik.
   - **Aksesibilitas Keyboard:** Mendukung navigasi `ArrowUp`, `ArrowDown`, `Enter`, `Escape`, dan klik di luar area untuk menutup dropdown.

---

### Bagian 2: Audit Endpoint Backend Master & Buat Komponen Reusable Frontend
1. **Pastikan Endpoint Pencarian Master Mendukung Seluruh Parameter Filter (`backend/internal/modules/master/`):**
   - **`GET /api/v1/master/devices`:** Pastikan parameter query mendukung `search` (mencari `device_code`, `device_name`, `brand`, `model_name`, dan `serial_number`), `outlet_id`, `operational_status`, `device_type`, `is_active`, `unassigned_room` (opsional `true` untuk unit gudang `room_id IS NULL`), serta `limit` (default 15–20). Pastikan juga `GET /api/v1/master/devices/:id` tersedia untuk hidrasi single-item.
   - **`GET /api/v1/master/vendors`, `GET /api/v1/master/couriers`, `GET /api/v1/master/outlets`:** Pastikan ketiganya mendukung `search`, `is_active`, dan `limit` (untuk `outlets`, urutkan `is_central_warehouse DESC, name ASC` saat `search` kosong agar Gudang Pusat muncul teratas).
2. **Buat Komponen Reusable di `frontend/src/components/ui/DebouncedMasterSelect.tsx`:**
   - Bangun berbasis TanStack Query (`useQuery`, `staleTime: 15_000`) mengikuti pola `DebouncedDocumentSelect.tsx` & `ItemPicker.tsx`, dan ekspor 4 komponen spesifik:
     - **`DebouncedDeviceSelect`:** Mendukung prop filter dinamis (`outletId`, `operationalStatus`, `deviceType`, `isActive`, `unassignedRoom`), mode **Pilih Unit Fisik** (mengembalikan `device_id` & objek `DeviceRow` lengkap) maupun mode **Salin Spesifikasi Perangkat** (mengisi `reference_device_id`, `device_type`, `device_name`, `device_brand`, `device_model`), serta mengecualikan `excludeDeviceIds` agar unit yang sama tidak dipilih ganda dalam satu dokumen transfer/shipment.
     - **`DebouncedVendorSelect`:** Untuk form & filter vendor.
     - **`DebouncedCourierSelect`:** Untuk form & filter kurir (mengembalikan objek kurir lengkap pada `onSelectOption` agar auto-fill pengemudi/plat armada internal tetap berjalan).
     - **`DebouncedOutletSelect`:** Untuk form & filter cabang.

---

### Bagian 3: Terapkan `DebouncedDeviceSelect` di Seluruh Alur `DEVICE` (IR, Triage, IT, PR, PO, Shipment, Movements)
Ganti seluruh pemilihan perangkat yang masih memakai `<select>` statis atau dropdown non-AJAX menjadi **`DebouncedDeviceSelect`**:
1. **Item Request (`frontend/src/modules/inventory/ItemRequestsPage.tsx`):**
   - Pada baris item bertipe `DEVICE` (Buat & Ubah IR): ganti pemilih **Salin Spesifikasi Perangkat Eksisting** menjadi `DebouncedDeviceSelect` (mencari kode `DEV-...`, nama alat, merek/model, atau nomor seri via AJAX 300 ms).
2. **Meja Triage HO (`frontend/src/modules/inventory/ItemRequestTriagePage.tsx`):**
   - Pada jalur pemenuhan **Item Transit (`IT`)** (baik modal triage satuan maupun modal triage massal): gunakan pencarian unit fisik berbasis AJAX 300 ms (`GET /api/v1/inventory/item-requests/triage/device-units` atau `DebouncedDeviceSelect` dengan `outletId = sourceOutletId`, `operationalStatus = 'AVAILABLE'`) sehingga operator bisa mencari berdasarkan nomor seri / kode `DEV-...` / nama alat.
3. **Item Transit / Transfer Antar-Cabang (`frontend/src/modules/inventory/InventoryTransfersPage.tsx`):**
   - Pada modal **Buat Pengajuan Transfer** saat baris bertipe `DEVICE` dipilih: ganti pemilih unit fisik di cabang asal menjadi `DebouncedDeviceSelect` (`outletId = sourceOutletId`, `operationalStatus = 'AVAILABLE'`, `excludeDeviceIds = <unit yang sudah dipilih di baris lain>`), dengan kuantitas terkunci `1`.
4. **Purchasing — PR & PO (`PurchaseRequestsPage.tsx` & `PurchaseOrdersPage.tsx`):**
   - Pada form **Buat / Ubah PR** dan **Buat PO Langsung (`Direct PO`)** saat baris bertipe `DEVICE` ditambahkan: ganti pemilih **Spesifikasi Acuan / Salin Spesifikasi Perangkat** menjadi `DebouncedDeviceSelect` (mencari ke `GET /api/v1/master/devices` secara AJAX 300 ms).
5. **Delivery / Surat Jalan (`DeliveryShipmentsPage.tsx` & Backend `delivery`):**
   - **Perbaiki dukungan `DEVICE` pada `CreateShipmentModal` & `ShipmentDetailModal`:**
     - Pada mode **Input Manual** di `CreateShipmentModal`: tambahkan pemilih tipe item (**Barang Produk/Bahan** vs **Perangkat (`DEVICE`)**); saat **Perangkat** dipilih, tampilkan `DebouncedDeviceSelect` (`outletId = sourceOutletId`, `operationalStatus = 'AVAILABLE'`) untuk memilih unit fisik `master.devices` (`quantity_shipped = 1`, anti-duplikat).
     - Pastikan `device_id` ikut dikirim pada payload `POST /api/v1/delivery/shipments`, fallback `item_name` membaca `device_name`, dan badge jenis item menampilkan **`Perangkat`** (bukan jatuh ke `'Bahan Baku'`), lengkap dengan kode `DEV-...` dan nomor seri.
     - Pada backend `delivery` (`GetReferenceDetail` & `CreateShipment`): pastikan referensi `STOCK_TRANSFER` dan `PURCHASE_ORDER` bertipe `DEVICE` terbaca lengkap (`INTERNAL_TRANSFER` wajib `device_id` & qty `1`; `EXTERNAL_INBOUND` dari `PO` mengizinkan `device_id = NULL` sebelum GRN).
6. **Inventory Movements (`frontend/src/modules/inventory/InventoryMovementsPage.tsx`):**
   - Pastikan pemilih unit perangkat di modal **Catat Mutasi Manual** (saat `item_type === 'DEVICE'`) dan filter perangkat menggunakan `DebouncedDeviceSelect` (`outletId = activeOutletId`).

---

### Bagian 4: Terapkan `DebouncedVendorSelect`, `DebouncedCourierSelect`, & `DebouncedOutletSelect` di Seluruh Form & Filter
Ganti seluruh `<select>` statis untuk **Vendor**, **Kurir**, dan **Cabang** pada **Form Modal** maupun **Grid Filter** di:
1. **Purchasing (`/purchasing/*`):**
   - `PurchaseOrdersPage.tsx`: Form (Vendor & Cabang Tujuan) + Filter (Vendor & Cabang).
   - `GoodsReceiptsPage.tsx`: Form (Kurir & Cabang Tujuan) + Filter (Kurir & Cabang).
   - `PurchaseRequestsPage.tsx`, `VendorBillsPage.tsx`, `DebitNotesPage.tsx`, `VendorDiscountsPage.tsx`: Form & Filter (Vendor dan/atau Cabang).
2. **Inventory (`/inventory/*`):**
   - `ItemRequestTriagePage.tsx`: Pemilih **Cabang Sumber Acuan** di header Triage + Filter **Cabang Peminta**.
   - `ItemRequestsPage.tsx`: Form Buat/Ubah IR (Cabang Peminta) + Filter Cabang.
   - `InventoryTransfersPage.tsx`: Form Buat Transfer (Cabang Asal & Tujuan) + Modal Proses Pengiriman Surat Jalan (Kurir, dengan mempertahankan auto-fill armada internal) + Filter Cabang.
3. **Delivery (`/logistics/shipments` / `/delivery/shipments`):**
   - `DeliveryShipmentsPage.tsx`: Form `CreateShipmentModal` (Kurir dengan auto-fill armada internal, Vendor Asal manual, Cabang Asal & Tujuan manual, serta label dinamis **"PT Pembeli / Penerima"** saat `EXTERNAL_INBOUND`) + Filter Kurir.

---

### Bagian 5: Gerbang Verifikasi, Rebuild Container & Commit
1. **Frontend Typecheck & Build:**
   ```bash
   cd frontend && npx tsc -b && npm run -s build
   ```

2. **Backend Build & Integration Test:**
    ```bash
        cd backend && go build ./... && go vet ./... && DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" go test -count=1 ./internal/modules/...
    ```

3. **Rebuild Container Docker:**

    ```bash
        docker compose up -d --build backend frontend
    ```

4. **Playwright E2E Regression & Uji AJAX Select Baru:**

    Perbarui selektor E2E yang berinteraksi dengan pemilih Vendor, Kurir, Cabang, maupun Perangkat (DEVICE), serta tambahkan verifikasi pencarian AJAX pada PO (Vendor & Device), GRN (Kurir), Triage & Transfer (Cabang & Device), dan Shipment (Kurir & Device).

    Jalankan:

    ```bash
    cd frontend && npx playwright test e2e/purchasing-module.spec.ts e2e/inventory-module.spec.ts e2e/delivery-and-lineage.spec.ts
    ```

6. **Update CONTEXT.md & Commit Bersih:**

    Perbarui CONTEXT.md dan buat commit bersih (feat(ui,purchasing,inventory,delivery): standarisasi AJAX search select untuk device, vendor, kurir, dan cabang).