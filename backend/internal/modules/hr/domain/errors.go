package domain

import "errors"

var (
	ErrNotFound                = errors.New("data tidak ditemukan")
	ErrDuplicate               = errors.New("data sudah terdaftar (konflik duplikat)")
	ErrValidation              = errors.New("validasi input tidak valid")
	ErrConflict                = errors.New("konflik status atau aturan integritas data")
	ErrComplianceBlocked       = errors.New("praktisi medis tidak memenuhi kepatuhan STR/SIP")
	ErrShiftOverlap            = errors.New("jadwal shift bertabrakan dengan jadwal aktif lain")
	ErrInsufficientLeaveQuota  = errors.New("sisa kuota cuti tidak mencukupi")
	ErrPeriodLocked            = errors.New("rekap presensi periode ini sudah dikunci")
	ErrOutsideGeofence         = errors.New("lokasi GPS di luar radius geofence outlet")
	ErrForbidden               = errors.New("aksi ditolak oleh kebijakan otorisasi")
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
