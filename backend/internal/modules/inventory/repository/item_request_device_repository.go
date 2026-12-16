package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// deviceSpecFields carries the SQL expressions that describe the perangkat
// specification requested by one item request line. SQL-embedded call sites use
// the inventory.item_request_items columns; parameterised call sites bind a
// loaded TriageLineRow through placeholders so the very same predicate drives
// the Real ATP counter, the allocator and the triage unit picker.
type deviceSpecFields struct {
	referenceID string
	deviceType  string
	deviceName  string
	deviceBrand string
	deviceModel string
}

// iriDeviceSpecFields reads the specification straight from the request line.
var iriDeviceSpecFields = deviceSpecFields{
	referenceID: "iri.reference_device_id",
	deviceType:  "iri.device_type",
	deviceName:  "iri.device_name",
	deviceBrand: "iri.device_brand",
	deviceModel: "iri.device_model",
}

// deviceSpecParams binds a loaded request line to the $1..$6 placeholders used
// by AllocateTransferDevicesForLine and ListTriageDeviceUnits.
func deviceSpecParams() deviceSpecFields {
	return deviceSpecFields{
		referenceID: "$2::int",
		deviceType:  "$3::varchar",
		deviceName:  "$4::varchar",
		deviceBrand: "$5::varchar",
		deviceModel: "$6::varchar",
	}
}

// deviceSpecMatchSQL builds the strict specification predicate for a spare
// perangkat unit:
//
//   - outlet = source warehouse, active, AVAILABLE and not installed in a room;
//   - when the request line carries a reference unit, the candidate must repeat
//     that unit's device_type, device_name, brand and model;
//   - otherwise the candidate must repeat the specification typed on the line;
//     a missing field never matches, so the Real ATP count is zero.
//
// Normalisation mirrors the business rule: names are compared case-insensitively
// after trimming and absent brand/model values compare equal to an empty string.
func deviceSpecMatchSQL(spec deviceSpecFields, deviceAlias, sourceOutletExpr string) string {
	return deviceAlias + `.outlet_id = ` + sourceOutletExpr + `
			  AND ` + deviceAlias + `.is_active = TRUE
			  AND ` + deviceAlias + `.operational_status = 'AVAILABLE'
			  AND ` + deviceAlias + `.room_id IS NULL
			  AND (
				CASE
				  WHEN ` + spec.referenceID + ` IS NOT NULL THEN EXISTS (
					SELECT 1 FROM master.devices rd
					WHERE rd.id = ` + spec.referenceID + `
					  AND rd.device_type = ` + deviceAlias + `.device_type
					  AND LOWER(TRIM(rd.device_name)) = LOWER(TRIM(` + deviceAlias + `.device_name))
					  AND COALESCE(LOWER(TRIM(rd.brand)), '') = COALESCE(LOWER(TRIM(` + deviceAlias + `.brand)), '')
					  AND COALESCE(LOWER(TRIM(rd.model_name)), '') = COALESCE(LOWER(TRIM(` + deviceAlias + `.model_name)), ''))
				  ELSE ` + deviceAlias + `.device_type = ` + spec.deviceType + `
					  AND LOWER(TRIM(` + deviceAlias + `.device_name)) = LOWER(TRIM(` + spec.deviceName + `))
					  AND COALESCE(LOWER(TRIM(` + deviceAlias + `.brand)), '') = COALESCE(LOWER(TRIM(` + spec.deviceBrand + `)), '')
					  AND COALESCE(LOWER(TRIM(` + deviceAlias + `.model_name)), '') = COALESCE(LOWER(TRIM(` + spec.deviceModel + `)), '')
				END
			  )`
}

// deviceLockExclusionSQL keeps units that are already reserved by an open
// transfer document out of the picker and out of an explicit allocation.
func deviceLockExclusionSQL(deviceAlias string) string {
	return `NOT EXISTS (
		SELECT 1 FROM inventory.stock_transfer_items sti
		JOIN inventory.stock_transfers st ON st.id = sti.stock_transfer_id
		WHERE sti.device_id = ` + deviceAlias + `.id
		  AND st.status IN ('REQUESTED', 'APPROVED', 'IN_TRANSIT', 'PARTIALLY_RECEIVED'))`
}

// triageLineFromItem adapts a request item into the triage line shape the
// device allocator consumes, so both item request entry points share one
// allocation routine.
func triageLineFromItem(item domain.ItemRequestItemRow) TriageLineRow {
	return TriageLineRow{
		ID:                item.ID,
		ItemRequestID:     item.ItemRequestID,
		ItemType:          item.ItemType,
		DeviceType:        item.DeviceType,
		DeviceName:        item.DeviceName,
		DeviceBrand:       item.DeviceBrand,
		DeviceModel:       item.DeviceModel,
		ReferenceDeviceID: item.ReferenceDeviceID,
		UnitID:            item.UnitID,
		QuantityRequested: item.QuantityRequested,
		QuantityRemaining: item.RemainingQuantity,
	}
}

// AllocateTransferDevicesForLine locks concrete perangkat units for one item
// request line inside the caller's transaction: one stock transfer item per
// physical unit plus the IN_TRANSIT flip on master.devices.
//
// explicitDeviceIDs is the list picked by the Head Office officer. When it is
// empty the allocator picks spec-matching spare units itself, preferring the
// line's reference unit first, and fails with ErrInsufficientDeviceUnits when
// the source warehouse cannot cover the requested quantity.
func (r *Repository) AllocateTransferDevicesForLine(ctx context.Context, exec DBTX, transferID string,
	line TriageLineRow, quantity decimal.Decimal, explicitDeviceIDs []int) ([]string, error) {
	if exec == nil {
		exec = r.db
	}
	if !quantity.Equal(quantity.Truncate(0)) || quantity.IntPart() < 1 {
		return nil, fmt.Errorf("kuantitas perangkat harus bilangan bulat minimal 1")
	}
	needed := int(quantity.IntPart())
	var sourceOutletID int
	if err := exec.QueryRow(ctx, `SELECT source_outlet_id FROM inventory.stock_transfers WHERE id = $1::uuid`, transferID).
		Scan(&sourceOutletID); err != nil {
		return nil, fmt.Errorf("ambil cabang asal transfer: %w", err)
	}

	deviceIDs := make([]int, 0, needed)
	if len(explicitDeviceIDs) > 0 {
		seen := make(map[int]bool, len(explicitDeviceIDs))
		distinct := make([]int, 0, len(explicitDeviceIDs))
		for _, deviceID := range explicitDeviceIDs {
			if seen[deviceID] {
				continue
			}
			seen[deviceID] = true
			distinct = append(distinct, deviceID)
		}
		if len(distinct) != needed {
			return nil, ErrInsufficientDeviceUnits
		}
		rows, err := exec.Query(ctx, `SELECT dv.id FROM master.devices dv
			WHERE dv.id = ANY($1::int[])
			  AND dv.outlet_id = $2::int
			  AND dv.is_active = TRUE
			  AND dv.operational_status = 'AVAILABLE'
			  AND `+deviceLockExclusionSQL("dv")+`
			ORDER BY dv.id`, distinct, sourceOutletID)
		if err != nil {
			return nil, fmt.Errorf("periksa unit perangkat terpilih: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			deviceIDs = append(deviceIDs, id)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(deviceIDs) != needed {
			return nil, ErrInvalidDeviceUnit
		}
	} else {
		specMatch := deviceSpecMatchSQL(deviceSpecParams(), "dv", "$1::int")
		rows, err := exec.Query(ctx, `SELECT dv.id FROM master.devices dv
			WHERE `+specMatch+`
			ORDER BY CASE WHEN dv.id = $7::int THEN 0 ELSE 1 END, dv.id
			LIMIT $8`, sourceOutletID, line.ReferenceDeviceID, line.DeviceType,
			line.DeviceName, line.DeviceBrand, line.DeviceModel, line.ReferenceDeviceID, needed)
		if err != nil {
			return nil, fmt.Errorf("cari perangkat sesuai spesifikasi: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			deviceIDs = append(deviceIDs, id)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(deviceIDs) < needed {
			return nil, ErrInsufficientDeviceUnits
		}
	}

	created := make([]string, 0, len(deviceIDs))
	for _, deviceID := range deviceIDs {
		var id string
		if err := exec.QueryRow(ctx, `INSERT INTO inventory.stock_transfer_items
			(stock_transfer_id, item_type, device_id, quantity_requested)
			VALUES ($1::uuid, 'DEVICE', $2, 1) RETURNING id::text`, transferID, deviceID).Scan(&id); err != nil {
			return nil, fmt.Errorf("simpan item transfer perangkat: %w", err)
		}
		if _, err := exec.Exec(ctx, `UPDATE master.devices SET operational_status = 'IN_TRANSIT', updated_at = NOW() WHERE id = $1`, deviceID); err != nil {
			return nil, fmt.Errorf("tandai perangkat dalam transit: %w", err)
		}
		created = append(created, id)
	}
	return created, nil
}

// ListTriageDeviceUnits returns every spare unit of the source warehouse that
// satisfies the line's specification, ordered by device code so the triage
// picker always renders the same sequence as the frontend expects.
func (r *Repository) ListTriageDeviceUnits(ctx context.Context, exec DBTX, line TriageLineRow, sourceOutletID int, search string) ([]domain.TriageDeviceUnit, error) {
	if exec == nil {
		exec = r.db
	}
	specMatch := deviceSpecMatchSQL(deviceSpecParams(), "dv", "$1::int")
	args := []any{sourceOutletID, line.ReferenceDeviceID, line.DeviceType,
		line.DeviceName, line.DeviceBrand, line.DeviceModel}
	searchCond := ""
	if trimmed := strings.TrimSpace(search); trimmed != "" {
		args = append(args, "%"+trimmed+"%")
		pattern := fmt.Sprintf("$%d", len(args))
		searchCond = fmt.Sprintf(` AND (dv.device_code ILIKE %[1]s OR dv.device_name ILIKE %[1]s OR dv.brand ILIKE %[1]s OR dv.model_name ILIKE %[1]s OR dv.serial_number ILIKE %[1]s)`, pattern)
	}
	rows, err := exec.Query(ctx, `SELECT dv.id, dv.device_code, dv.device_name, dv.device_type,
		dv.brand, dv.model_name, dv.serial_number, dv.operational_status
		FROM master.devices dv
		WHERE `+specMatch+`
		  AND `+deviceLockExclusionSQL("dv")+searchCond+`
		ORDER BY dv.device_code`, args...)
	if err != nil {
		return nil, fmt.Errorf("daftar unit perangkat: %w", err)
	}
	defer rows.Close()
	units := make([]domain.TriageDeviceUnit, 0)
	for rows.Next() {
		var unit domain.TriageDeviceUnit
		if err := rows.Scan(&unit.ID, &unit.DeviceCode, &unit.DeviceName, &unit.DeviceType,
			&unit.DeviceBrand, &unit.DeviceModel, &unit.SerialNumber, &unit.OperationalStatus); err != nil {
			return nil, err
		}
		units = append(units, unit)
	}
	return units, rows.Err()
}

// purchaseRequestItemSpec is the normalised shape of one
// purchasing.purchase_request_items row.
type purchaseRequestItemSpec struct {
	ItemType          string
	ProductID         *int
	IngredientID      *int
	DeviceType        *string
	DeviceName        *string
	DeviceBrand       *string
	DeviceModel       *string
	ReferenceDeviceID *int
	UnitID            int
}

// normalizePurchaseRequestItem guarantees a DEVICE row satisfies the purchasing
// constraints: no product/ingredient reference, a device_type (default OTHER), a
// mandatory device_name and a resolvable unit. PRODUCT and INGREDIENT rows pass
// through untouched.
func (r *Repository) normalizePurchaseRequestItem(ctx context.Context, exec DBTX, spec purchaseRequestItemSpec) (purchaseRequestItemSpec, error) {
	if !strings.EqualFold(strings.TrimSpace(spec.ItemType), "DEVICE") {
		return spec, nil
	}
	if exec == nil {
		exec = r.db
	}
	spec.ProductID, spec.IngredientID = nil, nil
	deviceType := strings.TrimSpace(derefString(spec.DeviceType))
	if deviceType == "" {
		deviceType = "OTHER"
	}
	spec.DeviceType = &deviceType
	if strings.TrimSpace(derefString(spec.DeviceName)) == "" {
		return spec, fmt.Errorf("%w: nama perangkat wajib diisi pada item perangkat", ErrInvalidState)
	}
	if spec.UnitID <= 0 {
		unitID, err := r.resolveDefaultUnitID(ctx, exec)
		if err != nil {
			return spec, err
		}
		spec.UnitID = unitID
	}
	return spec, nil
}

// resolveDefaultUnitID falls back to the UNIT/PCS catalog entry whenever a
// request line carries no usable unit, keeping the NOT NULL unit_id intact.
func (r *Repository) resolveDefaultUnitID(ctx context.Context, exec DBTX) (int, error) {
	var id int
	err := exec.QueryRow(ctx, `SELECT id FROM master.units WHERE code IN ('UNIT', 'PCS')
		ORDER BY CASE code WHEN 'UNIT' THEN 0 ELSE 1 END, id LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("%w: satuan UNIT/PCS belum terdaftar", ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("cari satuan perangkat: %w", err)
	}
	return id, nil
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
