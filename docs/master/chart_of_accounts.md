# Chart of Accounts — Modul `master.chart_of_accounts`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `chart_of_accounts` |
| Route prefix | `/api/v1/master/chart-of-accounts` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:chart_of_account:create` |
| Permission read | `master:chart_of_account:read` |
| Permission update | `master:chart_of_account:update` |
| Permission delete | `master:chart_of_account:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `account_code` | `character varying` | Tidak | - | - |
| `account_name` | `character varying` | Tidak | - | - |
| `account_type` | `character varying` | Tidak | - | - |
| `is_posting` | `boolean` | Tidak | - | - |
| `parent_id` | `integer` | Ya | - | master.chart_of_accounts (parent_id) |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    chart_of_accounts {
        int4 id PK
        varchar account_code
        varchar account_name
        varchar account_type
        bool is_posting
        int4 parent_id FK
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
    chart_of_accounts ||--o{ chart_of_accounts : "parent_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Chart of Accounts)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as ChartOfAccount Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/chart-of-accounts
    AX->>RL: GET /api/v1/master/chart-of-accounts?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:chart_of_account:read sesuai outlet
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

### 1. `GET /api/v1/master/chart-of-accounts`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `account_code`, `account_name`, `account_type`, `is_posting`, `parent_id`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `is_posting` | boolean | Tidak | Filter presisi kolom is_posting. |
| `parent_id` | integer | Tidak | Filter presisi kolom parent_id. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/chart-of-accounts?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar chart of account",
  "data": [
    {
      "id": 1,
      "account_code": "CODE-001",
      "account_name": "Contoh Account Name",
      "account_type": "Contoh Account Type",
      "is_posting": true,
      "parent_id": 1,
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

### 2. `POST /api/v1/master/chart-of-accounts`

Membuat data baru. Memerlukan permission `master:chart_of_account:create`.

**Contoh payload**

```json
{
  "account_code": "CODE-001",
  "account_name": "Contoh Account Name",
  "account_type": "Contoh Account Type",
  "is_posting": true,
  "parent_id": 1,
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "chart of account berhasil dibuat",
  "data": {
    "id": 1,
    "account_code": "CODE-001",
    "account_name": "Contoh Account Name",
    "account_type": "Contoh Account Type",
    "is_posting": true,
    "parent_id": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/chart-of-accounts/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail chart of account",
  "data": {
    "id": 1,
    "account_code": "CODE-001",
    "account_name": "Contoh Account Name",
    "account_type": "Contoh Account Type",
    "is_posting": true,
    "parent_id": 1,
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/chart-of-accounts/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:chart_of_account:update`.

**Contoh payload**

```json
{
  "account_code": "CODE-001",
  "account_name": "Contoh Account Name",
  "account_type": "Contoh Account Type",
  "is_posting": true,
  "parent_id": 1,
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/chart-of-accounts/:id`

Menghapus data secara permanen. Memerlukan permission `master:chart_of_account:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "chart of account berhasil dihapus"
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
