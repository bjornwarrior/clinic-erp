# Catalog Structure Histories — Modul `logs.catalog_structure_histories`

> Dokumentasi ini di-generate otomatis oleh `backend/gen`. Jalankan ulang generator jika struktur tabel berubah.

## Ringkasan Modul

| Atribut | Nilai |
| --- | --- |
| Schema PostgreSQL | `logs` |
| Tabel | `catalog_structure_histories` |
| Route prefix | `/api/v1/logs/catalog-structure-histories` |
| Soft delete | Tidak (hard delete) |
| Permission create | `logs:catalog_structure_history:create` |
| Permission read | `logs:catalog_structure_history:read` |
| Permission update | `logs:catalog_structure_history:update` |
| Permission delete | `logs:catalog_structure_history:delete` |

## Skema Kolom

| Kolom | Tipe PostgreSQL | Nullable | Primary Key | Foreign Key |
| --- | --- | --- | --- | --- |
| `id` | `bigint` | Tidak | Ya | - |
| `domain_type` | `character varying` | Tidak | - | - |
| `parent_id` | `integer` | Tidak | - | - |
| `target_level` | `character varying` | Tidak | - | - |
| `target_id` | `integer` | Ya | - | - |
| `action_type` | `character varying` | Tidak | - | - |
| `summary` | `text` | Tidak | - | - |
| `old_data` | `jsonb` | Ya | - | - |
| `new_data` | `jsonb` | Ya | - | - |
| `changed_by_user_id` | `uuid` | Ya | - | iam.users (changed_by_user_id) |
| `changed_at` | `timestamp with time zone` | Tidak | - | - |

## Diagram Relasi Entitas

```mermaid
erDiagram
    catalog_structure_histories {
        int8 id PK
        varchar domain_type
        int4 parent_id
        varchar target_level
        int4 target_id
        varchar action_type
        text summary
        jsonb old_data
        jsonb new_data
        uuid changed_by_user_id FK
        timestamptz changed_at
    }
    users ||--o{ catalog_structure_histories : "changed_by_user_id"
```

## Diagram Alur Request & Keamanan

```mermaid
sequenceDiagram
    autonumber
    participant UI as React UI (Catalog Structure Histories)
    participant AX as Axios apiClient
    participant RL as Echo Rate Limiter
    participant AU as IAM Authenticate
    participant RB as RBAC RequirePermission
    participant HA as CatalogStructureHistory Handler
    participant DB as PostgreSQL

    UI->>AX: User membuka halaman /logs/catalog-structure-histories
    AX->>RL: GET /api/v1/logs/catalog-structure-histories?page=1&limit=10
    RL->>AU: Validasi rate limit per IP
    AU->>AU: Verifikasi Bearer JWT + sesi aktif + X-Outlet-ID
    AU->>RB: Teruskan request terautentikasi
    RB->>RB: Cek permission logs:catalog_structure_history:read sesuai outlet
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

### 1. `GET /api/v1/logs/catalog-structure-histories`

Mengembalikan daftar data dengan pagination dan metadata.

**Query params**

| Param | Tipe | Wajib | Keterangan |
| --- | --- | --- | --- |
| `search` | string | Tidak | Pencarian ILIKE pada kolom teks dan label tabel induk (di-escape aman). |
| `page` | integer | Tidak | Halaman data, default `1`. |
| `limit` | integer | Tidak | Jumlah baris per halaman, default `20`, maksimum `100`. |
| `sort_by` | string | Tidak | Whitelist kolom: `id`, `domain_type`, `parent_id`, `target_level`, `target_id`, `action_type`, `summary`, `old_data`, `new_data`, `changed_by_user_id`, `changed_at`. |
| `sort_order` | string | Tidak | `asc` atau `desc`. |

**Contoh request**

```http
GET /api/v1/logs/catalog-structure-histories?page=1&limit=10&search=contoh HTTP/1.1
Authorization: Bearer <access_token>
X-Outlet-ID: 1
```

**Response 200 OK**

```json
{
  "success": true,
  "message": "daftar catalog structure history",
  "data": [
    {
      "id": 1,
      "domain_type": "Contoh Domain Type",
      "parent_id": 1,
      "target_level": "Contoh Target Level",
      "target_id": 1,
      "action_type": "Contoh Action Type",
      "summary": "Contoh Summary",
      "old_data": {},
      "new_data": {},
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

### 2. `POST /api/v1/logs/catalog-structure-histories`

Membuat data baru. Memerlukan permission `logs:catalog_structure_history:create`.

**Contoh payload**

```json
{
  "domain_type": "Contoh Domain Type",
  "parent_id": 1,
  "target_level": "Contoh Target Level",
  "target_id": 1,
  "action_type": "Contoh Action Type",
  "summary": "Contoh Summary",
  "old_data": {},
  "new_data": {},
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 201 Created**

```json
{
  "success": true,
  "message": "catalog structure history berhasil dibuat",
  "data": {
    "id": 1,
    "domain_type": "Contoh Domain Type",
    "parent_id": 1,
    "target_level": "Contoh Target Level",
    "target_id": 1,
    "action_type": "Contoh Action Type",
    "summary": "Contoh Summary",
    "old_data": {},
    "new_data": {},
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 3. `GET /api/v1/logs/catalog-structure-histories/:id`

Mengambil detail satu data berdasarkan primary key `id`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "detail catalog structure history",
  "data": {
    "id": 1,
    "domain_type": "Contoh Domain Type",
    "parent_id": 1,
    "target_level": "Contoh Target Level",
    "target_id": 1,
    "action_type": "Contoh Action Type",
    "summary": "Contoh Summary",
    "old_data": {},
    "new_data": {},
    "changed_by_user_id": "00000000-0000-0000-0000-000000000001",
    "changed_at": "2026-01-01T00:00:00Z"
  }
}
```

### 4. `PUT /api/v1/logs/catalog-structure-histories/:id`

Memperbarui seluruh field yang dapat diubah. Memerlukan permission `logs:catalog_structure_history:update`.

**Contoh payload**

```json
{
  "domain_type": "Contoh Domain Type",
  "parent_id": 1,
  "target_level": "Contoh Target Level",
  "target_id": 1,
  "action_type": "Contoh Action Type",
  "summary": "Contoh Summary",
  "old_data": {},
  "new_data": {},
  "changed_at": "2026-01-01T00:00:00Z"
}
```

**Response 200 OK** — mengembalikan envelope `success: true` dengan data terbaru.

### 5. `DELETE /api/v1/logs/catalog-structure-histories/:id`

Menghapus data secara permanen. Memerlukan permission `logs:catalog_structure_history:delete`.

**Response 200 OK**

```json
{
  "success": true,
  "message": "catalog structure history berhasil dihapus"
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
