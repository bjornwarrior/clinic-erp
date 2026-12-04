# Treatment Ingredient Histories — Modul `logs.treatment_ingredient_histories`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `logs` |
| Tabel | `treatment_ingredient_histories` |
| Route prefix | `/api/v1/logs/treatment-ingredient-histories` |
| Soft delete | Tidak (hard delete) |
| Permission create | `logs:treatment_ingredient_history:create` |
| Permission read | `logs:treatment_ingredient_history:read` |
| Permission update | `logs:treatment_ingredient_history:update` |
| Permission delete | `logs:treatment_ingredient_history:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | Tidak | Ya | - |
| `treatment_ingredient_id` | `integer` | Ya | - | - |
| `treatment_id` | `integer` | Tidak | - | master.treatments (treatment_id) |
| `ingredient_id` | `integer` | Ya | - | master.ingredients (ingredient_id) |
| `bom_version` | `integer` | Tidak | - | - |
| `action_type` | `character varying` | Tidak | - | - |
| `old_unit_id` | `integer` | Ya | - | master.units (old_unit_id) |
| `new_unit_id` | `integer` | Ya | - | master.units (new_unit_id) |
| `old_standard_quantity` | `numeric` | Ya | - | - |
| `new_standard_quantity` | `numeric` | Ya | - | - |
| `old_is_mandatory` | `boolean` | Ya | - | - |
| `new_is_mandatory` | `boolean` | Ya | - | - |
| `old_is_billable_extra` | `boolean` | Ya | - | - |
| `new_is_billable_extra` | `boolean` | Ya | - | - |
| `old_is_active` | `boolean` | Ya | - | - |
| `new_is_active` | `boolean` | Ya | - | - |
| `change_reason` | `text` | Ya | - | - |
| `changed_by_user_id` | `uuid` | Ya | - | iam.users (changed_by_user_id) |
| `changed_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    treatment_ingredient_histories {
        int8 id PK
        int4 treatment_ingredient_id
        int4 treatment_id FK
        int4 ingredient_id FK
        int4 bom_version
        varchar action_type
        int4 old_unit_id FK
        int4 new_unit_id FK
        numeric old_standard_quantity
        numeric new_standard_quantity
        bool old_is_mandatory
        bool new_is_mandatory
        bool old_is_billable_extra
        bool new_is_billable_extra
        bool old_is_active
        bool new_is_active
        text change_reason
        uuid changed_by_user_id FK
        timestamptz changed_at
    }
    treatments ||--o{ treatment_ingredient_histories : "treatment_id"
    ingredients ||--o{ treatment_ingredient_histories : "ingredient_id"
    units ||--o{ treatment_ingredient_histories : "old_unit_id"
    units ||--o{ treatment_ingredient_histories : "new_unit_id"
    users ||--o{ treatment_ingredient_histories : "changed_by_user_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Treatment Ingredient Histories)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as TreatmentIngredientHistory Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /logs/treatment-ingredient-histories
    AX->>RL: GET /api/v1/logs/treatment-ingredient-histories?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission logs:treatment_ingredient_history:read sesuai outlet
    alt Tidak memiliki permission
        RB-->>UI: 403 Forbidden (envelope error)
    else Permission valid
        RB->>HA: Teruskan request
        HA->>DB: SELECT ... LEFT JOIN tabel induk (auto-JOIN label)
        DB-->>HA: Rows + count
        HA-->>AX: 200 JSONWithMeta(data, PaginationMeta)
        AX-->>UI: Render tabel & badge relasi
    end
```

## Kontrak API REST

### 1. `GET /api/v1/logs/treatment-ingredient-histories`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `treatment_ingredient_id`, `treatment_id`, `ingredient_id`, `bom_version`, `action_type`, `old_unit_id`, `new_unit_id`, `old_standard_quantity`, `new_standard_quantity`, `old_is_mandatory`, `new_is_mandatory`, `old_is_billable_extra`, `new_is_billable_extra`, `old_is_active`, `new_is_active`, `change_reason`, `changed_by_user_id`, `changed_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `treatment_id` | integer | Tidak | Filter presisi kolom treatment_id. |
| `ingredient_id` | integer | Tidak | Filter presisi kolom ingredient_id. |
| `old_unit_id` | integer | Tidak | Filter presisi kolom old_unit_id. |
| `new_unit_id` | integer | Tidak | Filter presisi kolom new_unit_id. |
| `old_is_mandatory` | boolean | Tidak | Filter presisi kolom old_is_mandatory. |
| `new_is_mandatory` | boolean | Tidak | Filter presisi kolom new_is_mandatory. |
| `old_is_billable_extra` | boolean | Tidak | Filter presisi kolom old_is_billable_extra. |
| `new_is_billable_extra` | boolean | Tidak | Filter presisi kolom new_is_billable_extra. |
| `old_is_active` | boolean | Tidak | Filter presisi kolom old_is_active. |
| `new_is_active` | boolean | Tidak | Filter presisi kolom new_is_active. |

**Contoh request**

```http
GET /api/v1/logs/treatment-ingredient-histories?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar treatment ingredient history",
  "data": [
    {
      "id": 1,
      "treatment_ingredient_id": 1,
      "treatment_id": 1,
      "ingredient_id": 1,
      "bom_version": 1,
      "action_type": "Contoh Action Type",
      "old_unit_id": 1,
      "new_unit_id": 1,
      "old_standard_quantity": 1,
      "new_standard_quantity": 1,
      "old_is_mandatory": true,
      "new_is_mandatory": true,
      "old_is_billable_extra": true,
      "new_is_billable_extra": true,
      "old_is_active": true,
      "new_is_active": true,
      "change_reason": "Contoh Change Reason",
      "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
      "changed_at": "2026-01-01T00:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "limit": 10,
    "total_items": 1,
    "total_pages": 1
  }
}
```

### 2. `POST /api/v1/logs/treatment-ingredient-histories`

Membuat data baru. Memerlukan permission `logs:treatment_ingredient_history:create`.

**Contoh payload**

```json
{
  "treatment_ingredient_id": 1,
  "treatment_id": 1,
  "ingredient_id": 1,
  "bom_version": 1,
  "action_type": "Contoh Action Type",
  "old_unit_id": 1,
  "new_unit_id": 1,
  "old_standard_quantity": 1,
  "new_standard_quantity": 1,
  "old_is_mandatory": true,
  "new_is_mandatory": true,
  "old_is_billable_extra": true,
  "new_is_billable_extra": true,
  "old_is_active": true,
  "new_is_active": true,
  "change_reason": "Contoh Change Reason",
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "treatment ingredient history berhasil dibuat",
  "data": {
    "id": 1,
    "treatment_ingredient_id": 1,
    "treatment_id": 1,
    "ingredient_id": 1,
    "bom_version": 1,
    "action_type": "Contoh Action Type",
    "old_unit_id": 1,
    "new_unit_id": 1,
    "old_standard_quantity": 1,
    "new_standard_quantity": 1,
    "old_is_mandatory": true,
    "new_is_mandatory": true,
    "old_is_billable_extra": true,
    "new_is_billable_extra": true,
    "old_is_active": true,
    "new_is_active": true,
    "change_reason": "Contoh Change Reason",
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/logs/treatment-ingredient-histories/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail treatment ingredient history",
  "data": {
    "id": 1,
    "treatment_ingredient_id": 1,
    "treatment_id": 1,
    "ingredient_id": 1,
    "bom_version": 1,
    "action_type": "Contoh Action Type",
    "old_unit_id": 1,
    "new_unit_id": 1,
    "old_standard_quantity": 1,
    "new_standard_quantity": 1,
    "old_is_mandatory": true,
    "new_is_mandatory": true,
    "old_is_billable_extra": true,
    "new_is_billable_extra": true,
    "old_is_active": true,
    "new_is_active": true,
    "change_reason": "Contoh Change Reason",
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/logs/treatment-ingredient-histories/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `logs:treatment_ingredient_history:update`.

**Contoh payload**

```json
{
  "treatment_ingredient_id": 1,
  "treatment_id": 1,
  "ingredient_id": 1,
  "bom_version": 1,
  "action_type": "Contoh Action Type",
  "old_unit_id": 1,
  "new_unit_id": 1,
  "old_standard_quantity": 1,
  "new_standard_quantity": 1,
  "old_is_mandatory": true,
  "new_is_mandatory": true,
  "old_is_billable_extra": true,
  "new_is_billable_extra": true,
  "old_is_active": true,
  "new_is_active": true,
  "change_reason": "Contoh Change Reason",
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/logs/treatment-ingredient-histories/:id`

Menghapus data secara permanen. Memerlukan permission `logs:treatment_ingredient_history:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "treatment ingredient history berhasil dihapus"
}
```

## Matriks Status HTTP

| Status | Kondisi |
| --- | --- |
| `200 OK` | Request list, detail, update, atau delete berhasil. |
| `201 Created` | Data baru berhasil dibuat. |
| `400 Bad Request` | Payload/query tidak valid atau gagal validasi `go-playground/validator`. |
| `401 Unauthorized` | Bearer token tidak ada, kedaluwarsa, atau sesi sudah dicabut. |
| `403 Forbidden` | Token valid tetapi user tidak memiliki permission RBAC pada cabang aktif. |
| `404 Not Found` | Data dengan ID tersebut tidak ditemukan (atau sudah di-soft-delete). |
| `409 Conflict` | Pelanggaran unique constraint (kode/SKU duplikat). |
| `429 Too Many Requests` | Rate limiter global/auth menolak request. |
| `500 Internal Server Error` | Kesalahan tak terduga pada server/database. |
