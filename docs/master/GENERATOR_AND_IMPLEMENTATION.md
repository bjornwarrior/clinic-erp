# Panduan Generator Fullstack & Modul Master Data

Dokumen ini menjelaskan implementasi **Sprint 1.2**: perbaikan UI (Role Select All, sidebar), generator fullstack `backend/gen/main.go`, dan 4 modul master data hasil generate (`companies`, `outlets`, `rooms`, `devices`).

Tujuannya: agar developer baru bisa memahami **apa yang dibuat**, **di mana kodenya**, **bagaimana alurnya**, dan **bagaimana mengubah/menghasilkan ulang modul** dengan aman.

---

## 1. Ringkasan Arsitektur

### Sumber kebenaran (source of truth)
- **DDL tabel**: `backend/migrations/000001_init_master_schema.up.sql`  
  Generator membaca metadata tabel dari PostgreSQL (`information_schema`), bukan dari file SQL, tetapi DDL ini adalah definisi tabel yang menjadi acuan.
- **IAM/RBAC**: modul `backend/internal/modules/iam/*`
- **Response envelope**: `backend/internal/shared/response/*`
- **Frontend API client**: `frontend/src/api/client.ts`

### Komponen utama
| Area | File | Fungsi |
|---|---|---|
| Generator | `backend/gen/main.go` | Introspeksi schema PostgreSQL, render template Go/React/MD, tulis registry route/nav. |
| Backend registry hasil generate | `backend/internal/modules/master/generated_registry.go` | Mount semua route master generated + daftar permission resource. |
| Backend wiring | `backend/cmd/api/main.go` | Set `echo.Validator`, init IAM service, mount IAM + generated master routes. |
| IAM registry | `backend/internal/modules/iam/registry.go` | Permission matrix, dedupe, merge resource generated via `RegisterGeneratedResources`. |
| IAM middleware alias | `backend/internal/modules/iam/middleware.go` | `type Middleware = Service` agar kontrak modul generated stabil. |
| Frontend route mount | `frontend/src/App.tsx` | Render `generatedRoutes` di dalam `ProtectedRoute` + `DashboardLayout`. |
| Frontend generated routes | `frontend/src/routes/generatedRoutes.tsx` | Mapping path -> permission -> element list page. |
| Frontend generated nav | `frontend/src/routes/generatedNav.ts` | Metadata nav master untuk sidebar. |
| Sidebar | `frontend/src/layouts/DashboardLayout.tsx` | Sticky sidebar, accordion group, tooltip collapsed, permission guard. |
| Role form | `frontend/src/modules/iam/RoleFormPage.tsx` | Select All global + Select All per modul + indeterminate state. |

### 1.1 Alur request list (modul generated)

```mermaid
sequenceDiagram
    autonumber
    participant UI as React ListPage
    participant AX as apiClient
    participant AU as IAM Authenticate
    participant RB as RequirePermission
    participant H as Generated Handler
    participant S as Service
    participant R as Repository
    participant DB as PostgreSQL

    UI->>AX: roomApi.list(params)
    AX->>AU: GET /api/v1/master/rooms + Bearer JWT
    AU->>RB: Request terautentikasi
    RB->>H: Permission master:room:read valid
    H->>S: List(filter)
    S->>R: List(filter)
    R->>DB: SELECT + JOIN label FK + LIMIT/OFFSET
    DB-->>R: rows + total
    R-->>S: entities + total
    S-->>H: list response
    H-->>AX: response.JSONWithMeta(...)
    AX-->>UI: ApiEnvelope data + meta
```

### 1.2 Alur kerja generator

```mermaid
flowchart TD
    A[DDL / tabel PostgreSQL] --> B[Introspect kolom, PK, FK, label]
    B --> C[buildTemplateData]
    C --> D[Render backend Go]
    C --> E[Render frontend React]
    C --> F[Render docs Mermaid + REST]
    D --> G[master/&lt;module&gt;/]
    E --> H[modules/master/&lt;module&gt;/]
    G --> I[generateBackendRegistry]
    H --> J[scan meta.json]
    J --> K[generatedRoutes.tsx + generatedNav.ts]
    I --> L[generated_registry.go]
```

---

## 2. Cara Menjalankan Generator

Jalankan dari folder `backend` karena generator membaca `go.mod` dan menulis path relatif:

```bash
cd backend
go run ./gen -schema=master -table=companies -force
go run ./gen -schema=master -table=outlets -force
go run ./gen -schema=master -table=rooms -force
go run ./gen -schema=master -table=devices -force
```

Flag:
- `-schema`: schema PostgreSQL, default `master`.
- `-table`: nama tabel, wajib.
- `-force`: overwrite file yang sudah ada.

Generator akan:
1. Load `.env` (jika ada) untuk `DATABASE_URL`.
2. Rewrite host `@postgres:` menjadi `@localhost:` agar bisa jalan dari host machine.
3. Introspeksi kolom, primary key, foreign key, label field tabel referensi.
4. Render file backend/frontend/docs.
5. Tulis `meta.json` di backend dan frontend module.
6. Regenerate `internal/modules/master/generated_registry.go`.
7. Scan semua `frontend/src/modules/master/*/meta.json` lalu regenerate `frontend/src/routes/generatedRoutes.tsx` dan `generatedNav.ts`.

### Output per tabel
Backend: `backend/internal/modules/master/<singular>/`
- `dto.go`
- `repository.go`
- `service.go`
- `handler.go`
- `meta.json`

Frontend: `frontend/src/modules/master/<singular>/`
- `types.ts`
- `api.ts`
- `FormModal.tsx`
- `ListPage.tsx`
- `meta.json`

Docs:
- `docs/master/<table>.md`

---

## 3. Anatomi Generator (`backend/gen/main.go`)

Generator adalah satu file Go dengan template string besar. Bagian penting:

### 3.1 Introspeksi metadata
- `introspectTable()` membaca kolom dari `information_schema.columns`.
- `introspectForeignKeys()` membaca FK dari `table_constraints`, `key_column_usage`, `referential_constraints`, `constraint_column_usage`.
- `buildTemplateData()` menentukan:
  - Go type / TS type / input kind
  - required/nullable
  - validation tag (`required`, `max=...`)
  - FK label fields (`code/name/title/label/...`) untuk auto-JOIN
  - search/filter/sort whitelist
  - apakah tabel punya `deleted_at` (soft delete)

### 3.2 Konvensi data yang dihasilkan
- **PK**: kolom `isPrimaryKey`; handler parse `:id` sesuai tipe PK.
- **Audit**: `created_at/updated_at/deleted_at` tidak masuk form create/update.
- **Soft delete**: jika ada `deleted_at`, delete menjadi `UPDATE ... SET deleted_at=NOW()`, list/get menambah `WHERE deleted_at IS NULL`.
- **Hard delete**: jika tidak ada `deleted_at`, `DELETE FROM ...`.
- **Search**: kolom teks + label FK, menggunakan `ILIKE` dan `queryutil.EscapeLike`.
- **Sort**: whitelist berupa kolom tabel + kolom label FK yang di-JOIN (mis. `outlet_name`); di SQL di-map ke expression aman.
- **Filter**: kolom FK, boolean, enum-like (`status/state/type/kind`), dan kolom umum tertentu.

### 3.3 Template backend
- **DTO**: entity struct, create/update request, list filter, list response.
- **Repository**: SQL pgx, auto JOIN FK label, pagination, search, filter, sort.
- **Service**: validasi bisnis ringan, normalisasi pagination/sort, not-found/duplicate mapping.
- **Handler**: bind/validate, parse query params, permission middleware, response envelope.

### 3.4 Template frontend
- **types.ts**: entity TS, request, list params, paginated response.
- **api.ts**: axios calls via `apiClient`; `list()` mengembalikan `ApiEnvelope<Entity[]>` (berisi `data` + `meta`), sedangkan `getById/create/update` mengembalikan entity dan `delete` mengembalikan envelope.
- **FormModal.tsx**: create/edit modal, FK select async, boolean toggle, payload hanya editable fields.
- **ListPage.tsx**: search, filter, sort, pagination, create/edit modal, delete confirm.

### 3.5 Docs template
`docs/master/<table>.md` berisi:
- ringkasan modul
- schema kolom
- Mermaid `erDiagram`
- Mermaid `sequenceDiagram`
- endpoint + contoh request/response
- error contract 400/401/403/404/409

---

## 4. Integrasi Backend

### 4.1 Wiring utama
`backend/cmd/api/main.go`:
- membuat Echo + validator:

```go
e.Validator = &echoValidator{validator: validator.New()}
```

- membuat IAM service satu kali:

```go
iamService := iam.NewService(dbPool, cfg)
iam.RegisterRoutes(v1, iamService)
master.RegisterGeneratedRoutes(v1, dbPool, iamService)
```

`master.RegisterGeneratedRoutes` menerima `*iam.Middleware` (alias ke `*iam.Service`) sehingga generated module tidak tergantung implementasi IAM yang berubah-ubah.

### 4.2 Registry permission
`backend/internal/modules/iam/registry.go`:
- `PermissionRegistry` berisi resource statis (IAM + placeholder master).
- `RegisterGeneratedResources()` mendaftarkan/replace resource generated berdasarkan `Module+Resource`.
- `init()` pada `generated_registry.go` memanggil registrasi ini saat package di-import.
- `SyncPermissions()` menyinkronkan permission ke DB.

Efeknya: permission `master:company:*`, `master:outlet:*`, `master:room:*`, `master:device:*` ikut tampil di matrix Role Form.

### 4.3 Kontrak response
List endpoint generated:
```json
{
  "success": true,
  "message": "...",
  "data": [ ... ],
  "meta": { "page": 1, "limit": 10, "total_items": 1, "total_pages": 1 }
}
```

Endpoint lain memakai `response.JSON(...)` tanpa `meta`.

Error menggunakan envelope error standar (400/401/403/404/409).

---

## 5. Integrasi Frontend

### 5.1 Route mounting
`frontend/src/App.tsx`:

```tsx
import { generatedRoutes } from './routes/generatedRoutes'

{generatedRoutes.map((route) => (
  <Route
    key={route.path}
    path={route.path}
    element={
      <ProtectedRoute permission={route.permission}>
        <DashboardLayout>{route.element}</DashboardLayout>
      </ProtectedRoute>
    }
  />
))}
```

Setiap route generated diproteksi permission read modulnya.

### 5.2 Sidebar / nav
`frontend/src/layouts/DashboardLayout.tsx`:
- menggabungkan nav statis + `generatedMasterNav`.
- group nav bisa accordion buka/tutup.
- group route aktif otomatis terbuka saat route berubah.
- desktop sidebar `sticky top-0 h-screen`, nav internal scroll.
- mode collapsed menampilkan tooltip.

### 5.3 Role Select All
`frontend/src/modules/iam/RoleFormPage.tsx`:
- Select All global: pilih semua permission visible.
- Select All per module: toggle semua permission modul tersebut.
- checkbox modul punya state `checked` / `indeterminate`.
- SUPER_ADMIN tetap dikunci sesuai perilaku existing.

### 5.4 Aturan API client
`frontend/src/api/client.ts` tetap menjadi satu pintu HTTP. Jangan panggil `crypto.randomUUID()` langsung di feature code; gunakan `generateUUID()` bila perlu. Saat ini `X-Idempotency-Key` sudah di-set otomatis oleh interceptor untuk method tulis.

---

## 6. Anatomi Modul Generated (contoh: `rooms`)

### Backend
`backend/internal/modules/master/room/`
- `dto.go`: `Room`, `CreateRoomRequest`, `UpdateRoomRequest`, `ListRoomFilter`.
- `repository.go`: query SQL, JOIN `master.outlets` untuk `outlet_code/outlet_name`.
- `service.go`: normalisasi page/limit/sort, mapping error.
- `handler.go`: route `/master/rooms`, permission `master:room:*`.

### Frontend
`frontend/src/modules/master/room/`
- `types.ts`: `Room`, `CreateRoomPayload`, `UpdateRoomPayload`, `ListRoomFilter`.
- `api.ts`: `roomApi.list/getById/create/update/delete`.
- `FormModal.tsx`: select outlet async, field room.
- `ListPage.tsx`: tabel, filter outlet/is_active, search, sort, pagination.

### Docs
`docs/master/rooms.md`: schema, Mermaid, endpoint contract, contoh payload.

Pola ini sama untuk company/outlet/device; perbedaannya hanya kolom, FK, label, dan permission.

---

## 7. RBAC & Permission

Permission format generated:

```text
<module>:<resource>:<action>
```

Contoh:
- `master:company:read`
- `master:outlet:create`
- `master:room:update`
- `master:device:delete`

Di handler:

```go
grp.GET("", h.List, mw.RequirePermission("master:room:read"))
```

Di frontend route:

```ts
{ path: '/master/rooms', permission: 'master:room:read', element: <RoomListPage /> }
```

`ProtectedRoute` memeriksa permission sebelum render halaman.

---

## 8. Query Aman & Perilaku Data

- **SQL injection / sort injection**: `sort_by` divalidasi whitelist; identifier di-quote.
- **LIKE injection**: search memakai `queryutil.EscapeLike`.
- **Validasi payload**: `go-playground/validator/v10` melalui `e.Validator`.
- **Conflict**: unique violation dipetakan ke `409`.
- **Not found**: `pgx.ErrNoRows` / service not-found -> `404`.
- **Audit**: `created_at/updated_at` dari DB; `deleted_at` dipakai jika kolom ada.

Catatan master batch 1: tabel `companies/outlets/rooms/devices` **tidak punya `deleted_at`**, jadi delete adalah **hard delete**.

---

## 9. Cara Menambah Modul Master Baru

1. Pastikan tabel ada di PostgreSQL (migration/DDL).
2. Jalankan generator:

```bash
cd backend
go run ./gen -schema=master -table=<nama_tabel> -force
```

3. Pastikan backend compile:

```bash
cd backend
go mod tidy && go vet ./... && go build ./...
```

4. Pastikan frontend compile:

```bash
cd frontend
npm run lint && npm run build
```

5. Jika butuh permission baru terlihat di DB role matrix, jalankan app/startup sync permission (normal saat backend start) atau cek IAM permission sync.
6. Tambahkan menu khusus hanya jika butuh perilaku non-generated; default generated nav/routes sudah dibuat.

---

## 10. Kapan Boleh Edit File Generated?

Boleh, tapi dengan catatan:

- **Aman diedit sementara**: untuk bugfix cepat atau custom business rule.
- **Akan tertimpa** saat generator dijalankan lagi dengan `-force`.
- Jika perubahan bersifat umum/berulang, **ubah template di `backend/gen/main.go`**, lalu regenerate.

File yang biasanya *jangan* diedit manual kecuali paham konsekuensinya:
- `backend/internal/modules/master/generated_registry.go`
- `frontend/src/routes/generatedRoutes.tsx`
- `frontend/src/routes/generatedNav.ts`
- semua file generated module yang akan sering diregenerate

---

## 11. Troubleshooting

### Generator gagal koneksi DB
- Cek `backend/.env` / `DATABASE_URL`.
- Jalankan dari `backend/`.
- Generator mengubah `@postgres:` ke `@localhost:`; pastikan Postgres bisa diakses dari host.

### Frontend build error setelah regenerate
- Cek template TSX di `gen/main.go`.
- Pastikan map JSX dibungkus `{ ... }`.
- Pastikan label FK memakai nama kolom JSON (`snake_case`) yang ada di `types.ts`.

### Route tidak muncul
- Cek `frontend/src/routes/generatedRoutes.tsx` dan `generatedNav.ts`.
- Cek permission user/role.
- Cek `App.tsx` masih memetakan `generatedRoutes`.

### Permission tidak muncul di Role Form
- Cek `generated_registry.go` memiliki `init()` + `RegisterGeneratedResources`.
- Cek backend startup log `sinkronisasi permission registry selesai`.
- Cek resource terdaftar di `iam.PermissionRegistry`.

### 409 duplicate
- Biasanya unique constraint DB. Repository memetakan unique violation ke conflict.

### 400 validation
- Cek payload required/max/tag di DTO generated.
- Pastikan `e.Validator` terpasang di `main.go`.

---

## 12. File Referensi Cepat

```text
backend/gen/main.go
backend/cmd/api/main.go
backend/internal/modules/iam/registry.go
backend/internal/modules/iam/middleware.go
backend/internal/modules/master/generated_registry.go
backend/internal/modules/master/<module>/{dto,repository,service,handler}.go

frontend/src/App.tsx
frontend/src/layouts/DashboardLayout.tsx
frontend/src/modules/iam/RoleFormPage.tsx
frontend/src/routes/generatedRoutes.tsx
frontend/src/routes/generatedNav.ts
frontend/src/modules/master/<module>/{types,api,FormModal,ListPage}.tsx

docs/master/companies.md
docs/master/outlets.md
docs/master/rooms.md
docs/master/devices.md
```

---

## 13. Status Verifikasi Saat Dokumen Ini Ditulis

Sudah diverifikasi setelah regenerasi terakhir:
- `go mod tidy && go vet ./... && go build ./...` (backend) ✅
- `npm run lint && npm run build` (frontend) ✅
- `docker compose up --build -d` ✅
- Smoke test API live: login, list 4 modul, CRUD room, 400/401/409/404 ✅
- Docs master berisi Mermaid + kontrak 200/201/400/401/403/404/409 ✅
