# Regions & Areas — Modul `master.regions`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `regions` |
| Route prefix | `/api/v1/master/regions` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:region:create` |
| Permission read | `master:region:read` |
| Permission update | `master:region:update` |
| Permission delete | `master:region:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `parent_id` | `integer` | Ya | - | master.regions (parent_id) |
| `region_type` | `character varying` | Tidak | - | - |
| `code` | `character varying` | Ya | - | - |
| `name` | `character varying` | Tidak | - | - |
| `postal_code` | `character varying` | Ya | - | - |
| `country_id` | `integer` | Tidak | - | master.countries (country_id) |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    regions {
        int4 id PK
        int4 parent_id FK
        varchar region_type
        varchar code
        varchar name
        varchar postal_code
        int4 country_id FK
        bool is_active
        timestamptz created_at
    }
    regions ||--o{ regions : "parent_id"
    countries ||--o{ regions : "country_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Regions & Areas)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Region Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/regions
    AX->>RL: GET /api/v1/master/regions?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:region:read sesuai outlet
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

### 1. `GET /api/v1/master/regions`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `parent_id`, `region_type`, `code`, `name`, `postal_code`, `country_id`, `is_active`, `created_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `parent_id` | integer | Tidak | Filter presisi kolom parent_id. |
| `country_id` | integer | Tidak | Filter presisi kolom country_id. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/regions?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar region",
  "data": [
    {
      "id": 1,
      "parent_id": 1,
      "region_type": "Contoh Region Type",
      "code": "CODE-001",
      "name": "Contoh Name",
      "postal_code": "CODE-001",
      "country_id": 1,
      "is_active": true,
      "created_at": "2026-01-01T00:00:00Z"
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

### 2. `POST /api/v1/master/regions`

Membuat data baru. Memerlukan permission `master:region:create`.

**Contoh payload**

```json
{
  "parent_id": 1,
  "region_type": "Contoh Region Type",
  "code": "CODE-001",
  "name": "Contoh Name",
  "postal_code": "CODE-001",
  "country_id": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "region berhasil dibuat",
  "data": {
    "id": 1,
    "parent_id": 1,
    "region_type": "Contoh Region Type",
    "code": "CODE-001",
    "name": "Contoh Name",
    "postal_code": "CODE-001",
    "country_id": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/regions/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail region",
  "data": {
    "id": 1,
    "parent_id": 1,
    "region_type": "Contoh Region Type",
    "code": "CODE-001",
    "name": "Contoh Name",
    "postal_code": "CODE-001",
    "country_id": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/regions/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:region:update`.

**Contoh payload**

```json
{
  "parent_id": 1,
  "region_type": "Contoh Region Type",
  "code": "CODE-001",
  "name": "Contoh Name",
  "postal_code": "CODE-001",
  "country_id": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/regions/:id`

Menghapus data secara permanen. Memerlukan permission `master:region:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "region berhasil dihapus"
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
