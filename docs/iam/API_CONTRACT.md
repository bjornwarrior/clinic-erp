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
      "profile": {
        "id": "uuid",
        "username": "superadmin",
        "full_name": "Super Administrator",
        "user_type": "INTERNAL",
        "external_party_type": null,
        "external_party_ref": null,
        "linked_employee": null,
        "access_expires_at": null
      },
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

- **Response `401 Unauthorized` — `ACCOUNT_EXPIRED`** (akun memiliki `access_expires_at <= NOW()`; berlaku juga untuk `/auth/refresh` dan setiap request terproteksi yang melewati middleware `Authenticate`):
```json
{
  "success": false,
  "message": "Masa berlaku akun ini telah berakhir. Silakan hubungi administrator.",
  "data": {
    "error_code": "ACCOUNT_EXPIRED"
  },
  "error": "ACCOUNT_EXPIRED"
}
```
Frontend membersihkan token dan mengarahkan ke `/login?reason=account_expired` untuk menampilkan banner masa berlaku akun berakhir.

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

- **Status Codes**: `200`, `400` (input kosong/format tidak valid), `401` (kredensial salah / sesi dicabut / `ACCOUNT_EXPIRED`), `403` (akun nonaktif), `409` (`SESSION_LIMIT_REACHED`), `429` (`AUTH_RATE_LIMIT_EXCEEDED` / `RATE_LIMIT_EXCEEDED`).

---

### `POST /api/v1/auth/refresh`
- **Otorisasi**: Publik (membaca cookie `HttpOnly` `erp_refresh_token`)
- **Perilaku**: Menerapkan **Refresh Token Rotation**. Apabila refresh token yang sudah pernah dicabut (`revoked_at IS NOT NULL`) dikirim ulang, sistem otomatis mencabut **seluruh sesi aktif** user tersebut dan mengembalikan `401`.
- **Response `200 OK`**: Sama dengan struktur `POST /api/v1/auth/login` beserta rotasi cookie `erp_refresh_token` baru.
- **Response `401 Unauthorized`**:
  - `data.error_code = "SESSION_REVOKED"` jika sesi sudah dicabut/di-revoke, kedaluwarsa, atau idle timeout.
  - `data.error_code = "SESSION_REVOKED"` juga dikembalikan saat *refresh token reuse detection*; backend mencabut seluruh sesi aktif user.
  - `data.error_code = "ACCOUNT_EXPIRED"` dengan pesan `"Masa berlaku akun ini telah berakhir. Silakan hubungi administrator."` jika `iam.users.access_expires_at <= NOW()`.
- **Response `429 Too Many Requests`**: `data.error_code = "AUTH_RATE_LIMIT_EXCEEDED"` bila melewati `RATE_LIMIT_AUTH_RPM`.
- **Status Codes**: `200`, `401` (`SESSION_REVOKED` / `ACCOUNT_EXPIRED`), `403` (akun nonaktif), `429` (`AUTH_RATE_LIMIT_EXCEEDED`).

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
- **Response `200 OK`**: Mengembalikan profil user (termasuk `user_type`, field pihak eksternal, `linked_employee`, dan `access_expires_at`), array `roles` (dengan `outlet_code` & `outlet_name`), array `permissions` sesuai konteks cabang (khusus role `EXTERNAL` hanya permission `action='read'`), `accessible_outlets`, `active_outlet_id`, `effective_scope`, dan `has_global_role`.
- **Status Codes**: `200`, `400` (`invalid_outlet_header`), `401` (termasuk `ACCOUNT_EXPIRED`).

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
- **Query Params**: `role_scope` (`INTERNAL` | `EXTERNAL`, opsional; nilai lain `400`), `search` (nama/kode), `sort_by` (whitelist termasuk `role_scope`), `sort_order` (`asc` | `desc`).
- **Response `200 OK`**: Daftar seluruh role beserta `role_scope`, `is_internal` (`role_scope = 'INTERNAL'`), `user_count`, dan `permission_count`. Role `EXTERNAL_AUDITOR` muncul pada filter `EXTERNAL`.

### `GET /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:read`
- **Response `200 OK`**: Detail role beserta `role_scope` dan array `permission_ids`.

### `POST /api/v1/iam/roles`
- **Required Permission**: `iam:role:create`
- **Request Body**:
```json
{
  "code": "CLINIC_SUPERVISOR",
  "name": "Supervisor Klinik",
  "data_scope": "OUTLET",
  "role_scope": "INTERNAL",
  "max_active_sessions": 2,
  "description": "Mengawasi operasional ruang tindakan cabang",
  "is_active": true,
  "permission_ids": [1, 2, 12, 13]
}
```
- **Aturan `role_scope`**:
  - Hanya `INTERNAL` atau `EXTERNAL`; nilai kosong default `INTERNAL`; nilai lain ditolak `400`.
  - `EXTERNAL` hanya boleh memiliki permission dengan `action='read'`; penyertaan permission non-baca ditolak `400` dan seluruh transaksi rollback (tanpa denylist modul).
  - Role baru selalu `is_system=false`; `role_scope=EXTERNAL` tidak menjadikannya role sistem.
- **Status Codes**: `201`, `400`, `401`, `403`, `409` (kode duplikat).

### `PUT /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:update`
- **Request Body**: Sama seperti `POST /api/v1/iam/roles`.
- **Aturan Keamanan**:
  - Jika `is_system = true`, perubahan pada `code` ditolak (`403 Forbidden`).
  - Role `SUPER_ADMIN` tidak boleh dinonaktifkan (`is_active = false`) dan tidak boleh dicabut izin `iam:role:*`-nya (`403 Forbidden`).
  - `SUPER_ADMIN` dan seluruh role `is_system = true` ber-scope `INTERNAL` tidak dapat diubah `role_scope`-nya menjadi `EXTERNAL` (`403 Forbidden`).
  - `role_scope=EXTERNAL` tetap dibatasi hanya permission `action='read'` (`400` jika melanggar).
  - Mengubah `role_scope` saat role masih ditugaskan ke pengguna aktif yang `user_type`-nya tidak cocok ditolak `409 Conflict` dengan pesan `"Cakupan role tidak dapat diubah karena masih ditugaskan kepada pengguna yang tipe akunnya tidak sesuai. Lepaskan penugasan role tersebut terlebih dahulu."`.
- **Status Codes**: `200`, `400`, `401`, `403`, `404`, `409`.

### `DELETE /api/v1/iam/roles/:id`
- **Required Permission**: `iam:role:delete`
- **Aturan Keamanan**: Ditolak dengan `403 Forbidden` apabila `is_system = true` atau role masih digunakan oleh user aktif.
- **Status Codes**: `200`, `400`, `401`, `403`, `404`.

---

## 3. User & Multi-Outlet Role Assignment (`/api/v1/iam/users`)

### `GET /api/v1/iam/users`
- **Required Permission**: `iam:user:read`
- **Query Params**:
  - `page` (default `1`), `limit` (default `15`, max `100`).
  - `search` atau alias `q` (cari nama/username/email/field pihak eksternal/NIP atau nama karyawan tertaut).
  - `is_active` (`true` | `false`), `user_type` (`INTERNAL` | `EXTERNAL`), `link_status` (`LINKED` | `UNLINKED`), `expired` (`true` | `false`).
  - `sort_by` / `sort_order` mengikuti whitelist kolom termasuk `user_type`, `last_login_at`, `created_at`.
- **Response `200 OK`**: Daftar user dengan `user_type`, field pihak eksternal, `linked_employee` (termasuk email kerja karyawan), `access_expires_at`, ringkasan `roles`, dan `active_session_count`, beserta `meta` paginasi. Filter tidak valid menghasilkan `400`.

### `GET /api/v1/iam/users/:id`
- **Required Permission**: `iam:user:read`
- **Response `200 OK`**: Detail `profile` (termasuk `access_expires_at`), `linked_employee`, `roles`, dan `active_sessions`.

### `GET /api/v1/iam/employees/search`
- **Required Permission**: `iam:user:read`
- **Query Params**: `q` (cari nama/NIP/email kerja), `unlinked_only`, `include_user_id`, `page`, `offset`, `limit` (`15`, max `50`).
- **Response `200 OK`**: Opsi karyawan ringkas **non-PII** untuk auto-fill: `employee_id`, `full_name`, `employee_number`, `position_name`, `department_name`, `outlet_name`, **`email` kerja saja** (tanpa NIK, gaji, nomor HP pribadi), `is_active`, `linked_user_id`, `linked_username`, `linked_email`. Karyawan yang sudah tertaut ke akun lain ditandai agar tidak dapat dipilih.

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
  "access_expires_at": "2026-12-31T23:59:00Z",
  "user_type": "INTERNAL",
  "external_party_type": null,
  "external_party_ref": null,
  "employee_id": null,
  "roles": [
    { "role_id": 3, "outlet_id": 1 }
  ]
}
```
- **Aturan**:
  - `user_type` default `INTERNAL`; `EXTERNAL` wajib/mengizinkan `external_party_type` (`VENDOR` | `COURIER` | `AUDITOR` | `PATIENT` | `OTHER`) dan `external_party_ref` opsional (max 64 karakter), menolak `employee_id` dan role `INTERNAL`.
  - `INTERNAL` hanya boleh memegang role `INTERNAL`; tautan `employee_id` bersifat 1:1 atomik ke `hr.employees.user_id` (konflik `409`).
  - `roles` boleh kosong untuk akun `EXTERNAL` (0 role).
  - `access_expires_at` opsional (`ISO-8601`); `null`/kosong berarti tanpa batas.
- **Status Codes**: `201`, `400`, `401`, `403`, `409`.

### `PUT /api/v1/iam/users/:id`
- **Required Permission**: `iam:user:update`
- **Request Body**: Sama seperti `POST /api/v1/iam/users`. Field `username` **tidak diubah** oleh endpoint ini (diabaikan/dipertahankan); `password` opsional untuk reset password.
- **Aturan**:
  - Mengubah `user_type` saat pengguna masih memegang role scope lama atau masih tertaut karyawan ditolak `409 Conflict`.
  - Jika `is_active` diubah ke `false`, seluruh sesi aktif user dicabut. Jika `access_expires_at` diubah ke waktu lampau (`<= NOW()`), seluruh sesi aktif juga dicabut dalam transaksi yang sama (`iam.user_sessions.revoked_at = NOW()`).
  - Melepas tautan karyawan dilakukan dengan `employee_id: null`; memindahkan tautan ke karyawan lain yang belum tertaut diperbolehkan atomik.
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

---

## 4. Self-Service Dokumen untuk Akun Eksternal (`/api/v1/documents`)

Endpoint di bawah ini dapat dipakai akun `user_type=EXTERNAL` (termasuk 0 role atau `EXTERNAL_AUDITOR`) hanya untuk dokumen tempat akun ditugaskan sebagai penanda tangan pada snapshot `ACTIVE` terbaru. Semua akses eksternal dipaksa `IsFinance=false` dan `CanReadPII=false` (Cost Guard & masking aktif).

| Endpoint | Perilaku untuk Akun Eksternal |
| :--- | :--- |
| `GET /documents/pending-signatures` | Inbox slot `PENDING` milik sendiri pada snapshot `ACTIVE`; aman tanpa role. |
| `GET /documents/:docType/:sourceRef/render` | Diizinkan hanya jika `assigned_user_id = auth.UserID` pada snapshot `ACTIVE` terbaru sumber tersebut; dokumen lain `403`. |
| `GET /documents/:docType/:sourceRef/pdf` | Sama dengan render + Cost Guard; hanya tercatat setelah Gotenberg sukses. |
| `GET /documents/signatures/:signatureId/image` | Hanya snapshot tempat akun ditugaskan; selain itu `403`. |
| `POST /documents/snapshots/:snapshotId/signatures` | Hanya `signing_mode=SELF_DEVICE` dan slot bersumber eksternal (`VENDOR`, `COURIER`, `AUDITOR`, `RECEIVER`, `WITNESS`, `PATIENT`, `MANUAL`); mendukung `SIGNED` (`DRAW`/`UPLOAD`) dan `REFUSED_TO_SIGN` dengan `notes` wajib. `SHARED_DEVICE` dan slot internal `403`. |
| `POST /documents/snapshots` (`CreateSnapshot`) | `403 Forbidden` untuk akun eksternal. |
| `PUT /documents/snapshots/:snapshotId/signatories/:slotKey` (`AssignSignatory`) | `403 Forbidden` untuk akun eksternal. |
| `GET /documents/signers/search` | Tetap untuk operator internal; slot internal hanya mengembalikan karyawan internal aktif. Slot eksternal mengembalikan karyawan internal + akun `EXTERNAL` aktif/non-kedaluwarsa dengan `role_badge="Eksternal · <party>"`. |

Seluruh endpoint mutasi ERP/keuangan lain (IAM, HR, Purchasing, Accounting, Inventory, dsb.) tetap ditolak `403` untuk role `EXTERNAL` pada aksi non-read. Endpoint publik Fase 2D (`documents.signature_requests`, `/api/v1/public/sign/:token`, `/sign/doc/:token`) **tidak** disediakan pada track ini.
