# Kontrak API IAM & Autentikasi (`/api/v1`)

Seluruh endpoint mengembalikan format JSON Envelope standar:

```json
{
  "success": true,
  "message": "Pesan deskriptif",
  "data": {},
  "error": null,
  "meta": {
    "page": 1,
    "limit": 15,
    "total_items": 42,
    "total_pages": 3
  }
}
```

> **Catatan Header Konteks Cabang (`X-Outlet-ID`)**:
> Klien dapat menyertakan header `X-Outlet-ID: <outlet_id>` pada setiap request terproteksi. Jika user memiliki penugasan role cabang (`outlet_id IS NOT NULL`), header ini wajib sesuai cabang yang ditugaskan. User dengan role Pusat (`outlet_id IS NULL`) tetap diizinkan mengakses semua cabang maupun konteks global.

---

## 1. Authentication & Session Lifecycle (`/api/v1/auth`)

### `POST /api/v1/auth/login`
- **Otorisasi**: Publik
- **Rate Limit**: `RATE_LIMIT_AUTH_RPM` percobaan per menit per IP (default `5`).
- **Request Body**:
```json
{
  "identifier": "superadmin",
  "password": "********",
  "device_info": "Chrome on Linux",
  "force_takeover": false
}
```
*(Field `username` juga didukung sebagai alias `identifier`.)*

| Field | Tipe | Wajib | Keterangan |
| :--- | :--- | :--- | :--- |
| `identifier` | string | Ya | Username atau email (alias: `username`). |
| `password` | string | Ya | Password akun. |
| `device_info` | string | Tidak | Label perangkat yang ditampilkan pada daftar sesi. Jika kosong, backend menurunkan label dari `User-Agent`. |
| `force_takeover` | boolean | Tidak | Default `false`. Jika `true` dan kuota `max_active_sessions` penuh, backend mencabut sesi terlama (FIFO `last_used_at ASC`) lalu membuat sesi baru dalam satu transaksi. Hanya boleh dikirim setelah pengguna mengonfirmasi modal takeover. |

- **Response `200 OK`** (+ `Set-Cookie: erp_refresh_token=...; Path=/api/v1/auth; HttpOnly; SameSite=Lax`):
```json
{
  "success": true,
  "message": "Login berhasil",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "token_type": "Bearer",
    "expires_in": 900,
    "user": {
      "profile": { "id": "uuid", "username": "superadmin", "full_name": "Super Administrator" },
      "roles": [],
      "permissions": ["iam:role:read", "iam:user:read"],
      "accessible_outlets": [],
      "active_outlet_id": null,
      "effective_scope": "GLOBAL",
      "has_global_role": true
    }
  }
}
```

- **Response `409 Conflict` — `SESSION_LIMIT_REACHED`** (kuota sesi penuh dan `force_takeover` tidak dikirim):
```json
{
  "success": false,
  "message": "batas maksimal 1 perangkat aktif untuk akun ini telah tercapai",
  "data": {
    "error_code": "SESSION_LIMIT_REACHED",
    "max_active_sessions": 1,
    "active_sessions": [
      {
        "id": "3f2c9a8e-1b7d-4c6e-9f0a-2d5b8c1e7a44",
        "device_info": "Google Chrome on Windows",
        "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 ...",
        "ip_address": "192.168.1.10",
        "last_used_at": "2026-12-02T07:30:00Z",
        "created_at": "2026-12-02T06:10:00Z"
      }
    ]
  },
  "error": "SESSION_LIMIT_REACHED"
}
```
> Transaksi login di-*rollback*: tidak ada sesi baru yang dibuat dan sesi lama tetap aktif sampai klien mengirim ulang request dengan `force_takeover: true`.

- **Response `401 Unauthorized` — `SESSION_REVOKED`** (access/refresh token milik sesi yang sudah dicabut, termasuk akibat takeover atau revoke administrator):
```json
{
  "success": false,
  "message": "Sesi login sudah dicabut atau tidak aktif",
  "data": {
    "error_code": "SESSION_REVOKED"
  },
  "error": "SESSION_REVOKED"
}
```
Kode yang sama juga dikembalikan oleh `POST /auth/refresh` bila sesi refresh token sudah `revoked_at IS NOT NULL` atau terdeteksi *token reuse*. Frontend wajib membersihkan token dan mengarahkan ke `/login?reason=session_revoked`.

- **Response `429 Too Many Requests` — `AUTH_RATE_LIMIT_EXCEEDED`** (login/refresh melewati batas per menit):
```json
{
  "success": false,
  "message": "Terlalu banyak percobaan autentikasi. Silakan coba lagi dalam 1 menit.",
  "data": {
    "error_code": "AUTH_RATE_LIMIT_EXCEEDED"
  },
  "error": "AUTH_RATE_LIMIT_EXCEEDED"
}
```

- **Response `429 Too Many Requests` — `RATE_LIMIT_EXCEEDED`** (kuota global RPS/burst per IP):
```json
{
  "success": false,
  "message": "Terlalu banyak permintaan dari perangkat Anda. Silakan coba lagi beberapa saat.",
  "data": {
    "error_code": "RATE_LIMIT_EXCEEDED"
  },
  "error": "RATE_LIMIT_EXCEEDED"
}
```

- **Status Codes**: `200`, `400` (input kosong), `401` (kredensial salah / sesi dicabut), `403` (akun nonaktif), `409` (`SESSION_LIMIT_REACHED`), `429` (`AUTH_RATE_LIMIT_EXCEEDED` / `RATE_LIMIT_EXCEEDED`).

---

### `POST /api/v1/auth/refresh`
- **Otorisasi**: Publik (membaca cookie `HttpOnly` `erp_refresh_token`)
- **Perilaku**: Menerapkan **Refresh Token Rotation**. Apabila refresh token yang sudah pernah dicabut (`revoked_at IS NOT NULL`) dikirim ulang, sistem otomatis mencabut **seluruh sesi aktif** user tersebut dan mengembalikan `401`.
- **Response `200 OK`**: Sama dengan struktur `POST /api/v1/auth/login` beserta rotasi cookie `erp_refresh_token` baru.
- **Response `401 Unauthorized`**:
  - `data.error_code = "SESSION_REVOKED"` jika sesi sudah dicabut/di-revoke, kedaluwarsa, atau idle timeout.
  - `data.error_code = "SESSION_REVOKED"` juga dikembalikan saat *refresh token reuse detection*; backend mencabut seluruh sesi aktif user.
- **Response `429 Too Many Requests`**: `data.error_code = "AUTH_RATE_LIMIT_EXCEEDED"` bila melewati `RATE_LIMIT_AUTH_RPM`.
- **Status Codes**: `200`, `401` (`SESSION_REVOKED`), `403` (akun nonaktif), `429` (`AUTH_RATE_LIMIT_EXCEEDED`).

---

### `POST /api/v1/auth/logout`
- **Otorisasi**: Opsional Bearer token dan/atau cookie `erp_refresh_token`
- **Response `200 OK`** (+ hapus cookie `erp_refresh_token`):
```json
{
  "success": true,
  "message": "Logout berhasil"
}
```

---

### `GET /api/v1/auth/me`
- **Otorisasi**: `Authenticate` (`Authorization: Bearer <access_token>`)
- **Headers Opsional**: `X-Outlet-ID: <int>`
- **Response `200 OK`**: Mengembalikan profil user, array `roles` (dengan `outlet_code` & `outlet_name`), array `permissions` sesuai konteks cabang, `accessible_outlets`, `active_outlet_id`, `effective_scope`, dan `has_global_role`.
- **Status Codes**: `200`, `400` (`invalid_outlet_header`), `401`.

---

### `GET /api/v1/auth/me/sessions`
- **Otorisasi**: `Authenticate`
- **Response `200 OK`**:
```json
{
  "success": true,
  "message": "Daftar sesi aktif berhasil dimuat",
  "data": [
    {
      "id": "uuid",
      "device_info": "Google Chrome on Linux",
      "user_agent": "Mozilla/5.0...",
      "ip_address": "127.0.0.1",
      "last_used_at": "2026-12-02T07:30:00Z",
      "expires_at": "2026-12-09T07:30:00Z",
      "created_at": "2026-12-02T07:30:00Z",
      "is_current": true
    }
  ]
}
```

---

### `DELETE /api/v1/auth/me/sessions/:sessionId`
- **Otorisasi**: `Authenticate`
- **Response `200 OK`**: Mencabut sesi perangkat milik user yang sedang login.
- **Status Codes**: `200`, `400` (`invalid_uuid`), `401`, `404`.

---

## 2. Role & Filament Shield Permission Matrix (`/api/v1/iam`)

Semua endpoint di bawah ini wajib menyertakan `Authorization: Bearer <access_token>` dan opsional `X-Outlet-ID`.

### `GET /api/v1/iam/permissions/grouped`
- **Required Permission**: `iam:role:read`
- **Response `200 OK`**: Daftar modul -> resource -> daftar permission untuk render kartu matriks Filament Shield.

### `GET /api/v1/iam/roles`
- **Required Permission**: `iam:role:read`
- **Response `200 OK`**: Daftar seluruh role beserta `user_count` dan `permission_count`.

### `GET /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:read`
- **Response `200 OK`**: Detail role beserta array `permission_ids`.

### `POST /api/v1/iam/roles`
- **Required Permission**: `iam:role:create`
- **Request Body**:
```json
{
  "code": "CLINIC_SUPERVISOR",
  "name": "Supervisor Klinik",
  "data_scope": "OUTLET",
  "max_active_sessions": 2,
  "description": "Mengawasi operasional ruang tindakan cabang",
  "is_active": true,
  "permission_ids": [1, 2, 12, 13]
}
```
- **Status Codes**: `201`, `400`, `401`, `403`, `409` (kode duplikat).

### `PUT /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:update`
- **Request Body**: Sama seperti `POST /api/v1/iam/roles`.
- **Aturan Keamanan**:
  - Jika `is_system = true`, perubahan pada `code` ditolak (`403 Forbidden`).
  - Role `SUPER_ADMIN` tidak boleh dinonaktifkan (`is_active = false`) dan tidak boleh dicabut izin `iam:role:*`-nya (`403 Forbidden`).
- **Status Codes**: `200`, `400`, `401`, `403`, `404`, `409`.

### `DELETE /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:delete`
- **Aturan Keamanan**: Ditolak dengan `403 Forbidden` apabila `is_system = true` atau role masih digunakan oleh user aktif.
- **Status Codes**: `200`, `400`, `401`, `403`, `404`.

---

## 3. User & Multi-Outlet Role Assignment (`/api/v1/iam/users`)

### `GET /api/v1/iam/users`
- **Required Permission**: `iam:user:read`
- **Query Params**: `page` (default `1`), `limit` (default `15`, max `100`), `search` (cari nama/username/email), `is_active` (`true` | `false`).
- **Response `200 OK`**: Daftar user (dengan ringkasan `roles` dan `active_session_count`) beserta `meta` paginasi.

### `GET /api/v1/iam/users/:id`
- **Required Permission**: `iam:user:read`
- **Response `200 OK`**: Detail `profile`, `roles`, dan `active_sessions`.

### `POST /api/v1/iam/users`
- **Required Permission**: `iam:user:create`
- **Request Body**:
```json
{
  "username": "kasir.jkt",
  "email": "kasir.jkt@gloryclinic.local",
  "phone": "08123456789",
  "password": "StrongPassword123!",
  "full_name": "Siti Kasir Jakarta",
  "is_active": true,
  "must_change_password": true,
  "roles": [
    { "role_id": 3, "outlet_id": 1 }
  ]
}
```
*(Gunakan `"outlet_id": null` untuk penugasan Tingkat Pusat / Global.)*
- **Status Codes**: `201`, `400`, `401`, `403`, `409`.

### `PUT /api/v1/iam/users/:id`
- **Required Permission**: `iam:user:update`
- **Request Body**: Sama seperti `POST /api/v1/iam/users` (tanpa `username`, dan `password` bersifat opsional untuk reset password). Jika `is_active` diubah ke `false`, seluruh sesi aktif user otomatis dicabut.
- **Status Codes**: `200`, `400`, `401`, `403`, `404`, `409`.

### `GET /api/v1/iam/users/:id/sessions`
- **Required Permission**: `iam:user:read`
- **Response `200 OK`**: Daftar sesi aktif pengguna target.

### `POST /api/v1/iam/users/:id/revoke-sessions`
- **Required Permission**: `iam:user:revoke_session`
- **Response `200 OK`**:
```json
{
  "success": true,
  "message": "Seluruh sesi aktif pengguna berhasil diputus",
  "data": {
    "revoked_count": 2
  }
}
```

### `GET /api/v1/iam/outlets`
- **Required Permission**: `iam:user:read`
- **Response `200 OK`**: Daftar seluruh cabang aktif pada `master.outlets` untuk dropdown penugasan multi-cabang.
