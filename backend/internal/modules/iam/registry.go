package iam

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/config"
	"golang.org/x/crypto/bcrypt"
)

// PermissionDef defines a single granular permission in the declarative registry.
type PermissionDef struct {
	Action      string
	Name        string
	Description string
}

// ResourceDef groups permissions for a single resource (rendered as a Shield card).
// Module is optional and only populated by code generators so resources can be
// merged into the right ModuleDef without importing their package from IAM.
type ResourceDef struct {
	Module      string
	Resource    string
	Label       string
	Permissions []PermissionDef
}

// ModuleDef groups resources under a top-level ERP module.
type ModuleDef struct {
	Module    string
	Label     string
	Resources []ResourceDef
}

// PermissionRegistry declares all system permissions (equivalent to Laravel Filament Shield generate).
var PermissionRegistry = []ModuleDef{
	{
		Module: "iam",
		Label:  "Identity & Access Management",
		Resources: []ResourceDef{
			{
				Resource: "user",
				Label:    "Users",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Buat Akun Pengguna", Description: "Membuat kredensial akun baru untuk staf"},
					{Action: "read", Name: "Lihat Daftar Pengguna", Description: "Melihat daftar dan detail akun pengguna"},
					{Action: "update", Name: "Ubah Data & Role Pengguna", Description: "Memperbarui profil, status aktif, dan penugasan role pengguna"},
					{Action: "delete", Name: "Hapus Akun Pengguna", Description: "Menonaktifkan atau menghapus akun pengguna"},
					{Action: "revoke_session", Name: "Putus Paksa Sesi Login", Description: "Mencabut token sesi aktif pengguna dari perangkat tertentu atau semua perangkat"},
				},
			},
			{
				Resource: "role",
				Label:    "Roles & Permissions",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Buat Role Baru", Description: "Membuat peran kustom dan mengatur matriks hak aksesnya"},
					{Action: "read", Name: "Lihat Daftar Role & Hak Akses", Description: "Melihat daftar peran beserta matriks izinnya"},
					{Action: "update", Name: "Atur Matriks Permission Role", Description: "Menambah atau mencabut hak akses pada peran"},
					{Action: "delete", Name: "Hapus Role Kustom", Description: "Menghapus peran kustom yang tidak terpakai"},
				},
			},
			{
				Resource: "session",
				Label:    "User Sessions",
				Permissions: []PermissionDef{
					{Action: "read", Name: "Lihat Sesi Login Aktif", Description: "Memantau daftar sesi perangkat aktif di sistem"},
					{Action: "revoke", Name: "Cabut Sesi Perangkat", Description: "Memutus sesi perangkat pengguna yang sedang login"},
				},
			},
		},
	},
	{
		Module: "master",
		Label:  "Master Data",
		Resources: []ResourceDef{
			{
				Resource: "company",
				Label:    "Companies",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Perusahaan", Description: "Mendaftarkan entitas badan hukum baru"},
					{Action: "read", Name: "Lihat Data Perusahaan", Description: "Melihat profil badan hukum perusahaan"},
					{Action: "update", Name: "Ubah Data Perusahaan", Description: "Memperbarui informasi badan hukum perusahaan"},
					{Action: "delete", Name: "Hapus Data Perusahaan", Description: "Menghapus entitas perusahaan"},
				},
			},
			{
				Resource: "outlet",
				Label:    "Outlets & Branches",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Cabang Klinik", Description: "Mendaftarkan cabang klinik, gudang, atau kantor baru"},
					{Action: "read", Name: "Lihat Daftar Cabang Klinik", Description: "Melihat daftar cabang klinik"},
					{Action: "update", Name: "Ubah Data Cabang Klinik", Description: "Memperbarui informasi cabang klinik"},
					{Action: "delete", Name: "Hapus Cabang Klinik", Description: "Menonaktifkan atau menghapus cabang klinik"},
				},
			},
			{
				Resource: "room",
				Label:    "Treatment Rooms",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Ruang Tindakan", Description: "Mendaftarkan ruang tindakan, konsultasi, atau penyimpanan"},
					{Action: "read", Name: "Lihat Daftar Ruangan", Description: "Melihat daftar ruang tindakan dan kapasitasnya"},
					{Action: "update", Name: "Ubah Data Ruangan", Description: "Memperbarui informasi dan status ruang tindakan"},
					{Action: "delete", Name: "Hapus Ruangan", Description: "Menghapus ruang tindakan"},
				},
			},
			{
				Resource: "device",
				Label:    "Hardware Devices",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Daftarkan Perangkat", Description: "Mendaftarkan perangkat POS, EDC, scanner, atau printer cabang"},
					{Action: "read", Name: "Lihat Daftar Perangkat", Description: "Melihat daftar perangkat hardware cabang"},
					{Action: "update", Name: "Ubah Data Perangkat", Description: "Memperbarui konfigurasi perangkat hardware"},
					{Action: "delete", Name: "Hapus Perangkat", Description: "Menghapus registrasi perangkat hardware"},
				},
			},
			{
				Resource: "customer",
				Label:    "Customers & Patients",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Registrasi Pasien Baru", Description: "Mendaftarkan profil pasien atau pelanggan baru"},
					{Action: "read", Name: "Lihat Profil Pasien", Description: "Melihat daftar dan profil pelanggan/pasien"},
					{Action: "update", Name: "Ubah Profil Pasien", Description: "Memperbarui data demografis dan verifikasi pasien"},
					{Action: "delete", Name: "Hapus Data Pasien", Description: "Menonaktifkan atau menghapus profil pasien"},
				},
			},
			{
				Resource: "product",
				Label:    "Products & Skincare",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Produk / SKU", Description: "Mendaftarkan produk skincare, obat, atau bahan baku baru"},
					{Action: "read", Name: "Lihat Katalog Produk", Description: "Melihat daftar produk dan detail SKU"},
					{Action: "update", Name: "Ubah Data Produk", Description: "Memperbarui katalog, kategori, dan atribut pelacakan produk"},
					{Action: "delete", Name: "Hapus Produk", Description: "Menonaktifkan atau menghapus produk dari katalog"},
				},
			},
			{
				Resource: "service",
				Label:    "Medical Services",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Tindakan Medis", Description: "Mendaftarkan jenis perawatan, konsultasi, atau tindakan medis"},
					{Action: "read", Name: "Lihat Katalog Layanan", Description: "Melihat daftar tindakan medis dan durasinya"},
					{Action: "update", Name: "Ubah Tindakan Medis", Description: "Memperbarui detail layanan medis dan syarat consent"},
					{Action: "delete", Name: "Hapus Tindakan Medis", Description: "Menonaktifkan atau menghapus layanan medis"},
				},
			},
			{
				Resource: "coa",
				Label:    "Chart of Accounts",
				Permissions: []PermissionDef{
					{Action: "create", Name: "Tambah Akun COA", Description: "Membuat kode akun baru pada bagan akuntansi"},
					{Action: "read", Name: "Lihat Bagan Akun (COA)", Description: "Melihat struktur bagan akun standar perusahaan"},
					{Action: "update", Name: "Ubah Akun COA", Description: "Memperbarui nama, hierarki, atau status akun COA"},
					{Action: "delete", Name: "Hapus Akun COA", Description: "Menghapus akun COA yang belum memiliki jurnal"},
				},
			},
		},
	},
	{
		Module: "attendance",
		Label:  "Attendance & Time Management",
		Resources: []ResourceDef{
			{
				Resource: "self",
				Label:    "Absensi Mandiri (Clock-In/Out)",
				Permissions: []PermissionDef{
					{Action: "clock", Name: "Absensi Mandiri (Clock-In/Out)", Description: "Melakukan clock-in & clock-out berbasis GPS dan foto"},
					{Action: "read", Name: "Lihat Kehadiran Pribadi", Description: "Melihat jadwal, kehadiran, dan kuota cuti pribadi"},
				},
			},
			{
				Resource: "leave",
				Label:    "Cuti, Izin & Sakit",
				Permissions: []PermissionDef{
					{Action: "request", Name: "Ajukan Cuti / Izin / Sakit", Description: "Mengajukan permohonan cuti, izin, atau sakit beserta lampiran"},
					{Action: "approve", Name: "Setujui Cuti / Izin / Sakit", Description: "Menyetujui atau menolak pengajuan cuti, izin, dan sakit"},
				},
			},
			{
				Resource: "correction",
				Label:    "Koreksi Absensi",
				Permissions: []PermissionDef{
					{Action: "request", Name: "Ajukan Koreksi Absensi", Description: "Mengajukan perbaikan data kehadiran (lupa clock-in/out)"},
					{Action: "approve", Name: "Setujui Koreksi Absensi", Description: "Menyetujui atau menolak koreksi data kehadiran"},
				},
			},
			{
				Resource: "outlet",
				Label:    "Monitoring Kehadiran Cabang",
				Permissions: []PermissionDef{
					{Action: "read", Name: "Pantau Kehadiran Cabang", Description: "Melihat rekap kehadiran karyawan pada cabang yang dikelola"},
				},
			},
			{
				Resource: "daily",
				Label:    "Rekap Harian",
				Permissions: []PermissionDef{
					{Action: "edit_shift", Name: "Ubah Shift di Rekap Harian", Description: "Mengubah shift karyawan langsung dari Summary Daily beserta rekalkulasi otomatis"},
				},
			},
			{
				Resource: "master",
				Label:    "Master Data Attendance",
				Permissions: []PermissionDef{
					{Action: "manage", Name: "Kelola Master Data Attendance", Description: "Mengelola master shift, pola shift, geofencing, kalender libur, dan jenis cuti"},
				},
			},
			{
				Resource: "roster",
				Label:    "Roster Kerja",
				Permissions: []PermissionDef{
					{Action: "manage", Name: "Kelola Roster Kerja", Description: "Menyusun, mengubah, dan meng-generate roster kerja karyawan"},
				},
			},
			{
				Resource: "monthly",
				Label:    "Rekap Bulanan Payroll",
				Permissions: []PermissionDef{
					{Action: "read", Name: "Lihat Rekap Bulanan", Description: "Melihat matriks rekap kehadiran bulanan siap payroll"},
					{Action: "lock", Name: "Kunci Rekap Payroll Bulanan", Description: "Mengunci atau membuka kembali rekap kehadiran bulanan"},
				},
			},
			{
				Resource: "audit",
				Label:    "Audit Attendance",
				Permissions: []PermissionDef{
					{Action: "read", Name: "Lihat Audit Attendance", Description: "Melihat jejak audit perubahan jadwal, shift, approval, dan penguncian periode"},
				},
			},
		},
	},
}

// RegisterGeneratedResources merges resources produced by backend/gen into the
// declarative PermissionRegistry. It is idempotent so generated packages can call
// it from init() without duplicating entries when the process restarts.
func RegisterGeneratedResources(defs []ResourceDef) {
	for _, def := range defs {
		if def.Resource == "" {
			continue
		}
		module := strings.TrimSpace(def.Module)
		if module == "" {
			module = "master"
		}
		if def.Label == "" {
			def.Label = humanizeIdentifier(def.Resource)
		}

		moduleIdx := -1
		for i := range PermissionRegistry {
			if PermissionRegistry[i].Module == module {
				moduleIdx = i
				break
			}
		}
		if moduleIdx == -1 {
			PermissionRegistry = append(PermissionRegistry, ModuleDef{
				Module:    module,
				Label:     humanizeIdentifier(module),
				Resources: []ResourceDef{def},
			})
			continue
		}

		replaced := false
		for i := range PermissionRegistry[moduleIdx].Resources {
			if PermissionRegistry[moduleIdx].Resources[i].Resource == def.Resource {
				PermissionRegistry[moduleIdx].Resources[i] = def
				replaced = true
				break
			}
		}
		if !replaced {
			PermissionRegistry[moduleIdx].Resources = append(PermissionRegistry[moduleIdx].Resources, def)
		}
	}
}

func humanizeIdentifier(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "_", " "))
	if raw == "" {
		return "General"
	}
	return strings.ToUpper(raw[:1]) + raw[1:]
}

// ModuleLabelMap provides human-readable labels for modules stored in iam.permissions.
func ModuleLabel(module string) string {
	for _, m := range PermissionRegistry {
		if m.Module == module {
			return m.Label
		}
	}
	if module == "" {
		return "General"
	}
	return strings.ToUpper(module[:1]) + module[1:]
}

// ResourceLabelMap provides human-readable labels for resources stored in iam.permissions.
func ResourceLabel(module, resource string) string {
	for _, m := range PermissionRegistry {
		if m.Module != module {
			continue
		}
		for _, r := range m.Resources {
			if r.Resource == resource {
				return r.Label
			}
		}
	}
	if resource == "" {
		return "Resource"
	}
	return strings.ToUpper(resource[:1]) + resource[1:]
}

// SyncPermissions upserts all declarative permissions into iam.permissions and
// ensures SUPER_ADMIN always possesses every permission in iam.role_permissions.
func SyncPermissions(ctx context.Context, db *pgxpool.Pool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin permission sync tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const upsertSQL = `
		INSERT INTO iam.permissions (code, module, resource, action, name, description)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (code) DO UPDATE SET
			module      = EXCLUDED.module,
			resource    = EXCLUDED.resource,
			action      = EXCLUDED.action,
			name        = EXCLUDED.name,
			description = EXCLUDED.description
	`

	total := 0
	for _, mod := range PermissionRegistry {
		for _, res := range mod.Resources {
			for _, perm := range res.Permissions {
				code := fmt.Sprintf("%s:%s:%s", mod.Module, res.Resource, perm.Action)
				if _, err := tx.Exec(ctx, upsertSQL, code, mod.Module, res.Resource, perm.Action, perm.Name, perm.Description); err != nil {
					return fmt.Errorf("upsert permission %s: %w", code, err)
				}
				total++
			}
		}
	}

	const syncSuperAdminSQL = `
		INSERT INTO iam.role_permissions (role_id, permission_id)
		SELECT r.id, p.id
		FROM iam.roles r
		CROSS JOIN iam.permissions p
		WHERE r.code = $1
		ON CONFLICT DO NOTHING
	`
	if _, err := tx.Exec(ctx, syncSuperAdminSQL, RoleSuperAdmin); err != nil {
		return fmt.Errorf("sync SUPER_ADMIN permissions: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit permission sync tx: %w", err)
	}

	slog.Info("sinkronisasi permission registry selesai", "total_permissions", total)
	return nil
}

// BootstrapInitialAdmin seeds the very first SUPER_ADMIN account from environment variables
// if and only if iam.users has zero non-deleted users.
func BootstrapInitialAdmin(ctx context.Context, db *pgxpool.Pool, cfg *config.Config) error {
	var userCount int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM iam.users WHERE deleted_at IS NULL`).Scan(&userCount); err != nil {
		return fmt.Errorf("count users for bootstrap: %w", err)
	}
	if userCount > 0 {
		return nil
	}

	if cfg.InitialAdminUsername == "" || cfg.InitialAdminEmail == "" || cfg.InitialAdminPassword == "" {
		slog.Warn("iam.users kosong tetapi INITIAL_ADMIN_USERNAME/EMAIL/PASSWORD belum diset di environment; bootstrap admin dilewati")
		return nil
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(cfg.InitialAdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin bootstrap admin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var superAdminRoleID int
	if err := tx.QueryRow(ctx, `SELECT id FROM iam.roles WHERE code = $1`, RoleSuperAdmin).Scan(&superAdminRoleID); err != nil {
		return fmt.Errorf("lookup SUPER_ADMIN role for bootstrap: %w", err)
	}

	var userID string
	err = tx.QueryRow(ctx, `
		INSERT INTO iam.users (username, email, password_hash, full_name, is_active, must_change_password)
		VALUES ($1, $2, $3, $4, true, false)
		RETURNING id::text
	`, cfg.InitialAdminUsername, cfg.InitialAdminEmail, string(hashBytes), "Super Administrator").Scan(&userID)
	if err != nil {
		return fmt.Errorf("insert initial super admin user: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO iam.user_roles (user_id, role_id, outlet_id, assigned_by)
		VALUES ($1::uuid, $2, NULL, NULL)
		ON CONFLICT DO NOTHING
	`, userID, superAdminRoleID); err != nil {
		return fmt.Errorf("assign SUPER_ADMIN role to initial user: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit bootstrap admin tx: %w", err)
	}

	slog.Info("initial super admin berhasil di-bootstrap dari environment", "username", cfg.InitialAdminUsername)
	return nil
}
