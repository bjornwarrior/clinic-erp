package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

var clinicalLogSortColumns = map[string]string{
	"waste_log_number":    "l.waste_log_number",
	"category":            "wt.name",
	"outlet_name":         "o.name",
	"weight_kilogram":     "l.weight_kilogram",
	"container_count":     "l.container_count",
	"generated_at":        "l.generated_at",
	"storage_deadline_at": "l.storage_deadline_at",
	"status":              "l.status",
}

const clinicalLogSelect = `SELECT l.id::text, l.waste_log_number, l.company_id, c.name, l.outlet_id, o.name,
	l.waste_type_id, wt.code, wt.name, wt.hazard_classification,
	l.source_type, COALESCE(l.source_document_id::text, ''), l.source_document_number,
	l.weight_kilogram::text, l.container_count, l.container_type, l.storage_location_code,
	l.generated_at, l.storage_deadline_at, l.status, COALESCE(u.full_name, ''), l.notes, l.created_at,
	mi.waste_manifest_id::text, m.manifest_number
	FROM waste.clinical_waste_logs l
	JOIN master.companies c ON c.id = l.company_id
	JOIN master.outlets o ON o.id = l.outlet_id
	JOIN master.waste_types wt ON wt.id = l.waste_type_id
	LEFT JOIN iam.users u ON u.id = l.recorded_by_user_id
	LEFT JOIN waste.waste_manifest_items mi ON mi.clinical_waste_log_id = l.id
	LEFT JOIN waste.waste_manifests m ON m.id = mi.waste_manifest_id`

func buildClinicalWhere(f domain.ClinicalWasteLogFilter) *whereBuilder {
	w := &whereBuilder{}
	if f.OutletID != nil {
		w.add("l.outlet_id = $%d", *f.OutletID)
	}
	if f.WasteTypeID != nil {
		w.add("l.waste_type_id = $%d", *f.WasteTypeID)
	}
	if strings.TrimSpace(f.Status) != "" {
		w.add("l.status = $%d", strings.TrimSpace(f.Status))
	}
	if strings.TrimSpace(f.SourceType) != "" {
		w.add("l.source_type = $%d", strings.TrimSpace(f.SourceType))
	}
	if strings.TrimSpace(f.Search) != "" {
		w.add("(l.waste_log_number ILIKE '%%' || $%d || '%%' OR COALESCE(l.source_document_number, '') ILIKE '%%' || $%d || '%%' OR COALESCE(l.notes, '') ILIKE '%%' || $%d || '%%')",
			strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search))
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		w.add("l.generated_at::date >= $%d::date", strings.TrimSpace(f.DateFrom))
	}
	if strings.TrimSpace(f.DateTo) != "" {
		w.add("l.generated_at::date <= $%d::date", strings.TrimSpace(f.DateTo))
	}
	return w
}

func (r *Repository) ListClinicalLogs(ctx context.Context, exec DBTX, f domain.ClinicalWasteLogFilter) ([]domain.ClinicalWasteLogRow, int64, *domain.ClinicalWasteLogSummary, error) {
	page, limit := normalizePage(f.Page, f.Limit)
	where := buildClinicalWhere(f)

	summary := &domain.ClinicalWasteLogSummary{}
	var activeWeight, handedWeight string
	err := exec.QueryRow(ctx, `SELECT
		COALESCE(SUM(CASE WHEN l.status IN ('STORED_IN_TPS','SCHEDULED_FOR_PICKUP') THEN l.weight_kilogram ELSE 0 END), 0)::text,
		COUNT(*) FILTER (WHERE l.status IN ('STORED_IN_TPS','SCHEDULED_FOR_PICKUP') AND l.storage_deadline_at <= NOW() + INTERVAL '3 days')::bigint,
		COUNT(*) FILTER (WHERE l.status IN ('STORED_IN_TPS','SCHEDULED_FOR_PICKUP') AND l.generated_at <= NOW() - INTERVAL '1 day')::bigint,
		COALESCE(SUM(CASE WHEN l.status IN ('HANDED_OVER','CERTIFIED_DESTROYED')
			AND date_trunc('month', COALESCE(l.updated_at, l.generated_at)) = date_trunc('month', NOW())
			THEN l.weight_kilogram ELSE 0 END), 0)::text,
		COUNT(*) FILTER (WHERE l.status IN ('STORED_IN_TPS','SCHEDULED_FOR_PICKUP'))::bigint
		FROM waste.clinical_waste_logs l
		JOIN master.waste_types wt ON wt.id = l.waste_type_id
		WHERE `+where.sql(), where.args...).
		Scan(&activeWeight, &summary.NearDeadlineCount, &summary.ReadyForPickupCount, &handedWeight, &summary.TotalActiveLogs)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("hitung ringkasan TPS limbah: %w", err)
	}
	summary.ActiveWeight = dec(activeWeight)
	summary.HandedOverWeight = dec(handedWeight)

	var total int64
	if err := exec.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM waste.clinical_waste_logs l
		JOIN master.waste_types wt ON wt.id = l.waste_type_id WHERE `+where.sql(), where.args...).Scan(&total); err != nil {
		return nil, 0, nil, fmt.Errorf("hitung TPS limbah: %w", err)
	}

	orderBy := sortedClause(f.SortBy, f.SortDir, clinicalLogSortColumns, "l.generated_at DESC")
	args := append([]any{}, where.args...)
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`%s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, clinicalLogSelect, where.sql(), orderBy, len(args)-1, len(args))
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ambil daftar TPS limbah: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ClinicalWasteLogRow, 0)
	for rows.Next() {
		row, err := scanClinicalLog(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, row)
	}
	return out, total, summary, rows.Err()
}

func scanClinicalLog(sc rowScanner) (domain.ClinicalWasteLogRow, error) {
	var row domain.ClinicalWasteLogRow
	var weight string
	var sourceDocID *string
	var manifestID *string
	err := sc.Scan(&row.ID, &row.WasteLogNumber, &row.CompanyID, &row.CompanyName, &row.OutletID, &row.OutletName,
		&row.WasteTypeID, &row.WasteTypeCode, &row.WasteTypeName, &row.HazardLabel,
		&row.SourceType, &sourceDocID, &row.SourceDocumentNumber,
		&weight, &row.ContainerCount, &row.ContainerType, &row.StorageLocationCode,
		&row.GeneratedAt, &row.StorageDeadlineAt, &row.Status, &row.RecordedByName, &row.Notes, &row.CreatedAt,
		&manifestID, &row.ManifestNumber)
	if err != nil {
		return row, err
	}
	if sourceDocID != nil && *sourceDocID != "" {
		row.SourceDocumentID = sourceDocID
	}
	row.ManifestID = manifestID
	row.WeightKilogram = dec(weight)
	row.DaysRemaining = int(time.Until(row.StorageDeadlineAt).Hours() / 24)
	return row, nil
}

func (r *Repository) GetClinicalLog(ctx context.Context, exec DBTX, id string) (*domain.ClinicalWasteLogRow, error) {
	row, err := scanClinicalLog(exec.QueryRow(ctx, clinicalLogSelect+` WHERE l.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil TPS limbah: %w", err)
	}
	return &row, nil
}

func (r *Repository) wasteTypeMaxStorageDays(ctx context.Context, exec DBTX, wasteTypeID int) (int, error) {
	var maxDays int
	if err := exec.QueryRow(ctx, `SELECT max_storage_days FROM master.waste_types WHERE id = $1`, wasteTypeID).Scan(&maxDays); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("%w: jenis limbah tidak ditemukan", ErrInvalidInput)
		}
		return 0, fmt.Errorf("ambil masa simpan jenis limbah: %w", err)
	}
	return maxDays, nil
}

// InsertClinicalLog creates a TPS entry and derives storage_deadline_at from the
// waste type's max_storage_days.
func (r *Repository) InsertClinicalLog(ctx context.Context, exec DBTX, id, number string,
	input domain.ClinicalWasteLogInput, actorID string) (string, error) {
	maxDays, err := r.wasteTypeMaxStorageDays(ctx, exec, input.WasteTypeID)
	if err != nil {
		return "", err
	}
	generatedAt := time.Now()
	if input.GeneratedAt != nil {
		generatedAt = *input.GeneratedAt
	}
	deadline := generatedAt.AddDate(0, 0, maxDays)
	var newID string
	if err := exec.QueryRow(ctx, `INSERT INTO waste.clinical_waste_logs
		(id, waste_log_number, company_id, outlet_id, waste_type_id, source_type,
		 source_document_id, source_document_number, weight_kilogram, container_count, container_type,
		 storage_location_code, generated_at, storage_deadline_at, status, recorded_by_user_id, notes)
		VALUES (COALESCE(NULLIF($1, '')::uuid, gen_random_uuid()), $2, $3, $4, $5, $6,
		 NULLIF($7, '')::uuid, $8, $9, $10, $11, $12, $13, $14, 'STORED_IN_TPS', NULLIF($15, '')::uuid, $16)
		RETURNING id::text`,
		id, number, input.CompanyID, input.OutletID, input.WasteTypeID, input.SourceType,
		strValue(input.SourceDocumentID), input.SourceDocumentNumber, input.WeightKilogram,
		input.ContainerCount, input.ContainerType, strPtr(input.StorageLocationCode),
		generatedAt, deadline, actorID, strPtr(input.Notes)).Scan(&newID); err != nil {
		if isDuplicate(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("catat timbulan limbah TPS: %w", err)
	}
	return newID, nil
}

// UpsertClinicalLog implements the Daily Bucket Upsert: one STORED_IN_TPS row
// per outlet + calendar day + waste type, accumulating weight and containers.
func (r *Repository) UpsertClinicalLog(ctx context.Context, exec DBTX,
	input domain.ClinicalWasteLogInput, actorID string) (id, number string, merged bool, err error) {
	generatedAt := time.Now()
	if input.GeneratedAt != nil {
		generatedAt = *input.GeneratedAt
	}
	maxDays, err := r.wasteTypeMaxStorageDays(ctx, exec, input.WasteTypeID)
	if err != nil {
		return "", "", false, err
	}
	err = exec.QueryRow(ctx, `SELECT id::text, waste_log_number
		FROM waste.clinical_waste_logs
		WHERE outlet_id = $1 AND waste_type_id = $2 AND status = 'STORED_IN_TPS'
		  AND generated_at::date = $3::date
		ORDER BY created_at ASC LIMIT 1 FOR UPDATE`,
		input.OutletID, input.WasteTypeID, generatedAt.Format("2006-01-02")).Scan(&id, &number)
	if err == nil {
		if _, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs
			SET weight_kilogram = weight_kilogram + $2,
			    container_count = container_count + $3,
			    storage_location_code = COALESCE(storage_location_code, $4),
			    updated_at = NOW()
			WHERE id = $1::uuid`,
			id, input.WeightKilogram, input.ContainerCount, strPtr(input.StorageLocationCode)); err != nil {
			return "", "", false, fmt.Errorf("perbarui ember harian timbulan TPS: %w", err)
		}
		return id, number, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, fmt.Errorf("cari ember harian timbulan TPS: %w", err)
	}
	number, err = r.NextDocumentNumber(ctx, exec, "waste.clinical_waste_logs", "waste_log_number", "LOG")
	if err != nil {
		return "", "", false, err
	}
	deadline := generatedAt.AddDate(0, 0, maxDays)
	if err := exec.QueryRow(ctx, `INSERT INTO waste.clinical_waste_logs
		(waste_log_number, company_id, outlet_id, waste_type_id, source_type,
		 source_document_id, source_document_number, weight_kilogram, container_count, container_type,
		 storage_location_code, generated_at, storage_deadline_at, status, recorded_by_user_id, notes)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8, $9, $10, $11, $12, $13,
			'STORED_IN_TPS', NULLIF($14, '')::uuid, $15)
		RETURNING id::text`,
		number, input.CompanyID, input.OutletID, input.WasteTypeID, input.SourceType,
		strValue(input.SourceDocumentID), input.SourceDocumentNumber, input.WeightKilogram,
		input.ContainerCount, input.ContainerType, strPtr(input.StorageLocationCode),
		generatedAt, deadline, actorID, strPtr(input.Notes)).Scan(&id); err != nil {
		if isDuplicate(err) {
			return "", "", false, ErrDuplicate
		}
		return "", "", false, fmt.Errorf("catat timbulan limbah TPS: %w", err)
	}
	return id, number, false, nil
}

func (r *Repository) UpdateClinicalLog(ctx context.Context, exec DBTX, id string,
	input domain.ClinicalWasteLogInput) error {
	maxDays, err := r.wasteTypeMaxStorageDays(ctx, exec, input.WasteTypeID)
	if err != nil {
		return err
	}
	generatedAt := time.Now()
	if input.GeneratedAt != nil {
		generatedAt = *input.GeneratedAt
	}
	tag, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs SET
		waste_type_id = $2, weight_kilogram = $3, container_count = $4, container_type = $5,
		storage_location_code = $6, generated_at = $7, storage_deadline_at = $8, notes = $9, updated_at = NOW()
		WHERE id = $1::uuid AND status = 'STORED_IN_TPS'`,
		id, input.WasteTypeID, input.WeightKilogram, input.ContainerCount, input.ContainerType,
		strPtr(input.StorageLocationCode), generatedAt, generatedAt.AddDate(0, 0, maxDays), strPtr(input.Notes))
	if err != nil {
		return fmt.Errorf("perbarui timbulan limbah TPS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: hanya timbulan berstatus tersimpan di TPS yang dapat diubah", ErrInvalidState)
	}
	return nil
}

func (r *Repository) DeleteClinicalLog(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `DELETE FROM waste.clinical_waste_logs l
		WHERE l.id = $1::uuid AND l.status = 'STORED_IN_TPS'
		  AND NOT EXISTS (SELECT 1 FROM waste.waste_manifest_items mi WHERE mi.clinical_waste_log_id = l.id)`, id)
	if err != nil {
		return fmt.Errorf("hapus timbulan limbah TPS: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: timbulan yang sudah masuk manifest atau tidak berstatus TPS tidak dapat dihapus", ErrInvalidState)
	}
	return nil
}

// AvailableLogs lists TPS entries that can still be added to a manifest.
func (r *Repository) AvailableLogs(ctx context.Context, exec DBTX, outletID int) ([]domain.ClinicalWasteLogRow, error) {
	rows, err := exec.Query(ctx, `SELECT l.id::text, l.waste_log_number, l.company_id, c.name, l.outlet_id, o.name,
		l.waste_type_id, wt.code, wt.name, wt.hazard_classification,
		l.source_type, COALESCE(l.source_document_id::text, ''), l.source_document_number,
		l.weight_kilogram::text, l.container_count, l.container_type, l.storage_location_code,
		l.generated_at, l.storage_deadline_at, l.status, COALESCE(u.full_name, ''), l.notes, l.created_at,
		NULL::text, NULL::text
		FROM waste.clinical_waste_logs l
		JOIN master.companies c ON c.id = l.company_id
		JOIN master.outlets o ON o.id = l.outlet_id
		JOIN master.waste_types wt ON wt.id = l.waste_type_id
		LEFT JOIN iam.users u ON u.id = l.recorded_by_user_id
		WHERE l.outlet_id = $1 AND l.status IN ('STORED_IN_TPS','SCHEDULED_FOR_PICKUP')
		  AND NOT EXISTS (SELECT 1 FROM waste.waste_manifest_items mi WHERE mi.clinical_waste_log_id = l.id)
		ORDER BY l.storage_deadline_at ASC`, outletID)
	if err != nil {
		return nil, fmt.Errorf("ambil timbulan siap angkut: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ClinicalWasteLogRow, 0)
	for rows.Next() {
		row, err := scanClinicalLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) UpdateLogStatus(ctx context.Context, exec DBTX, id, status string) error {
	if _, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs SET status = $2, updated_at = NOW()
		WHERE id = $1::uuid`, id, status); err != nil {
		return fmt.Errorf("perbarui status timbulan limbah: %w", err)
	}
	return nil
}
