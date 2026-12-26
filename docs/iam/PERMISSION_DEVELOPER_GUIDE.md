# Panduan Developer: Menambah Modul, Permission & Konfigurasi Baru

Panduan ini menjelaskan langkah standar untuk mendaftarkan *permission* baru, memproteksi endpoint backend Go, menjaga UI React dengan `<PermissionGuard>`, dan mengelola variabel `.env` pada Sprint berikutnya.

---

## 1. Mendaftarkan Permission Baru di Go Registry

Konvensi penamaan kode permission adalah **`module:resource:action`** (huruf kecil dan `snake_case`, misalnya `pos:invoice:void`).

1. Buka file [registry.go](file:///home/farras/project-erp/backend/internal/modules/iam/registry.go).
2. Tambahkan modul baru atau resource baru pada slice `PermissionRegistry`:

```go
{
	Module: "pos",
	Label:  "Point of Sale & Billing",
	Resources: []ResourceDef{
		{
			Resource: "invoice",
			Label:    "Invoices",
			Permissions: []PermissionDef{
				{Action: "create", Name: "Buat Tagihan POS", Description: "Membuat invoice transaksi baru"},
				{Action: "read", Name: "Lihat Daftar Tagihan", Description: "Melihat histori invoice"},
				{Action: "void", Name: "Batalkan Tagihan (Void)", Description: "Melakukan void pada invoice yang sudah terbit"},
			},
		},
	},
},
```

3. **Sinkronisasi Otomatis**: Saat backend dijalankan (`go run ./cmd/api`), `iam.SyncPermissions` otomatis melakukan `UPSERT` ke `iam.permissions` dan memberikan izin baru tersebut kepada `SUPER_ADMIN`. UI Filament Shield pada `/iam/roles/:id/edit` akan langsung menampilkan modul tab dan kartu resource baru tanpa perlu menulis kode UI tambahan!

---

## 2. Memasang Middleware Otorisasi di Route Echo

Saat mendaftarkan route modul baru di Go, pasang `svc.Authenticate` pada group dan `svc.RequirePermission("...")` pada masing-masing endpoint:

```go
posGroup := v1.Group("/pos", iamService.Authenticate)
posGroup.GET("/invoices", handler.ListInvoices, iamService.RequirePermission("pos:invoice:read"))
posGroup.POST("/invoices", handler.CreateInvoice, iamService.RequirePermission("pos:invoice:create"))
posGroup.POST("/invoices/:id/void", handler.VoidInvoice, iamService.RequirePermission("pos:invoice:void"))
```

Untuk mengambil konteks cabang dan cakupan data di dalam handler/service:

```go
authCtx, ok := iam.GetAuthContext(c)
if !ok {
	return response.Error(c, http.StatusUnauthorized, "Konteks otentikasi tidak ditemukan", "unauthenticated")
}

// authCtx.UserID         -> UUID pengguna
// authCtx.OutletID       -> *int dari header X-Outlet-ID (nil jika Global/HQ)
// authCtx.EffectiveScope -> "GLOBAL" | "OUTLET" | "SELF"
```

---

## 3. Menggunakan `<PermissionGuard>` & `<ProtectedRoute>` di React

1. **Proteksi Route Halaman** di [App.tsx](file:///home/farras/project-erp/frontend/src/App.tsx):

```tsx
<Route
  path="/pos/invoices"
  element={
    <ProtectedRoute permission="pos:invoice:read">
      <DashboardLayout>
        <InvoicesPage />
      </DashboardLayout>
    </ProtectedRoute>
  }
/>
```

2. **Proteksi Tombol / Komponen UI** menggunakan [PermissionGuard.tsx](file:///home/farras/project-erp/frontend/src/components/PermissionGuard.tsx):

```tsx
<PermissionGuard permission="pos:invoice:void">
  <button type="button" onClick={handleVoid}>
    Void Invoice
  </button>
</PermissionGuard>
```

3. **Pemeriksaan Programatik** via `useAuth()`:

```tsx
const { hasPermission, activeOutletId } = useAuth()
if (hasPermission('pos:invoice:create')) {
  // ...
}
```

Semua permintaan Axios melalui `apiClient` di [client.ts](file:///home/farras/project-erp/frontend/src/api/client.ts) otomatis menyisipkan `Authorization`, `X-Outlet-ID`, `X-Idempotency-Key`, dan menangani rotasi token `401` secara transparan.

---

## 4. Menambahkan Variabel `.env` Baru

Terapkan aturan **Zero Hardcoded Secrets & Endpoints**:
1. Tambahkan nama variabel beserta nilai contoh aman ke **ketiga template** yang relevan:
   - [/.env.example](file:///home/farras/project-erp/.env.example)
   - [backend/.env.example](file:///home/farras/project-erp/backend/.env.example) (jika dipakai backend)
   - [frontend/.env.example](file:///home/farras/project-erp/frontend/.env.example) (gunakan awalan `VITE_` jika dipakai frontend)
2. Tambahkan nilai lokal aktual ke `.env` masing-masing (file `.env` sudah masuk `.gitignore`).
3. Teruskan variabel tersebut di [docker-compose.yml](file:///home/farras/project-erp/docker-compose.yml) menggunakan sintaks `${NAMA_VARIABEL}`.
4. Untuk backend Go, tambahkan field di struct `Config` dan muat di `Load()` pada [config.go](file:///home/farras/project-erp/backend/internal/config/config.go) (tambahkan validasi fail-fast jika bersifat wajib).

---

## 5. Kontrak Track IAM: Role Eksternal, Masa Berlaku Akun & Self-Service Dokumen

Saat menambah modul, resource, atau permission baru, patuhi kontrak berikut agar patch IAM tetap konsisten:

1. **Allowlist read-only untuk `role_scope='EXTERNAL'`**
   - Jangan membuat denylist nama modul/aksi. Cukup daftarkan permission dengan `action: "read"` pada `iam/registry.go`; permission non-baca otomatis ditolak untuk role eksternal oleh `validateRolePermissionScope` (`ErrValidation`/`400`) dan tidak pernah lolos middleware walaupun tersisip di DB karena query otorisasi memuat `AND (r.role_scope = 'INTERNAL' OR p.action = 'read')`.
   - Semua query otorisasi (`HasPermission`, `RequirePermission`, `RequireAnyPermission`, `GetMe`) wajib mempertahankan klausa tersebut.
   - Role `is_system=true` ber-scope `INTERNAL` dan `SUPER_ADMIN` tidak boleh diubah ke `EXTERNAL` (`403`). Role eksternal bawaan `EXTERNAL_AUDITOR` (`is_system=false`) tidak di-reset oleh `SyncPermissions`; jangan menambahkan logika yang menghapus/menimpa role non-sistem saat startup.

2. **Kecocokan tipe akun & role**
   - `INTERNAL` hanya menerima role `INTERNAL`; `EXTERNAL` hanya menerima role `EXTERNAL` dan boleh `0` role. Validasi dilakukan di `replaceUserRoles` dalam transaksi yang sama dengan mutasi user.
   - Saat mengubah `user_type`, cek konflik role scope dan tautan karyawan lebih dulu (`409 Conflict`) sebelum update.
   - `hr.employees.user_id` tetap satu-satunya sumber tautan 1:1; `iam.users.employee_id` tidak dipakai.

3. **Masa berlaku akun (`access_expires_at`)**
   - Setiap jalur autentikasi (`Login`, `Refresh`/`RotateRefreshSession`, middleware `Authenticate`) wajib memeriksa `access_expires_at <= NOW()` dan mengembalikan `401` dengan `data.error_code = "ACCOUNT_EXPIRED"` serta pesan `"Masa berlaku akun ini telah berakhir. Silakan hubungi administrator."`.
   - Mutasi yang mengubah akun menjadi nonaktif atau expiry lampau wajib mencabut sesi aktif (`UPDATE iam.user_sessions SET revoked_at = NOW() ...`) dalam `DBTX` yang sama.
   - Frontend `api/client.ts` menangani `ACCOUNT_EXPIRED` ke `/login?reason=account_expired`; jangan mencoba refresh token untuk kode ini.

4. **Pencarian karyawan non-PII**
   - `GET /api/v1/iam/employees/search` hanya boleh mengembalikan field ringkas termasuk email kerja. Dilarang menambahkan NIK, gaji, atau nomor HP pribadi ke payload auto-fill user.
   - `username` tidak dapat diubah melalui `PUT /iam/users/:id`; UI menguncinya saat mode sunting.

5. **Penanda tangan eksternal & guard dokumen**
   - Slot internal (`EMPLOYEE`, `SUPERVISOR`, `HRD`, `CREATOR`, `APPROVER`) hanya menerima akun/karyawan internal. Slot eksternal (`VENDOR`, `COURIER`, `AUDITOR`, `RECEIVER`, `WITNESS`, `PATIENT`, `MANUAL`) menerima karyawan internal atau akun `EXTERNAL` aktif/non-kedaluwarsa dengan badge `"Eksternal · <party>"`.
   - `resolveActor` wajib memaksa `IsFinance=false` dan `CanReadPII=false` untuk akun eksternal. Guard akses dokumen eksternal memakai assignment snapshot (`IsAssignedSignerForSource`/`IsAssignedSignerForSnapshot`), bukan permission modul. `CreateSnapshot`, `AssignSignatory`, dan mode `SHARED_DEVICE` selalu `403` untuk akun eksternal; tanda tangan hanya `SELF_DEVICE` pada slot eksternal.
   - Pembatalan/void dokumen tetap wajib memanggil `RevokeSnapshot` dalam transaksi yang sama; snapshot `REVOKED` tidak boleh ditandatangani dan hilang dari inbox.
   - Frontend: pengguna `EXTERNAL` mendarat di `/documents/pending-signatures`; sidebar hanya menampilkan menu yang diizinkan + "Tanda Tangan Saya". Jangan menampilkan kontrol `AssignSignatory`/`SHARED_DEVICE` untuk akun eksternal.

6. **Migrasi & pengujian**
   - Perubahan skema ditambahkan sebagai migrasi reversible baru (contoh: `20261228170000_iam_external_role_scope_and_access_expiry.{up,down}.sql`) dan diuji `up → down → up`.
   - Test backend wajib mencakup: seed `EXTERNAL_AUDITOR`, penolakan permission non-baca, konversi scope role sistem `403`, konflik assignee `409`, mismatch tipe/role `400`, `ACCOUNT_EXPIRED` pada login/refresh/`Authenticate`, pencabutan sesi expiry lampau, filter user, dan isolasi self-service dokumen eksternal (0 role / `EXTERNAL_AUDITOR` hanya bisa miliknya, ditolak pada dokumen lain/mutasi).
