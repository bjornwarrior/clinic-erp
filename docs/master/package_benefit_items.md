# Package Benefit Items — Modul `master.package_benefit_items`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `package_benefit_items` |
| Route prefix | `/api/v1/master/package-benefit-items` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:package_benefit_item:create` |
| Permission read | `master:package_benefit_item:read` |
| Permission update | `master:package_benefit_item:update` |
| Permission delete | `master:package_benefit_item:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `package_benefit_id` | `integer` | Tidak | - | master.package_benefits (package_benefit_id) |
| `item_type` | `character varying` | Tidak | - | - |
| `treatment_id` | `integer` | Ya | - | master.treatments (treatment_id) |
| `product_id` | `integer` | Ya | - | master.products (product_id) |
| `quota_weight` | `numeric` | Tidak | - | - |
| `override_allocated_price` | `numeric` | Ya | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    package_benefit_items {
        int4 id PK
        int4 package_benefit_id FK
        varchar item_type
        int4 treatment_id FK
        int4 product_id FK
        numeric quota_weight
        numeric override_allocated_price
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    package_benefits ||--o{ package_benefit_items : "package_benefit_id"
    treatments ||--o{ package_benefit_items : "treatment_id"
    products ||--o{ package_benefit_items : "product_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Package Benefit Items)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as PackageBenefitItem Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/package-benefit-items
    AX->>RL: GET /api/v1/master/package-benefit-items?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:package_benefit_item:read sesuai outlet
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

### 1. `GET /api/v1/master/package-benefit-items`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `package_benefit_id`, `item_type`, `treatment_id`, `product_id`, `quota_weight`, `override_allocated_price`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `package_benefit_id` | integer | Tidak | Filter presisi kolom package_benefit_id. |
| `treatment_id` | integer | Tidak | Filter presisi kolom treatment_id. |
| `product_id` | integer | Tidak | Filter presisi kolom product_id. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/package-benefit-items?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar package benefit item",
  "data": [
    {
      "id": 1,
      "package_benefit_id": 1,
      "item_type": "Contoh Item Type",
      "treatment_id": 1,
      "product_id": 1,
      "quota_weight": 1,
      "override_allocated_price": 1,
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

### 2. `POST /api/v1/master/package-benefit-items`

Membuat data baru. Memerlukan permission `master:package_benefit_item:create`.

**Contoh payload**

```json
{
  "package_benefit_id": 1,
  "item_type": "Contoh Item Type",
  "treatment_id": 1,
  "product_id": 1,
  "quota_weight": 1,
  "override_allocated_price": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "package benefit item berhasil dibuat",
  "data": {
    "id": 1,
    "package_benefit_id": 1,
    "item_type": "Contoh Item Type",
    "treatment_id": 1,
    "product_id": 1,
    "quota_weight": 1,
    "override_allocated_price": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/package-benefit-items/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail package benefit item",
  "data": {
    "id": 1,
    "package_benefit_id": 1,
    "item_type": "Contoh Item Type",
    "treatment_id": 1,
    "product_id": 1,
    "quota_weight": 1,
    "override_allocated_price": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/package-benefit-items/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:package_benefit_item:update`.

**Contoh payload**

```json
{
  "package_benefit_id": 1,
  "item_type": "Contoh Item Type",
  "treatment_id": 1,
  "product_id": 1,
  "quota_weight": 1,
  "override_allocated_price": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/package-benefit-items/:id`

Menghapus data secara permanen. Memerlukan permission `master:package_benefit_item:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "package benefit item berhasil dihapus"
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
