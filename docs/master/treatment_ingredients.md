# Treatment Formularium (BOM) — Modul `master.treatment_ingredients`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `treatment_ingredients` |
| Route prefix | `/api/v1/master/treatment-ingredients` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:treatment_ingredient:create` |
| Permission read | `master:treatment_ingredient:read` |
| Permission update | `master:treatment_ingredient:update` |
| Permission delete | `master:treatment_ingredient:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `treatment_id` | `integer` | Tidak | - | master.treatments (treatment_id) |
| `ingredient_id` | `integer` | Tidak | - | master.ingredients (ingredient_id) |
| `unit_id` | `integer` | Tidak | - | master.units (unit_id) |
| `standard_quantity` | `numeric` | Tidak | - | - |
| `is_mandatory` | `boolean` | Tidak | - | - |
| `is_billable_extra` | `boolean` | Tidak | - | - |
| `notes` | `text` | Ya | - | - |
| `change_reason` | `text` | Ya | - | - |
| `updated_by_user_id` | `uuid` | Ya | - | iam.users (updated_by_user_id) |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    treatment_ingredients {
        int4 id PK
        int4 treatment_id FK
        int4 ingredient_id FK
        int4 unit_id FK
        numeric standard_quantity
        bool is_mandatory
        bool is_billable_extra
        text notes
        text change_reason
        uuid updated_by_user_id FK
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    treatments ||--o{ treatment_ingredients : "treatment_id"
    ingredients ||--o{ treatment_ingredients : "ingredient_id"
    units ||--o{ treatment_ingredients : "unit_id"
    users ||--o{ treatment_ingredients : "updated_by_user_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Treatment Formularium (BOM))
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as TreatmentIngredient Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/treatment-ingredients
    AX->>RL: GET /api/v1/master/treatment-ingredients?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:treatment_ingredient:read sesuai outlet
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

### 1. `GET /api/v1/master/treatment-ingredients`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `treatment_id`, `ingredient_id`, `unit_id`, `standard_quantity`, `is_mandatory`, `is_billable_extra`, `notes`, `change_reason`, `updated_by_user_id`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `treatment_id` | integer | Tidak | Filter presisi kolom treatment_id. |
| `ingredient_id` | integer | Tidak | Filter presisi kolom ingredient_id. |
| `unit_id` | integer | Tidak | Filter presisi kolom unit_id. |
| `is_mandatory` | boolean | Tidak | Filter presisi kolom is_mandatory. |
| `is_billable_extra` | boolean | Tidak | Filter presisi kolom is_billable_extra. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/treatment-ingredients?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar treatment ingredient",
  "data": [
    {
      "id": 1,
      "treatment_id": 1,
      "ingredient_id": 1,
      "unit_id": 1,
      "standard_quantity": 1,
      "is_mandatory": true,
      "is_billable_extra": true,
      "notes": "Contoh Notes",
      "change_reason": "Contoh Change Reason",
      "updated_by_user_id": "00000000-0000-0000-0000-000000000001",
      "is_active": true,
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-01T00:00:00Z"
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

### 2. `POST /api/v1/master/treatment-ingredients`

Membuat data baru. Memerlukan permission `master:treatment_ingredient:create`.

**Contoh payload**

```json
{
  "treatment_id": 1,
  "ingredient_id": 1,
  "unit_id": 1,
  "standard_quantity": 1,
  "is_mandatory": true,
  "is_billable_extra": true,
  "notes": "Contoh Notes",
  "change_reason": "Contoh Change Reason",
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "treatment ingredient berhasil dibuat",
  "data": {
    "id": 1,
    "treatment_id": 1,
    "ingredient_id": 1,
    "unit_id": 1,
    "standard_quantity": 1,
    "is_mandatory": true,
    "is_billable_extra": true,
    "notes": "Contoh Notes",
    "change_reason": "Contoh Change Reason",
    "updated_by_user_id": "00000000-0000-0000-0000-000000000001",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/treatment-ingredients/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail treatment ingredient",
  "data": {
    "id": 1,
    "treatment_id": 1,
    "ingredient_id": 1,
    "unit_id": 1,
    "standard_quantity": 1,
    "is_mandatory": true,
    "is_billable_extra": true,
    "notes": "Contoh Notes",
    "change_reason": "Contoh Change Reason",
    "updated_by_user_id": "00000000-0000-0000-0000-000000000001",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/treatment-ingredients/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:treatment_ingredient:update`.

**Contoh payload**

```json
{
  "treatment_id": 1,
  "ingredient_id": 1,
  "unit_id": 1,
  "standard_quantity": 1,
  "is_mandatory": true,
  "is_billable_extra": true,
  "notes": "Contoh Notes",
  "change_reason": "Contoh Change Reason",
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/treatment-ingredients/:id`

Menghapus data secara permanen. Memerlukan permission `master:treatment_ingredient:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "treatment ingredient berhasil dihapus"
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
