# System Parameters — Modul `master.system_parameters`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `system_parameters` |
| Route prefix | `/api/v1/master/system-parameters` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:system_parameter:create` |
| Permission read | `master:system_parameter:read` |
| Permission update | `master:system_parameter:update` |
| Permission delete | `master:system_parameter:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `param_key` | `character varying` | Tidak | - | - |
| `param_value` | `text` | Ya | - | - |
| `data_type` | `character varying` | Tidak | - | - |
| `description` | `text` | Ya | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    system_parameters {
        int4 id PK
        varchar param_key
        text param_value
        varchar data_type
        text description
        bool is_active
        timestamptz created_at
        timestamptz updated_at
    }
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (System Parameters)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as SystemParameter Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/system-parameters
    AX->>RL: GET /api/v1/master/system-parameters?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:system_parameter:read sesuai outlet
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

### 1. `GET /api/v1/master/system-parameters`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `param_key`, `param_value`, `data_type`, `description`, `is_active`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/system-parameters?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar system parameter",
  "data": [
    {
      "id": 1,
      "param_key": "Contoh Param Key",
      "param_value": "Contoh Param Value",
      "data_type": "Contoh Data Type",
      "description": "Contoh Description",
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

### 2. `POST /api/v1/master/system-parameters`

Membuat data baru. Memerlukan permission `master:system_parameter:create`.

**Contoh payload**

```json
{
  "param_key": "Contoh Param Key",
  "param_value": "Contoh Param Value",
  "data_type": "Contoh Data Type",
  "description": "Contoh Description",
  "is_active": true
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "system parameter berhasil dibuat",
  "data": {
    "id": 1,
    "param_key": "Contoh Param Key",
    "param_value": "Contoh Param Value",
    "data_type": "Contoh Data Type",
    "description": "Contoh Description",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/system-parameters/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail system parameter",
  "data": {
    "id": 1,
    "param_key": "Contoh Param Key",
    "param_value": "Contoh Param Value",
    "data_type": "Contoh Data Type",
    "description": "Contoh Description",
    "is_active": true,
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/system-parameters/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:system_parameter:update`.

**Contoh payload**

```json
{
  "param_key": "Contoh Param Key",
  "param_value": "Contoh Param Value",
  "data_type": "Contoh Data Type",
  "description": "Contoh Description",
  "is_active": true
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/system-parameters/:id`

Menghapus data secara permanen. Memerlukan permission `master:system_parameter:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "system parameter berhasil dihapus"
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
