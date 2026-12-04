# Vendors & Suppliers — Modul `master.vendors`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `vendors` |
| Route prefix | `/api/v1/master/vendors` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:vendor:create` |
| Permission read | `master:vendor:read` |
| Permission update | `master:vendor:update` |
| Permission delete | `master:vendor:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `vendor_code` | `character varying` | Tidak | - | - |
| `name` | `character varying` | Tidak | - | - |
| `vendor_type` | `character varying` | Tidak | - | - |
| `tax_id_number` | `character varying` | Ya | - | - |
| `phone` | `character varying` | Ya | - | - |
| `email` | `character varying` | Ya | - | - |
| `address` | `text` | Ya | - | - |
| `payment_terms_days` | `integer` | Tidak | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    vendors {
        int4 id PK
        varchar vendor_code
        varchar name
        varchar vendor_type
        varchar tax_id_number
        varchar phone
        varchar email
        text address
        int4 payment_terms_days
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Vendors & Suppliers)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Vendor Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/vendors
    AX->>RL: GET /api/v1/master/vendors?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:vendor:read sesuai outlet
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

### 1. `GET /api/v1/master/vendors`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `vendor_code`, `name`, `vendor_type`, `tax_id_number`, `phone`, `email`, `address`, `payment_terms_days`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/vendors?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar vendor",
  "data": [
    {
      "id": 1,
      "vendor_code": "CODE-001",
      "name": "Contoh Name",
      "vendor_type": "Contoh Vendor Type",
      "tax_id_number": "Contoh Tax ID Number",
      "phone": "08123456789",
      "email": "admin@example.com",
      "address": "Contoh Address",
      "payment_terms_days": 1,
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

### 2. `POST /api/v1/master/vendors`

Membuat data baru. Memerlukan permission `master:vendor:create`.

**Contoh payload**

```json
{
  "vendor_code": "CODE-001",
  "name": "Contoh Name",
  "vendor_type": "Contoh Vendor Type",
  "tax_id_number": "Contoh Tax ID Number",
  "phone": "08123456789",
  "email": "admin@example.com",
  "address": "Contoh Address",
  "payment_terms_days": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "vendor berhasil dibuat",
  "data": {
    "id": 1,
    "vendor_code": "CODE-001",
    "name": "Contoh Name",
    "vendor_type": "Contoh Vendor Type",
    "tax_id_number": "Contoh Tax ID Number",
    "phone": "08123456789",
    "email": "admin@example.com",
    "address": "Contoh Address",
    "payment_terms_days": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/vendors/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail vendor",
  "data": {
    "id": 1,
    "vendor_code": "CODE-001",
    "name": "Contoh Name",
    "vendor_type": "Contoh Vendor Type",
    "tax_id_number": "Contoh Tax ID Number",
    "phone": "08123456789",
    "email": "admin@example.com",
    "address": "Contoh Address",
    "payment_terms_days": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/vendors/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:vendor:update`.

**Contoh payload**

```json
{
  "vendor_code": "CODE-001",
  "name": "Contoh Name",
  "vendor_type": "Contoh Vendor Type",
  "tax_id_number": "Contoh Tax ID Number",
  "phone": "08123456789",
  "email": "admin@example.com",
  "address": "Contoh Address",
  "payment_terms_days": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/vendors/:id`

Menghapus data secara permanen. Memerlukan permission `master:vendor:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "vendor berhasil dihapus"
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
