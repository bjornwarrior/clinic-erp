package domain

import "errors"

var (
	ErrNotFound               = errors.New("data tidak ditemukan")
	ErrDuplicate              = errors.New("data sudah terdaftar (konflik duplikat)")
	ErrValidation             = errors.New("validasi input tidak valid")
	ErrConflict               = errors.New("konflik status atau aturan integritas data")
	ErrInsufficientLeaveQuota = errors.New("sisa kuota cuti tidak mencukupi")
	ErrPeriodLocked           = errors.New("periode absensi bulan ini sudah dikunci untuk payroll")
	ErrOutsideGeofence        = errors.New("lokasi GPS di luar radius geofence outlet")
	ErrForbidden              = errors.New("aksi ditolak oleh kebijakan otorisasi")
	ErrEmployeeInactive       = errors.New("karyawan tidak aktif atau sudah tidak bekerja")
	ErrEmployeeNotLinked      = errors.New("akun login belum terhubung dengan data karyawan")
	ErrAlreadyClocked         = errors.New("presensi untuk tahap ini sudah tercatat")
	ErrNotClockedIn           = errors.New("belum ada clock-in pada hari ini")
)

type AppError struct {
	Cause   error
	Message string
	Code    string
}

func (e *AppError) Error() string { return e.Message }
func (e *AppError) Unwrap() error { return e.Cause }

func NewAppError(cause error, code, msg string) error {
	return &AppError{Cause: cause, Code: code, Message: msg}
}
