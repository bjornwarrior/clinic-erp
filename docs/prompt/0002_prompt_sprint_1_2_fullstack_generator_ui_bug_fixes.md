# TASK: Sprint 1.2 — Fullstack CRUD Generator (Go + React + Mermaid Docs), Master Data Batch 1, & Perbaikan Bug UI

Bertindaklah sebagai **Senior Fullstack & Platform Engineer (Go + Echo + PostgreSQL + React + TypeScript + Tailwind CSS)**. Tugasmu adalah menyelesaikan dua bagian pekerjaan pada repositori `project-erp`:

1. **Perbaikan Bug & Peningkatan UX Frontend (`frontend/src/`)**:
   - Memperbaiki bug tombol *Select All* di halaman form Role (`RoleFormPage.tsx`) dan menambahkan **Toggle Select All per Module** (misal: aktifkan semua izin untuk modul `iam` atau `master` sekaligus).
   - Memperbaiki bug *layout* sidebar di `DashboardLayout.tsx` agar sidebar tetap terkunci pada tinggi layar (`sticky top-0 h-screen`) dengan scroll internal mandiri (tidak ikut memanjang ke bawah saat konten utama panjang).
   - Mengubah grup menu sidebar per-skema/modul menjadi **Accordion Dropdown** yang dapat dibuka-tutup (default hanya grup pertama yang terbuka, grup lainnya tertutup agar rapi dan hemat ruang).
2. **Fullstack Code & Docs Generator (`backend/gen/main.go`) + Eksekusi Batch 1 Master Data**:
   - Meng-upgrade `backend/gen/main.go` menjadi generator *fullstack* yang membaca metadata kolom & *Foreign Key* PostgreSQL untuk menghasilkan:
     - **Backend Go**: `dto.go`, `repository.go` (*Auto-JOIN* label induk, `queryutil.EscapeLikePattern`, `SanitizeSort`), `service.go`, `handler.go` (`response.JSONWithMeta` + RBAC `RequirePermission`), serta `generated_registry.go` yang terhubung otomatis ke `cmd/api/main.go` dan `iam/registry.go`.
     - **Frontend React**: `types.ts`, `api.ts` (TanStack Query), `FormModal.tsx` (otomatis merender `<select>` dropdown untuk *Foreign Key* dan *toggle* untuk `boolean`), `ListPage.tsx`, serta `src/routes/generatedRoutes.tsx` & `src/routes/generatedNav.ts`.
     - **Dokumentasi API per Module**: File `docs/<schema>/<table_name>.md` lengkap dengan **Mermaid `erDiagram`**, **Mermaid `sequenceDiagram`**, dan kontrak endpoint REST.
   - Menjalankan generator untuk **Batch 1 Master Data**: `companies`, `outlets`, `rooms`, dan `devices`.

---

## 1. ATURAN WAJIB & STANDAR PROYEK

- **Source of Truth Database**: Gunakan skema yang sudah ada pada `backend/migrations/000001_init_master_schema.up.sql` tanpa mengubah DDL tabel.
- **Response Envelope Backend**: Wajib memakai `response.JSONWithMeta` dengan `response.PaginationMeta` untuk endpoint list (`GET /api/v1/<schema>/<route>`), dan `response.JSON` untuk endpoint lainnya agar seragam dengan modul IAM.
- **Echo Request Validator**: Pastikan `e.Validator` terdaftar di `backend/cmd/api/main.go` menggunakan `github.com/go-playground/validator/v10` sebelum handler memanggil `c.Validate(&req)`.
- **Kompatibilitas HP via IP LAN (HTTP)**: Jangan gunakan `crypto.randomUUID()` secara langsung; pertahankan helper `generateUUID()` dari `frontend/src/api/client.ts`.
- **Tema UI**: Seluruh komponen baru maupun perbaikan UI wajib mendukung **Light Mode (Biru Muda & Putih)** dan **Dark Mode (Biru Hitam / Deep Midnight Navy)** menggunakan variabel CSS tema (`--bg-surface`, `--bg-app-alt`, `--border-card`, `--primary`, dll.).

---

## 2. BAGIAN A: PERBAIKAN BUG UI & UX FRONTEND (`frontend/src/`)

### A1. Perbaikan Bug Toggle Select All & Penambahan Toggle Per-Module (`frontend/src/modules/iam/RoleFormPage.tsx`)
Periksa file `frontend/src/modules/iam/RoleFormPage.tsx` (catatan: user menyebutnya RolesListPage, namun komponen matriks permission berada di `RoleFormPage.tsx`):
1. **Perbaiki Bug `Select All` Global (`handleToggleAllGlobal`)**:
   - Pastikan pengecekan `allSelected` dan perilaku toggle tidak mengalami inkonsistensi ketika filter pencarian (`permSearch`) atau tab modul (`activeModuleTab`) sedang aktif, maupun saat `lockedSuperAdminPermIds` ada.
   - Pastikan ketika `Select All` diklik saat posisi *indeterminate* atau *unchecked*, seluruh `allPermissionIds` langsung terpilih tanpa ada yang tertinggal, dan ketika *checked*, seluruh izin ter-uncheck (kecuali `lockedSuperAdminPermIds` pada `SUPER_ADMIN`).
2. **Tambahkan Toggle `Select All` pada Header Setiap Module (`filteredModules.map`)**:
   - Di sebelah judul modul (misalnya **Identity & Access Management** atau **Master Data**), tambahkan komponen `<ShieldToggleSwitch>` beserta label ringkas (misalnya `"Pilih Semua <Module Label>"` atau badge counter `modSelectedCount/modIds.length`) untuk mengaktifkan atau menonaktifkan **seluruh permission di dalam modul tersebut saja** (`mod.resources.flatMap(r => r.permissions)`), lengkap dengan status `checked` dan `indeterminate` (menghormati `lockedSuperAdminPermIds`).

### A2. Perbaikan Layout Sidebar Fixed/Sticky (`frontend/src/layouts/DashboardLayout.tsx`)
1. **Perbaiki Kontainer Desktop Sidebar (`<aside>`)**:
   - Saat ini `<aside>` mengikuti tinggi dokumen sehingga ikut memanjang dan ter-scroll bersama halaman utama.
   - Ubah `<aside>` desktop menjadi **`sticky top-0 h-screen shrink-0 overflow-hidden`** (dengan `flex flex-col`), sementara bagian `<nav>` di dalamnya memiliki **`flex-1 overflow-y-auto`**. Dengan demikian, header logo di atas dan tombol **Keluar** di bawah selalu menempel rapi di layar meskipun tabel di area konten utama memiliki ratusan baris.

### A3. Sidebar Schema/Module Accordion Dropdown (`frontend/src/layouts/DashboardLayout.tsx`)
1. **Ubah Label Grup Menu Menjadi Collapsible Accordion**:
   - Setiap grup navigasi per skema/modul di sidebar (seperti **Overview**, **Access Control**, **Master Data**, dan modul operasional berikutnya) harus memiliki header yang dapat diklik untuk membuka/menutup daftar menu di bawahnya (dengan ikon panah `ChevronDown` yang berotasi halus).
   - **Perilaku Default**: Hanya grup modul **pertama yang terlihat/diizinkan** bagi user yang terbuka secara default (`openGroup === firstVisibleGroup`), sedangkan grup modul lainnya tertutup agar hemat ruang dan tidak penuh sesak.
   - **Auto-Expand Rute Aktif**: Jika pengguna membuka URL tertentu secara langsung (misalnya `/master/outlets` atau `/iam/users`), grup yang menaungi rute aktif tersebut otomatis terbuka.
   - **Integrasi RBAC (`PermissionGuard`)**: Tetap bungkus setiap grup dengan `<PermissionGuard anyOf={[...]}>` sehingga jika user tidak memiliki satu pun hak akses pada modul/skema tersebut, header dropdown grupnya tidak dirender sama sekali.
   - Saat sidebar dalam mode `collapsed` (ikon saja), tampilkan ikon item menu secara langsung dengan `title` tooltip.

---

## 3. BAGIAN B: UPGRADE FULLSTACK GENERATOR (`backend/gen/main.go`)

Perbarui `backend/gen/main.go` (jalankan `go mod tidy` jika menambah `github.com/go-playground/validator/v10`) agar satu kali perintah:
```bash
go run ./gen -schema=master -table=<nama_tabel> -force
```
menghasilkan seluruh artefak berikut secara lengkap dan konsisten:

### B1. Introspection Foreign Key & Auto-JOIN Query (Go)
1. **Deteksi Relasi Induk dari PostgreSQL**:
   - Query `information_schema.referential_constraints`, `information_schema.key_column_usage`, dan `information_schema.constraint_column_usage` untuk mendeteksi setiap kolom `*_id` yang merupakan *Foreign Key* beserta `referenced_table_schema` dan `referenced_table_name`.
   - Periksa kolom apa saja yang dimiliki tabel induk tersebut (`name`, `full_name`, `title`, `code`) untuk menentukan kolom labelnya.
2. **Pemisahan Write DTO vs. Read DTO (`dto.go`)**:
   - `Create<Entity>Request` dan `Update<Entity>Request`: Menggunakan ID (`OutletID int`, `CompanyID int`, dll.) dengan tag validasi `validate:"required,gt=0"` (jika `NOT NULL`) atau `validate:"omitempty,gt=0"` (jika `NULL`).
   - `<Entity>` (Read Response): Menyertakan kolom ID asli **ditambah** field label hasil JOIN (contoh: `OutletName *string` `json:"outlet_name,omitempty"` dan `OutletCode *string` `json:"outlet_code,omitempty"`).
3. **Repository Aman dengan Auto-JOIN (`repository.go`)**:
   - `GetByID` dan `List` melakukan `LEFT JOIN <ref_schema>.<ref_table> fk_<alias> ON t.<fk_col> = fk_<alias>.id` sehingga label induk ikut terambil.
   - Pencarian `?search=...` wajib menggunakan `queryutil.EscapeLikePattern` dan menyertakan kolom label tabel induk ke kondisi `ILIKE`.
   - Pengurutan `?sort_by=...&sort_order=...` wajib menggunakan `queryutil.SanitizeSort` dengan *strict whitelist*.
   - Mendukung *Soft Delete* otomatis jika tabel memiliki kolom `deleted_at`.
4. **Handler & Response Meta (`handler.go`)**:
   - `List` mengembalikan `response.JSONWithMeta(c, http.StatusOK, ..., items, response.PaginationMeta{Page: ..., Limit: ..., TotalItems: total, TotalPages: totalPages})`.
   - Mengamankan seluruh rute dengan `mw.Authenticate` dan `mw.RequirePermission("<schema>:<resource>:{create,read,update,delete}")`.

### B2. Auto-Wiring Backend (`generated_registry.go`)
- Setiap kali `gen` dijalankan, pindai direktori `backend/internal/modules/master/*` dan tulis ulang file `backend/internal/modules/master/generated_registry.go` yang berisi:
  1. `RegisterGeneratedRoutes(v1 *echo.Group, db *pgxpool.Pool, mw *iam.Middleware)` untuk mendaftarkan seluruh modul hasil generate.
  2. `GeneratedResources() []iam.ResourceDef` agar otomatis digabungkan ke dalam `iam.PermissionRegistry` di `backend/internal/modules/iam/registry.go` (sehingga otomatis tersinkronisasi saat startup dan muncul di matriks *Filament Shield*).
- Hubungkan `master.RegisterGeneratedRoutes(...)` di `backend/cmd/api/main.go`.

### B3. Fullstack React UI Generator (`frontend/src/modules/<schema>/<pkg>/`)
Setiap eksekusi `gen` juga membuat 4 file UI di `frontend/src/modules/<schema>/<pkg>/`:
1. **`types.ts`**: Interface TypeScript untuk entity, payload create/update, dan filter.
2. **`api.ts`**: Pemanggilan `apiClient` untuk `list`, `getByID`, `create`, `update`, `delete` yang terintegrasi dengan `response.data` dan `response.meta`.
3. **`FormModal.tsx`**:
   - Modal Tambah & Edit yang responsif dan mendukung Light/Dark mode.
   - Kolom `*_id` (*Foreign Key*) otomatis merender `<select>` dropdown yang memanggil endpoint list tabel induknya (misalnya `/master/companies` atau `/master/outlets`), menampilkan label `[code] name` kepada user, dan mengirim nilai integer `id` saat submit.
   - Kolom `boolean` merender *toggle switch* bergaya `ShieldToggleSwitch`.
4. **`ListPage.tsx`**:
   - Tabel daftar data dengan pencarian (`search`), filter dropdown untuk kolom `boolean` dan *Foreign Key*, paginasi (`meta.page`, `meta.total_pages`), serta tombol Tambah/Edit/Hapus yang dibungkus `<PermissionGuard>`.
   - Menampilkan badge label hasil *Auto-JOIN* (`outlet_code` & `outlet_name`) pada kolom relasi, bukan angka mentah ID.
5. **Auto-Routing & Auto-Navigation (`frontend/src/routes/generatedRoutes.tsx` & `generatedNav.ts`)**:
   - Generator otomatis memperbarui kedua file tersebut setiap kali dijalankan, lalu menghubungkannya ke `App.tsx` (dengan `<ProtectedRoute permission="...">`) dan `DashboardLayout.tsx` (di dalam grup accordion **Master Data**).

### B4. Generator Dokumentasi API Per-Module (`docs/<schema>/<table_name>.md`)
Setiap eksekusi `gen` wajib membuat atau memperbarui file Markdown di **`docs/<schema>/<table_name>.md`** yang berisi:
1. Ringkasan modul, *route prefix*, perilaku *soft delete*, dan daftar kode *permission*.
2. **Diagram Relasi Entitas (`Mermaid erDiagram`)** yang dibentuk dari struktur kolom dan relasi *Foreign Key* tabel.
3. **Diagram Alur Request & Keamanan (`Mermaid sequenceDiagram`)** yang menggambarkan alur request dari React $\rightarrow$ Axios $\rightarrow$ Go Echo Rate Limiter $\rightarrow$ IAM RBAC Middleware $\rightarrow$ PostgreSQL.
4. **Kontrak API REST Lengkap** (`GET` list + query params, `POST`, `GET /:id`, `PUT /:id`, `DELETE /:id`) beserta contoh payload JSON dan kode status HTTP (`200`, `201`, `400`, `401`, `403`, `404`, `409`).

---

## 4. BAGIAN C: EKSEKUSI BATCH 1 MASTER DATA & VERIFIKASI

1. Jalankan generator untuk 4 tabel inti organisasi & lokasi klinik:
   ```bash
   cd backend
   go run ./gen -schema=master -table=companies -force
   go run ./gen -schema=master -table=outlets -force
   go run ./gen -schema=master -table=rooms -force
   go run ./gen -schema=master -table=devices -force
   ```
2. Pastikan keempat dokumentasi modul tercipta rapi:
   - `docs/master/companies.md`
   - `docs/master/outlets.md`
   - `docs/master/rooms.md`
   - `docs/master/devices.md`
3. Jalankan kompilasi penuh untuk memastikan nol error:
   - `cd backend && go mod tidy && go vet ./... && go build ./...`
   - `cd frontend && npm run build`
4. Bangun ulang dan jalankan Docker Compose (`docker compose up --build -d`), lalu verifikasi:
   - Sidebar di browser tetap terkunci (`sticky h-screen`) saat halaman panjang dan grup menu skema tampil sebagai *accordion dropdown* (default grup pertama terbuka, sisanya tertutup).
   - Halaman `/iam/roles/:id/edit` memiliki toggle *Select All* global yang akurat dan toggle *Select All* per-module yang berfungsi baik.
   - Menu **Master Data** muncul di sidebar untuk `SUPER_ADMIN`, dan halaman `Companies`, `Outlets`, `Rooms`, serta `Devices` dapat melakukan CRUD penuh dengan dropdown relasi *Foreign Key* yang terisi otomatis.
