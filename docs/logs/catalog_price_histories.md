# Catalog Price Histories — Modul `logs.catalog_price_histories`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `logs` |
| Tabel | `catalog_price_histories` |
| Route prefix | `/api/v1/logs/catalog-price-histories` |
| Soft delete | Tidak (hard delete) |
| Permission create | `logs:catalog_price_history:create` |
| Permission read | `logs:catalog_price_history:read` |
| Permission update | `logs:catalog_price_history:update` |
| Permission delete | `logs:catalog_price_history:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | Tidak | Ya | - |
| `catalog_price_id` | `integer` | Tidak | - | - |
| `item_type` | `character varying` | Tidak | - | - |
| `product_id` | `integer` | Ya | - | master.products (product_id) |
| `treatment_id` | `integer` | Ya | - | master.treatments (treatment_id) |
| `administration_fee_id` | `integer` | Ya | - | master.administration_fees (administration_fee_id) |
| `package_id` | `integer` | Ya | - | master.packages (package_id) |
| `membership_id` | `integer` | Ya | - | master.memberships (membership_id) |
| `outlet_id` | `integer` | Ya | - | master.outlets (outlet_id) |
| `action_type` | `character varying` | Tidak | - | - |
| `old_regular_price` | `numeric` | Ya | - | - |
| `new_regular_price` | `numeric` | Tidak | - | - |
| `old_bottom_price` | `numeric` | Ya | - | - |
| `new_bottom_price` | `numeric` | Tidak | - | - |
| `effective_from` | `timestamp with time zone` | Tidak | - | - |
| `change_reason` | `text` | Ya | - | - |
| `changed_by_user_id` | `uuid` | Ya | - | iam.users (changed_by_user_id) |
| `changed_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    catalog_price_histories {
        int8 id PK
        int4 catalog_price_id
        varchar item_type
        int4 product_id FK
        int4 treatment_id FK
        int4 administration_fee_id FK
        int4 package_id FK
        int4 membership_id FK
        int4 outlet_id FK
        varchar action_type
        numeric old_regular_price
        numeric new_regular_price
        numeric old_bottom_price
        numeric new_bottom_price
        timestamptz effective_from
        text change_reason
        uuid changed_by_user_id FK
        timestamptz changed_at
    }
    products ||--o{ catalog_price_histories : "product_id"
    treatments ||--o{ catalog_price_histories : "treatment_id"
    administration_fees ||--o{ catalog_price_histories : "administration_fee_id"
    packages ||--o{ catalog_price_histories : "package_id"
    memberships ||--o{ catalog_price_histories : "membership_id"
    outlets ||--o{ catalog_price_histories : "outlet_id"
    users ||--o{ catalog_price_histories : "changed_by_user_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Catalog Price Histories)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as CatalogPriceHistory Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /logs/catalog-price-histories
    AX->>RL: GET /api/v1/logs/catalog-price-histories?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission logs:catalog_price_history:read sesuai outlet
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

### 1. `GET /api/v1/logs/catalog-price-histories`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `catalog_price_id`, `item_type`, `product_id`, `treatment_id`, `administration_fee_id`, `package_id`, `membership_id`, `outlet_id`, `action_type`, `old_regular_price`, `new_regular_price`, `old_bottom_price`, `new_bottom_price`, `effective_from`, `change_reason`, `changed_by_user_id`, `changed_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `product_id` | integer | Tidak | Filter presisi kolom product_id. |
| `treatment_id` | integer | Tidak | Filter presisi kolom treatment_id. |
| `administration_fee_id` | integer | Tidak | Filter presisi kolom administration_fee_id. |
| `package_id` | integer | Tidak | Filter presisi kolom package_id. |
| `membership_id` | integer | Tidak | Filter presisi kolom membership_id. |
| `outlet_id` | integer | Tidak | Filter presisi kolom outlet_id. |

**Contoh request**

```http
GET /api/v1/logs/catalog-price-histories?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar catalog price history",
  "data": [
    {
      "id": 1,
      "catalog_price_id": 1,
      "item_type": "Contoh Item Type",
      "product_id": 1,
      "treatment_id": 1,
      "administration_fee_id": 1,
      "package_id": 1,
      "membership_id": 1,
      "outlet_id": 1,
      "action_type": "Contoh Action Type",
      "old_regular_price": 1,
      "new_regular_price": 1,
      "old_bottom_price": 1,
      "new_bottom_price": 1,
      "effective_from": "2026-01-01T00:00:00Z",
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

### 2. `POST /api/v1/logs/catalog-price-histories`

Membuat data baru. Memerlukan permission `logs:catalog_price_history:create`.

**Contoh payload**

```json
{
  "catalog_price_id": 1,
  "item_type": "Contoh Item Type",
  "product_id": 1,
  "treatment_id": 1,
  "administration_fee_id": 1,
  "package_id": 1,
  "membership_id": 1,
  "outlet_id": 1,
  "action_type": "Contoh Action Type",
  "old_regular_price": 1,
  "new_regular_price": 1,
  "old_bottom_price": 1,
  "new_bottom_price": 1,
  "effective_from": "2026-01-01T00:00:00Z",
  "change_reason": "Contoh Change Reason",
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "catalog price history berhasil dibuat",
  "data": {
    "id": 1,
    "catalog_price_id": 1,
    "item_type": "Contoh Item Type",
    "product_id": 1,
    "treatment_id": 1,
    "administration_fee_id": 1,
    "package_id": 1,
    "membership_id": 1,
    "outlet_id": 1,
    "action_type": "Contoh Action Type",
    "old_regular_price": 1,
    "new_regular_price": 1,
    "old_bottom_price": 1,
    "new_bottom_price": 1,
    "effective_from": "2026-01-01T00:00:00Z",
    "change_reason": "Contoh Change Reason",
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/logs/catalog-price-histories/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail catalog price history",
  "data": {
    "id": 1,
    "catalog_price_id": 1,
    "item_type": "Contoh Item Type",
    "product_id": 1,
    "treatment_id": 1,
    "administration_fee_id": 1,
    "package_id": 1,
    "membership_id": 1,
    "outlet_id": 1,
    "action_type": "Contoh Action Type",
    "old_regular_price": 1,
    "new_regular_price": 1,
    "old_bottom_price": 1,
    "new_bottom_price": 1,
    "effective_from": "2026-01-01T00:00:00Z",
    "change_reason": "Contoh Change Reason",
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/logs/catalog-price-histories/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `logs:catalog_price_history:update`.

**Contoh payload**

```json
{
  "catalog_price_id": 1,
  "item_type": "Contoh Item Type",
  "product_id": 1,
  "treatment_id": 1,
  "administration_fee_id": 1,
  "package_id": 1,
  "membership_id": 1,
  "outlet_id": 1,
  "action_type": "Contoh Action Type",
  "old_regular_price": 1,
  "new_regular_price": 1,
  "old_bottom_price": 1,
  "new_bottom_price": 1,
  "effective_from": "2026-01-01T00:00:00Z",
  "change_reason": "Contoh Change Reason",
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/logs/catalog-price-histories/:id`

Menghapus data secara permanen. Memerlukan permission `logs:catalog_price_history:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "catalog price history berhasil dihapus"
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
