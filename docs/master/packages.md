# Packages & Bundles — Modul `master.packages`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `packages` |
| Route prefix | `/api/v1/master/packages` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:package:create` |
| Permission read | `master:package:read` |
| Permission update | `master:package:update` |
| Permission delete | `master:package:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `code` | `character varying` | Tidak | - | - |
| `name` | `character varying` | Tidak | - | - |
| `description` | `text` | Ya | - | - |
| `category_id` | `integer` | Ya | - | master.catalog_categories (category_id) |
| `validity_months` | `integer` | Ya | - | - |
| `is_shareable` | `boolean` | Tidak | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    packages {
        int4 id PK
        varchar code
        varchar name
        text description
        int4 category_id FK
        int4 validity_months
        bool is_shareable
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    catalog_categories ||--o{ packages : "category_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Packages & Bundles)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Package Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/packages
    AX->>RL: GET /api/v1/master/packages?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:package:read sesuai outlet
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

### 1. `GET /api/v1/master/packages`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `code`, `name`, `description`, `category_id`, `validity_months`, `is_shareable`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `category_id` | integer | Tidak | Filter presisi kolom category_id. |
| `is_shareable` | boolean | Tidak | Filter presisi kolom is_shareable. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/packages?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar package",
  "data": [
    {
      "id": 1,
      "code": "CODE-001",
      "name": "Contoh Name",
      "description": "Contoh Description",
      "category_id": 1,
      "validity_months": 1,
      "is_shareable": true,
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

### 2. `POST /api/v1/master/packages`

Membuat data baru. Memerlukan permission `master:package:create`.

**Contoh payload**

```json
{
  "code": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "category_id": 1,
  "validity_months": 1,
  "is_shareable": true,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "package berhasil dibuat",
  "data": {
    "id": 1,
    "code": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "category_id": 1,
    "validity_months": 1,
    "is_shareable": true,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/packages/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail package",
  "data": {
    "id": 1,
    "code": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "category_id": 1,
    "validity_months": 1,
    "is_shareable": true,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/packages/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:package:update`.

**Contoh payload**

```json
{
  "code": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "category_id": 1,
  "validity_months": 1,
  "is_shareable": true,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/packages/:id`

Menghapus data secara permanen. Memerlukan permission `master:package:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "package berhasil dihapus"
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
