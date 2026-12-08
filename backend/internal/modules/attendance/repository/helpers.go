package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	attdomain "github.com/username/project-erp/backend/internal/modules/attendance/domain"
)

// DBTX is the minimal executor contract so every mutation can run inside the same
// transaction as its audit-trail insert (same-transaction atomicity).
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func isCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

func nullableStr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func norm(s string) string { return strings.TrimSpace(s) }

func boolOrDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func strOrNil(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

// Page normalization helpers keep list endpoints predictable.
func normalizePage(page, limit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	return page, limit
}

func offsetOf(page, limit int) int { return (page - 1) * limit }

// mapDBError converts common PostgreSQL integrity errors into domain errors.
func mapDBError(err error, duplicateCode, duplicateMsg string) error {
	if err == nil {
		return nil
	}
	if isUniqueViolation(err) {
		if duplicateMsg == "" {
			duplicateMsg = "Data sudah terdaftar"
		}
		return attdomain.NewAppError(attdomain.ErrDuplicate, duplicateCode, duplicateMsg)
	}
	if isForeignKeyViolation(err) {
		return attdomain.NewAppError(attdomain.ErrValidation, "INVALID_REFERENCE", "Referensi data tidak valid atau masih dipakai data lain")
	}
	if isCheckViolation(err) {
		return attdomain.NewAppError(attdomain.ErrValidation, "CHECK_VIOLATION", "Nilai yang dikirim melanggar aturan validasi data")
	}
	return err
}
