# Arsitektur IAM & RBAC (Enterprise Filament Shield Model)

Dokumen ini menjelaskan desain arsitektur modul **Identity & Access Management (IAM)** dan **Role-Based Access Control (RBAC)** pada proyek `project-erp` (Glory Clinic Management System).

---

## 1. Pemisahan Skema `iam` vs `master`

Database PostgreSQL memisahkan tanggung jawab keamanan dan data master ke dalam dua skema berbeda:

- **`master`**: Menyimpan entitas bisnis, struktur organisasi, lokasi fisik (`master.companies`, `master.outlets`), katalog produk/layanan, dan referensi keuangan.
- **`iam`**: Menyimpan kredensial pengguna (`iam.users`), definisi peran (`iam.roles`), hak akses granular (`iam.permissions`), matriks izin (`iam.role_permissions`), penugasan peran per cabang (`iam.user_roles`), dan sesi token aktif (`iam.user_sessions`).

**Alasan pemisahan:**
1. **Least Privilege & Auditability**: Perubahan pada tabel autentikasi dan hak akses dapat diaudit dan diproteksi terpisah dari operasional klinis/kasir.
2. **Modular Boundary**: Modul `iam` hanya bergantung pada `master.outlets(id)` untuk cakupan penugasan cabang (`iam.user_roles.outlet_id`), sehingga skema `iam` tetap ramping dan independen dari tabel operasional lainnya.
3. **Soft-Link ke HR**: `iam.users.employee_id` bertipe `INT` tanpa hard foreign key ke `hr.employees` agar migrasi awal tetap berjalan independen sebelum modul HR diaktifkan, dengan partial unique index `uq_users_active_employee_id` (`WHERE employee_id IS NOT NULL AND deleted_at IS NULL`).

---

## 2. Strategi Hybrid Primary Key (`UUID` vs `INT`)

Proyek ini mengadopsi strategi **Hybrid Primary Key**:

| Tabel | Tipe PK | Alasan Teknis |
| :--- | :--- | :--- |
| `iam.users` | `UUID` (`gen_random_uuid()`) | Mencegah enumerasi ID pengguna pada endpoint publik/API (anti-IDOR) dan aman untuk referensi eksternal/token `sub`. |
| `iam.user_sessions` | `UUID` (`gen_random_uuid()`) | Menjadi `sid` (Session ID) di dalam klaim JWT tanpa membocorkan jumlah total sesi atau urutan pembuatan. |
| `iam.roles` | `INT` (`GENERATED ALWAYS AS IDENTITY`) | Efisiensi *join* dan ukuran indeks kecil pada tabel matriks `iam.role_permissions` & `iam.user_roles`. |
| `iam.permissions` | `INT` (`GENERATED ALWAYS AS IDENTITY`) | Ukuran integer 4-byte mempercepat pencocokan `role_permissions` di hot-path middleware otorisasi. |
| `iam.user_roles` | `BIGINT` (`GENERATED ALWAYS AS IDENTITY`) | Menampung histori penugasan lintas user, role, dan cabang dengan kapasitas tinggi. |

---

## 3. Alur Dual-Token + Refresh Token Rotation + Reuse Detection

Sistem menggunakan kombinasi **Short-Lived Access Token (JWT HS256)** di memori/storage klien dan **Long-Lived Refresh Token** di cookie `HttpOnly` (`erp_refresh_token`), dengan rotasi satu kali pakai (*Refresh Token Rotation*) dan deteksi penyalahgunaan (*Token Reuse Detection*).

```mermaid
sequenceDiagram
    autonumber
    actor User as Klien (React / Browser)
    participant API as Go Echo API (/api/v1/auth)
    participant DB as PostgreSQL (iam.user_sessions)

    User->>API: POST /auth/login (identifier, password)
    API->>DB: Validasi bcrypt & kunci sesi aktif (FOR UPDATE)
    Note over API,DB: Hitung MIN(max_active_sessions) role aktif.<br/>Jika penuh tanpa force_takeover: rollback + 409.
    DB-->>API: Simpan SHA-256(refresh_token) + session_id (sid)
    API-->>User: 200 OK { access_token (JWT) } + Set-Cookie: erp_refresh_token (HttpOnly)

    Note over User,API: Request operasional menggunakan Access Token
    User->>API: GET /api/v1/iam/roles (Authorization: Bearer JWT, X-Outlet-ID)
    API->>DB: Cek sesi sid belum di-revoke & user aktif
    API-->>User: 200 OK / 401 jika Access Token expired

    Note over User,API: Refresh Token Rotation saat 401
    User->>API: POST /auth/refresh (Cookie: erp_refresh_token)
    API->>DB: SELECT ... FROM iam.user_sessions WHERE refresh_token_hash = SHA256(token) FOR UPDATE
    alt Token valid & revoked_at IS NULL
        API->>DB: UPDATE sesi lama SET revoked_at = NOW()
        API->>DB: INSERT sesi baru dengan hash token rotasi baru
        API-->>User: 200 OK { access_token baru } + Set-Cookie: token baru
    else Token sudah pernah dipakai (revoked_at IS NOT NULL)
        Note over API,DB: REUSE DETECTION! Indikasi token dicuri.
        API->>DB: UPDATE iam.user_sessions SET revoked_at = NOW() WHERE user_id = ...
        API-->>User: 401 Unauthorized (Seluruh sesi user dicabut)
    end
```

---

## 4. Interactive Session Takeover (`max_active_sessions`)

Setiap role pada `iam.roles` memiliki kolom `max_active_sessions INT NULL`:
- `NULL`: Bebas multi-perangkat (misalnya `SUPER_ADMIN`).
- Bilangan bulat positif (misalnya `CASHIER = 1`, `BRANCH_MGR = 3`): Membatasi jumlah sesi aktif simultan.

Login tidak lagi memutus perangkat lama secara diam-diam. Backend menerapkan **Interactive Session Takeover** agar pemilik akun memberikan konfirmasi eksplisit sebelum sesi perangkat lain dicabut:

1. Backend menghitung batas terketat dari seluruh role aktif user: `SELECT MIN(r.max_active_sessions)` (`NULL` diabaikan oleh `MIN`, sehingga role tanpa batas tidak melonggarkan role ketat).
2. Backend mengunci baris sesi aktif user dengan `ORDER BY last_used_at ASC FOR UPDATE` untuk mencegah *race condition* login bersamaan.
3. Jika jumlah sesi aktif `>= max_active_sessions` dan request **tidak** menyertakan `force_takeover: true`, transaksi di-*rollback* dan API mengembalikan `409 Conflict` dengan `data.error_code = "SESSION_LIMIT_REACHED"`, `data.max_active_sessions`, dan `data.active_sessions`. **Tidak ada sesi baru yang dibuat dan seluruh sesi lama tetap aktif.**
4. Frontend menampilkan modal konfirmasi berisi daftar `active_sessions` (perangkat, IP, dan waktu terakhir aktif). User dapat memilih **Batal** (tidak ada perubahan) atau **Putuskan Sesi Lama & Masuk**.
5. Jika dikonfirmasi, frontend mengirim ulang `POST /auth/login` dengan kredensial yang sama ditambah `force_takeover: true`. Backend mencabut sesi terlama sesuai urutan `last_used_at ASC` (FIFO) sebanyak `jumlah_sesi - max_active_sessions + 1`, lalu membuat sesi baru dalam transaksi yang sama.
6. Perangkat lama yang masih memegang access token akan ditolak pada request berikutnya oleh middleware `Authenticate` dengan `401 Unauthorized` dan `data.error_code = "SESSION_REVOKED"` karena baris `iam.user_sessions`-nya sudah memiliki `revoked_at`. Frontend langsung membersihkan access token, menghapus state autentikasi, dan mengarahkan pengguna ke `/login?reason=session_revoked` untuk menampilkan banner informasi.

```mermaid
sequenceDiagram
    autonumber
    actor New as Perangkat Baru (Browser)
    actor Old as Perangkat Lama
    participant FE as React Frontend
    participant API as Go Echo API
    participant DB as PostgreSQL (iam.user_sessions)

    New->>FE: Input kredensial & submit login
    FE->>API: POST /api/v1/auth/login { identifier, password }
    API->>DB: BEGIN; lock sesi aktif user (FOR UPDATE)
    Note over API,DB: count(active) >= max_active_sessions<br/>dan force_takeover = false
    API-->>FE: 409 Conflict { data.error_code: SESSION_LIMIT_REACHED,<br/>max_active_sessions, active_sessions[] }
    Note over API,DB: Transaksi di-rollback.<br/>Sesi lama TIDAK dicabut.
    FE->>FE: Tampilkan modal "Batas Perangkat Aktif Tercapai"
    FE-->>New: Daftar perangkat aktif (device, IP, last_used_at)

    alt User menekan "Batal"
        New->>FE: Tutup modal
        Note over Old,FE: Sesi lama tetap aktif, tidak ada perubahan.
    else User menekan "Putuskan Sesi Lama & Masuk"
        FE->>API: POST /api/v1/auth/login { ..., force_takeover: true }
        API->>DB: UPDATE sesi terlama SET revoked_at = NOW() (FIFO)
        API->>DB: INSERT sesi baru + refresh_token_hash
        API->>DB: COMMIT
        API-->>FE: 200 OK { access_token baru } + Set-Cookie refresh baru
        FE-->>New: Redirect ke dashboard

        Old->>API: GET /api/v1/iam/roles (Bearer access token lama)
        API->>DB: Cek us.revoked_at IS NULL untuk sid lama
        DB-->>API: Sesi sudah revoked
        API-->>Old: 401 Unauthorized { data.error_code: SESSION_REVOKED }
        Old->>FE: Interceptor bersihkan token + redirect
        FE-->>Old: /login?reason=session_revoked + banner "Sesi Berakhir"
    end
```

> **Catatan keamanan frontend**: Interceptor Axios menangani `SESSION_REVOKED` pada request API biasa **maupun** pada kegagalan `/auth/refresh`. Refresh tidak pernah dicoba ulang untuk kode ini (mencegah *infinite refresh loop*), access token dihapus, dan pengguna diarahkan ke halaman login dengan alasan yang jelas.

---

## 5. Resolusi `Outlet Scope` dan `Data Scope`

Model RBAC mendukung penugasan role yang terikat cabang pada `iam.user_roles`:
- **`outlet_id IS NULL`**: Role berlaku di **Tingkat Pusat (HQ / Global)** dan otomatis sah untuk semua cabang aktif.
- **`outlet_id = <ID>`**: Role hanya berlaku ketika klien mengirim konteks cabang yang sesuai melalui header `X-Outlet-ID: <ID>`.

Middleware `RequirePermission("module:resource:action")`:
1. Membaca `AuthContext` hasil verifikasi `Authenticate` (`UserID`, `SessionID`, dan `OutletID` dari header `X-Outlet-ID`).
2. Mengevaluasi izin pada `iam.user_roles` JOIN `iam.roles` JOIN `iam.role_permissions` JOIN `iam.permissions` dengan kondisi:
   - `r.is_active = true`
   - `p.code = <permission_code>`
   - `(ur.outlet_id IS NULL OR ($outlet_id IS NOT NULL AND ur.outlet_id = $outlet_id))`
3. Jika ada kecocokan, middleware menentukan `EffectiveScope` tertinggi (`GLOBAL` > `OUTLET` > `SELF`) dan menyuntikkannya ke `AuthContext` agar handler/service bisnis dapat memfilter query berdasarkan tingkat cakupan data.

---

## 6. Sinkronisasi Permission Otomatis (Setara `shield:generate`)

`backend/internal/modules/iam/registry.go` menyimpan definisi deklaratif seluruh permission sistem dalam hierarki `Module -> Resource -> Actions`. Saat aplikasi Go startup:
1. `iam.SyncPermissions(ctx, dbPool)` menjalankan `UPSERT` (`INSERT ... ON CONFLICT (code) DO UPDATE`) ke tabel `iam.permissions`.
2. Sistem otomatis memetakan seluruh permission tersebut ke role `SUPER_ADMIN` pada `iam.role_permissions`.
3. `iam.BootstrapInitialAdmin(ctx, dbPool, cfg)` membuat akun super admin perdana dari variabel `.env` (`INITIAL_ADMIN_*`) hanya apabila `iam.users` masih kosong.

---

## 7. Lapisan Keamanan API (Defense in Depth)

Selain RBAC dan session lifecycle, API Go menerapkan beberapa lapisan pertahanan berikut pada `backend/cmd/api/main.go` dan `backend/internal/modules/iam/`:

### 7.1 Multi-Layer Rate Limiter & DoS Protection

| Lapisan | Middleware / Implementasi | Perilaku saat limit terlampaui |
| :--- | :--- | :--- |
| **Global RPS/Burst** | `middleware.RateLimiterWithConfig` dengan `rate.Limit(RATE_LIMIT_GLOBAL_RPS)` dan `Burst = RATE_LIMIT_GLOBAL_BURST` | `429 Too Many Requests` + `data.error_code = RATE_LIMIT_EXCEEDED` |
| **Strict Auth RPM** | `iam.NewAuthRateLimiter(RATE_LIMIT_AUTH_RPM)` khusus `POST /auth/login` & `POST /auth/refresh`, keyed per `c.RealIP()` | `429 Too Many Requests` + `data.error_code = AUTH_RATE_LIMIT_EXCEEDED` (mencegah brute-force & bcrypt CPU exhaustion) |
| **Body Limit** | `middleware.BodyLimit(MAX_REQUEST_BODY_SIZE)` | Request melebihi batas ditolak sebelum handler dijalankan |
| **Context Timeout** | `middleware.ContextTimeout(REQUEST_TIMEOUT_SECONDS)` | Query/DB yang menggantung dibatalkan otomatis |
| **Security Headers** | `middleware.Secure()` | Menambahkan header proteksi browser (mis. `X-Content-Type-Options`, `X-Frame-Options`, `X-XSS-Protection`; HSTS pada deployment TLS) |
| **CORS Allowlist** | `middleware.CORSWithConfig` dengan `CORS_ALLOWED_ORIGINS` + `AllowCredentials` | Origin di luar allowlist tidak mendapat izin akses browser |

Rate limiter global maupun auth menggunakan *memory store* dengan masa kedaluwarsa 3 menit, sehingga penghitung otomatis dibersihkan dan tidak tumbuh tanpa batas.

### 7.2 SQL Injection & Query Abuse Hardening

1. **Parameterized Queries**: Seluruh query `pgx` menggunakan placeholder `$1`, `$2`, dst. Tidak ada interpolasi string input pengguna ke dalam SQL.
2. **Sort Whitelisting**: `queryutil.SanitizeSort(sortBy, sortOrder, allowedColumns, fallback)` hanya mengizinkan kolom dari map whitelist (`allowedRoleSortColumns`, `allowedUserSortColumns`) dan arah `ASC`/`DESC`. Nilai liar otomatis jatuh ke kolom default, sehingga klausa `ORDER BY` tidak dapat disuntik.
3. **ILIKE Wildcard Escaping**: `queryutil.EscapeLikePattern` meng-escape karakter `%`, `_`, dan `\` sebelum nilai dimasukkan ke pola `ILIKE '%...%'`. Query pencarian selalu menyertakan `ESCAPE '\'`, sehingga payload seperti `' OR 1=1 --` atau `%` diperlakukan sebagai teks literal, bukan wildcard/operator SQL.
4. **Instan Session Revocation**: Setiap request terproteksi memverifikasi `iam.user_sessions.revoked_at IS NULL`, `expires_at`, idle timeout, dan status user aktif sebelum handler dijalankan.

### 7.3 Matriks Variabel Keamanan

| Variabel | Default | Fungsi |
| :--- | :--- | :--- |
| `SESSION_IDLE_TIMEOUT_HOURS` | `12` | Batas idle sebelum sesi dianggap tidak aktif (dicek middleware & refresh). |
| `RATE_LIMIT_GLOBAL_RPS` | `20` | Rata-rata request per detik per IP untuk seluruh API. |
| `RATE_LIMIT_GLOBAL_BURST` | `40` | Toleransi burst global sebelum limiter menolak. |
| `RATE_LIMIT_AUTH_RPM` | `5` | Maksimum percobaan login/refresh per menit per IP. |
| `MAX_REQUEST_BODY_SIZE` | `2M` | Ukuran maksimum body request (format Echo, mis. `2M`). |
| `REQUEST_TIMEOUT_SECONDS` | `15` | Timeout konteks request/DB. |
| `COOKIE_SECURE` | `false` | Wajib `true` di production HTTPS untuk cookie refresh `HttpOnly`. |

---

## 8. Daftar Variabel Environment (`.env`)

Seluruh kredensial, TTL token, CORS, dan endpoint dikelola terpusat tanpa *hardcode* di kode program:

| Variabel | Level | Keterangan |
| :--- | :--- | :--- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_PORT` | Root | Kredensial & port kontainer PostgreSQL untuk Docker Compose. |
| `APP_PORT`, `APP_ENV` | Root, Backend | Port HTTP server Go (`8080`) dan mode lingkungan (`development`/`production`). |
| `DATABASE_URL` | Root, Backend | DSN koneksi PostgreSQL (`pgxpool`). **Wajib (Fail-Fast)**. |
| `JWT_SECRET` | Root, Backend | Kunci rahasia HMAC-SHA256 JWT Access Token. **Wajib (Fail-Fast)**. |
| `JWT_ACCESS_TTL_MINUTES` | Root, Backend | Masa berlaku Access Token dalam menit (default: `15`). |
| `JWT_REFRESH_TTL_HOURS` | Root, Backend | Masa berlaku Refresh Token & cookie dalam jam (default: `168`). |
| `COOKIE_SECURE` | Root, Backend | Set `true` di production HTTPS agar cookie `erp_refresh_token` hanya dikirim via TLS. |
| `CORS_ALLOWED_ORIGINS` | Root, Backend | Daftar origin frontend yang diizinkan (dipisahkan koma). |
| `INITIAL_ADMIN_USERNAME`, `INITIAL_ADMIN_EMAIL`, `INITIAL_ADMIN_PASSWORD` | Root, Backend | Kredensial bootstrap `SUPER_ADMIN` perdana saat database user masih kosong. |
| `VITE_API_BASE_URL` | Root, Frontend | Base URL API backend untuk Axios client (contoh: `http://localhost:8080/api/v1`). |
| `VITE_APP_NAME` | Root, Frontend | Nama aplikasi yang ditampilkan di judul halaman, login, dan sidebar. |
| `VITE_REQUEST_TIMEOUT_MS` | Root, Frontend | Batas timeout request Axios dalam milidetik (default: `15000`). |
| `SESSION_IDLE_TIMEOUT_HOURS` | Root, Backend | Batas idle sesi login sebelum dianggap tidak aktif (default: `12`). |
| `RATE_LIMIT_GLOBAL_RPS`, `RATE_LIMIT_GLOBAL_BURST` | Root, Backend | Kuota rate limiter global per IP (default RPS `20`, burst `40`). |
| `RATE_LIMIT_AUTH_RPM` | Root, Backend | Kuota ketat percobaan login/refresh per IP per menit (default `5`). |
| `MAX_REQUEST_BODY_SIZE` | Root, Backend | Batas ukuran body request; payload lebih besar ditolak (default `2M`). |
| `REQUEST_TIMEOUT_SECONDS` | Root, Backend | Timeout konteks eksekusi request/DB (default `15` detik). |
