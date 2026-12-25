# DESIGN.md — Design System & Component Guide
## Enterprise Aesthetic & Health Clinic ERP (Frontend)

> Dokumen ini adalah **acuan tunggal (single source of truth)** untuk seluruh keputusan visual dan interaksi di `frontend/`.
> Seluruh token, nama kelas Tailwind, nama CSS variable, dan nama props komponen di bawah ini **diekstrak langsung dari kode aktual** — bukan usulan teoretis.
> Dokumen ini bersifat **read-only terhadap kode**: tidak ada file sumber yang diubah saat audit dilakukan.

**Versi stack yang menjadi dasar dokumen**

| Aspek | Nilai aktual | Sumber |
|---|---|---|
| UI library | React 19 + TypeScript 6 | `frontend/package.json` |
| Build tool | Vite 8 (`@vitejs/plugin-react`) | `frontend/vite.config.ts` |
| Styling | **Tailwind CSS v4** via `@tailwindcss/vite` — **tanpa `tailwind.config.*`** | `frontend/package.json`, `vite.config.ts` |
| Entry CSS | `@import "tailwindcss";` + `@custom-variant dark` | `frontend/src/index.css` |
| Data layer | TanStack React Query v5 + Axios | `package.json`, `src/App.tsx` |
| Routing | React Router v7 (`BrowserRouter`) | `src/App.tsx` |
| Ikon | `lucide-react` | seluruh komponen |
| Nama aplikasi | `VITE_APP_NAME` → default `'ERP System'`, contoh env: `Glory Clinic ERP` | `src/api/client.ts`, `.env.example` |
| Bahasa UI | Bahasa Indonesia (`<html lang="id">`) | `index.html` |

---

## 1. Filosofi Desain & Identitas Visual

### 1.1 Karakter antarmuka

Sistem dirancang sebagai **workspace operasional klinik multi-cabang**, bukan landing page marketing. Karakter yang dijaga:

1. **Bersih & low-noise.** Permukaan putih/biru- sangat muda sebagai kanvas (`--bg-app`), kartu putih (`--bg-surface`), dan satu aksen biru (`--primary`). Tidak ada gradien dekoratif, ilustrasi besar, atau ornamen — semua piksel dipakai untuk data.
2. **Kontras tinggi & hierarki tegas.** Tiga lapis teks baku: judul (`--text-primary`, `font-bold`), metadata (`--text-secondary`, `text-xs`/`text-[11px]`), dan aksen (`--primary-soft-text`). Label section selalu `uppercase tracking-wider` agar mata bisa memindai blok form panjang.
3. **Kepadatan informasi tanpa sesak.** Baris data memakai tinggi ringkas (`px-3 py-2`, `px-5 py-3`), sudut `rounded-xl`/`rounded-2xl`, dan border tipis 1px `--border-card` sebagai pemisah utama — **bayangan dipakai minimal** (`shadow-xs` untuk kartu, `shadow-sm` untuk elemen mengambang, `shadow-2xl` hanya untuk dialog).
4. **Satu bahasa visual lintas modul.** Semua halaman memakai primitif yang sama dari `frontend/src/modules/catalog/ui.tsx` (12 file mengimpor berkas ini, termasuk seluruh modul `hr/`). Modul baru (`attendance`, `payroll`, `taxation`, `pos`) **wajib** memakai primitif yang sama, bukan membuat ulang.
5. **Klinik-first.** Istilah bisnis natural: "Cabang", "Penempatan", "Gaji Pokok", "Tunjangan", "STR/SIP", "Cuti & Lembur", "Kuota Praktik", "Alasan Terminasi" — bukan nama kolom database.
6. **Auditable by design.** Setiap layar mutasi punya jalur balik yang jelas: badge status, banner sukses, banner error yang bisa ditutup, konfirmasi hapus, dan penampil riwayat perubahan yang manusiawi.

### 1.2 Standar copywriting Bahasa Indonesia

**DILARANG:**

| Dilarang | Contoh salah | Wajib diganti |
|---|---|---|
| Karakter `_` pada label/UI | `home_outlet_id`, `is_active`, `EXPIRING_SOON` | `Cabang Homebase`, `Status Aktif`, `Segera Kedaluwarsa` |
| UUID / angka ID mentah | `3f2a9c1e-…`, `Outlet #7` | `[JKT-01] Klinik Jakarta Selatan` |
| Kebocoran nama tabel/schema | `hr.employee_salaries` | `Gaji Pokok` |
| Raw JSON dump di layar utama | `<pre>{JSON.stringify(x)}</pre>` | tabel `Sebelum → Sesudah` atau daftar label-nilai |
| Enum mentah ber-underscore | `ON_LEAVE`, `DEACTIVATED` | `Cuti`, `Dinonaktifkan` |
| Tombol tanpa aksi jelas | `OK`, `Submit` | `Simpan Profil`, `Update Penempatan`, `Ya, Hapus` |

**WAJIB:**

- Label memakai **Title Case natural** untuk judul (`Employee Directory`, `Master Data HR`) dan **sentence case** untuk deskripsi/tombol aksi panjang.
- Tombol destruktif selalu spesifik: `Hapus Foto`, `Nonaktifkan Posisi`, `Ya, Hapus` — bukan `Hapus` polos tanpa konteks.
- Kondisi kosong selalu menjelaskan **langkah berikutnya**, bukan hanya "tidak ada data":
  ```tsx
  <EmptyState
    icon={Stethoscope}
    title="Tidak ada praktisi yang cocok"
    description={search.trim() || licenseStatus
      ? 'Ubah kata kunci atau filter status STR/SIP untuk melihat data lain.'
      : 'Isi detail STR/SIP pada karyawan berperan dokter/terapis.'}
  />
  ```
- Pesan error dinormalisasi lewat `extractErrorMessage(e, 'Gagal menyimpan kontrak')` dari `src/api/client.ts` — **fallback Bahasa Indonesia wajib ada** di setiap `onError`.
- Istilah flag "modul sprint berikutnya" memakai badge `Soon` (`text-[10px]`), contoh di sidebar `Antrean & Registrasi`, `Rekam Medis & EMR`, `Kasir & Billing POS`.

### 1.3 Peta sumber kebenaran (baca ini sebelum menulis UI baru)

| Kebutuhan | Berkas acuan |
|---|---|
| Token warna & base body | `frontend/src/index.css` |
| Primitif komponen | `frontend/src/modules/catalog/ui.tsx` |
| Formatter angka/tanggal/enum | `frontend/src/modules/catalog/format.ts` |
| Shell navigasi | `frontend/src/layouts/DashboardLayout.tsx` |
| Routing + provider | `frontend/src/App.tsx` |
| Gating izin | `frontend/src/components/PermissionGuard.tsx` |
| Tema light/dark | `frontend/src/contexts/ThemeContext.tsx` |
| Pola Master–Detail HR | `frontend/src/modules/hr/pages/EmployeeDirectoryPage.tsx` |
| Pola master CRUD inline | `frontend/src/modules/hr/pages/MasterHRPage.tsx` |
| Pola audit log manusiawi | `EmployeeDirectoryPage.tsx` (tab `audit`) + `frontend/src/modules/catalog/AuditTimeline.tsx` |
| Pola CRUD generated (modal + tabel + paginasi) | `frontend/src/modules/master/department/{ListPage,FormModal}.tsx` |
| Debounce search | `frontend/src/modules/hr/hooks/useHrQueries.ts` |

---

## 2. Sistem Warna & CSS Variables (`Design Tokens`)

### 2.1 Implementasi tema (Tailwind v4, tanpa config file)

```css
/* frontend/src/index.css */
@import "tailwindcss";
@custom-variant dark (&:where(.dark, .dark *));

:root { /* Light */ }
.dark  { /* Dark */ }
```

- **Tidak ada** `tailwind.config.js/ts`. Kustomisasi dilakukan murni lewat CSS (`:root`, `.dark`, `@custom-variant`).
- Dark mode memakai **class strategy varian**: `@custom-variant dark (&:where(.dark, .dark *))`, sehingga `dark:` aktif ketika `<html class="dark">`.
- `ThemeProvider` menambahkan/menghapus class `dark` pada `document.documentElement`, menyimpan preferensi di `localStorage` key **`erp_theme`**, dan fallback ke `prefers-color-scheme`.
- Setiap token didefinisikan **dua kali** (light + dark) — jangan menambah token hanya di satu blok.
- `color-scheme: light | dark` ikut di-set agar scrollbar & kontrol native selaras.

### 2.2 Tabel token lengkap (nilai aktual)

| CSS Variable | Light | Dark | Fungsi semantik | Kelas utilitas yang dipakai di kode |
|---|---|---|---|---|
| `--bg-app` | `#F0F9FF` | `#060B19` | Latar aplikasi / shell | `bg-[var(--bg-app)]` |
| `--bg-app-alt` | `#F8FAFC` | `#060B19` | Latar kontrol form, area dalam kartu, kartu timeline | `bg-[var(--bg-app-alt)]` |
| `--bg-surface` | `#FFFFFF` | `#0B132B` | Permukaan kartu, panel, sidebar, header | `bg-[var(--bg-surface)]` |
| `--bg-muted` | `#F1F5F9` | `#0F172A` | Hover baris/tombol ghost, header tabel, chip netral | `bg-[var(--bg-muted)]`, `bg-[var(--bg-muted)]/30`, `/40`, `/60` |
| `--border-subtle` | `#E0F2FE` | `#1D3557` | Border shell: sidebar, header, divider grup nav | `border-[var(--border-subtle)]` |
| `--border-card` | `#E2E8F0` | `#1E293B` | Border kartu, input, tabel, baris daftar (dominan) | `border-[var(--border-card)]`, `divide-[var(--border-card)]` |
| `--text-primary` | `#0F172A` | `#F1F5F9` | Teks utama, judul, nilai sel | `text-[var(--text-primary)]` |
| `--text-secondary` | `#475569` | `#94A3B8` | Metadata, label field, deskripsi, placeholder | `text-[var(--text-secondary)]`, `text-[var(--text-secondary)]/60` |
| `--primary` | `#0284C7` | `#0EA5E9` | Aksen utama: tombol primer, border fokus, ikon aktif | `bg-[var(--primary)]`, `text-[var(--primary)]`, `border-[var(--primary)]` |
| `--primary-hover` | `#0369A1` | `#0284C7` | Hover tombol primer | `hover:bg-[var(--primary-hover)]` |
| `--primary-soft-bg` | `#E0F2FE` | `rgba(14, 165, 233, 0.15)` | Latar lembut aksen: nav aktif, badge primary, item terpilih | `bg-[var(--primary-soft-bg)]` |
| `--primary-soft-text` | `#0369A1` | `#38BDF8` | Teks di atas latar lembut | `text-[var(--primary-soft-text)]` |

### 2.3 Warna status (palet Tailwind, bukan CSS variable)

Status **tidak** memakai CSS variable; dipakai keluarga warna Tailwind dengan pola *alpha background + teks 600 (light) / 400 (dark)*:

| Makna | Keluarga | Badge (`Badge`) | Alert (`Alert`) |
|---|---|---|---|
| Sukses / Aktif | `emerald` | `bg-emerald-500/15 text-emerald-600 dark:text-emerald-400` | `border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400` |
| Info / Netral-informatif | `sky` | `bg-sky-500/15 text-sky-600 dark:text-sky-400` | `border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-400` |
| Peringatan / Segera berakhir | `amber` | `bg-amber-500/15 text-amber-600 dark:text-amber-400` | `border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400` |
| Bahaya / Kedaluwarsa / Hapus | `rose` | `bg-rose-500/15 text-rose-600 dark:text-rose-400` | `border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400` |
| Netral / Nonaktif / Riwayat | `slate` | `bg-slate-500/15 text-slate-600 dark:text-slate-300` | — |
| Aksen merek | `--primary-soft-*` | `bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]` | — |

Overlay/backdrop dialog & drawer mobile: `bg-slate-950/60` + `backdrop-blur-xs`.

### 2.4 Pemetaan peran visual → kelas kanonik

```tsx
// Kartu / panel
"rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs"

// Shell (sidebar, header)
"border-[var(--border-subtle)] bg-[var(--bg-surface)]"

// Input & select
"w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm
 text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none
 disabled:cursor-not-allowed disabled:opacity-60"

// Tombol primer
"bg-[var(--primary)] text-white hover:bg-[var(--primary-hover)]"

// Nav aktif / item terpilih
"border-[var(--primary)] bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]"

// Baris data
"rounded-xl border border-[var(--border-card)] px-3 py-2 text-sm"

// Hover netral
"hover:bg-[var(--bg-muted)]"
```

### 2.5 Catatan audit warna (temuan, bukan instruksi perubahan)

| # | Temuan | Dampak | Rekomendasi (saat menyentuh file terkait) |
|---|---|---|---|
| 1 | `--bg-subtle` dipakai **5×** (`EmployeeDirectoryPage.tsx` baris 209/496/507, `EmployeeFormTabs.tsx` baris 262/279) tetapi **tidak didefinisikan** di `:root` maupun `.dark` | Background transparan → placeholder avatar/audit card tampak "menempel" ke kartu, dan tidak adaptif dark mode | Definisikan `--bg-subtle` di kedua blok, **atau** ganti ke `var(--bg-muted)` / `var(--bg-app-alt)` |
| 2 | `frontend/src/App.css` memakai `--accent`, `--accent-bg`, `--accent-border`, `--border`, `--text-h`, `--social-bg`, `--shadow` yang **tidak ada**, dan berkas ini **tidak diimpor** oleh `main.tsx` | Dead code sisa template Vite; membingungkan kontributor baru | Hapus berkas (di luar scope audit ini) |
| 3 | Font `'Inter'` dirujuk di `body` tetapi **tidak dimuat** (tidak ada `<link>` di `index.html`, tidak ada `@font-face`) | Render aktual memakai `system-ui` — metrik lebar bisa berbeda antar OS | Muat Inter via `@font-face`/CDN, atau hapus dari daftar jika memang mengandalkan system font |
| 4 | Beberapa layar menampilkan nominal tanpa formatter (`Rp {s.basic_salary}`, `Rp {a.amount}`) | Pemisah ribuan hilang (`Rp 10000000`) | Gunakan `formatRupiah()` dari `modules/catalog/format.ts` |

---

## 3. Tipografi & Hierarki Teks

### 3.1 Font family

```css
body {
  font-family: 'Inter', system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}
```

- **Sans (seluruh UI):** Inter → fallback system stack. Tidak ada display font.
- **Mono (`font-mono`):** memakai stack default Tailwind (`ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, …`), dipakai **hanya** untuk data berkode:
  - NIK/NIP karyawan: `<p className="font-mono text-[11px] …">{e.employee_number}</p>`
  - Nomor kontrak, nomor sertifikat, kode produk/SKU
  - Tanggal ISO pada matriks roster & nilai diff audit (`DiffValue`)
  - Angka nominal pada diff audit

### 3.2 Skala ukuran teks (yang benar-benar dipakai)

| Kelas | Ukuran | Penggunaan kanonik |
|---|---|---|
| `text-[10px]` | 10px | Micro-label: header tabel padat, chip `Soon`, caption placeholder foto "Belum ada foto", label kartu kuota (`text-[10px] font-semibold uppercase`) |
| `text-[11px]` | 11px | Metadata sekunder, badge (`Badge` = `text-[11px]`), hint/error field, NIP mono, timestamp, eyebrow sub-nav |
| `text-xs` | 12px | **Teks kontrol**: label `Field`, tombol (`Button` = `text-xs`), tab bar, sel tabel, deskripsi kartu, teks bantuan |
| `text-sm` | 14px | Isi utama: paragraf deskripsi, `TextInput` & `SelectInput`, baris daftar, header tabel generated |
| `text-base` | 16px | Judul kartu CTA dashboard ("Matriks Role & Permission (Shield)") |
| `text-lg` | 18px | Angka ringkasan (`StatCard` value), judul dialog (`FormModal`, konfirmasi hapus) |
| `text-2xl` | 24px | `PageHeader` H1, judul halaman list |
| `text-4xl`+ | — | Tidak dipakai di UI aplikasi |

**Rasio hierarki halaman (kanonik):**
`eyebrow 11px uppercase` → `H1 24px bold` → `deskripsi 14px secondary` → `judul kartu 14px bold uppercase` → `label 12px semibold uppercase` → `nilai 14px primary` → `metadata 11px secondary`.

### 3.3 Ketebalan & casing

| Pola | Kelas | Dipakai pada |
|---|---|---|
| Judul halaman | `text-2xl font-bold tracking-tight` | `PageHeader` |
| Eyebrow / kicker | `text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]` | `PageHeader` (`eyebrow="HR & Attendance"`) |
| Judul section kartu | `text-sm font-bold uppercase tracking-wider` | `SectionCard` title |
| Sub-judul blok dalam kartu | `text-xs font-bold uppercase tracking-wider text-[var(--text-secondary)]` | "Kontrak Kerja", "Tunjangan", "Riwayat Appraisal", "Pengalaman Kerja (Timeline)" |
| Label field | `text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]` | `Field` |
| Header tabel | `uppercase tracking-wider` + `text-[10px] font-bold` **atau** `text-xs font-semibold` | Dua varian ada di kode; lihat §6.11 |
| Badge | `text-[11px] font-semibold` | `Badge` |
| Angka kunci | `text-lg font-bold` / `text-2xl font-bold` | `StatCard`, dashboard |
| Nama entitas pada baris | `text-sm font-semibold text-[var(--text-primary)]` | Baris daftar karyawan, master |

Button dan tab selalu `text-xs font-semibold` (bukan `text-sm`) — ini yang membuat UI terasa "padat tapi rapi".

### 3.4 Format angka, tanggal, dan mata uang

Gunakan **selalu** helper dari `frontend/src/modules/catalog/format.ts`:

| Helper | Output contoh | Implementasi |
|---|---|---|
| `formatRupiah(10000000)` | `Rp 10.000.000,00` | `Intl.NumberFormat('id-ID', { style:'currency', currency:'IDR', maximumFractionDigits:2 })` |
| `formatNumber(1250.5)` | `1.250,5` | `Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 })` |
| `formatDate('2026-12-08')` | `8 Des 2026` | `Intl.DateTimeFormat('id-ID', { dateStyle:'medium' })` |
| `formatDateTime('2026-12-08T10:30:00Z')` | `8 Des 2026, 17.30` | `dateStyle:'medium', timeStyle:'short'` |
| `humanizeEnum('ON_LEAVE')` | `On Leave` | lowercase → split `_` → Title Case |
| `toDateInputValue(v)` | `2026-12-08` | `slice(0,10)` untuk `<input type="date">` |
| `todayDateInput()` | `2026-12-08` | default nilai tanggal form |

**Varian pada audit log & timeline HR** (`EmployeeDirectoryPage.tsx`) memakai format eksplisit:

```tsx
// tanggal lokal ringkas: "08 Des 2026"
d.toLocaleDateString('id-ID', { day:'2-digit', month:'short', year:'numeric' })

// timestamp lengkap + zona waktu: "08 Des 2026, 17.30 WIB"
new Date(l.created_at).toLocaleString('id-ID', {
  day:'2-digit', month:'short', year:'numeric',
  hour:'2-digit', minute:'2-digit', timeZoneName:'short',
})

// nominal pada diff audit: "Rp 10.000.000"
'Rp ' + Number(v).toLocaleString('id-ID')
```

**Waktu relatif** (`relTime`) dipakai di audit log: `baru saja`, `N menit lalu`, `N jam lalu`, `N hari lalu`, lalu jatuh ke tanggal absolut setelah 7 hari.

**Aturan:**
- Tanggal tak terbatas selalu ditulis **`Sekarang / Tidak Terbatas`** (bukan `null`, `-`, atau kosong).
- Rentang tanggal memakai `s/d`: `08 Jan 2026 s/d 31 Des 2026`.
- Nominal selalu prefiks `Rp` + spasi; jangan pernah menampilkan angka mentah tanpa pemisah ribuan.
- Desimal memakai koma (locale `id-ID`), bukan titik.

---

## 4. Spacing, Radius, Border & Elevasi

### 4.1 Skala spacing yang dipakai

| Konteks | Kelas | Catatan |
|---|---|---|
| Jarak antar-blok halaman | `space-y-5` (mayoritas), `space-y-6`, `space-y-4` | `space-y-5` = standar halaman HR; `space-y-6` = halaman list katalog |
| Padding dalam kartu (`SectionCard` body) | `p-5` | Tetap, sudah dibungkus komponen |
| Padding header kartu | `px-5 py-4` | Dengan `border-b` |
| Padding halaman utama | `p-4 sm:p-6` | Dari `DashboardLayout` `<main>` |
| Grid form (12 kolom) | `gap-3` (rapat, form padat) / `gap-4` (form profil) / `gap-2` (grid mini dalam blok) | Lihat §5 |
| Grid kartu statistik | `gap-4` atau `gap-5` | Dashboard |
| Kontrol form | `px-3.5 py-2` | `inputClass` di `ui.tsx` |
| Tombol | `px-3.5 py-2` (`Button`), `px-3 py-2` (label upload) | |
| Baris daftar | `px-3 py-2` (rapat) / `px-3 py-2.5` (baris karyawan dengan avatar) | |
| Sel tabel data | `px-5 py-3` / `px-5 py-4` (dengan konten dua baris) | |
| Chip filter (pill) | `px-3 py-1.5` + `rounded-full` | |
| Badge | `px-2.5 py-0.5` + `rounded-full` | |
| Gap ikon↔teks di tombol | `gap-1.5` (badge `gap-1`, nav `gap-3`) | |

### 4.2 Radius

| Kelas | Peran |
|---|---|
| `rounded-full` | Badge, pill filter, avatar inisial, tombol switch, indikator timeline |
| `rounded-xl` | **Default interaktif**: tombol, input, select, baris daftar, nav item, kotak ikon kecil |
| `rounded-2xl` | **Default kontainer**: kartu, panel, tab bar, dialog, tabel wrapper |
| `rounded-lg` | Elemen mini: chip kode, tombol ikon header, kotak label-nilai audit, thumbnail persegi |
| `rounded-md` | Micro-chip: badge `Soon`, kode entitas pada sel tabel generated |

Aturan praktis: **kontrol = `xl`, kontainer = `2xl`, elemen di dalam kontrol = `lg`/`md`**.

### 4.3 Border

- Ketebalan selalu `border` (1px) — tidak ada border 2px kecuali spinner (`border-2`) dan titik timeline (`border-2` aksen surface).
- Border kartu/input/tabel: `border-[var(--border-card)]`.
- Border shell (sidebar/header): `border-[var(--border-subtle)]`.
- Border fokus input: `focus:border-[var(--primary)]` + `focus:outline-none` (Login juga menambah `focus:ring-2 focus:ring-[var(--primary)]/20`).
- Border putus-putus: **hanya** untuk **state kosong / slot belum terisi**
  (`border border-dashed border-[var(--border-card)]` pada `EmptyState`, placeholder foto, avatar fallback).
- Border aksen tipis: `border-rose-500/30`, `border-amber-400/40` untuk alert/danger button.
- Pemisah horizontal: `border-t border-[var(--border-card)] pt-4` (antar-blok di dalam `SectionCard`) dan `border-b` pada header.
- Tabel: `divide-y divide-[var(--border-card)]` untuk baris generated; atau `border-b ... last:border-b-0` pada tabel katalog.

### 4.4 Elevasi

| Kelas | Penggunaan |
|---|---|
| `shadow-xs` | Kartu & panel standar (`SectionCard`, `StatCard`, tab bar, wrapper tabel) |
| `shadow-sm` | Elemen kecil mengangkat: logo sidebar, tab aktif, tombol CTA generated, tombol login |
| `shadow-xl` / `shadow-2xl` | Dialog/modal (`shadow-2xl`), kartu login (`shadow-xl shadow-sky-950/5 dark:shadow-black/40`) |
| Tanpa shadow | Baris daftar, input, badge, nav item — dipisahkan border |

Prinsip: **satu tingkat elevasi per lapisan**. Kartu di atas kanvas = `xs`. Dialog di atas segalanya = `2xl` + backdrop blur. Jangan menumpuk `shadow-md`/`lg` (tidak dipakai sama sekali di basis kode).

### 4.5 Scroll & tinggi kontainer

| Pola | Kelas aktual | Dipakai di |
|---|---|---|
| Daftar master (panel kiri) | `max-h-[62vh] space-y-2 overflow-auto pr-1` | `EmployeeDirectoryPage` daftar karyawan |
| Dialog form panjang | `max-h-[90vh] w-full max-w-2xl overflow-y-auto` | `FormModal` generated |
| Tabel lebar | `<div className="overflow-x-auto">` + `table min-w-[980px]` | `ProductListPage` |
| Tab bar sempit | `overflow-x-auto` + `flex min-w-max` | `TabBar` |
| Preview JSON audit (opsional, dalam `<details>`) | `max-h-40 overflow-auto` | `AuditTimeline` |
| Nav sidebar | `min-h-0 flex-1 space-y-2.5 overflow-y-auto px-3 py-4` | `DashboardLayout` |

Aturan: **scroll vertikal di daftar, scroll horizontal hanya pada tabel** — halaman tidak boleh punya horizontal scrollbar (§8).

---

## 5. Arsitektur Layout & Sistem Grid Responsif

### 5.1 Struktur `DashboardLayout`

```
┌──────────────────────────────────────────────────────────────┐
│ aside (sticky top-0 h-screen w-64 / w-20, hidden lg:flex)    │
│  ├─ brand header h-16 (logo 9×9 rounded-xl bg primary)       │
│  ├─ nav (group collapsible + sub-group Master)               │
│  └─ footer (kartu user + tombol Keluar)                      │
├──────────────────────────────────────────────────────────────┤
│ div.flex.min-w-0.flex-1.flex-col                              │
│  ├─ header sticky top-0 z-30 h-16 bg-surface/95 backdrop-blur │
│  │   ├─ mobile menu button (lg:hidden)                        │
│  │   ├─ outlet switcher (select, max-w-[230px])               │
│  │   ├─ theme toggle (Light/Dark)                             │
│  │   ├─ user chip (avatar inisial 2 huruf)                    │
│  │   └─ tombol Logout                                         │
│  └─ main.mx-auto.w-full.max-w-7xl.flex-1.p-4.sm:p-6 {children}│
└──────────────────────────────────────────────────────────────┘
```

Detail penting (nilai aktual):

| Elemen | Kelas / perilaku |
|---|---|
| Shell | `flex min-h-screen bg-[var(--bg-app)] text-[var(--text-primary)]` |
| Sidebar desktop | `sticky top-0 hidden h-screen shrink-0 flex-col overflow-hidden border-r border-[var(--border-subtle)] bg-[var(--bg-surface)] transition-all duration-200 lg:flex` + `w-64` (normal) / `w-20` (collapsed) |
| Sidebar mobile | overlay `fixed inset-0 z-50 flex lg:hidden`, backdrop `bg-slate-950/60 backdrop-blur-xs`, panel `w-72` |
| Header | `sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 px-4 backdrop-blur-sm sm:px-6` |
| Main | `mx-auto w-full max-w-7xl flex-1 p-4 sm:p-6` |
| Brand | Ikon `Shield` dalam `h-9 w-9 rounded-xl bg-[var(--primary)] text-white shadow-sm`; nama = `APP_NAME`; sub-label `Enterprise Shield IAM` (`text-[11px]`) |
| Nav item | `flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium transition-colors`; aktif `bg-[var(--primary-soft-bg)] text-[var(--primary-soft-text)]`; idle `text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]` |
| Grup nav (header) | `mb-1 flex w-full items-center justify-between rounded-lg px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]` + chevron rotate `-rotate-90` saat tertutup |
| Sub-grup Master | Indentasi `ml-2.5 border-l border-[var(--border-subtle)] pl-2` |
| Item disabled | `cursor-not-allowed … text-[var(--text-secondary)]/60` + badge `Soon` (`rounded-md bg-[var(--bg-muted)] px-1.5 py-0.5 text-[10px] font-medium`) |
| Outlet switcher | `<select>` `max-w-[230px] rounded-xl border … px-3 py-1.5 text-xs font-medium`, opsi global `Semua Cabang / Kantor Pusat (Global)`, opsi cabang `[{outlet.code}] {outlet.name}` |
| Footer sidebar | Kartu user `rounded-xl bg-[var(--bg-muted)] px-3 py-2.5` (nama + `@username • Scope: EFFECTIVE_SCOPE`), lalu tombol `Keluar` (`text-rose-600 hover:bg-rose-500/10`) |

**Perilaku navigasi:**
- Grup terbuka otomatis saat route aktif (`openGroups` + `lastAutoOpenKey`), termasuk sub-grup Master.
- Saat collapsed (`w-20`), semua grup dirender flat dengan divider `h-px bg-[var(--border-subtle)]` dan item hanya ikon + `title` tooltip.
- Visibilitas grup disaring oleh `hasPermission` per item dan `anyOf` per grup; grup kosong tidak dirender.
- Mobile: klik item menutup overlay (`setMobileOpen(false)`).

### 5.2 Grid 12 kolom (standar form)

Form HR memakai **`grid grid-cols-12 gap-3`** dengan proporsi tetap. Total commit kode: 17 blok `grid-cols-12`.

| Blok | Pola kelas | Lebar efektif |
|---|---|---|
| Field penuh | `col-span-12` | 12/12 — untuk field lebar/akhir baris & baris tombol aksi |
| Dua kolom | `col-span-12 md:col-span-6` | 6/12 di `md` |
| Tiga kolom | `col-span-12 md:col-span-4` | 4/12 |
| Empat kolom | `col-span-12 md:col-span-6 xl:col-span-3` | 3/12 di `xl` |
| Field sempit (tahun, level) | `col-span-6 md:col-span-2` atau `col-span-12 md:col-span-2` | 2/12 |
| Baris tombol | `col-span-12 flex flex-wrap gap-2` | — |
| Toggle di baris field | `col-span-12 md:col-span-2 flex items-end pb-1` | sejajar baseline input |

Contoh nyata (Penempatan Cabang, `EmployeeDirectoryPage.tsx`):

```tsx
<div className="grid grid-cols-12 gap-3 items-end">
  <div className="col-span-12 md:col-span-6 xl:col-span-3">
    <Field label="Cabang" required><SelectInput … /></Field>
  </div>
  <div className="col-span-12 md:col-span-6 xl:col-span-3">
    <Field label="Posisi" required><SelectInput … /></Field>
  </div>
  <div className="col-span-12 md:col-span-6 xl:col-span-2">
    <Field label="Level"><SelectInput … /></Field>
  </div>
  <div className="col-span-12 md:col-span-6 xl:col-span-2">
    <Field label="Efektif Dari" required><TextInput type="date" … /></Field>
  </div>
  <div className="col-span-12 md:col-span-6 xl:col-span-2">
    <Field label="Berlaku Sampai"><TextInput type="date" … /></Field>
  </div>
  <div className="col-span-12 xl:col-span-2 flex items-end pb-1">
    <label className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
      <input type="checkbox" … /> Cabang Utama
    </label>
  </div>
  <div className="col-span-12 flex flex-wrap gap-2">
    <Button type="button" variant="primary">Tambah Penempatan</Button>
    <Button type="button" variant="secondary">Batal</Button>
  </div>
</div>
```

**Aturan turunan:**
- Selalu `items-end` bila satu baris mencampur `Field` + tombol/toggle → label & kontrol rata bawah.
- Tombol submit dalam grid diberi `col-span-12` (bukan `justify-self`).
- Untuk form panjang non-12-col, varian yang sah: `grid gap-4 md:grid-cols-2 xl:grid-cols-3` (profil karyawan) dan `grid gap-3 md:grid-cols-2 xl:grid-cols-4` (master HR), `xl:grid-cols-6` (roster/geofence padat).
- Grid mini di dalam blok memakai `grid grid-cols-12 gap-2` (bukan `gap-3`) agar tetap rapat.

### 5.3 Master–Detail split layout

Dua rasio yang sudah terbukti, **pilih salah satu**:

| Rasio | Kelas | Kapan dipakai |
|---|---|---|
| Panel daftar sempit | `grid gap-5 xl:grid-cols-[340px_minmax(0,1fr)]` | Direktori karyawan: daftar kiri 340px tetap, workspace kanan fleksibel |
| Dua panel seimbang | `grid gap-5 xl:grid-cols-[1.1fr_0.9fr]` | Kepatuhan medis: daftar praktisi vs form STR/SIP + kuota |

Struktur kanonik:

```tsx
<div className="grid gap-5 xl:grid-cols-[340px_minmax(0,1fr)]">
  <SectionCard title="Daftar Karyawan" description="Cari dan pilih karyawan untuk dikelola.">
    {/* filter: search + select + daftar scroll max-h-[62vh] */}
  </SectionCard>

  <div className="space-y-4">
    <TabBar tabs={TABS} active={tab} onChange={setTab} />
    {tab === 'profile' && <EmployeeFormTabs … />}
  </div>
</div>
```

Ketentuan:
- Di bawah `xl` panel menjadi satu kolom (daftar di atas, detail di bawah) — **jangan** paksa split di mobile.
- Panel detail selalu dimulai dengan `TabBar` bila ada >2 domain data.
- Bila belum ada item terpilih, tampilkan teks panduan, bukan form kosong:
  `<p className="text-sm text-[var(--text-secondary)]">Pilih karyawan terlebih dahulu.</p>`
- Header halaman (`PageHeader`) berada **di luar** grid, diikuti banner error/sukses.

### 5.4 Halaman workspace penuh (pengganti drawer)

Tidak ada komponen Drawer di basis kode. Entitas kompleks (produk, ingredient, treatment, package, membership) memakai **route workspace penuh**:

```
/master/products        → ProductListPage
/master/products/new    → ProductWorkspace
/master/products/:id    → ProductWorkspace
```

Setiap route dibungkus `ProtectedRoute permission="…"` + `DashboardLayout` (`App.tsx`). Untuk sprint berikutnya (`attendance`, `payroll`, `taxation`, `pos`), ikuti pola: **list page + workspace page + route izin terpisah untuk create/read/update**.

---

## 6. Katalog Komponen UI (`Component Reference`)

Semua primitif berada di **`frontend/src/modules/catalog/ui.tsx`** (satu-satunya sumber; diimpor lintas modul dengan path relatif `../../catalog/ui`).

Ekspor: `Badge`, `PageHeader`, `SectionCard`, `Field`, `TextInput`, `TextArea`, `SelectInput`, `Button`, `Toggle`, `TabBar` (+ tipe `TabItem`), `Alert`, `EmptyState`, `LoadingBlock`, `StatCard`, tipe `BadgeTone`.

### 6.1 `SectionCard` — kontainer utama

| Prop | Tipe | Default | Wajib |
|---|---|---|---|
| `title` | `string` | — | tidak |
| `description` | `string` | — | tidak |
| `actions` | `ReactNode` | — | tidak |
| `children` | `ReactNode` | — | **ya** |
| `className` | `string` | `''` | tidak |

Perilaku: header (dengan `border-b`) hanya dirender jika salah satu dari `title`/`description`/`actions` ada. Body selalu `p-5`.

```tsx
<section className="rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] shadow-xs …">
  <div className="flex flex-col gap-2 border-b border-[var(--border-card)] px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
    <h2 className="text-sm font-bold uppercase tracking-wider text-[var(--text-primary)]">{title}</h2>
    <p className="mt-1 text-xs text-[var(--text-secondary)]">{description}</p>
    <div className="flex flex-wrap items-center gap-2">{actions}</div>
  </div>
  <div className="p-5">{children}</div>
</section>
```

Pemakaian kanonik:

```tsx
<SectionCard
  title="Penempatan Cabang & Kontrak"
  description="Penempatan multi-outlet (utama/sekunder + periode efektif) dan kontrak kerja."
  actions={<Button variant="secondary" onClick={muatUlang}>Muat Ulang</Button>}
>
  …
</SectionCard>
```

### 6.2 `PageHeader` — kepala halaman

| Prop | Tipe | Wajib |
|---|---|---|
| `title` | `string` | **ya** |
| `description` | `string` | tidak |
| `actions` | `ReactNode` | tidak |
| `eyebrow` | `string` | tidak |

```tsx
<PageHeader
  eyebrow="HR & Attendance"
  title="Employee Directory"
  description="Master karyawan, PII SSOT, penempatan multi-cabang, kontrak, kompensasi, dan offboarding."
  actions={<Button variant="secondary"><Plus className="h-4 w-4" />Karyawan Baru</Button>}
/>
```

Kelas kunci: eyebrow `mb-1 text-[11px] font-bold uppercase tracking-[0.18em] text-[var(--primary)]`; judul `text-2xl font-bold tracking-tight`; deskripsi `mt-1 max-w-3xl text-sm text-[var(--text-secondary)]`; actions `flex flex-wrap items-center gap-2`. Layout responsif: `flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between`.

> Catatan: halaman list yang di-generate (`modules/master/**/ListPage.tsx`) belum memakai `PageHeader` dan menulis H1 manual — saat menyentuhnya, migrasikan ke `PageHeader` agar konsisten.

### 6.3 `Button`

| Prop | Tipe | Default |
|---|---|---|
| `variant` | `'primary' \| 'secondary' \| 'danger' \| 'ghost'` | `'secondary'` |
| `className` | `string` | `''` |
| lainnya | `ButtonHTMLAttributes<HTMLButtonElement>` | — |

Basis kelas:
```
inline-flex items-center justify-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold
transition disabled:cursor-not-allowed disabled:opacity-50
```

| Variant | Kelas | Kapan |
|---|---|---|
| `primary` | `bg-[var(--primary)] text-white hover:bg-[var(--primary-hover)]` | Aksi utama per blok: Simpan, Tambah, Update |
| `secondary` | `border border-[var(--border-card)] text-[var(--text-primary)] hover:border-[var(--primary)] hover:text-[var(--primary)]` | Aksi alternatif/default: Batal, Muat Kuota, Simpan Sekunder |
| `danger` | `border border-rose-500/30 text-rose-600 hover:bg-rose-500/10 dark:text-rose-400` | Aksi destruktif non-modal: Hapus Aturan, Batalkan Shift |
| `ghost` | `text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]` | Aksi inline pada baris: Edit, ikon `Trash2` |

**Aturan wajib:** komponen ini **memaksa `type="button"`** sebelum spread props. Artinya:
- Semua tombol non-submit bebas memakainya (default aman, tidak memicu submit form).
- Untuk tombol **submit** di dalam `<form>`, gunakan `<button type="submit">` native (pola `FormModal` generated), karena `Button` tidak bisa menjadi submit.

Perilaku state:
- **hover:** perubahan warna/border saja (tanpa translate/scale) — konsisten di seluruh aplikasi.
- **focus:** mengandalkan `focus-visible` browser + `focus:outline-none` pada input; tidak ada ring kustom pada `Button`.
- **disabled:** `disabled:opacity-50` + `disabled:cursor-not-allowed`; saat mutation pending, teks diganti status proses (`Menyimpan...`, `Menghapus...`, `Mengunggah...`).
- **loading:** tidak ada spinner bawaan; pola aktual = ganti label + `disabled={mutation.isPending}`.

```tsx
<Button type="button" variant="primary" disabled={addAssignment.isPending} onClick={…}>
  {editingAssignment ? 'Update Penempatan' : 'Tambah Penempatan'}
</Button>
{editingAssignment && (
  <Button type="button" variant="secondary" onClick={resetAssignment}>Batal</Button>
)}
{/* aksi baris */}
<Button variant="ghost" onClick={() => mulaiEdit(a.id)}>Edit</Button>
<Button variant="ghost" onClick={() => { if (confirm('Hapus penempatan ini?')) deleteAssignment.mutate(a.id) }}>
  <Trash2 className="h-4 w-4" />
</Button>
```

Ikon di tombol: `h-4 w-4` untuk tombol utama, `h-3.5 w-3.5` untuk tombol kecil/danger di tabel.

### 6.4 `Badge`

| Prop | Tipe | Default |
|---|---|---|
| `children` | `ReactNode` | — (wajib) |
| `tone` | `'primary' \| 'success' \| 'warning' \| 'danger' \| 'neutral' \| 'info'` (`BadgeTone`) | `'neutral'` |

Basis: `inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-semibold`.

**Kamus pemakaian status (wajib konsisten):**

| Domain | Nilai | Tone + label |
|---|---|---|
| Status kerja | `ACTIVE` → success `Aktif`-style; `PROBATION` → info; lainnya → neutral | `tone={e.employment_status === 'ACTIVE' ? 'success' : e.employment_status === 'PROBATION' ? 'info' : 'neutral'}` |
| Penempatan | `is_primary` → primary `Cabang Utama`; else neutral `Sekunder` | |
| Masa berlaku | aktif → success `Aktif`; `effective_to` lewat → warning `Berakhir`; else neutral `Nonaktif` | |
| Kontrak | `ACTIVE` → success `Aktif`; `EXPIRED`/ended → warning; `TERMINATED` → danger | |
| Gaji | aktif → success `Aktif`; nonaktif → neutral `Riwayat` | |
| Aksi audit | `CREATED`/`ACTIVATED` → success; `DELETED`/`TERMINATED` → danger; `DEACTIVATED` → warning; lainnya → info | Lihat §7.5 |
| Lisensi medis | `EXPIRED`/`CRITICAL_30` → danger; `WARNING_60` → warning; `NOTICE_90` → info; `VALID` → success; `UNSET` → neutral | `MedicalLicenseBadge` |
| Roster | `CONFIRMED`/`COMPLETED` → success; `CANCELLED` → danger; else primary; `Floating` → warning; `Tukar Shift` → info | `RosterMatrixGrid` |
| Pre-order | warning `PO • N Hari` | `ProductListPage` |

```tsx
<Badge tone="success">Aktif</Badge>
<Badge tone="primary">Cabang Utama</Badge>
<Badge tone="warning">Berakhir</Badge>
<Badge tone="danger"><ShieldAlert className="h-3 w-3" />SIP Kedaluwarsa</Badge>
```

### 6.5 `Field` (wrapper label + kontrol + hint/error)

| Prop | Tipe | Wajib |
|---|---|---|
| `label` | `string` | **ya** |
| `htmlFor` | `string` | tidak |
| `required` | `boolean` | tidak |
| `hint` | `string` | tidak |
| `error` | `string \| null` | tidak |
| `children` | `ReactNode` | **ya** |

Perilaku: bintang merah `text-rose-500` bila `required`; `hint` disembunyikan saat ada `error`; error berwarna `text-rose-500` dan `font-semibold`.

```tsx
<Field label="Gaji Pokok (IDR)" required hint="Nilai sebelum tunjangan & potongan.">
  <TextInput type="number" value={salary.basic_salary} onChange={…} placeholder="0.00" />
</Field>
```

### 6.6 `TextInput` / `TextArea` / `SelectInput`

Menerima seluruh atribut HTML native (`InputHTMLAttributes`, `TextareaHTMLAttributes`, `SelectHTMLAttributes`) + `className` tambahan (di-append setelah `inputClass`).

`inputClass` (dipakai ketiganya):
```
w-full rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-2 text-sm
text-[var(--text-primary)] focus:border-[var(--primary)] focus:outline-none
disabled:cursor-not-allowed disabled:opacity-60
```

**Aturan konversi payload (`"" → null`) — WAJIB:**

| Kasus | Salah | Benar |
|---|---|---|
| Tanggal opsional | `effective_to: ''` | `effective_to: norm(v)` → `null` |
| Angka opsional | `job_level_id: ''` lalu `Number('') = 0` | `v ? Number(v) : null` |
| FK opsional | `salary_grade_id: ''` terkirim | `salary_grade_id: salary_grade_id ? Number(x) : null` |
| Teks opsional | `notes: '   '` | `notes: norm(notes)` (trim → null) |

Helper yang sudah dipakai konsisten di `EmployeeDirectoryPage.tsx`:

```tsx
const norm = (v?: string) => { const s = (v ?? '').trim(); return s === '' ? null : s }
```

**Larangan input ID manual:** dropdown relasi wajib `<SelectInput>`/`<select>` dengan label entitas, bukan `<TextInput>` berisi angka:

```tsx
<SelectInput value={assign.outlet_id} onChange={(e) => setAssign({ ...assign, outlet_id: e.target.value })}>
  <option value="">Pilih</option>
  {(outlets.data ?? []).map((o) => (
    <option key={String(o.id)} value={String(o.id)}>[{o.code}] {o.name}</option>
  ))}
</SelectInput>
```

Konvensi opsi:
- Placeholder wajib: `Pilih`, `Pilih perusahaan`, `Pilih cabang`, `Semua posisi`, atau `(Opsional)`.
- Label opsi referensi: `[{code}] {name}` untuk entitas berkode; `{name} ({code})` untuk master HR; `{name} ({start_time}-{end_time})` untuk shift.
- `value` selalu `String(id)` (select native hanya string), konversi ke angka saat membangun payload.

Teks panjang memakai `TextArea` (auto tersedia) — dipakai untuk catatan/alasan multi-baris.

### 6.7 `Toggle` (switch boolean)

| Prop | Tipe | Wajib |
|---|---|---|
| `checked` | `boolean` | **ya** |
| `onChange` | `(next: boolean) => void` | **ya** |
| `label` | `string` | **ya** |
| `description` | `string` | tidak |
| `disabled` | `boolean` | tidak |

Anatomi: kartu `rounded-xl border border-[var(--border-card)] bg-[var(--bg-app-alt)] px-3.5 py-3` (label kiri, switch kanan). Track `h-6 w-11 rounded-full border`; aktif `border-[var(--primary)] bg-[var(--primary)]`, nonaktif `border-[var(--border-card)] bg-[var(--bg-muted)]`. Knob `h-4 w-4 rounded-full bg-white shadow-xs` dengan translasi `translate-x-1` / `translate-x-5`, berisi ikon `Check` (aktif) atau `Minus` (nonaktif) ukuran `h-2.5 w-2.5 stroke-[3]`.

Aksesibilitas: `role="switch"`, `aria-checked`, `aria-label={label}`.

```tsx
<Toggle checked={emp.is_active} onChange={(v) => setEmp({ ...emp, is_active: v })}
        label="Karyawan Aktif" description="Nonaktifkan untuk menyembunyikan dari operasi." />
```

Aturan penempatan: selalu di dalam `div className="flex items-end pb-1"` (grid) atau `col-span-12` penuh jika deskripsi panjang.

### 6.8 `TabBar` (navigasi dalam halaman)

Tipe item: `TabItem = { id: string; label: string; icon?: LucideIcon; disabled?: boolean }`

| Prop | Tipe | Wajib |
|---|---|---|
| `tabs` | `TabItem[]` | **ya** |
| `active` | `string` | **ya** |
| `onChange` | `(id: string) => void` | **ya** |

Wadah: `overflow-x-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-1.5 shadow-xs`; inner `flex min-w-max items-center gap-1`. Tab aktif: `bg-[var(--primary)] text-white shadow-sm`. Idle: `text-[var(--text-secondary)] hover:bg-[var(--bg-muted)] hover:text-[var(--text-primary)]`. Disabled: `cursor-not-allowed opacity-45`.

```tsx
const TABS = [
  { id: 'profile', label: 'Profil & PII', icon: UserRound },
  { id: 'assignment', label: 'Penempatan & Kontrak', icon: Building2 },
  { id: 'compensation', label: 'Kompensasi & Kinerja', icon: Wallet },
  { id: 'medical', label: 'Medis & Jadwal', icon: Stethoscope },
  { id: 'offboarding', label: 'Offboarding', icon: BadgeCheck },
  { id: 'audit', label: 'Audit Log', icon: History },
]
<TabBar tabs={TABS} active={tab} onChange={setTab} />
```

Konvensi: tab `Audit Log`/`Riwayat` selalu **terakhir**; perpindahan tab mereset state edit (`setEditingId(null)`, lihat `MasterHRPage`).

### 6.9 `Alert` (banner error & sukses)

| Prop | Tipe | Wajib |
|---|---|---|
| `children` | `ReactNode` | **ya** |
| `tone` | `'success' \| 'error' \| 'info' \| 'warning'` | tidak (default `'info'`) |
| `onClose` | `() => void` | tidak |

Basis: `flex items-start justify-between gap-3 rounded-xl border px-4 py-3 text-sm` + `whitespace-pre-line` pada isi (mendukung pesan multi-baris dari backend). Tombol tutup `aria-label="Tutup notifikasi"` ikon `X h-4 w-4`.

**Pola state standar** (hampir semua halaman):

```tsx
const [banner, setBanner] = useState<string | null>(null)  // sukses
const [err, setErr] = useState<string | null>(null)        // error

{err && <Alert tone="error" onClose={() => setErr(null)}>{err}</Alert>}
{banner && <Alert tone="success" onClose={() => setBanner(null)}>{banner}</Alert>}
```

Ketentuan:
- Banner diletakkan **tepat di bawah `PageHeader`**, sebelum grid konten.
- Setiap `onSuccess` mutation: set banner positif (spesifik: "Penempatan cabang berhasil ditambahkan."), lalu `setErr(null)`.
- Setiap `onError`: `setErr(extractErrorMessage(e, 'Gagal …'))` dan `setOk(null)`.
- Alert `warning` dipakai untuk konteks non-error yang penting, mis. status terminasi aktif (`<Alert tone="warning">Status terminasi saat ini: …</Alert>`).

### 6.10 `EmptyState`, `LoadingBlock`, `StatCard`

**`EmptyState`**

| Prop | Tipe | Wajib |
|---|---|---|
| `title` | `string` | **ya** |
| `description` | `string` | tidak |
| `action` | `ReactNode` | tidak |
| `icon` | `LucideIcon` | tidak |

Wadah: `flex flex-col items-center justify-center rounded-2xl border border-dashed border-[var(--border-card)] bg-[var(--bg-app-alt)] px-6 py-10 text-center`; ikon dalam lingkaran `mb-3 flex h-11 w-11 … rounded-full bg-[var(--primary-soft-bg)] text-[var(--primary)]`.

**`LoadingBlock`**

| Prop | Tipe | Default |
|---|---|---|
| `label` | `string` | `'Memuat data...'` |

Wadah: `flex items-center justify-center rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] px-6 py-10 text-sm text-[var(--text-secondary)]`; spinner `mr-3 h-4 w-4 animate-spin rounded-full border-2 border-[var(--primary)] border-t-transparent`.

Label wajib spesifik: `Memuat karyawan...`, `Memuat praktisi...`, `Memuat riwayat harga...`, `Memuat riwayat perubahan...`.

**`StatCard`**

| Prop | Tipe | Wajib |
|---|---|---|
| `label` | `string` | **ya** |
| `value` | `string` | **ya** |
| `subtext` | `string` | tidak |
| `tone` | `BadgeTone` | tidak (default `neutral`) |

```tsx
<StatCard label="Total Quota" value={formatNumber(totalQuota)}
          subtext="Akumulasi seluruh benefit aktif" tone="info" />
```

**Urutan render state yang benar** (ikuti `EmployeeDirectoryPage`):
`isLoading` → `LoadingBlock` › `data.length === 0` → `EmptyState` › `isFetching` → spinner kecil di dalam input (`Loader2` absolute right-3).

### 6.11 Tabel data

Dua keluarga tabel yang sah:

| Tipe | Ciri | Berkas acuan |
|---|---|---|
| **Tabel data katalog** | Wrapper `overflow-hidden rounded-2xl border … shadow-xs` > `overflow-x-auto` > `table w-full min-w-[980px] border-collapse text-left text-sm`; header `bg-[var(--bg-muted)]/60 text-[10px] font-bold uppercase tracking-wider`; baris hover `hover:bg-[var(--bg-muted)]/30`; paginasi kustom di footer | `ProductListPage.tsx` |
| **Tabel generated master** | `table w-full border-collapse text-left text-sm`; header `text-xs font-semibold uppercase tracking-wider`; `tbody divide-y divide-[var(--border-card)]`; sel `px-5 py-4 align-top`; empty/loading via satu `<tr><td colSpan={99}>`; paginasi meta `Halaman X dari Y (N data)` | `modules/master/department/ListPage.tsx` |
| **Tabel padat (roster)** | `text-left text-xs`, header `font-semibold uppercase tracking-wider`, sel `px-4 py-3` | `RosterMatrixGrid.tsx` |

Aturan sel:
- Nama entitas primer: `text-sm font-semibold text-[var(--text-primary)]`.
- Kode/ID bisnis: `font-mono text-[11px] text-[var(--text-secondary)]`.
- Teks panjang: `line-clamp-2 max-w-[28ch]` + `title` attribute (tooltip).
- Referensi FK: chip kode `rounded-md bg-[var(--primary-soft-bg)] px-2 py-0.5 text-[11px] font-bold text-[var(--primary-soft-text)]` + nama entitas di sebelahnya; **jangan** cetak `#id` kecuali benar-benar tidak ada nama (`'#' + String(item.company_id)` hanya sebagai fallback terakhir).
- Kolom aksi: rata kanan (`text-right`), tombol `Button`/tombol bordered `px-2.5 py-1.5 text-xs`.
- Nominal: rata kanan, `formatRupiah`.

### 6.12 Modal / dialog / overlay

Tidak ada komponen `Modal` generik; pola inline yang **wajib** diikuti:

```tsx
<div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-xs">
  <div className="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-6 shadow-2xl">
    <div className="mb-5 flex items-center justify-between border-b border-[var(--border-card)] pb-4">
      <div>
        <h2 className="text-lg font-bold text-[var(--text-primary)]">Edit Departments</h2>
        <p className="text-xs text-[var(--text-secondary)]">Lengkapi data department di bawah ini.</p>
      </div>
      <button type="button" onClick={onClose} className="rounded-lg p-1.5 text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]">
        <X className="h-5 w-5" />
      </button>
    </div>
    {error && <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-600 dark:text-rose-400">{error}</div>}
    <form onSubmit={handleSubmit} className="space-y-4">…</form>
  </div>
</div>
```

Varian ukuran: `max-w-md` (konfirmasi hapus), `max-w-lg` (modal operasional seperti kunci rekap), `max-w-2xl` (form master).
Footer aksi: `flex justify-end gap-2.5 border-t border-[var(--border-card)] pt-4`; tombol batal `border … text-[var(--text-secondary)] hover:bg-[var(--bg-muted)]`; tombol konfirmasi destruktif `bg-rose-600 text-white hover:bg-rose-700 disabled:opacity-60` dengan label proses `Menghapus...`.

**Konfirmasi hapus** — dua pola yang sah:
1. `window.confirm` untuk aksi baris cepat: `if (confirm('Hapus penempatan ini?')) deleteAssignment.mutate(a.id)`
2. Modal konfirmasi (`deleteTarget` state) untuk entitas master yang di-generate: judul `Hapus Departments?`, penjelasan dampak, tombol `Batal` / `Ya, Hapus`.

### 6.13 Media uploader (foto karyawan)

Sumber: `EmployeeFormTabs.tsx`. Konstanta wajib:

```tsx
const MAX_PHOTO_BYTES = 5 * 1024 * 1024                 // 5MB
const ALLOWED_PHOTO_TYPES = ['image/jpeg', 'image/png', 'image/webp']
```

Struktur (live preview + tombol ganti/hapus, **tanpa input URL teks**):

```tsx
<Field label="Foto Profil / Avatar">
  <div className="space-y-2">
    {emp.photo_url ? (
      <img src={fileUrl(emp.photo_url)} alt="Foto profil"
           className="h-24 w-24 rounded-xl border border-[var(--border-card)] object-cover" />
    ) : (
      <div className="flex h-24 w-24 items-center justify-center rounded-xl border border-dashed
                      border-[var(--border-card)] bg-[var(--bg-subtle)] text-[10px] text-[var(--text-secondary)]">
        Belum ada foto
      </div>
    )}
    <div className="flex flex-wrap items-center gap-2">
      <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-[var(--border-card)]
                        bg-white px-3 py-2 text-sm font-medium text-[var(--text-primary)] hover:border-[var(--primary)]">
        <input type="file" className="hidden" accept="image/jpeg,image/png,image/webp"
               disabled={uploadingPhoto==='avatar'}
               onChange={(e) => { const f = e.target.files?.[0] || null; void uploadPhoto('avatar', f); e.currentTarget.value = '' }} />
        {uploadingPhoto==='avatar' ? 'Mengunggah...' : emp.photo_url ? 'Ganti Foto' : 'Pilih & Upload Foto'}
      </label>
      {emp.photo_url && (
        <Button type="button" variant="ghost" disabled={clearingPhoto==='avatar'} onClick={() => void removePhoto('avatar')}>
          {clearingPhoto==='avatar' ? 'Menghapus...' : 'Hapus Foto'}
        </Button>
      )}
    </div>
    <p className="text-xs text-[var(--text-secondary)]">JPG/PNG/WEBP maks 5MB. Bisa upload sebelum simpan karyawan baru.</p>
  </div>
</Field>
```

Ketentuan perilaku:
- **Validasi klien lebih dulu**: ukuran > 5MB → `"Ukuran foto maksimal 5MB. Pilih file yang lebih kecil."`; tipe tidak diizinkan → `"Format foto harus JPG, PNG, atau WEBP."`
- **Pre-save upload** didukung: `hrApi.uploadPhotoFile(type, file)` mengembalikan `url` yang disimpan ke state lalu ikut terkirim saat "Simpan Profil".
- **Reset input file** dengan `e.currentTarget.value = ''` agar file yang sama bisa dipilih ulang.
- **Preview** memakai `fileUrl()` (`modules/hr/utils/fileUrl.ts`) yang mengubah path relatif (`/uploads/hr/photos/…`) menjadi origin backend (`VITE_API_BASE_URL`), dan membiarkan URL absolut (`http/data/blob`) apa adanya.
- Rasio slot: avatar `h-24 w-24`, foto identitas formal `h-24 w-32`, thumbnail di daftar `h-10 w-10 rounded-lg object-cover`.
- Penghapusan foto: bila karyawan sudah tersimpan, `removePhoto` **langsung mem-persist** (update employee dengan `photo_url: null`) lalu invalidate query; bila belum tersimpan, cukup kosongkan state dan beri tahu "Simpan profil untuk menerapkan."
- Selalu tampilkan status proses pada label tombol, dan `null`-kan error/banner di awal operasi.

### 6.14 Gating izin (`PermissionGuard`, `ProtectedRoute`)

| Komponen | Props | Perilaku |
|---|---|---|
| `PermissionGuard` | `permission?: string`, `anyOf?: string[]`, `children`, `fallback?: ReactNode` (default `null`) | Menyembunyikan elemen (tombol aksi, nav item, kartu) bila izin tidak dimiliki |
| `ProtectedRoute` | `permission?: string`, `children` | Redirect ke `/login` (atau `/login?reason=session_revoked`); bila izin kurang menampilkan layar **403 "Akses Ditolak (403)"** |

```tsx
<PermissionGuard permission="hr:employee:offboard">
  <Button variant="danger" …>Simpan Offboarding</Button>
</PermissionGuard>
```

Konvensi: nama izin `domain:resource:action` (`hr:employee:read`, `master:product:create`, `attendance:schedule:read`, `iam:role:update`). Tombol mutasi **selalu** dibungkus di halaman yang mendukung multi-role.

---

## 7. Pola UX Standar Modul ERP (`Domain UX Patterns`)

### 7.1 Filter bar & pencarian AJAX ter-debounce

**Hook debounce** (`modules/hr/hooks/useHrQueries.ts`, default **350ms**):

```tsx
export function useDebouncedValue<T>(value: T, delayMs = 350): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return debounced
}
```

Pemakaian (server-side search):

```tsx
const [search, setSearch] = useState('')
const debouncedSearch = useDebouncedValue(search, 350)
const [status, setStatus] = useState('')

const employees = useEmployees({
  search: debouncedSearch.trim() || undefined,   // undefined = jangan kirim param kosong
  employment_status: status || undefined,
  limit: 30,
})
```

**Anatomi filter bar:**

```tsx
{/* 1. Search dengan ikon + spinner fetching */}
<div className="relative">
  <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--text-secondary)]" />
  <TextInput value={search} onChange={(e) => setSearch(e.target.value)}
             placeholder="Cari nama / NIP / email / no. HP..." className="pl-9 pr-9" />
  {employees.isFetching && (
    <Loader2 className="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-[var(--text-secondary)]" />
  )}
</div>

{/* 2. Select filter status (opsi pertama = "Semua …") */}
<SelectInput value={status} onChange={(e) => setStatus(e.target.value)}>
  <option value="">Semua status</option>
  {['ACTIVE','PROBATION','ON_LEAVE','RESIGNED','TERMINATED','RETIRED'].map((s) => (
    <option key={s} value={s}>{s}</option>
  ))}
</SelectInput>
```

Varian **filter bar kartu** (satu baris, responsif) untuk halaman list:

```tsx
<div className="flex flex-col gap-3 rounded-2xl border border-[var(--border-card)] bg-[var(--bg-surface)] p-4 shadow-xs lg:flex-row lg:items-center lg:justify-between">
  <div className="flex flex-wrap items-center gap-2">{/* pill filter */}</div>
  <div className="relative w-full lg:max-w-xs">
    <Search className="pointer-events-none absolute left-3.5 …" />
    <TextInput … className="pl-10" aria-label="Cari katalog" />
  </div>
</div>
```

**Pill filter aktif**: `inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-semibold transition` + aktif `border-[var(--primary)] bg-[var(--primary)] text-white shadow-xs`, idle `border-[var(--border-card)] text-[var(--text-secondary)] hover:border-[var(--primary)] hover:text-[var(--primary)]`; counter `rounded-full px-1.5 text-[10px]` dengan `bg-white/20` saat aktif atau `bg-[var(--bg-muted)]`.

**Grid filter dua kolom** (daftar praktisi): `mb-3 grid gap-2 md:grid-cols-[1fr_220px]`.

**Aturan:**
- Debounce **hanya** untuk pencarian yang memicu request; pencarian client-side (sudah semua data di memori) boleh langsung tanpa debounce.
- Setiap perubahan filter mereset halaman ke 1 (`setPage(1)`).
- Nilai kosong tidak dikirim ke API (`|| undefined`), dan FK kosong menjadi `null`.
- Rentang 350–400ms; jangan di bawah 300ms.

### 7.2 Pemilihan Data Master: AJAX Search Select Option vs Static Select

Data master bervolume besar **tidak boleh** dimuat seluruhnya ke elemen `<select>` HTML statis. Gunakan komponen reusable `DebouncedMasterSelect.tsx` (`frontend/src/components/ui/DebouncedMasterSelect.tsx`) untuk seluruh pemilihan data master berikut di **form (Buat/Ubah)** maupun **grid filter daftar**.

#### 7.2.1 Klasifikasi Wajib Berdasarkan Volume Pertumbuhan Data

**High-Cardinality Master Data — Wajib AJAX Search Select Option (Form & Filter):**

| Entitas | Tabel | Alasan |
| --- | --- | --- |
| Perangkat / Alat Medis & Operasional | `master.devices` | Setiap unit ber-nomor seri adalah baris tersendiri; ribuan unit dapat terkumpul |
| Vendor / Pemasok | `master.vendors` | Terus bertambah lintas kategori pengadaan |
| Kurir / Armada Internal & Eksternal | `master.couriers` | Bertambah mengikuti operasional logistik |
| Cabang / Gudang Pusat | `master.outlets` | Bertambah mengikuti ekspansi jaringan klinik |
| Produk | `master.products` | Ribuan SKU katalog |
| Bahan Baku | `master.ingredients` | Ribuan item bahan baku |
| Modul mendatang: Pasien (`customer_accounts`) & Karyawan/Praktisi (`hr.employees`) | — | Volume tinggi, pencarian berbasis nama/kode/identitas |

**Larangan:** Dilarang memuat seluruh baris tabel master High-Cardinality di atas ke elemen `<select>` HTML statis (mis. `deviceApi.list({ limit: 100 })` lalu `options.map(...)`).

**Low-Cardinality Lookup / Enum Statis — Boleh `<select>` Biasa:**

- Data referensi kecil dengan jumlah tetap (< 30 baris): `master.companies` (PT internal klinik), `master.units` (Satuan), `master.departments` (Departemen), `master.waste_types`, `master.waste_container_types`.
- Enum tetap: status, metode alokasi ongkir, urgensi, jenis perangkat (`MEDICAL`, `POS`, `EDC`, `SCANNER`, `RFID`, `PRINTER`, `OTHER`), status operasional perangkat (`AVAILABLE`, `IN_USE`, `IN_TRANSIT`, `MAINTENANCE`, `RETIRED`).

#### 7.2.2 Standar Perilaku UX Komponen AJAX Search Select

- **Debounce 300 ms** setelah pengguna berhenti mengetik sebelum memanggil API (berbasis TanStack Query, `staleTime: 15_000`).
- **Initial Quick List:** saat fokus/klik dengan kotak pencarian kosong (`search = ""`), otomatis memuat **15 data aktif teratas/terbaru** (`limit=15`, `is_active=true`) agar pengguna dapat langsung memilih tanpa menebak kata kunci.
- **Tampilan Kartu Opsi Dua Baris & Badge:**
  - **Perangkat (`DEVICE`):** Baris 1 = `device_name` + badge jenis perangkat (`Alat Medis`, `Mesin Kasir`, dll.) + badge status (`Tersedia`, `Perawatan`, dll.); Baris 2 = kode monospace `DEV-YYYYMM-XXXX`, merek/model, `SN: <serial_number>`, serta cabang/ruangan saat ini.
  - **Vendor:** Nama pemasok + kode vendor monospace + alamat/kontak (telepon/email).
  - **Kurir:** Nama kurir + badge `Armada Internal` / `Kurir Eksternal` + nomor polisi & nama pengemudi (bila internal).
  - **Cabang:** Nama cabang + kode cabang monospace + kota/wilayah + badge `Gudang Pusat` (bila `is_central_warehouse`).
- **Hidrasi Label Edit/Prefill & Mode Filter:**
  - **Form Field:** mendukung `required`, tombol hapus pilihan (`×`), dan hidrasi otomatis label item terpilih saat mode **Ubah / Edit** atau **Prefill URL** melalui `GET /master/{devices,vendors,couriers,outlets}/:id` meskipun ID terpilih berada di luar 15 baris awal.
  - **Filter Daftar:** menampilkan placeholder `"Semua Perangkat"` / `"Semua Cabang"` / `"Semua Vendor"` / `"Semua Kurir"`, tombol hapus pilihan (`×`), dan ikut ter-reset saat tombol **Reset Filter** diklik.
- **Aksesibilitas Keyboard:** navigasi `ArrowUp`, `ArrowDown`, `Enter`, `Escape`, dan klik di luar area untuk menutup dropdown.

#### 7.2.3 Komponen Reusable & Kontrak Backend

`frontend/src/components/ui/DebouncedMasterSelect.tsx` mengekspor empat komponen spesifik:

```tsx
import {
  DebouncedDeviceSelect,
  DebouncedVendorSelect,
  DebouncedCourierSelect,
  DebouncedOutletSelect,
} from '../../components/ui/DebouncedMasterSelect'

// Mode filter (placeholder "Semua Cabang" + tombol ×)
<DebouncedOutletSelect
  valueId={outletId || null}
  onChange={(outlet) => { setOutletId(outlet?.id ?? ''); setPage(1) }}
  placeholder="Semua Cabang"
  ariaLabel="Filter cabang"
/>

// Mode form — pilih unit fisik perangkat (qty 1, anti-duplikat)
<DebouncedDeviceSelect
  outletId={sourceOutletId}
  operationalStatus="AVAILABLE"
  excludeDeviceIds={rows.map((row) => row.device_id)}
  value={selectedDevice}
  onChange={setSelectedDevice}
  placeholder="Cari perangkat di cabang asal..."
  ariaLabel="Pilih unit perangkat"
  required
/>

// Mode salin spesifikasi perangkat (PR/PO/IR)
<DebouncedDeviceSelect
  mode="spec"
  valueId={referenceDeviceId || null}
  onChange={(device) => {
    if (!device) return
    updateDevice({
      reference_device_id: device.id,
      device_type: device.device_type || 'MEDICAL',
      device_name: device.device_name || '',
      device_brand: device.brand || '',
      device_model: device.model_name || '',
    })
  }}
  ariaLabel="Salin spesifikasi perangkat"
/>
```

- `DebouncedDeviceSelect`: mendukung filter dinamis `outletId`, `operationalStatus`, `deviceType`, `isActive`, `unassignedRoom`, mode **Pilih Unit Fisik** (`unit`) yang mengembalikan objek `Device` lengkap (termasuk `id` sebagai `device_id`), mode **Salin Spesifikasi Perangkat** (`spec`), serta `excludeDeviceIds` agar unit yang sama tidak dipilih ganda dalam satu dokumen transfer/shipment.
- `DebouncedVendorSelect`: form & filter vendor; `onChange` mengembalikan objek `Vendor` lengkap.
- `DebouncedCourierSelect`: form & filter kurir; `onChange` mengembalikan objek `Courier` lengkap (termasuk `courier_type`, `driver_name`, `driver_phone`, `vehicle_plate_number`, `vehicle_type`, `outlet_id`) agar auto-fill armada internal tetap berjalan.
- `DebouncedOutletSelect`: form & filter cabang; `onChange` mengembalikan objek `Outlet` lengkap (termasuk `is_central_warehouse`, `company_id`, `company_name`).

**Kontrak API yang wajib didukung:**

- `GET /api/v1/master/devices`: `search` (mencari `device_code`, `device_name`, `brand`, `model_name`, `serial_number`), `outlet_id`, `operational_status`, `device_type`, `is_active`, `unassigned_room` (opsional `true` untuk unit gudang `room_id IS NULL`), `limit` (default 15–20), serta `GET /api/v1/master/devices/:id` untuk hidrasi.
- `GET /api/v1/master/vendors`, `GET /api/v1/master/couriers`, `GET /api/v1/master/outlets`: mendukung `search`, `is_active`, dan `limit`. Untuk `outlets`, saat `search` kosong hasil diurutkan `is_central_warehouse DESC, name ASC` agar Gudang Pusat muncul teratas.

### 7.3 Master–Detail + tab domain

Alur baku sebuah halaman HR:
1. `PageHeader` + banner.
2. Grid Master–Detail (§5.3).
3. Panel kiri: search debounce + filter + daftar scroll `max-h-[62vh]`.
4. Panel kanan: `TabBar` + konten per tab; tab tanpa item terpilih menampilkan instruksi.
5. Detail dimuat lazy berdasarkan `selectedId` (`enabled: !!selectedId` pada `useQuery`).

Baris daftar terpilih (state selection visual):

```tsx
<button key={e.id} type="button" onClick={() => setSelectedId(e.id)}
  className={`w-full rounded-xl border px-3 py-2.5 text-left transition ${
    selectedId === e.id
      ? 'border-[var(--primary)] bg-[var(--primary-soft-bg)]'
      : 'border-[var(--border-card)] hover:border-[var(--primary)]/50'
  }`}>
```

Isi baris: avatar/thumbnail (`h-10 w-10 rounded-lg` atau fallback dashed + `UserRound`), nama `truncate text-sm font-semibold`, badge status di kanan, dan metadata mono `text-[11px]` (NIP • cabang).

### 7.4 CRUD inline (state `editingId`) & modal

**Pola form + list dalam satu `SectionCard`** (`MasterHRPage`, tab `positions`):

```tsx
const [editingId, setEditingId] = useState<number | null>(null)
const [err, setErr] = useState<string | null>(null)
const [ok, setOk] = useState<string | null>(null)

const save = useMutation({
  mutationFn: () => editingId ? api.update(editingId, payload) : api.create(payload),
  onSuccess: () => {
    setOk(editingId ? 'Posisi diperbarui.' : 'Posisi ditambahkan.')
    setErr(null); setEditingId(null); resetForm(); invalidate()
  },
  onError: (e) => { setOk(null); setErr(extractErrorMessage(e, 'Gagal simpan posisi')) },
})

// Form
<Button type="button" variant="primary" disabled={save.isPending} onClick={() => {
  setErr(null)
  if (!form.code.trim() || !form.name.trim()) { setErr('Kode dan nama wajib diisi.'); return }
  save.mutate()
}}>
  <Save className="h-4 w-4" />{editingId ? 'Update' : 'Simpan'}
</Button>
{editingId && (
  <Button type="button" variant="secondary" onClick={() => { setEditingId(null); resetForm() }}>Batal</Button>
)}

// Baris
<Button type="button" variant="ghost" onClick={() => {
  setEditingId(r.id); setErr(null); setOk(null); setForm(toForm(r))
}}>Edit</Button>
```

Ketentuan wajib:
- **Satu tombol dinamis** (`editingId ? 'Update' : 'Simpan'`) + tombol `Batal` yang hanya muncul saat edit.
- Validasi klien **sebelum** `mutate()`, pesan spesifik dan actionable (`Max gaji tidak boleh lebih kecil dari min gaji.`).
- Setelah sukses: reset form ke nilai awal, `setEditingId(null)`, invalidasi query.
- Setelah gagal: form **tetap terisi** agar pengguna bisa memperbaiki.
- Tombol hapus pada baris memakai konfirmasi; untuk master, "hapus" = **nonaktifkan (soft)** dan label UI disesuaikan (`Nonaktifkan posisi ini?`).

**Pola modal CRUD** (`modules/master/**`): state `modalOpen` + `editing` di list page, modal memakai `key={editing?.id ?? 'new'}` agar state form ter-reset per entitas, dan `onSaved(message)` menutup modal + set banner + `invalidateQueries`.

### 7.5 Auto-refresh via React Query (wajib)

Konfigurasi global (`App.tsx`): `retry: 1`, `refetchOnWindowFocus: false`. Referensi query statis memakai `staleTime: 60_000`.

| Aksi | Invalidasi wajib |
|---|---|
| Simpan profil karyawan | `['hr-employees']` + `['hr-employee-profile', saved.id]` |
| Mutasi sub-entitas (penempatan, kontrak, gaji, tunjangan, medis, jadwal, keluarga, appraisal, disipliner) | `['hr-employee-profile', selectedId]` + `['hr-employees']` |
| Master HR | seluruh key master terkait (`['hr-job-positions']`, `['hr-job-levels']`, `['hr-employment-types']`, `['hr-salary-grades']`, `['hr-allowance-types']`, `['hr-commission-rules']`, `['hr-termination-reasons']`) |
| Hapus / nonaktifkan | key list entitas induk |
| Upload/hapus foto | `['hr-employee-profile', id]` + `['hr-employees']` |

```tsx
const invalidate = () => {
  void qc.invalidateQueries({ queryKey: ['hr-employee-profile', selectedId] })
  void qc.invalidateQueries({ queryKey: ['hr-employees'] })
}
```

Aturan: **jangan** melakukan refetch manual dengan `window.location.reload()`. Key query harus deterministik dan menyertakan seluruh filter (`['hr-employees', params]`).

### 7.6 Audit log & timeline manusiawi

**A. Audit log per-entitas (tab `audit`)** — acuan `EmployeeDirectoryPage.tsx`.

Langkah transformasi yang **wajib** diikuti:

1. **Kamus label aksi**
   ```tsx
   const actionLabel = { CREATED:'Ditambahkan', UPDATED:'Diperbarui', DELETED:'Dihapus',
     ACTIVATED:'Diaktifkan', DEACTIVATED:'Dinonaktifkan', TERMINATED:'Terminasi', UPSERTED:'Disimpan' }
   ```
2. **Tone badge per aksi** (`DELETED`/`TERMINATED` → danger, `DEACTIVATED` → warning, `CREATED`/`ACTIVATED` → success, lainnya info).
3. **Kamus label entitas** (`entityLabel`): `EMPLOYEE` → `Data Karyawan`, `EMPLOYEE_PERSONAL_DETAIL` → `Data Pribadi (PII)`, `EMPLOYEE_ASSIGNMENT` → `Penempatan`, `EMPLOYEE_MEDICAL_DETAIL` → `Data Medis (STR/SIP)`, dst.
4. **Kamus label field** (`fieldLabel`): `full_name` → `Nama Lengkap`, `str_number` → `Nomor STR`, `basic_salary` → `Gaji Pokok`, `home_outlet_id` → `Cabang Homebase`, dst. Fallback:
   ```tsx
   const humanizeFieldLabel = (key: string) => {
     if (fieldLabel[key]) return fieldLabel[key]
     const normalized = key.replace(/_id$/, '').replace(/_/g, ' ').trim()
     return normalized ? normalized.replace(/\w/g, (c) => c.toUpperCase()) : 'Field'
   }
   ```
5. **Resolusi ID → nama** (`refMaps`): bangun `Map<string,string>` dari query referensi (`companies`, `outlets`, `positions`, `levels`, `empTypes`, `grades`, `allowanceTypes`, `termReasons`, `currencies`, `banks`, `specialties`, karyawan untuk `reviewer_employee_id`/`issued_by_employee_id`).
6. **Sembunyikan kunci teknis**:
   ```tsx
   const hideKeys = new Set(['id','employee_id','created_at','updated_at','old_uuid','actor_user_id','actor_employee_id'])
   const resolvableIdKey = (k) => !k.toLowerCase().endsWith('_id') || Boolean(refMaps[k.toLowerCase()])
   ```
   → field `*_id` yang tidak punya peta referensi **tidak dirender** (bukan ditampilkan sebagai angka).
7. **Format nilai** (`fmtVal`): `null`/`''` → `-`; boolean → `Ya`/`Tidak`; array → join `, `; nominal → `Rp 10.000.000`; tanggal → `08 Des 2026` (+jam bila ada `T`); enum ber-underscore → `humanizeEnum`.
8. **Ringkasan entri**: `Entitas: Nama` (mis. `Penempatan: [JKT-01] Klinik Jakarta Selatan`) memakai `pickName(new_values) || pickName(old_values)`.
9. **Tabel diff untuk `UPDATED`** (3 kolom, **tanpa horizontal scrollbar halaman**):
   ```tsx
   <div className="mt-3 overflow-x-auto">
     <table className="w-full text-xs">
       <thead><tr className="text-left text-[var(--text-secondary)]">
         <th className="py-1 pr-2">Field</th><th className="py-1 pr-2">Sebelum</th><th className="py-1">Sesudah</th>
       </tr></thead>
       <tbody>
         {changed.map((k) => (
           <tr key={k} className="border-t border-[var(--border-card)] align-top">
             <td className="py-1.5 pr-2 font-medium text-[var(--text-primary)]">{humanizeFieldLabel(k)}</td>
             <td className="py-1.5 pr-2 text-[var(--text-secondary)] break-words">{fmtVal(k, oldV?.[k])}</td>
             <td className="py-1.5 text-[var(--text-primary)] break-words">{fmtVal(k, newV?.[k])}</td>
           </tr>
         ))}
       </tbody>
     </table>
   </div>
   ```
   `break-words` + tanpa `whitespace-nowrap` adalah kunci agar tidak muncul scroll horizontal.
10. **Kartu entri**: `rounded-xl border px-4 py-3 text-sm`; khusus `DELETED` → `border-red-200 bg-red-50/30`. Untuk `CREATED`/`DELETED`/aksi lain, nilai ditampilkan sebagai grid label-nilai `sm:grid-cols-2` (maks 10–12 field): `rounded-lg bg-[var(--bg-subtle)] px-2 py-1.5 text-xs`.
11. **Kotak alasan** (jika `l.reason` ada):
    ```tsx
    <div className="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
      <span className="font-semibold">Catatan:</span> {l.reason}
    </div>
    ```
12. **Metadata**: `Oleh: {l.actor_name || 'Pengguna' | 'Sistem'}` + timestamp `08 Des 2026, 17.30 WIB` + relatif `3 hari lalu`.
13. **Filter audit**: select "Semua aksi" (`max-w-[180px]`) & "Semua kategori" (`max-w-[220px]`), plus `EmptyState` `Belum ada riwayat` / `Perubahan data karyawan akan muncul di sini.`

**B. Timeline per-domain** (`modules/catalog/AuditTimeline.tsx`):

- Wadah: `<ol className="relative space-y-4 border-l border-[var(--border-card)] pl-5">`, tiap entri `<li className="relative rounded-2xl border … bg-[var(--bg-app-alt)] p-4">` dengan titik `<span className="absolute -left-[27px] top-5 h-3 w-3 rounded-full border-2 border-[var(--bg-surface)] bg-[var(--primary)]" />`.
- Header entri: `Badge` aksi + nama pelaku (`changed_by_user_name || 'Sistem / Trigger'`) + `Badge` konteks (`outlet_name` atau `Global / Default`) + timestamp `text-[11px]`.
- **Komponen diff `DiffValue`** (nilai lama dicoret merah, nilai baru hijau, mono):
  ```tsx
  <span className="rounded-md bg-rose-500/10 px-2 py-0.5 font-mono text-[11px] text-rose-600 line-through dark:text-rose-400">{before}</span>
  <span className="text-[var(--text-secondary)]">→</span>
  <span className="rounded-md bg-emerald-500/10 px-2 py-0.5 font-mono text-[11px] font-semibold text-emerald-600 dark:text-emerald-400">{after}</span>
  ```
- Alasan perubahan: kotak `rounded-lg bg-[var(--bg-surface)] px-3 py-2 text-[11px]` dengan prefiks **`Alasan: `**.
- Snapshot JSON mentah **hanya** boleh ada di dalam `<details><summary>Lihat detail snapshot data</summary>` dengan `<pre className="max-h-40 overflow-auto … font-mono text-[10px]">` — tidak pernah terbuka default.

**Larangan audit log (dari AGENTS.md, tercermin di kode):**
- ❌ menampilkan `*_id` mentah, UUID, atau `actor_user_id`
- ❌ menampilkan key ber-underscore
- ❌ horizontal scrollbar pada level halaman
- ❌ raw JSON dump terbuka

### 7.7 Konfirmasi destruktif & state proses

- Aksi hapus **tidak pernah** langsung jalan: `confirm(...)` atau modal `deleteTarget`.
- Teks konfirmasi menyebut objek + dampak: `Hapus penempatan ini?`, `Nonaktifkan aturan komisi ini?`, `Hapus Departments?` + penjelasan.
- Selama mutation berjalan: tombol `disabled={mutation.isPending}` dan label berubah (`Menyimpan...`, `Menghapus...`, `Mengunggah...`).
- Untuk proses panjang (generate/lock rekap bulanan), gunakan modal khusus (`AttendanceSummaryLockModal`) dengan 3 aksi: `Generate / Hitung Ulang`, `Buka Kunci`, `Kunci Periode`, semua `disabled={isBusy}`.

### 7.8 Pola domain klinik yang harus dijaga di UI

| Aturan bisnis | Cermin UI wajib |
|---|---|
| Hanya 1 penempatan primary per karyawan | Saat menandai "Cabang Utama", tampilkan badge `primary` pada baris terpilih dan jelaskan bahwa primary lama otomatis di-demote (banner sukses). |
| Hanya 1 gaji aktif | Riwayat gaji tampil dengan badge `Aktif`/`Riwayat`; form selalu "tambah versi baru" bertanggal efektif. |
| `sip_expiry_date <= str_expiry_date` | Tampilkan aturan di `description` kartu: "Aturan: SIP wajib <= STR. STR boleh kosong masa berlaku (seumur hidup)." dan pesan error menyebut aturan. |
| STR seumur hidup | Field tanggal kosong = seumur hidup; beri hint `kosong = seumur hidup`, badge `STR Seumur Hidup`. |
| `work_days.length === work_days_per_week` | Hari kerja dipilih via tombol hari (Sen–Min) dan jumlahnya **read-only auto-hitung** (`<TextInput readOnly value={String(sched.work_days.length)} />`). |
| PII masking | UI hanya menampilkan PII pada form yang berizin; audit log otomatis menampilkan versi tersamar dari backend — jangan menambahkan pembongkaran manual. |
| Multi-cabang | Header selalu menampilkan outlet switcher; setiap label referensi cabang memakai format `[KODE] Nama`. |

### 7.9 Standar Filter, Sorting & KPI Summary Card (Wajib)

- **Kartu KPI mengikuti konteks, bukan global.** Nilai `StatCard` di kepala halaman workspace wajib dihitung dari cabang aktif (`activeOutletId`) dan seluruh filter halaman (status, jenis, rentang tanggal, pencarian). Jangan membuat query KPI terpisah yang mengabaikan filter; minta backend mengembalikan objek `summary` di respons daftar agar satu sumber kebenaran. Saat pengguna mengganti cabang di header, query key KPI harus ikut berubah.
- **Grid filter 12 kolom proporsional.** Gunakan `grid gap-3 md:grid-cols-2 lg:grid-cols-12 lg:items-end`; setiap kontrol dibungkus `Field` dengan `lg:col-span-2` s/d `lg:col-span-4`. Tombol **Reset Filter** diletakkan pada kolom terakhir dan tidak boleh menumpuk/overflow. Halaman transaksional wajib menyertakan **Dari Tanggal** dan **Sampai Tanggal**.
- **Sorting tri-state di seluruh kolom.** Header tabel memakai tombol dengan siklus `ASC → DESC → default`, indikator `ArrowUp`/`ArrowDown`/`ArrowUpDown`, atribut `aria-sort`, dan selalu me-reset `page` ke 1. Nilai dikirim sebagai `sort_by` + `sort_dir`; backend memvalidasi lewat whitelist kolom.
- **Pagination riwayat konsisten.** Setiap tabel riwayat menampilkan `Sebelumnya`, `Halaman X / Y`, `Berikutnya`, dan jumlah baris yang ditampilkan. Pagination KPI tidak boleh memakai angka global.
- **Varians kuantitas per satuan & opsi batch.** Selisih opname/penyesuaian ditampilkan per satuan dasar (`+2 VIAL`, `-3 VIAL`, `0 (Sesuai)`, `+1 BOX, -4 VIAL`) dan tidak pernah dijumlahkan lintas satuan. Dialog biaya yang mendukung target batch wajib menyediakan dropdown **Batch (Opsional)** dengan opsi default `Semua batch aktif (dibagi proporsional)`; pilihan batch di-reset saat cabang/item berubah.
- **Filter cabang aktif sejak render pertama.** Halaman daftar stok/transaksi per cabang wajib memakai `useState<number | ''>(() => activeOutletId ?? '')` dan menyinkronkan filter lewat `useEffect` ketika `activeOutletId` di header berubah. Fetch pertama tidak boleh mengirim tanpa `outlet_id` lalu menampilkan baris lintas cabang. Tombol **Reset Filter** mengembalikan filter cabang ke `activeOutletId ?? ''` (bukan `''`); opsi **Semua cabang** hanya boleh dipilih secara sadar oleh pengguna.
- **Kolom Sisa / Awal per cabang.** Tabel batch menampilkan `quantity / initial_quantity` milik cabang tersebut (`batch_stocks.initial_quantity`), bukan total lot global. Bila `global_initial_quantity` berbeda, tampilkan tooltip/ikon informasi berisi total lot global agar konteks pemindahan antar-cabang tetap jelas.

---

## 8. Checklist Kepatuhan UI (Do's & Don'ts)

Centang **semua** sebelum sebuah fitur frontend dinyatakan selesai.

### 8.1 Struktur & layout

- [ ] Halaman dibungkus `DashboardLayout` lewat `App.tsx` dan dilindungi `ProtectedRoute permission="…"`.
- [ ] Header memakai `PageHeader` (eyebrow domain + judul + deskripsi + actions).
- [ ] Konten memakai `SectionCard`; tidak ada `<div>` ber-`rounded-2xl border` buatan sendiri untuk kartu baru.
- [ ] Jarak antar-blok `space-y-5`, grid form 12 kolom `gap-3`, grid kartu `gap-4`.
- [ ] Split layout memakai salah satu rasio resmi (`[340px_minmax(0,1fr)]` atau `[1.1fr_0.9fr]`) dan turun ke satu kolom di bawah `xl`.
- [ ] Tidak ada horizontal scrollbar pada level halaman; scroll horizontal hanya di dalam wrapper tabel (`overflow-x-auto`).

### 8.2 Warna & tipografi

- [ ] Semua warna permukaan/border/teks memakai `var(--…)`; status memakai keluarga `emerald/sky/amber/rose/slate` dengan pola `/15` (badge) atau `/10 + /30` (alert).
- [ ] Tidak ada warna hex/`bg-gray-*`/`text-blue-*` hardcoded di luar pola di atas.
- [ ] Label section `uppercase tracking-wider`; ukuran teks mengikuti skala §3.2 (tidak lebih kecil dari `text-[10px]`).
- [ ] Kode/nomor referensi memakai `font-mono`; nominal memakai `formatRupiah`; tanggal memakai `id-ID` (`08 Des 2026`).
- [ ] Dark mode diverifikasi (setiap token punya padanan `.dark`).

### 8.3 Copywriting

- [ ] Tidak ada karakter `_` pada label UI, header tabel, badge, maupun audit log.
- [ ] Tidak ada UUID/angka ID mentah yang terlihat pengguna (selalu resolve ke nama, atau fallback `-`).
- [ ] Tidak ada raw JSON dump terbuka / nama tabel / nama kolom database di layar.
- [ ] Empty state menjelaskan **langkah berikutnya**, bukan hanya "tidak ada data".
- [ ] Setiap `onError` memakai `extractErrorMessage(e, 'Gagal …')` dengan fallback Bahasa Indonesia.

### 8.4 Form & data

- [ ] Setiap kontrol memakai `Field` dengan label + `required` bila wajib.
- [ ] Relasi memakai `SelectInput` berlabel entitas (`[KODE] Nama`), **bukan** input angka ID.
- [ ] Opsi kosong dikonversi: teks `'' → null` (trim), angka `'' → null`, FK `'' → null` — tidak pernah `0` atau `"0"`.
- [ ] Tanggal form memakai `<TextInput type="date">` dengan nilai `YYYY-MM-DD`; rentang divalidasi (`end >= start`).
- [ ] Validasi klien dijalankan sebelum `mutate()` dengan pesan spesifik.
- [ ] Tombol non-submit memakai `Button` (otomatis `type="button"`); tombol submit di `<form>` memakai `type="submit"` native.
- [ ] Semua field opsional punya placeholder `(Opsional)` atau hint.

### 8.5 Mutasi & state

- [ ] Pola `editingId`/`editingX` untuk inline edit; satu tombol dinamis `Simpan`/`Update` + `Batal` saat edit.
- [ ] `disabled={mutation.isPending}` + label proses pada setiap tombol mutasi.
- [ ] Sukses → banner `Alert tone="success"` spesifik + reset form + invalidasi query.
- [ ] Gagal → `Alert tone="error"` + form tetap terisi.
- [ ] Hapus selalu dikonfirmasi; master data = nonaktifkan (soft), bukan delete fisik.
- [ ] Tidak ada `window.location.reload()`; refresh memakai `invalidateQueries`.

### 8.6 Daftar, tabel, dan pencarian

- [ ] Search server-side memakai `useDebouncedValue(search, 350)`; state fetch ditampilkan (`Loader2` di input atau `LoadingBlock`).
- [ ] Perubahan filter mereset `page` ke 1; nilai filter kosong tidak dikirim ke API.
- [ ] Urutan state: loading → empty → data; `isFetching` tidak mengosongkan daftar (hindari flicker).
- [ ] Baris terpilih memakai `border-[var(--primary)] bg-[var(--primary-soft-bg)]`.
- [ ] Paginasi menampilkan jumlah data + kontrol Prev/Next yang disabled di batas.

### 8.7 Media & audit

- [ ] Upload foto: validasi tipe (`jpeg/png/webp`) dan ukuran (maks 5MB) di klien, preview langsung, tombol ganti/hapus, tanpa input URL teks.
- [ ] Preview memakai `fileUrl()`; path relatif tidak pernah dipakai langsung sebagai `src`.
- [ ] Audit log: label field/entitas/aksi dari kamus, nilai diformat, `*_id` tersembunyi atau teresolusi, diff `Sebelum → Sesudah`, kotak `Catatan:` untuk `reason`.
- [ ] Timeline memakai garis `border-l` + titik `bg-[var(--primary)]` dan `Badge` aksi bertone benar.

### 8.8 Gate verifikasi akhir (wajib lulus 100%)

```bash
# 1. Frontend type-check + production build
cd /home/farras/project-erp/frontend && npm run -s build

# 2. (bila menyentuh backend terkait) build, vet, dan test modul
cd /home/farras/project-erp/backend && go build ./... && go vet ./...
cd /home/farras/project-erp/backend && \
  DATABASE_URL="postgres://erp_user:erp_secret@localhost:5432/erp_db?sslmode=disable" \
  go test -v ./internal/modules/...
```

### 8.9 Don'ts ringkas (satu baris per larangan)

| ❌ Jangan | ✅ Lakukan |
|---|---|
| `border-gray-200`, `bg-blue-600`, `text-slate-500` untuk struktur UI | `border-[var(--border-card)]`, `bg-[var(--primary)]`, `text-[var(--text-secondary)]` |
| `rounded-md` untuk kartu, `rounded-3xl` bebas | Kartu `rounded-2xl`, kontrol `rounded-xl`, pill `rounded-full` |
| `shadow-md`/`shadow-lg` untuk kartu | `shadow-xs` (kartu), `shadow-sm` (elemen kecil), `shadow-2xl` (dialog) |
| `text-[9px]`, `text-3xl` di tabel | Minimum `text-[10px]`, judul halaman `text-2xl` |
| `<input value={outlet_id}>` berisi angka | `<SelectInput>` dengan opsi `[KODE] Nama` |
| `title="home_outlet_id"` | `title="Cabang Homebase"` |
| Menampilkan `JSON.stringify(record)` | Grid label-nilai / tabel diff |
| `alert()` untuk feedback sukses | `<Alert tone="success" onClose={…}>` |
| `fetch` ulang manual setelah simpan | `queryClient.invalidateQueries({ queryKey: [...] })` |
| Komponen baru duplikat `ui.tsx` | Impor dari `modules/catalog/ui` |

---

## Lampiran A — Ringkasan kelas Tailwind yang paling sering dipakai

Angka di bawah adalah hasil hitung kemunculan di `frontend/src` dan berguna untuk menilai apakah sebuah kelas adalah **konvensi** atau **pengecualian**.

| Kelas | Kemunculan | Status |
|---|---|---|
| `border-[var(--border-card)]` | ~1.340 | **Wajib** untuk border kartu/input/tabel |
| `text-[var(--text-secondary)]` | ~1.230 | Standar metadata |
| `text-[var(--text-primary)]` | ~1.000 | Standar teks utama |
| `border-[var(--primary)]` | ~555 | Fokus/terpilih |
| `bg-[var(--bg-app-alt)]` | ~530 | Latar kontrol & sub-panel |
| `bg-[var(--bg-muted)]` | ~394 | Hover & header tabel |
| `bg-[var(--bg-surface)]` | ~238 | Permukaan kartu |
| `rounded-xl` | ~906 | Kontrol & baris (dominan) |
| `rounded-2xl` | ~231 | Kontainer |
| `rounded-full` | ~241 | Badge/pill/avatar |
| `shadow-xs` | ~123 | Kartu |
| `max-h-[90vh]` | ~45 | Dialog |
| `max-h-[62vh]` | 1 | Daftar master (khusus, disengaja) |
| `grid-cols-12` | 17 blok | Form padat |

## Lampiran B — Inventaris komponen & berkas UI

| Berkas | Isi |
|---|---|
| `frontend/src/modules/catalog/ui.tsx` | 14 primitif: `Badge`, `PageHeader`, `SectionCard`, `Field`, `TextInput`, `TextArea`, `SelectInput`, `Button`, `Toggle`, `TabBar`, `Alert`, `EmptyState`, `LoadingBlock`, `StatCard` |
| `frontend/src/components/PermissionGuard.tsx` | `PermissionGuard`, `ProtectedRoute` (+ layar 403 & loading sesi) |
| `frontend/src/layouts/DashboardLayout.tsx` | Shell: sidebar collapsible, grup/sub-grup nav, header (outlet switcher, tema, user, logout), `<main>` |
| `frontend/src/contexts/ThemeContext.tsx` | Light/dark via class `.dark`, key `erp_theme` |
| `frontend/src/modules/catalog/format.ts` | `formatRupiah`, `formatNumber`, `formatDate`, `formatDateTime`, `toDateInputValue`, `toIsoTimestamp`, `humanizeEnum`, `todayDateInput` |
| `frontend/src/modules/hr/utils/fileUrl.ts` | Resolusi URL file upload ke origin backend |
| `frontend/src/modules/hr/hooks/useHrQueries.ts` | `useDebouncedValue` + seluruh hook query HR |
| `frontend/src/modules/hr/components/*` | `EmployeeFormTabs`, `MedicalLicenseBadge`, `PractitionerQuotaCard`, `RosterMatrixGrid`, `AttendanceSummaryLockModal`, `GeofenceMapPreview`, `LeaveApprovalStepper` |
| `frontend/src/modules/catalog/*` | `ProductListPage`, `TreatmentListPage`, `PackageListPage`, `MembershipListPage`, `ProductWorkspace`, `IngredientWorkspace`, `TreatmentWorkspace`, `PackageWorkspace`, `MembershipWorkspace`, `PriceMatrixTab`, `BomBuilderTab`, `QuotaPoolBuilder`, `AuditTimeline` |
| `frontend/src/modules/master/**/{ListPage,FormModal}.tsx` | CRUD generated (tabel + modal + paginasi meta) |

---

**Dokumen ini selesai.** Setiap penambahan modul (`attendance`, `payroll`, `taxation`, `pos`) harus memperbarui Lampiran B bila menambah primitif baru, dan **tidak boleh** menyimpang dari token pada §2 tanpa mendefinisikan token tersebut di `frontend/src/index.css` (light **dan** dark).
