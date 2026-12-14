package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
)

var manifestSortColumns = map[string]string{
	"manifest_number":       "m.manifest_number",
	"festronik_manifest_number": "m.festronik_manifest_number",
	"outlet_name":           "o.name",
	"transporter_name":      "v.name",
	"handed_over_at":        "m.handed_over_at",
	"total_weight_kilogram": "m.total_weight_kilogram",
	"total_containers":      "m.total_containers",
	"status":                "m.status",
	"created_at":            "m.created_at",
}

const manifestSelect = `SELECT m.id::text, m.manifest_number, m.festronik_manifest_number,
	m.company_id, c.name, m.outlet_id, o.name, m.transporter_vendor_id, v.name, v.environmental_license_number,
	m.vehicle_plate_number, m.driver_name, m.driver_license_number, m.internal_witness_name,
	m.pickup_scheduled_at, m.handed_over_at, m.total_weight_kilogram::text, m.total_containers,
	m.handover_photo_url, m.destruction_certificate_number, m.destruction_certificate_url,
	m.certified_destroyed_at, m.status, COALESCE(u.full_name, ''), m.notes, m.created_at, m.updated_at,
	COALESCE(mi.item_count, 0)
	FROM waste.waste_manifests m
	JOIN master.companies c ON c.id = m.company_id
	JOIN master.outlets o ON o.id = m.outlet_id
	JOIN master.vendors v ON v.id = m.transporter_vendor_id
	LEFT JOIN iam.users u ON u.id = m.created_by_user_id
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS item_count FROM waste.waste_manifest_items x WHERE x.waste_manifest_id = m.id
	) mi ON true`

func scanManifest(sc rowScanner) (domain.WasteManifestRow, error) {
	var row domain.WasteManifestRow
	var weight string
	err := sc.Scan(&row.ID, &row.ManifestNumber, &row.FestronikManifestNumber,
		&row.CompanyID, &row.CompanyName, &row.OutletID, &row.OutletName, &row.TransporterVendorID,
		&row.TransporterVendorName, &row.EnvironmentalLicenseNumber,
		&row.VehiclePlateNumber, &row.DriverName, &row.DriverLicenseNumber, &row.InternalWitnessName,
		&row.PickupScheduledAt, &row.HandedOverAt, &weight, &row.TotalContainers,
		&row.HandoverPhotoURL, &row.DestructionCertificateNumber, &row.DestructionCertificateURL,
		&row.CertifiedDestroyedAt, &row.Status, &row.CreatedByName, &row.Notes, &row.CreatedAt, &row.UpdatedAt,
		&row.ItemCount)
	if err != nil {
		return row, err
	}
	row.TotalWeightKilogram = dec(weight)
	return row, nil
}

func buildManifestWhere(f domain.WasteManifestFilter) *whereBuilder {
	w := &whereBuilder{}
	if f.OutletID != nil {
		w.add("m.outlet_id = $%d", *f.OutletID)
	}
	if strings.TrimSpace(f.Status) != "" {
		w.add("m.status = $%d", strings.TrimSpace(f.Status))
	}
	if f.VendorID != nil {
		w.add("m.transporter_vendor_id = $%d", *f.VendorID)
	}
	if strings.TrimSpace(f.Search) != "" {
		w.add("(m.manifest_number ILIKE '%%' || $%d || '%%' OR COALESCE(m.festronik_manifest_number, '') ILIKE '%%' || $%d || '%%' OR m.vehicle_plate_number ILIKE '%%' || $%d || '%%' OR m.driver_name ILIKE '%%' || $%d || '%%' OR v.name ILIKE '%%' || $%d || '%%')",
			strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search), strings.TrimSpace(f.Search))
	}
	if strings.TrimSpace(f.DateFrom) != "" {
		w.add("m.created_at::date >= $%d::date", strings.TrimSpace(f.DateFrom))
	}
	if strings.TrimSpace(f.DateTo) != "" {
		w.add("m.created_at::date <= $%d::date", strings.TrimSpace(f.DateTo))
	}
	return w
}

func (r *Repository) ListManifests(ctx context.Context, exec DBTX, f domain.WasteManifestFilter) ([]domain.WasteManifestRow, int64, *domain.WasteManifestSummary, error) {
	page, limit := normalizePage(f.Page, f.Limit)
	where := buildManifestWhere(f)

	summary := &domain.WasteManifestSummary{}
	var weight string
	var total int64
	err := exec.QueryRow(ctx, `SELECT COUNT(*)::bigint,
		COUNT(*) FILTER (WHERE m.status = 'DRAFT')::bigint,
		COUNT(*) FILTER (WHERE m.status = 'HANDED_OVER')::bigint,
		COUNT(*) FILTER (WHERE m.status = 'CERTIFIED_DESTROYED')::bigint,
		COALESCE(SUM(m.total_weight_kilogram), 0)::text,
		COALESCE(SUM(m.total_containers), 0)::bigint
		FROM waste.waste_manifests m
		JOIN master.vendors v ON v.id = m.transporter_vendor_id
		WHERE `+where.sql(), where.args...).
		Scan(&total, &summary.DraftCount, &summary.HandedOverCount, &summary.CertifiedCount, &weight, &summary.TotalContainers)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("hitung ringkasan manifest B3: %w", err)
	}
	summary.TotalManifests = total
	summary.TotalWeight = dec(weight)

	orderBy := sortedClause(f.SortBy, f.SortDir, manifestSortColumns, "m.created_at DESC")
	args := append([]any{}, where.args...)
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`%s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`, manifestSelect, where.sql(), orderBy, len(args)-1, len(args))
	rows, err := exec.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ambil daftar manifest B3: %w", err)
	}
	defer rows.Close()
	out := make([]domain.WasteManifestRow, 0)
	for rows.Next() {
		row, err := scanManifest(rows)
		if err != nil {
			return nil, 0, nil, err
		}
		out = append(out, row)
	}
	return out, total, summary, rows.Err()
}

func (r *Repository) GetManifest(ctx context.Context, exec DBTX, id string) (*domain.WasteManifestRow, error) {
	row, err := scanManifest(exec.QueryRow(ctx, manifestSelect+` WHERE m.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil manifest B3: %w", err)
	}
	rows, err := exec.Query(ctx, `SELECT mi.id::text, mi.clinical_waste_log_id::text, l.waste_log_number,
		wc.category_code, wc.category_name, mi.weight_kilogram::text, mi.container_count
		FROM waste.waste_manifest_items mi
		JOIN waste.clinical_waste_logs l ON l.id = mi.clinical_waste_log_id
		JOIN waste.waste_categories wc ON wc.id = l.waste_category_id
		WHERE mi.waste_manifest_id = $1::uuid
		ORDER BY wc.category_code, l.waste_log_number`, id)
	if err != nil {
		return nil, fmt.Errorf("ambil rincian manifest B3: %w", err)
	}
	defer rows.Close()
	items := make([]domain.WasteManifestItem, 0)
	for rows.Next() {
		var it domain.WasteManifestItem
		var weight string
		if err := rows.Scan(&it.ID, &it.ClinicalWasteLogID, &it.WasteLogNumber,
			&it.WasteCategoryCode, &it.WasteCategoryName, &weight, &it.ContainerCount); err != nil {
			return nil, err
		}
		it.WeightKilogram = dec(weight)
		items = append(items, it)
	}
	row.Items = items
	return &row, rows.Err()
}

func (r *Repository) InsertManifest(ctx context.Context, exec DBTX, number string,
	input domain.WasteManifestInput, actorID string) (string, error) {
	companyID, err := r.OutletCompany(ctx, exec, input.OutletID)
	if err != nil {
		return "", err
	}
	var pickup any = nil
	if input.PickupScheduledAt != nil && strings.TrimSpace(*input.PickupScheduledAt) != "" {
		if parsed, perr := parseAnyTime(strings.TrimSpace(*input.PickupScheduledAt)); perr == nil {
			pickup = parsed
		}
	}
	var id string
	err = exec.QueryRow(ctx, `INSERT INTO waste.waste_manifests
		(manifest_number, company_id, outlet_id, transporter_vendor_id, vehicle_plate_number,
		 driver_name, driver_license_number, internal_witness_name, pickup_scheduled_at, status, notes, created_by_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'DRAFT', $10, NULLIF($11, '')::uuid)
		RETURNING id::text`,
		number, companyID, input.OutletID, input.TransporterVendorID, input.VehiclePlateNumber,
		input.DriverName, strPtr(input.DriverLicenseNumber), input.InternalWitnessName,
		pickup, strPtr(input.Notes), actorID).Scan(&id)
	if err != nil {
		if isDuplicate(err) {
			return "", ErrDuplicate
		}
		return "", fmt.Errorf("buat manifest B3: %w", err)
	}
	return id, nil
}

// LogForManifest returns the weight/container/outlet/status of one TPS entry.
func (r *Repository) LogForManifest(ctx context.Context, exec DBTX, logID string) (outletID int, weight decimal.Decimal, containers int, status string, err error) {
	var raw string
	err = exec.QueryRow(ctx, `SELECT outlet_id, weight_kilogram::text, container_count, status
		FROM waste.clinical_waste_logs WHERE id = $1::uuid FOR UPDATE`, logID).Scan(&outletID, &raw, &containers, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, decimal.Zero, 0, "", fmt.Errorf("%w: timbulan TPS tidak ditemukan", ErrInvalidInput)
	}
	if err != nil {
		return 0, decimal.Zero, 0, "", fmt.Errorf("ambil timbulan manifest: %w", err)
	}
	return outletID, dec(raw), containers, status, nil
}

func (r *Repository) AddManifestItem(ctx context.Context, exec DBTX, manifestID, logID string,
	weight decimal.Decimal, containers int) error {
	if _, err := exec.Exec(ctx, `INSERT INTO waste.waste_manifest_items
		(waste_manifest_id, clinical_waste_log_id, weight_kilogram, container_count)
		VALUES ($1::uuid, $2::uuid, $3, $4)`, manifestID, logID, weight, containers); err != nil {
		if isDuplicate(err) {
			return fmt.Errorf("%w: timbulan sudah tercatat pada manifest lain", ErrInvalidState)
		}
		return fmt.Errorf("tambah rincian manifest: %w", err)
	}
	return nil
}

func (r *Repository) RecalculateManifestTotals(ctx context.Context, exec DBTX, manifestID string) error {
	if _, err := exec.Exec(ctx, `UPDATE waste.waste_manifests m SET
		total_weight_kilogram = COALESCE((SELECT SUM(weight_kilogram) FROM waste.waste_manifest_items WHERE waste_manifest_id = m.id), 0),
		total_containers = COALESCE((SELECT SUM(container_count) FROM waste.waste_manifest_items WHERE waste_manifest_id = m.id), 0),
		updated_at = NOW()
		WHERE m.id = $1::uuid`, manifestID); err != nil {
		return fmt.Errorf("hitung total manifest: %w", err)
	}
	return nil
}

func (r *Repository) HandoverManifest(ctx context.Context, exec DBTX, id string,
	input domain.WasteManifestHandoverInput) error {
	var handedAt any = time.Now()
	if input.HandedOverAt != nil && strings.TrimSpace(*input.HandedOverAt) != "" {
		if parsed, perr := parseAnyTime(strings.TrimSpace(*input.HandedOverAt)); perr == nil {
			handedAt = parsed
		}
	}
	query := `UPDATE waste.waste_manifests SET
		festronik_manifest_number = $2, vehicle_plate_number = $3, driver_name = $4,
		driver_license_number = $5, internal_witness_name = $6, handed_over_at = $7,
		handover_photo_url = $8, notes = COALESCE($9, notes), status = 'HANDED_OVER', updated_at = NOW()
		WHERE id = $1::uuid AND status = 'DRAFT'`
	tag, err := exec.Exec(ctx, query, id, strPtr(input.FestronikManifestNumber), input.VehiclePlateNumber,
		input.DriverName, strPtr(input.DriverLicenseNumber), input.InternalWitnessName,
		handedAt, strPtr(input.HandoverPhotoURL), strPtr(input.Notes))
	if err != nil {
		return fmt.Errorf("serah terima manifest B3: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: hanya manifest draf yang dapat diserahterimakan", ErrInvalidState)
	}
	if _, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs l SET status = 'HANDED_OVER', updated_at = NOW()
		FROM waste.waste_manifest_items mi
		WHERE mi.waste_manifest_id = $1::uuid AND mi.clinical_waste_log_id = l.id`, id); err != nil {
		return fmt.Errorf("perbarui status timbulan terangkut: %w", err)
	}
	return nil
}

func (r *Repository) CertifyManifest(ctx context.Context, exec DBTX, id string,
	input domain.WasteManifestCertifyInput) error {
	var certifiedAt any = time.Now()
	if input.CertifiedDestroyedAt != nil && strings.TrimSpace(*input.CertifiedDestroyedAt) != "" {
		if parsed, perr := parseAnyTime(strings.TrimSpace(*input.CertifiedDestroyedAt)); perr == nil {
			certifiedAt = parsed
		}
	}
	query := `UPDATE waste.waste_manifests SET
		destruction_certificate_number = $2, destruction_certificate_url = $3,
		certified_destroyed_at = $4, notes = COALESCE($5, notes),
		status = 'CERTIFIED_DESTROYED', updated_at = NOW()
		WHERE id = $1::uuid AND status = 'HANDED_OVER'`
	tag, err := exec.Exec(ctx, query, id, input.DestructionCertificateNumber,
		strPtr(input.DestructionCertificateURL), certifiedAt, strPtr(input.Notes))
	if err != nil {
		return fmt.Errorf("unggah sertifikat pemusnahan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: hanya manifest yang sudah diserahterimakan dapat disertifikasi", ErrInvalidState)
	}
	if _, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs l SET status = 'CERTIFIED_DESTROYED', updated_at = NOW()
		FROM waste.waste_manifest_items mi
		WHERE mi.waste_manifest_id = $1::uuid AND mi.clinical_waste_log_id = l.id`, id); err != nil {
		return fmt.Errorf("perbarui status timbulan termusnahkan: %w", err)
	}
	return nil
}

func (r *Repository) CancelManifest(ctx context.Context, exec DBTX, id string) error {
	tag, err := exec.Exec(ctx, `UPDATE waste.waste_manifests SET status = 'CANCELLED', updated_at = NOW()
		WHERE id = $1::uuid AND status = 'DRAFT'`, id)
	if err != nil {
		return fmt.Errorf("batalkan manifest B3: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: hanya manifest draf yang dapat dibatalkan", ErrInvalidState)
	}
	if _, err := exec.Exec(ctx, `UPDATE waste.clinical_waste_logs l SET status = 'STORED_IN_TPS', updated_at = NOW()
		FROM waste.waste_manifest_items mi
		WHERE mi.waste_manifest_id = $1::uuid AND mi.clinical_waste_log_id = l.id`, id); err != nil {
		return fmt.Errorf("kembalikan status timbulan ke TPS: %w", err)
	}
	if _, err := exec.Exec(ctx, `DELETE FROM waste.waste_manifest_items WHERE waste_manifest_id = $1::uuid`, id); err != nil {
		return fmt.Errorf("lepas rincian manifest: %w", err)
	}
	return nil
}

func parseAnyTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02T15:04", raw); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02", raw)
}
