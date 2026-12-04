# Products & SKUs — Modul `master.products`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `products` |
| Route prefix | `/api/v1/master/products` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:product:create` |
| Permission read | `master:product:read` |
| Permission update | `master:product:update` |
| Permission delete | `master:product:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `sku` | `character varying` | Tidak | - | - |
| `barcode` | `character varying` | Ya | - | - |
| `name` | `character varying` | Tidak | - | - |
| `description` | `text` | Ya | - | - |
| `product_type` | `character varying` | Tidak | - | - |
| `category_id` | `integer` | Ya | - | master.catalog_categories (category_id) |
| `brand_id` | `integer` | Ya | - | master.brands (brand_id) |
| `unit_id` | `integer` | Tidak | - | master.units (unit_id) |
| `is_tracked_serial` | `boolean` | Tidak | - | - |
| `is_tracked_batch` | `boolean` | Tidak | - | - |
| `is_recipe` | `boolean` | Tidak | - | - |
| `requires_prescription` | `boolean` | Tidak | - | - |
| `is_preorder` | `boolean` | Tidak | - | - |
| `preorder_lead_time_days` | `integer` | Ya | - | - |
| `min_stock_alert` | `numeric` | Tidak | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    products {
        int4 id PK
        varchar sku
        varchar barcode
        varchar name
        text description
        varchar product_type
        int4 category_id FK
        int4 brand_id FK
        int4 unit_id FK
        bool is_tracked_serial
        bool is_tracked_batch
        bool is_recipe
        bool requires_prescription
        bool is_preorder
        int4 preorder_lead_time_days
        numeric min_stock_alert
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    catalog_categories ||--o{ products : "category_id"
    brands ||--o{ products : "brand_id"
    units ||--o{ products : "unit_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Products & SKUs)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Product Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/products
    AX->>RL: GET /api/v1/master/products?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:product:read sesuai outlet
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

### 1. `GET /api/v1/master/products`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `sku`, `barcode`, `name`, `description`, `product_type`, `category_id`, `brand_id`, `unit_id`, `is_tracked_serial`, `is_tracked_batch`, `is_recipe`, `requires_prescription`, `is_preorder`, `preorder_lead_time_days`, `min_stock_alert`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `category_id` | integer | Tidak | Filter presisi kolom category_id. |
| `brand_id` | integer | Tidak | Filter presisi kolom brand_id. |
| `unit_id` | integer | Tidak | Filter presisi kolom unit_id. |
| `is_tracked_serial` | boolean | Tidak | Filter presisi kolom is_tracked_serial. |
| `is_tracked_batch` | boolean | Tidak | Filter presisi kolom is_tracked_batch. |
| `is_recipe` | boolean | Tidak | Filter presisi kolom is_recipe. |
| `requires_prescription` | boolean | Tidak | Filter presisi kolom requires_prescription. |
| `is_preorder` | boolean | Tidak | Filter presisi kolom is_preorder. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/products?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar product",
  "data": [
    {
      "id": 1,
      "sku": "Contoh SKU",
      "barcode": "CODE-001",
      "name": "Contoh Name",
      "description": "Contoh Description",
      "product_type": "Contoh Product Type",
      "category_id": 1,
      "brand_id": 1,
      "unit_id": 1,
      "is_tracked_serial": true,
      "is_tracked_batch": true,
      "is_recipe": true,
      "requires_prescription": true,
      "is_preorder": true,
      "preorder_lead_time_days": 1,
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

### 2. `POST /api/v1/master/products`

Membuat data baru. Memerlukan permission `master:product:create`.

**Contoh payload**

```json
{
  "sku": "Contoh SKU",
  "barcode": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "product_type": "Contoh Product Type",
  "category_id": 1,
  "brand_id": 1,
  "unit_id": 1,
  "is_tracked_serial": true,
  "is_tracked_batch": true,
  "is_recipe": true,
  "requires_prescription": true,
  "is_preorder": true,
  "preorder_lead_time_days": 1,
  "min_stock_alert": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "product berhasil dibuat",
  "data": {
    "id": 1,
    "sku": "Contoh SKU",
    "barcode": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "product_type": "Contoh Product Type",
    "category_id": 1,
    "brand_id": 1,
    "unit_id": 1,
    "is_tracked_serial": true,
    "is_tracked_batch": true,
    "is_recipe": true,
    "requires_prescription": true,
    "is_preorder": true,
    "preorder_lead_time_days": 1,
    "min_stock_alert": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/products/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail product",
  "data": {
    "id": 1,
    "sku": "Contoh SKU",
    "barcode": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "product_type": "Contoh Product Type",
    "category_id": 1,
    "brand_id": 1,
    "unit_id": 1,
    "is_tracked_serial": true,
    "is_tracked_batch": true,
    "is_recipe": true,
    "requires_prescription": true,
    "is_preorder": true,
    "preorder_lead_time_days": 1,
    "min_stock_alert": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/products/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:product:update`.

**Contoh payload**

```json
{
  "sku": "Contoh SKU",
  "barcode": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "product_type": "Contoh Product Type",
  "category_id": 1,
  "brand_id": 1,
  "unit_id": 1,
  "is_tracked_serial": true,
  "is_tracked_batch": true,
  "is_recipe": true,
  "requires_prescription": true,
  "is_preorder": true,
  "preorder_lead_time_days": 1,
  "min_stock_alert": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/products/:id`

Menghapus data secara permanen. Memerlukan permission `master:product:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "product berhasil dihapus"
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
