# Membership Benefits — Modul `master.membership_benefits`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `membership_benefits` |
| Route prefix | `/api/v1/master/membership-benefits` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:membership_benefit:create` |
| Permission read | `master:membership_benefit:read` |
| Permission update | `master:membership_benefit:update` |
| Permission delete | `master:membership_benefit:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `membership_id` | `integer` | Tidak | - | master.memberships (membership_id) |
| `code` | `character varying` | Tidak | - | - |
| `name` | `character varying` | Tidak | - | - |
| `description` | `text` | Ya | - | - |
| `cycle_number` | `integer` | Ya | - | - |
| `quota_per_cycle` | `numeric` | Tidak | - | - |
| `unit_id` | `integer` | Tidak | - | master.units (unit_id) |
| `allocated_price_per_quota` | `numeric` | Tidak | - | - |
| `sort_order` | `smallint` | Tidak | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    membership_benefits {
        int4 id PK
        int4 membership_id FK
        varchar code
        varchar name
        text description
        int4 cycle_number
        numeric quota_per_cycle
        int4 unit_id FK
        numeric allocated_price_per_quota
        int2 sort_order
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    memberships ||--o{ membership_benefits : "membership_id"
    units ||--o{ membership_benefits : "unit_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Membership Benefits)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as MembershipBenefit Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/membership-benefits
    AX->>RL: GET /api/v1/master/membership-benefits?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:membership_benefit:read sesuai outlet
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

### 1. `GET /api/v1/master/membership-benefits`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `membership_id`, `code`, `name`, `description`, `cycle_number`, `quota_per_cycle`, `unit_id`, `allocated_price_per_quota`, `sort_order`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `membership_id` | integer | Tidak | Filter presisi kolom membership_id. |
| `unit_id` | integer | Tidak | Filter presisi kolom unit_id. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/membership-benefits?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar membership benefit",
  "data": [
    {
      "id": 1,
      "membership_id": 1,
      "code": "CODE-001",
      "name": "Contoh Name",
      "description": "Contoh Description",
      "cycle_number": 1,
      "quota_per_cycle": 1,
      "unit_id": 1,
      "allocated_price_per_quota": 1,
      "sort_order": 1,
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

### 2. `POST /api/v1/master/membership-benefits`

Membuat data baru. Memerlukan permission `master:membership_benefit:create`.

**Contoh payload**

```json
{
  "membership_id": 1,
  "code": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "cycle_number": 1,
  "quota_per_cycle": 1,
  "unit_id": 1,
  "allocated_price_per_quota": 1,
  "sort_order": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "membership benefit berhasil dibuat",
  "data": {
    "id": 1,
    "membership_id": 1,
    "code": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "cycle_number": 1,
    "quota_per_cycle": 1,
    "unit_id": 1,
    "allocated_price_per_quota": 1,
    "sort_order": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/membership-benefits/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail membership benefit",
  "data": {
    "id": 1,
    "membership_id": 1,
    "code": "CODE-001",
    "name": "Contoh Name",
    "description": "Contoh Description",
    "cycle_number": 1,
    "quota_per_cycle": 1,
    "unit_id": 1,
    "allocated_price_per_quota": 1,
    "sort_order": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/membership-benefits/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:membership_benefit:update`.

**Contoh payload**

```json
{
  "membership_id": 1,
  "code": "CODE-001",
  "name": "Contoh Name",
  "description": "Contoh Description",
  "cycle_number": 1,
  "quota_per_cycle": 1,
  "unit_id": 1,
  "allocated_price_per_quota": 1,
  "sort_order": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/membership-benefits/:id`

Menghapus data secara permanen. Memerlukan permission `master:membership_benefit:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "membership benefit berhasil dihapus"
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
