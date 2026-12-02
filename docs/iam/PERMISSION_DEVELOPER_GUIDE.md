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
