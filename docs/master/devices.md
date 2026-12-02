# Hardware Devices — Modul `master.devices`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `master` |
| Tabel | `devices` |
| Route prefix | `/api/v1/master/devices` |
| Soft delete | Tidak (hard delete) |
| Permission create | `master:device:create` |
| Permission read | `master:device:read` |
| Permission update | `master:device:update` |
| Permission delete | `master:device:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `integer` | Tidak | Ya | - |
| `outlet_id` | `integer` | Tidak | - | master.outlets (outlet_id) |
| `device_code` | `character varying` | Tidak | - | - |
| `device_name` | `character varying` | Tidak | - | - |
| `device_type` | `character varying` | Tidak | - | - |
| `serial_number` | `character varying` | Ya | - | - |
| `is_active` | `boolean` | Tidak | - | - |
| `last_seen_at` | `timestamp with time zone` | Ya | - | - |
| `created_at` | `timestamp with time zone` | Tidak | - | - |
| `updated_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    devices {
        int4 id PK
        int4 outlet_id FK
        varchar device_code
        varchar device_name
        varchar device_type
        varchar serial_number
        bool is_active
        timestamptz last_seen_at
        timestamptz created_at
        timestamptz updated_at
    }
    outlets ||--o{ devices : "outlet_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Hardware Devices)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as Device Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /master/devices
    AX->>RL: GET /api/v1/master/devices?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission master:device:read sesuai outlet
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

### 1. `GET /api/v1/master/devices`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `outlet_id`, `device_code`, `device_name`, `device_type`, `serial_number`, `is_active`, `last_seen_at`, `created_at`, `updated_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |
| `outlet_id` | integer | Tidak | Filter presisi kolom outlet_id. |
| `is_active` | boolean | Tidak | Filter presisi kolom is_active. |

**Contoh request**

```http
GET /api/v1/master/devices?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar device",
  "data": [
    {
      "id": 1,
      "outlet_id": 1,
      "device_code": "CODE-001",
      "device_name": "Contoh Device Name",
      "device_type": "Contoh Device Type",
      "serial_number": "Contoh Serial Number",
      "is_active": true,
      "last_seen_at": "2026-01-01T00:00:00Z",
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

### 2. `POST /api/v1/master/devices`

Membuat data baru. Memerlukan permission `master:device:create`.

**Contoh payload**

```json
{
  "outlet_id": 1,
  "device_code": "CODE-001",
  "device_name": "Contoh Device Name",
  "device_type": "Contoh Device Type",
  "serial_number": "Contoh Serial Number",
  "is_active": true,
  "last_seen_at": "2026-01-01T00:00:00Z"
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "device berhasil dibuat",
  "data": {
    "id": 1,
    "outlet_id": 1,
    "device_code": "CODE-001",
    "device_name": "Contoh Device Name",
    "device_type": "Contoh Device Type",
    "serial_number": "Contoh Serial Number",
    "is_active": true,
    "last_seen_at": "2026-01-01T00:00:00Z",
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/master/devices/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail device",
  "data": {
    "id": 1,
    "outlet_id": 1,
    "device_code": "CODE-001",
    "device_name": "Contoh Device Name",
    "device_type": "Contoh Device Type",
    "serial_number": "Contoh Serial Number",
    "is_active": true,
    "last_seen_at": "2026-01-01T00:00:00Z",
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/master/devices/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `master:device:update`.

**Contoh payload**

```json
{
  "outlet_id": 1,
  "device_code": "CODE-001",
  "device_name": "Contoh Device Name",
  "device_type": "Contoh Device Type",
  "serial_number": "Contoh Serial Number",
  "is_active": true,
  "last_seen_at": "2026-01-01T00:00:00Z"
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/master/devices/:id`

Menghapus data secara permanen. Memerlukan permission `master:device:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "device berhasil dihapus"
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
