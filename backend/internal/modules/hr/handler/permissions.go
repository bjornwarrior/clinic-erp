package handler

import "github.com/username/project-erp/backend/internal/modules/iam"

func init() {
	iam.RegisterGeneratedResources(PermissionResources())
}

// PermissionResources registers HR and Attendance granular permissions into IAM's
// Filament Shield PermissionRegistry during startup.
func PermissionResources() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "hr",
			Resource: "employee",
			Label:    "Employees & Contracts",
			Permissions: []iam.PermissionDef{
				{Action: "create", Name: "Tambah Karyawan", Description: "Mendaftarkan profil karyawan, alamat, keluarga, dan kontrak baru"},
				{Action: "read", Name: "Lihat Direktori Karyawan", Description: "Melihat daftar dan profil lengkap karyawan"},
				{Action: "update", Name: "Ubah Data Karyawan", Description: "Memperbarui profil, penugasan cabang, kontrak, dan KPI karyawan"},
				{Action: "offboard", Name: "Proses Offboarding / Terminasi", Description: "Memproses pengunduran diri, PHK, dan exit clearance"},
			},
		},
		{
			Module:   "hr",
			Resource: "pii",
			Label:    "Employee PII & Bank",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat PII & Rekening Karyawan", Description: "Mengakses NIK, NPWP, BPJS, dan nomor rekening payroll"},
				{Action: "update", Name: "Ubah PII & Rekening Karyawan", Description: "Memperbarui NIK, NPWP, BPJS, dan rekening bank karyawan"},
			},
		},
		{
			Module:   "hr",
			Resource: "medical",
			Label:    "Medical Compliance (STR/SIP)",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Legalitas Medis", Description: "Memantau STR, SIP, sertifikasi, dan kuota praktik dokter/terapis"},
				{Action: "update", Name: "Kelola STR/SIP & Kuota Praktik", Description: "Mengatur data legalitas STR/SIP dan kapasitas slot praktik"},
			},
		},
		{
			Module:   "hr",
			Resource: "compensation",
			Label:    "Compensation & Grades",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Gaji & Tunjangan", Description: "Melihat rentang gaji grade, gaji pokok, tunjangan, dan aturan komisi"},
				{Action: "update", Name: "Atur Gaji & Tunjangan", Description: "Menetapkan gaji pokok, tunjangan, dan aturan kelayakan komisi"},
			},
		},
		{
			Module:   "hr",
			Resource: "organization",
			Label:    "HR Master Structure",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Struktur Jabatan HR", Description: "Melihat katalog posisi, level kepangkatan, dan ikatan kerja"},
				{Action: "manage", Name: "Kelola Struktur Jabatan HR", Description: "Membuat dan mengubah katalog posisi, level, dan alasan terminasi"},
			},
		},
		{
			Module:   "attendance",
			Resource: "schedule",
			Label:    "Shifts & Roster",
			Permissions: []iam.PermissionDef{
				{Action: "create", Name: "Susun Jadwal & Tukar Shift", Description: "Membuat roster kerja lintas cabang dan pengajuan tukar shift"},
				{Action: "read", Name: "Lihat Roster & Shift", Description: "Melihat jadwal shift, geofence lokasi, dan kalender libur"},
				{Action: "update", Name: "Setujui Tukar Shift & Ubah Roster", Description: "Mengubah status jadwal kerja dan menyetujui tukar shift"},
			},
		},
		{
			Module:   "attendance",
			Resource: "clock",
			Label:    "Attendance, Leave & Overtime",
			Permissions: []iam.PermissionDef{
				{Action: "create", Name: "Clock-In/Out, Cuti & SPKL", Description: "Merekam absensi GPS, mengajukan koreksi, cuti, dinas luar, dan lembur"},
				{Action: "read", Name: "Lihat Presensi, Cuti & Rekap", Description: "Melihat presensi harian, saldo cuti, lembur, dan rekap bulanan"},
				{Action: "approve", Name: "Verifikasi & Kunci Presensi", Description: "Menyetujui cuti, koreksi, lembur, dinas luar, serta mengunci rekap bulanan"},
			},
		},
	}
}
