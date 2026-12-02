# TASK: Implementasi Interactive Session Takeover, SQL Injection Hardening, & Multi-Layer Rate Limiter

Bertindaklah sebagai **Senior Fullstack & Security Platform Engineer (Go + React + PostgreSQL)**. Tugasmu adalah meningkatkan keamanan dan pengalaman pengguna pada modul **IAM & API Infrastructure** di proyek `project-erp` dengan menerapkan tiga pilar utama:
1. **Interactive Session Takeover** (mengganti *silent FIFO auto-revoke* saat kuota perangkat penuh menjadi dialog konfirmasi ambil alih sesi + notifikasi putus sesi instan di perangkat lama).
2. **SQL Injection & Query Abuse Hardening** (audit seluruh query `pgxpool`, standarisasi *whitelist* kolom `ORDER BY`, dan *escaping* karakter wildcard `ILIKE`).
3. **Multi-Layer Rate Limiter & API DoS Protection** (proteksi brute-force login, pembatas ukuran payload, security headers, dan timeout per request berbasis `.env`).

---

## 1. KONTEKS REPOSITORI & ATURAN WAJIB

- **Source of Truth Database**:
  - Gunakan struktur tabel yang sudah ada pada `backend/migrations/000002_init_iam_schema.up.sql` (`iam.users`, `iam.roles`, `iam.permissions`, `iam.user_roles`, `iam.role_permissions`, `iam.user_sessions`) **tanpa mengubah skema DDL**.
- **Zero Hardcoded Secrets / Config**:
  - Seluruh konfigurasi wajib dibaca dari `.env` (tambahkan variabel baru ke `.env`, `.env.example`, `backend/.env.example`, dan `docker-compose.yml`).
- **Kompatibilitas Akses HP (HTTP IP LAN)**:
  - Pertahankan helper `generateUUID()` berbasis fallback `crypto.getRandomValues` pada `frontend/src/` agar aplikasi tetap berfungsi normal saat diakses dari browser HP melalui alamat IP jaringan lokal (`http://172.27.x.x:5173`).
- **Tema UI**:
  - Seluruh modal, dialog konfirmasi, dan banner peringatan wajib mendukung tema **Light Mode (Biru Muda & Putih)** dan **Dark Mode (Biru Hitam / Deep Midnight Navy)** serta responsif pada layar ponsel maupun desktop.

---

## 2. KONFIGURASI ENVIRONMENT BARU (`.env` & `backend/internal/config/config.go`)

Tambahkan variabel konfigurasi berikut ke `.env`, `.env.example`, `backend/.env.example`, `docker-compose.yml`, serta muat ke dalam struct `Config` di `backend/internal/config/config.go` dengan nilai default yang aman:

```env
# Session & API Security Hardening
SESSION_IDLE_TIMEOUT_HOURS=12
RATE_LIMIT_GLOBAL_RPS=20
RATE_LIMIT_GLOBAL_BURST=40
RATE_LIMIT_AUTH_RPM=5
MAX_REQUEST_BODY_SIZE=2M
REQUEST_TIMEOUT_SECONDS=15
```

---

## 3. LAPISAN KEAMANAN 1: MULTI-LAYER RATE LIMITER & DoS PROTECTION (GO)

Perbarui `backend/cmd/api/main.go` dan `backend/internal/modules/iam/handler.go` menggunakan middleware bawaan Echo v4 (`github.com/labstack/echo/v4/middleware` dan `golang.org/x/time/rate`):

### A. Global API Hardening di `backend/cmd/api/main.go`
Pasang middleware berikut setelah `e.Use(middleware.Recover())` dan sebelum rute API:
1. **Security Headers**: `e.Use(middleware.Secure())` untuk menyuntikkan header `X-Frame-Options`, `X-Content-Type-Options: nosniff`, dan perlindungan XSS browser.
2. **Request Body Limit**: `e.Use(middleware.BodyLimit(cfg.MaxRequestBodySize))` (default `2M`) untuk mencegah serangan *Memory Exhaustion (OOM)* akibat payload JSON raksasa.
3. **Request Context Timeout**: `e.Use(middleware.ContextTimeout(time.Duration(cfg.RequestTimeoutSeconds) * time.Second))` (default `15s`) agar goroutine dan koneksi `pgxpool` tidak menggantung.
4. **Global Rate Limiter per IP**: Gunakan `middleware.RateLimiterWithConfig` berbasis `NewRateLimiterMemoryStoreWithConfig` dengan `Rate: rate.Limit(cfg.RateLimitGlobalRPS)` dan `Burst: cfg.RateLimitGlobalBurst` menggunakan `IdentifierExtractor: func(c echo.Context) (string, error) { return c.RealIP(), nil }`. Jika terlampaui, kembalikan HTTP **`429 Too Many Requests`** dengan response envelope standar proyek dan `"error_code": "RATE_LIMIT_EXCEEDED"`.

### B. Strict Auth Rate Limiter di `backend/internal/modules/iam/handler.go`
Pasang *rate limiter* khusus yang lebih ketat pada grup `/api/v1/auth` untuk mencegah *brute-force password* dan pembebanan CPU `bcrypt`:
- Terapkan khusus pada endpoint **`POST /api/v1/auth/login`** dan **`POST /api/v1/auth/refresh`**.
- Batasi sesuai `cfg.RateLimitAuthRPM` (default **5 request per menit per IP**, `Rate: rate.Every(time.Minute / time.Duration(rpm))`, `Burst: rpm`, `ExpiresIn: 3 * time.Minute`).
- Saat batas terlampaui, kembalikan HTTP **`429 Too Many Requests`** dengan pesan ramah pengguna: `"Terlalu banyak percobaan autentikasi. Silakan coba lagi dalam 1 menit."` dan `"error_code": "AUTH_RATE_LIMIT_EXCEEDED"`.

---

## 4. LAPISAN KEAMANAN 2: SQL INJECTION & QUERY ABUSE HARDENING (GO)

1. **Audit Seluruh Query Eksisting**:
   - Periksa seluruh file di `backend/internal/` dan pastikan **100% query SQL menggunakan *parameterized placeholders* (`$1`, `$2`, dst.)** tanpa konkatenasi string (`+` atau `fmt.Sprintf`) pada nilai input pengguna.
2. **Buat Package Utilitas Query Aman (`backend/internal/shared/queryutil/safe_sql.go`)**:
   - Buat utilitas standar yang akan dipakai oleh modul `iam` maupun seluruh modul CRUD pada sprint berikutnya:
     - `EscapeLikePattern(input string) string`: Melakukan *escape* karakter khusus PostgreSQL `LIKE/ILIKE` (`\`, `%`, `_`) menggunakan `strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)` agar input pencarian pengguna tidak memicu *wildcard backtracking DoS*.
     - `SanitizeSort(sortBy, sortOrder string, allowedColumns map[string]string, defaultCol string) (column string, direction string)`: Memvalidasi nama kolom pengurutan terhadap *strict whitelist map* dan memastikan arah pengurutan hanya `ASC` atau `DESC`.
3. **Terapkan pada Query Pencarian di `iam/repository.go`**:
   - Gunakan `queryutil.EscapeLikePattern` pada filter pencarian `ListUsers` dan `ListRoles` dengan klausa `ILIKE '%' || $n || '%' ESCAPE '\'`.

---

## 5. FITUR UTAMA: INTERACTIVE SESSION TAKEOVER & INSTANT REVOCATION

Ubah mekanisme pembatasan sesi aktif (`max_active_sessions`) pada `backend/internal/modules/iam/`:

### A. Update DTO & Error (`model.go`)
- Tambahkan `ForceTakeover bool` (`json:"force_takeover"`) pada `LoginRequest`.
- Buat struct `ActiveSessionInfo`:
  ```go
  type ActiveSessionInfo struct {
      ID         uuid.UUID `json:"id"`
      DeviceInfo *string   `json:"device_info"`
      UserAgent  *string   `json:"user_agent"`
      IPAddress  *string   `json:"ip_address"`
      LastUsedAt time.Time `json:"last_used_at"`
      CreatedAt  time.Time `json:"created_at"`
  }
  ```
- Buat error khusus `SessionLimitExceededError` yang menyimpan `MaxSessions int` dan `ActiveSessions []ActiveSessionInfo`.

### B. Update Repository & Service (`repository.go` & `service.go`)
1. **Kondisi Sesi Aktif (Termasuk Idle Timeout)**:
   - Sesi dianggap aktif hanya jika: `revoked_at IS NULL AND expires_at > NOW() AND last_used_at > NOW() - ($idleHours * INTERVAL '1 hour')`.
2. **Logika `CreateSessionWithInteractiveTakeover`**:
   - Di dalam transaksi database (`tx`), jika `maxSessions != nil && *maxSessions > 0`:
     - Kunci dan ambil daftar sesi aktif user (`FOR UPDATE`) diurutkan berdasarkan `last_used_at ASC`.
     - **Jika `len(activeSessions) >= *maxSessions` dan `!forceTakeover`**:
       - Batalkan transaksi (*rollback*), jangan buat sesi baru, dan kembalikan `SessionLimitExceededError` berisi daftar `activeSessions`.
     - **Jika `len(activeSessions) >= *maxSessions` dan `forceTakeover == true`**:
       - Cabut sesi terlama sebanyak `excess := len(activeSessions) - *maxSessions + 1` dengan meng-update `SET revoked_at = NOW()` pada `id` sesi tersebut, lalu buat sesi baru dan kembalikan token.
3. **Respons `409 Conflict` di `handler.go`**:
   - Jika `service.Login` mengembalikan `SessionLimitExceededError`, kirim HTTP **`409 Conflict`** dengan payload di dalam field `data`:
     ```json
     {
       "error_code": "SESSION_LIMIT_REACHED",
       "max_active_sessions": 1,
       "active_sessions": [
         {
           "id": "...",
           "device_info": "Chrome on Linux",
           "user_agent": "Mozilla/5.0...",
           "ip_address": "172.27.114.56",
           "last_used_at": "2026-12-02T08:30:00Z",
           "created_at": "2026-12-02T08:00:00Z"
         }
       ]
     }
     ```

### C. Instant Revocation Check pada Middleware `Authenticate` (`middleware.go`)
- Setelah memvalidasi signature JWT `access_token`, periksa status sesi di database berdasarkan primary key `claims.SessionID` (`IsSessionActive(ctx, sessionID, idleTimeoutHours)`).
- Jika sesi sudah memiliki `revoked_at IS NOT NULL`, sudah melewati `expires_at`, atau melewati *idle timeout*, langsung kembalikan HTTP **`401 Unauthorized`** dengan `"error_code": "SESSION_REVOKED"` pada payload `data` agar perangkat lama langsung terputus begitu melakukan aksi berikutnya.
- Terapkan kode error `"SESSION_REVOKED"` yang sama pada endpoint `POST /api/v1/auth/refresh` jika refresh token gagal karena sesi telah dicabut.

---

## 6. FRONTEND UI/UX: MODAL TAKEOVER & NOTIFIKASI SESI TERPUTUS

Perbarui `frontend/src/`:

1. **Modal Konfirmasi Interactive Takeover (`LoginPage.tsx`)**:
   - Saat submit login menerima HTTP **`409 Conflict`** dengan `error_code === 'SESSION_LIMIT_REACHED'`:
     - Pertahankan kredensial di state komponen dan buka **Modal Konfirmasi Ambil Alih Sesi**.
     - Tampilkan judul **"Batas Perangkat Aktif Tercapai"**, informasi kuota (`max_active_sessions`), serta daftar kartu perangkat aktif dari `active_sessions` (ikon Desktop/Mobile berdasarkan `user_agent`, nama perangkat/browser, `ip_address`, dan waktu terakhir aktif relatif).
     - Sediakan tombol **"Batal"** dan tombol utama **"Putuskan Sesi Lama & Masuk"** (dengan state *loading*) yang mengirim ulang `POST /auth/login` dengan `force_takeover: true`.
   - Jika menerima HTTP **`429 Too Many Requests`**, tampilkan pesan peringatan yang jelas pada form login.

2. **Axios Interceptor & Banner Informasi di Perangkat Lama (`api/client.ts` & `LoginPage.tsx`)**:
   - Pada response interceptor Axios, tangkap respons **`401 Unauthorized`** yang memiliki `error_code === 'SESSION_REVOKED'` (baik dari request API biasa maupun dari `/auth/refresh`), bersihkan state autentikasi di memori, dan arahkan ke `/login?reason=session_revoked`.
   - Di `LoginPage.tsx`, tampilkan *alert banner* yang jelas dan sopan saat query param `reason=session_revoked` terdeteksi:
     > *"Sesi Anda pada perangkat ini telah diakhiri karena akun digunakan untuk masuk di perangkat lain atau diputus oleh administrator."*

---

## 7. PEMBARUAN DOKUMENTASI TEKNIS (`docs/iam/`)

Perbarui dokumentasi di `docs/iam/`:
1. `docs/iam/ARCHITECTURE_AND_RBAC.md`:
   - Tambahkan diagram sequence Mermaid untuk alur **Interactive Session Takeover (`409 Conflict` -> `force_takeover: true` -> `401 SESSION_REVOKED`)**.
   - Dokumentasikan arsitektur pertahanan API (*Multi-Layer Rate Limiter*, *Body Limit*, *Context Timeout*, *Parameterized Queries*, *Sort Whitelisting*, dan *ILIKE Wildcard Escaping*).
2. `docs/iam/API_CONTRACT.md`:
   - Dokumentasikan field `force_takeover` pada `POST /api/v1/auth/login`, contoh respons `409 Conflict` (`SESSION_LIMIT_REACHED`), `401 Unauthorized` (`SESSION_REVOKED`), dan `429 Too Many Requests` (`RATE_LIMIT_EXCEEDED` / `AUTH_RATE_LIMIT_EXCEEDED`).

---

## 8. VERIFIKASI AKHIR

1. Jalankan `go build ./...` dan `go vet ./...` di `backend/` serta pastikan tidak ada error.
2. Jalankan `npm run build` di `frontend/` dan pastikan build TypeScript + Vite sukses tanpa error.
3. Jalankan ulang Docker Compose (`docker compose up --build -d`) dan verifikasi:
   - Login dengan user `CASHIER` (`max_active_sessions = 1`) di Laptop, lalu coba login di HP/Incognito -> muncul modal konfirmasi perangkat aktif (`409`), klik **"Putuskan Sesi Lama & Masuk"** -> HP masuk ke dashboard, dan sesi Laptop lama otomatis diarahkan ke `/login?reason=session_revoked` saat diklik.
   - Uji mengirim payload `' OR 1=1 --` pada login & pencarian user -> ditangani aman tanpa error SQL.
   - Uji mengirim > 5 percobaan login salah dalam 1 menit -> server memblokir dengan HTTP `429 Too Many Requests`.