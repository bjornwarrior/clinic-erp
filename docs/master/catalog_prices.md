# Catalog Prices — Modul `master.catalog_prices`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `catalog_prices` |
| Route prefix | `/api/v1/master/catalog-prices` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:catalog_price:create` |
| Permission read | `master:catalog_price:read` |
| Permission update | `master:catalog_price:update` |
| Permission delete | `master:catalog_price:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `item_type` | `character varying` | Tidak | - | - |
| `product_id` | `integer` | Ya | - | master.products (product_id) |
| `treatment_id` | `integer` | Ya | - | master.treatments (treatment_id) |
| `administration_fee_id` | `integer` | Ya | - | master.administration_fees (administration_fee_id) |
| `package_id` | `integer` | Ya | - | master.packages (package_id) |
| `membership_id` | `integer` | Ya | - | master.memberships (membership_id) |
| `outlet_id` | `integer` | Ya | - | master.outlets (outlet_id) |
| `currency_id` | `integer` | Tidak | - | master.currencies (currency_id) |
| `tax_rate_id` | `integer` | Ya | - | master.tax_rates (tax_rate_id) |
| `is_tax_inclusive` | `boolean` | Tidak | - | - |
| `regular_price` | `numeric` | Tidak | - | - |
| `bottom_price` | `numeric` | Tidak | - | - |
| `effective_from` | `timestamp with time zone` | Tidak | - | - |
| `effective_to` | `timestamp with time zone` | Ya | - | - |
| `change_reason` | `text` | Ya | - | - |
| `updated_by_user_id` | `uuid` | Ya | - | iam.users (updated_by_user_id) |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    catalog_prices {
        int4 id PK
        varchar item_type
        int4 product_id FK
        int4 treatment_id FK
        int4 administration_fee_id FK
        int4 package_id FK
        int4 membership_id FK
        int4 outlet_id FK
        int4 currency_id FK
        int4 tax_rate_id FK
        bool is_tax_inclusive
        numeric regular_price
        numeric bottom_price
        timestamptz effective_from
        timestamptz effective_to
        text change_reason
        uuid updated_by_user_id FK
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    users ||--o{ catalog_prices : "updated_by_user_id"
    products ||--o{ catalog_prices : "product_id"
    treatments ||--o{ catalog_prices : "treatment_id"
    administration_fees ||--o{ catalog_prices : "administration_fee_id"
    packages ||--o{ catalog_prices : "package_id"
    memberships ||--o{ catalog_prices : "membership_id"
    outlets ||--o{ catalog_prices : "outlet_id"
    currencies ||--o{ catalog_prices : "currency_id"
    tax_rates ||--o{ catalog_prices : "tax_rate_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Catalog Prices)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as CatalogPrice Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/catalog-prices
    AX->>RL: GET /api/v1/master/catalog-prices?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:catalog_price:read sesuai outlet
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

### 1. `GET /api/v1/master/catalog-prices`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `item_type`, `product_id`, `treatment_id`, `administration_fee_id`, `package_id`, `membership_id`, `outlet_id`, `currency_id`, `tax_rate_id`, `is_tax_inclusive`, `regular_price`, `bottom_price`, `effective_from`, `effective_to`, `change_reason`, `updated_by_user_id`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `product_id` | integer | Tidak | Filter presisi kolom product_id. |
| `treatment_id` | integer | Tidak | Filter presisi kolom treatment_id. |
| `administration_fee_id` | integer | Tidak | Filter presisi kolom administration_fee_id. |
| `package_id` | integer | Tidak | Filter presisi kolom package_id. |
| `membership_id` | integer | Tidak | Filter presisi kolom membership_id. |
| `outlet_id` | integer | Tidak | Filter presisi kolom outlet_id. |
| `currency_id` | integer | Tidak | Filter presisi kolom currency_id. |
| `tax_rate_id` | integer | Tidak | Filter presisi kolom tax_rate_id. |
| `is_tax_inclusive` | boolean | Tidak | Filter presisi kolom is_tax_inclusive. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/catalog-prices?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar catalog price",
  "data": [
    {
      "id": 1,
      "item_type": "Contoh Item Type",
      "product_id": 1,
      "treatment_id": 1,
      "administration_fee_id": 1,
      "package_id": 1,
      "membership_id": 1,
      "outlet_id": 1,
      "currency_id": 1,
      "tax_rate_id": 1,
      "is_tax_inclusive": true,
      "regular_price": 1,
      "bottom_price": 1,
      "effective_from": "2026-01-01T00:00:00Z",
      "effective_to": "2026-01-01T00:00:00Z",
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

### 2. `POST /api/v1/master/catalog-prices`

Membuat data baru. Memerlukan permission `master:catalog_price:create`.

**Contoh payload**

```json
{
  "item_type": "Contoh Item Type",
  "product_id": 1,
  "treatment_id": 1,
  "administration_fee_id": 1,
  "package_id": 1,
  "membership_id": 1,
  "outlet_id": 1,
  "currency_id": 1,
  "tax_rate_id": 1,
  "is_tax_inclusive": true,
  "regular_price": 1,
  "bottom_price": 1,
  "effective_from": "2026-01-01T00:00:00Z",
  "effective_to": "2026-01-01T00:00:00Z",
  "change_reason": "Contoh Change Reason",
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "catalog price berhasil dibuat",
  "data": {
    "id": 1,
    "item_type": "Contoh Item Type",
    "product_id": 1,
    "treatment_id": 1,
    "administration_fee_id": 1,
    "package_id": 1,
    "membership_id": 1,
    "outlet_id": 1,
    "currency_id": 1,
    "tax_rate_id": 1,
    "is_tax_inclusive": true,
    "regular_price": 1,
    "bottom_price": 1,
    "effective_from": "2026-01-01T00:00:00Z",
    "effective_to": "2026-01-01T00:00:00Z",
    "change_reason": "Contoh Change Reason",
    "updated_by_user_id": "00000000-0000-0000-0000-000000000001",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/catalog-prices/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail catalog price",
  "data": {
    "id": 1,
    "item_type": "Contoh Item Type",
    "product_id": 1,
    "treatment_id": 1,
    "administration_fee_id": 1,
    "package_id": 1,
    "membership_id": 1,
    "outlet_id": 1,
    "currency_id": 1,
    "tax_rate_id": 1,
    "is_tax_inclusive": true,
    "regular_price": 1,
    "bottom_price": 1,
    "effective_from": "2026-01-01T00:00:00Z",
    "effective_to": "2026-01-01T00:00:00Z",
    "change_reason": "Contoh Change Reason",
    "updated_by_user_id": "00000000-0000-0000-0000-000000000001",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/catalog-prices/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:catalog_price:update`.

**Contoh payload**

```json
{
  "item_type": "Contoh Item Type",
  "product_id": 1,
  "treatment_id": 1,
  "administration_fee_id": 1,
  "package_id": 1,
  "membership_id": 1,
  "outlet_id": 1,
  "currency_id": 1,
  "tax_rate_id": 1,
  "is_tax_inclusive": true,
  "regular_price": 1,
  "bottom_price": 1,
  "effective_from": "2026-01-01T00:00:00Z",
  "effective_to": "2026-01-01T00:00:00Z",
  "change_reason": "Contoh Change Reason",
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/catalog-prices/:id`

Menghapus data secara permanen. Memerlukan permission `master:catalog_price:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "catalog price berhasil dihapus"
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
