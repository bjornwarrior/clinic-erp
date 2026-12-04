# Ingredients & Raw Materials — Modul `master.ingredients`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `ingredients` |
| Route prefix | `/api/v1/master/ingredients` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:ingredient:create` |
| Permission read | `master:ingredient:read` |
| Permission update | `master:ingredient:update` |
| Permission delete | `master:ingredient:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `code` | `character varying` | Tidak | - | - |
| `barcode` | `character varying` | Ya | - | - |
| `name` | `character varying` | Tidak | - | - |
| `description` | `text` | Ya | - | - |
| `ingredient_type` | `character varying` | Tidak | - | - |
| `category_id` | `integer` | Ya | - | master.catalog_categories (category_id) |
| `brand_id` | `integer` | Ya | - | master.brands (brand_id) |
| `unit_id` | `integer` | Tidak | - | master.units (unit_id) |
| `is_tracked_batch` | `boolean` | Tidak | - | - |
| `is_tracked_expiry` | `boolean` | Tidak | - | - |
| `requires_cold_chain` | `boolean` | Tidak | - | - |
| `requires_doctor_approval` | `boolean` | Tidak | - | - |
| `min_stock_alert` | `numeric` | Tidak | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    ingredients {
        int4 id PK
        varchar code
        varchar barcode
        varchar name
        text description
        varchar ingredient_type
        int4 category_id FK
        int4 brand_id FK
        int4 unit_id FK
        bool is_tracked_batch
        bool is_tracked_expiry
        bool requires_cold_chain
        bool requires_doctor_approval
        numeric min_stock_alert
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    catalog_categories ||--o{ ingredients : "category_id"
    brands ||--o{ ingredients : "brand_id"
    units ||--o{ ingredients : "unit_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Ingredients & Raw Materials)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Ingredient Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/ingredients
    AX->>RL: GET /api/v1/master/ingredients?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:ingredient:read sesuai outlet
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

### 1. `GET /api/v1/master/ingredients`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `code`, `barcode`, `name`, `description`, `ingredient_type`, `category_id`, `brand_id`, `unit_id`, `is_tracked_batch`, `is_tracked_expiry`, `requires_cold_chain`, `requires_doctor_approval`, `min_stock_alert`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `category_id` | integer | Tidak | Filter presisi kolom category_id. |
| `brand_id` | integer | Tidak | Filter presisi kolom brand_id. |
| `unit_id` | integer | Tidak | Filter presisi kolom unit_id. |
| `is_tracked_batch` | boolean | Tidak | Filter presisi kolom is_tracked_batch. |
| `is_tracked_expiry` | boolean | Tidak | Filter presisi kolom is_tracked_expiry. |
| `requires_cold_chain` | boolean | Tidak | Filter presisi kolom requires_cold_chain. |
| `requires_doctor_approval` | boolean | Tidak | Filter presisi kolom requires_doctor_approval. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/ingredients?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar ingredient",
  "data": [
    {
      "id": 1,
      "code": "CODE-001",
      "barcode": "CODE-001",
      "name": "Contoh Name",
      "description": "Contoh Description",
      "ingredient_type": "Contoh Ingredient Type",
      "category_id": 1,
      "brand_id": 1,
      "unit_id": 1,
      "is_tracked_batch": true,
      "is_tracked_expiry": true,
      "requires_cold_chain": true,
      "requires_doctor_approval": true,
      "min_stock_alert": 1,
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

### 2. `POST /api/v1/master/ingredients`

Membuat data baru. Memerlukan permission `master:ingredient:create`.

**Contoh payload**

```json
{
  "code": "CODE-001",
  "barcode": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "ingredient_type": "Contoh Ingredient Type",
  "category_id": 1,
  "brand_id": 1,
  "unit_id": 1,
  "is_tracked_batch": true,
  "is_tracked_expiry": true,
  "requires_cold_chain": true,
  "requires_doctor_approval": true,
  "min_stock_alert": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "ingredient berhasil dibuat",
  "data": {
    "id": 1,
    "code": "CODE-001",
    "barcode": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "ingredient_type": "Contoh Ingredient Type",
    "category_id": 1,
    "brand_id": 1,
    "unit_id": 1,
    "is_tracked_batch": true,
    "is_tracked_expiry": true,
    "requires_cold_chain": true,
    "requires_doctor_approval": true,
    "min_stock_alert": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/ingredients/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail ingredient",
  "data": {
    "id": 1,
    "code": "CODE-001",
    "barcode": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "ingredient_type": "Contoh Ingredient Type",
    "category_id": 1,
    "brand_id": 1,
    "unit_id": 1,
    "is_tracked_batch": true,
    "is_tracked_expiry": true,
    "requires_cold_chain": true,
    "requires_doctor_approval": true,
    "min_stock_alert": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/ingredients/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:ingredient:update`.

**Contoh payload**

```json
{
  "code": "CODE-001",
  "barcode": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "ingredient_type": "Contoh Ingredient Type",
  "category_id": 1,
  "brand_id": 1,
  "unit_id": 1,
  "is_tracked_batch": true,
  "is_tracked_expiry": true,
  "requires_cold_chain": true,
  "requires_doctor_approval": true,
  "min_stock_alert": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/ingredients/:id`

Menghapus data secara permanen. Memerlukan permission `master:ingredient:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "ingredient berhasil dihapus"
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
