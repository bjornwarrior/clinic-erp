package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

// -----------------------------------------------------------------------------
// 1. ITEM_REQUEST
// -----------------------------------------------------------------------------

type itemRequestProvider struct{}

func (itemRequestProvider) DocType() string             { return "ITEM_REQUEST" }
func (itemRequestProvider) RequiredPermission() string  { return "inventory:item_request:read" }

func (itemRequestProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, purpose, urgency, notes, status, deptName, requesterID, requesterName, neededByRaw, validatedID, approvedID string
	var outletID, companyID int
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT ir.item_request_number, ir.requesting_outlet_id, o.company_id,
		COALESCE(d.name,''), COALESCE(ir.requested_by_user_id::text,''), COALESCE(u.full_name,''),
		COALESCE(ir.purpose,''), COALESCE(ir.urgency,''), COALESCE(ir.needed_by_date::text,''),
		COALESCE(ir.notes,''), ir.status, ir.created_at,
		COALESCE(ir.validated_by_manager_user_id::text,''), COALESCE(ir.approved_by_head_office_user_id::text,'')
		FROM inventory.item_requests ir
		JOIN master.outlets o ON o.id = ir.requesting_outlet_id
		LEFT JOIN master.departments d ON d.id = ir.requesting_department_id
		LEFT JOIN iam.users u ON u.id = ir.requested_by_user_id
		WHERE ir.id::text = $1`, sourceRef).Scan(&number, &outletID, &companyID,
		&deptName, &requesterID, &requesterName, &purpose, &urgency, &neededByRaw,
		&notes, &status, &createdAt, &validatedID, &approvedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil item request: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT iri.item_type,
		COALESCE(p.sku, i.code, '-'), COALESCE(p.name, i.name, NULLIF(iri.device_name,''), '-'),
		COALESCE(iri.quantity_requested,0)::text, COALESCE(iri.quantity_transferred,0)::text,
		COALESCE(iri.quantity_purchased,0)::text, COALESCE(iri.quantity_delivered,0)::text,
		COALESCE(un.symbol, un.code, '-'), COALESCE(iri.notes,'')
		FROM inventory.item_request_items iri
		LEFT JOIN master.products p ON p.id = iri.product_id
		LEFT JOIN master.ingredients i ON i.id = iri.ingredient_id
		LEFT JOIN master.units un ON un.id = iri.unit_id
		WHERE iri.item_request_id = $1::uuid
		ORDER BY iri.created_at, iri.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item item request: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var itemType, code, name, qReq, qTrf, qPur, qDel, unit, itemNotes string
		if err := rows.Scan(&itemType, &code, &name, &qReq, &qTrf, &qPur, &qDel, &unit, &itemNotes); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name,
			"quantity_requested": formatQtyStr(qReq), "quantity_transferred": formatQtyStr(qTrf),
			"quantity_purchased": formatQtyStr(qPur), "quantity_delivered": formatQtyStr(qDel),
			"unit": unit, "notes": itemNotes,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	approverName := fetchUserName(ctx, q, validatedID)
	if approverName == "" {
		approverName = fetchUserName(ctx, q, approvedID)
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Pemohon", requesterName), lv("Departemen", deptName),
			lv("Tujuan", statusLabel(purpose)), lv("Urgensi", statusLabel(urgency)),
			lv("Dibutuhkan Tanggal", formatDateString(neededByRaw)), lv("Status", statusLabel(status)),
			lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"),
			col("quantity_requested", "Diminta", "right"), col("quantity_transferred", "Ditransfer", "right"),
			col("quantity_purchased", "Dibeli", "right"), col("quantity_delivered", "Diterima", "right"),
			col("unit", "Satuan"), col("notes", "Catatan"),
		),
		Rows:    tableRows,
		Notes:   notes,
		Signatories: map[string]string{
			"pemohon": requesterName, "kepala_cabang": approverName, "gudang": "",
		},
		Placeholders: map[string]string{
			"requester_name": requesterName, "department_name": deptName,
			"purpose": statusLabel(purpose), "urgency": statusLabel(urgency),
			"needed_by_date": formatDateString(neededByRaw), "total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 2. STOCK_TRANSFER
// -----------------------------------------------------------------------------

type stockTransferProvider struct{}

func (stockTransferProvider) DocType() string            { return "STOCK_TRANSFER" }
func (stockTransferProvider) RequiredPermission() string { return "inventory:transfer:read" }

func (stockTransferProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, notes, requestedID, approvedID, shipmentNumber, trackingNumber, courierName, driverName string
	var sourceID, targetID, companyID int
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT st.transfer_number, st.source_outlet_id, st.target_outlet_id, so.company_id,
		st.status, COALESCE(st.notes,''), st.created_at,
		COALESCE(st.requested_by_user_id::text,''), COALESCE(st.approved_by_user_id::text,''),
		COALESCE(sh.shipment_number,''), COALESCE(sh.tracking_number,''),
		COALESCE(cr.name, sh.driver_name, ''), COALESCE(sh.driver_name,'')
		FROM inventory.stock_transfers st
		JOIN master.outlets so ON so.id = st.source_outlet_id
		LEFT JOIN delivery.shipments sh ON sh.id = st.shipment_id
		LEFT JOIN master.couriers cr ON cr.id = sh.courier_id
		WHERE st.id::text = $1`, sourceRef).Scan(&number, &sourceID, &targetID, &companyID,
		&status, &notes, &createdAt, &requestedID, &approvedID,
		&shipmentNumber, &trackingNumber, &courierName, &driverName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil stock transfer: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	sourceOutlet, err := fetchOutlet(ctx, q, sourceID)
	if err != nil {
		return nil, err
	}
	targetOutlet, err := fetchOutlet(ctx, q, targetID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(sti.device_name,''), '-'),
		COALESCE(b.batch_number, '-'),
		COALESCE(sti.quantity_requested,0)::text, COALESCE(sti.quantity_sent,0)::text,
		COALESCE(sti.quantity_received,0)::text, COALESCE(sti.quantity_damaged,0)::text,
		COALESCE(un.symbol, un.code, '-')
		FROM inventory.stock_transfer_items sti
		LEFT JOIN master.products p ON p.id = sti.product_id
		LEFT JOIN master.ingredients i ON i.id = sti.ingredient_id
		LEFT JOIN master.units un ON un.id = COALESCE(p.unit_id, i.unit_id)
		LEFT JOIN inventory.item_batches b ON b.id = sti.batch_id
		WHERE sti.stock_transfer_id = $1::uuid
		ORDER BY sti.created_at, sti.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item transfer: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, batch, qReq, qSent, qRecv, qDmg, unit string
		if err := rows.Scan(&code, &name, &batch, &qReq, &qSent, &qRecv, &qDmg, &unit); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name, "batch_number": batch,
			"quantity_requested": formatQtyStr(qReq), "quantity_sent": formatQtyStr(qSent),
			"quantity_received": formatQtyStr(qRecv), "quantity_damaged": formatQtyStr(qDmg),
			"unit": unit,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	courier := courierName
	if courier == "" {
		courier = driverName
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       sourceID,
		Company:        company,
		Outlet:         sourceOutlet,
		Counterparty:   &targetOutlet,
		MetaFields: []domain.LabelValue{
			lv("Cabang Asal", sourceOutlet.Name), lv("Cabang Tujuan", targetOutlet.Name),
			lv("Kurir", courier), lv("No Resi", trackingNumber),
			lv("No Pengiriman", shipmentNumber), lv("Status", statusLabel(status)),
			lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"), col("batch_number", "Batch"),
			col("quantity_requested", "Diminta", "right"), col("quantity_sent", "Dikirim", "right"),
			col("quantity_received", "Diterima", "right"), col("quantity_damaged", "Rusak", "right"),
			col("unit", "Satuan"),
		),
		Rows:  tableRows,
		Notes: notes,
		Signatories: map[string]string{
			"gudang_asal": fetchUserName(ctx, q, requestedID), "kurir": courier, "penerima_tujuan": "",
		},
		Placeholders: map[string]string{
			"source_outlet_name": sourceOutlet.Name, "target_outlet_name": targetOutlet.Name,
			"courier_name": courier, "tracking_number": trackingNumber,
			"total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 3. PURCHASE_REQUEST
// -----------------------------------------------------------------------------

type purchaseRequestProvider struct{}

func (purchaseRequestProvider) DocType() string            { return "PURCHASE_REQUEST" }
func (purchaseRequestProvider) RequiredPermission() string { return "purchasing:request:read" }

func (purchaseRequestProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, notes, purpose, urgency, priority, expectedRaw, deptName, requesterName, l1ID, l2ID string
	var outletID, companyID int
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT pr.purchase_request_number, pr.destination_outlet_id, pr.buyer_company_id,
		pr.status, COALESCE(pr.notes,''), COALESCE(pr.purpose,''), COALESCE(pr.urgency,''),
		COALESCE(pr.priority,''), COALESCE(pr.expected_delivery_date::text,''),
		COALESCE(d.name,''), COALESCE(u.full_name,''), pr.created_at,
		COALESCE(pr.approval_level_1_by_user_id::text,''), COALESCE(pr.approval_level_2_by_user_id::text,'')
		FROM purchasing.purchase_requests pr
		LEFT JOIN master.departments d ON d.id = pr.requesting_department_id
		LEFT JOIN iam.users u ON u.id = pr.requested_by_user_id
		WHERE pr.id::text = $1`, sourceRef).Scan(&number, &outletID, &companyID,
		&status, &notes, &purpose, &urgency, &priority, &expectedRaw,
		&deptName, &requesterName, &createdAt, &l1ID, &l2ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil purchase request: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(pri.device_name,''), '-'),
		COALESCE(pri.quantity_requested,0)::text, COALESCE(pri.quantity_ordered,0)::text,
		COALESCE(un.symbol, un.code, '-'), COALESCE(pri.notes,'')
		FROM purchasing.purchase_request_items pri
		LEFT JOIN master.products p ON p.id = pri.product_id
		LEFT JOIN master.ingredients i ON i.id = pri.ingredient_id
		LEFT JOIN master.units un ON un.id = pri.unit_id
		WHERE pri.purchase_request_id = $1::uuid
		ORDER BY pri.created_at, pri.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item purchase request: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, qReq, qOrd, unit, itemNotes string
		if err := rows.Scan(&code, &name, &qReq, &qOrd, &unit, &itemNotes); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name,
			"quantity_requested": formatQtyStr(qReq), "quantity_ordered": formatQtyStr(qOrd),
			"unit": unit, "notes": itemNotes,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	approver := fetchUserName(ctx, q, l2ID)
	if approver == "" {
		approver = fetchUserName(ctx, q, l1ID)
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields: []domain.LabelValue{
			lv("Pengaju", requesterName), lv("Departemen", deptName),
			lv("Tujuan", statusLabel(purpose)), lv("Urgensi", statusLabel(urgency)),
			lv("Prioritas", statusLabel(priority)),
			lv("Perkiraan Pengiriman", formatDateString(expectedRaw)),
			lv("Status", statusLabel(status)), lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"),
			col("quantity_requested", "Diminta", "right"), col("quantity_ordered", "Dipesan", "right"),
			col("unit", "Satuan"), col("notes", "Catatan"),
		),
		Rows:  tableRows,
		Notes: notes,
		Signatories: map[string]string{
			"pengaju": requesterName, "penyetuju": approver,
		},
		Placeholders: map[string]string{
			"requester_name": requesterName, "department_name": deptName,
			"purpose": statusLabel(purpose), "urgency": statusLabel(urgency),
			"expected_delivery_date": formatDateString(expectedRaw),
			"total_items":            strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 4. PURCHASE_ORDER
// -----------------------------------------------------------------------------

type purchaseOrderProvider struct{}

func (purchaseOrderProvider) DocType() string            { return "PURCHASE_ORDER" }
func (purchaseOrderProvider) RequiredPermission() string { return "purchasing:order:read" }

func (purchaseOrderProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, notes, paymentTerms, expectedRaw, currency, prNumber, creatorID, approverID string
	var vendorID, companyID, outletID int
	var subtotal, discount, tax, total, orderDiscount string
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT po.purchase_order_number, po.vendor_id, po.buyer_company_id, po.destination_outlet_id,
		po.status, COALESCE(po.notes,''), COALESCE(po.payment_terms,''),
		COALESCE(po.expected_delivery_date::text,''), COALESCE(po.currency_code,'IDR'),
		po.subtotal_amount::text, COALESCE(po.discount_amount,0)::text, COALESCE(po.tax_amount,0)::text,
		po.total_amount::text, COALESCE(po.order_discount_amount,0)::text,
		COALESCE(pr.purchase_request_number,''), COALESCE(po.created_by_user_id::text,''),
		COALESCE(po.approved_by_user_id::text,''), po.created_at
		FROM purchasing.purchase_orders po
		LEFT JOIN purchasing.purchase_requests pr ON pr.id = po.purchase_request_id
		WHERE po.id::text = $1`, sourceRef).Scan(&number, &vendorID, &companyID, &outletID,
		&status, &notes, &paymentTerms, &expectedRaw, &currency,
		&subtotal, &discount, &tax, &total, &orderDiscount, &prNumber, &creatorID, &approverID, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil purchase order: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	vendor, err := fetchVendor(ctx, q, vendorID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(poi.device_name,''), '-'),
		COALESCE(poi.quantity_ordered,0)::text, COALESCE(un.symbol, un.code, '-'),
		COALESCE(poi.unit_price,0)::text, COALESCE(poi.discount_amount,0)::text,
		COALESCE(poi.tax_amount,0)::text, COALESCE(poi.subtotal_amount,0)::text
		FROM purchasing.purchase_order_items poi
		LEFT JOIN master.products p ON p.id = poi.product_id
		LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
		LEFT JOIN master.units un ON un.id = poi.unit_id
		WHERE poi.purchase_order_id = $1::uuid
		ORDER BY poi.created_at, poi.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item purchase order: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, qty, unit, price, disc, taxAmt, sub string
		if err := rows.Scan(&code, &name, &qty, &unit, &price, &disc, &taxAmt, &sub); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name,
			"quantity_ordered": formatQtyStr(qty), "unit": unit,
			"unit_price": formatIDR(dec(price)), "discount_amount": formatIDR(dec(disc)),
			"tax_amount": formatIDR(dec(taxAmt)), "subtotal_amount": formatIDR(dec(sub)),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	creator := fetchUserName(ctx, q, creatorID)
	approver := fetchUserName(ctx, q, approverID)
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   &vendor,
		MetaFields: []domain.LabelValue{
			lv("Vendor", vendor.Name), lv("No PR", prNumber),
			lv("Estimasi Kirim", formatDateString(expectedRaw)),
			lv("Termin Pembayaran", paymentTerms), lv("Mata Uang", currency),
			lv("Status", statusLabel(status)), lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"),
			col("quantity_ordered", "Qty", "right"), col("unit", "Satuan"),
			col("unit_price", "Harga Satuan", "right"), col("discount_amount", "Diskon", "right"),
			col("tax_amount", "Pajak", "right"), col("subtotal_amount", "Subtotal", "right"),
		),
		Rows: tableRows,
		Totals: []domain.LabelValue{
			lv("Subtotal", formatIDR(dec(subtotal))),
			lv("Diskon", formatIDR(dec(discount).Add(dec(orderDiscount)))),
			lv("Pajak", formatIDR(dec(tax))),
			lv("Total", formatIDR(dec(total))),
		},
		Notes: notes,
		Signatories: map[string]string{
			"purchasing": creator, "manajer": approver, "konfirmasi_vendor": "",
		},
		Placeholders: map[string]string{
			"vendor_name": vendor.Name, "vendor_address": vendor.Address,
			"vendor_phone": vendor.Phone, "vendor_email": vendor.Email,
			"purchase_request_number": prNumber, "payment_terms": paymentTerms,
			"expected_delivery_date": formatDateString(expectedRaw),
			"subtotal_amount": formatIDR(dec(subtotal)),
			"discount_amount": formatIDR(dec(discount).Add(dec(orderDiscount))),
			"tax_amount": formatIDR(dec(tax)), "total_amount": formatIDR(dec(total)),
			"total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 5. GOODS_RECEIPT
// -----------------------------------------------------------------------------

type goodsReceiptProvider struct{}

func (goodsReceiptProvider) DocType() string            { return "GOODS_RECEIPT" }
func (goodsReceiptProvider) RequiredPermission() string { return "purchasing:receipt:read" }

func (goodsReceiptProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, notes, poNumber, vendorName, courierName, trackingNumber, receivedByID, receivedByName, receivedAtRaw, shippingCost string
	var vendorID, companyID, outletID int
	var receivedAt *time.Time
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT gr.goods_receipt_number, gr.receiver_company_id, gr.destination_outlet_id,
		gr.status, COALESCE(gr.notes,''), COALESCE(po.purchase_order_number,''), COALESCE(po.vendor_id,0),
		COALESCE(cr.name, gr.shipping_carrier_name, ''), COALESCE(gr.tracking_number,''),
		COALESCE(gr.received_by_user_id::text,''), COALESCE(u.full_name,''),
		gr.received_at, COALESCE(gr.shipping_cost,0)::text, gr.created_at
		FROM purchasing.goods_receipts gr
		LEFT JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
		LEFT JOIN master.couriers cr ON cr.id = gr.courier_id
		LEFT JOIN iam.users u ON u.id = gr.received_by_user_id
		WHERE gr.id::text = $1`, sourceRef).Scan(&number, &companyID, &outletID,
		&status, &notes, &poNumber, &vendorID, &courierName, &trackingNumber,
		&receivedByID, &receivedByName, &receivedAt, &shippingCost, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil goods receipt: %w", err)
	}
	receivedAtRaw = formatDateShortPtr(receivedAt)
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	var counterparty *domain.PartyBlock
	if vendorID > 0 {
		v, err := fetchVendor(ctx, q, vendorID)
		if err != nil {
			return nil, err
		}
		vendorName = v.Name
		counterparty = &v
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(gri.device_name,''), '-'),
		COALESCE(gri.batch_number,'-'), COALESCE(gri.expiry_date::text,''),
		COALESCE(gri.quantity_ordered,0)::text, COALESCE(gri.quantity_received,0)::text,
		COALESCE(gri.quantity_accepted,0)::text, COALESCE(gri.quantity_rejected,0)::text,
		COALESCE(un.symbol, un.code, '-'), COALESCE(gri.rejection_reason,'')
		FROM purchasing.goods_receipt_items gri
		LEFT JOIN master.products p ON p.id = gri.product_id
		LEFT JOIN master.ingredients i ON i.id = gri.ingredient_id
		LEFT JOIN master.units un ON un.id = gri.unit_id
		WHERE gri.goods_receipt_id = $1::uuid
		ORDER BY gri.created_at, gri.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item goods receipt: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, batch, expiry, qOrd, qRecv, qAcc, qRej, unit, rejReason string
		if err := rows.Scan(&code, &name, &batch, &expiry, &qOrd, &qRecv, &qAcc, &qRej, &unit, &rejReason); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name, "batch_number": batch,
			"expiry_date": formatDateString(expiry),
			"quantity_ordered": formatQtyStr(qOrd), "quantity_received": formatQtyStr(qRecv),
			"quantity_accepted": formatQtyStr(qAcc), "quantity_rejected": formatQtyStr(qRej),
			"unit": unit, "rejection_reason": rejReason,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   counterparty,
		MetaFields: []domain.LabelValue{
			lv("Nomor PO", poNumber), lv("Vendor", vendorName),
			lv("Kurir", courierName), lv("No Resi", trackingNumber),
			lv("Diterima Oleh", receivedByName), lv("Waktu Terima", receivedAtRaw),
			lv("Ongkos Kirim", formatIDR(dec(shippingCost))), lv("Status", statusLabel(status)),
			lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"), col("batch_number", "Batch"),
			col("expiry_date", "Kedaluwarsa"),
			col("quantity_ordered", "Dipesan", "right"), col("quantity_received", "Diterima", "right"),
			col("quantity_accepted", "Diterima Baik", "right"), col("quantity_rejected", "Ditolak", "right"),
			col("unit", "Satuan"), col("rejection_reason", "Alasan Tolak"),
		),
		Rows:  tableRows,
		Notes: notes,
		Signatories: map[string]string{
			"kurir_vendor": courierName, "petugas_qc": receivedByName, "kepala_gudang": "",
		},
		Placeholders: map[string]string{
			"vendor_name": vendorName, "purchase_order_number": poNumber,
			"courier_name": courierName, "tracking_number": trackingNumber,
			"received_by_name": receivedByName, "received_at": receivedAtRaw,
			"shipping_cost": formatIDR(dec(shippingCost)), "total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 10. DELIVERY_SHIPMENT
// -----------------------------------------------------------------------------

type deliveryShipmentProvider struct{}

func (deliveryShipmentProvider) DocType() string            { return "DELIVERY_SHIPMENT" }
func (deliveryShipmentProvider) RequiredPermission() string { return "delivery:shipment:read" }

func (deliveryShipmentProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, notes, trackingNumber, courierName, driverName, driverPhone, plate, vehicleType string
	var companyID, sourceID, targetID, courierID int
	var originAddr, originCity, destAddr, destCity, extName, extAddr, extPhone string
	var shippedAt, deliveredAt *time.Time
	var createdAt time.Time
	var totalWeight, totalVolume string
	var totalPackages int
	err := q.QueryRow(ctx, `SELECT sh.shipment_number, sh.company_id, COALESCE(sh.source_outlet_id,0), COALESCE(sh.target_outlet_id,0),
		sh.status, COALESCE(sh.notes,''), COALESCE(sh.tracking_number,''), COALESCE(sh.courier_id,0),
		COALESCE(cr.name,''), COALESCE(sh.driver_name, cr.driver_name, ''), COALESCE(sh.driver_phone, cr.driver_phone, ''),
		COALESCE(sh.vehicle_plate_number, cr.vehicle_plate_number, ''), COALESCE(sh.vehicle_type, cr.vehicle_type, ''),
		COALESCE(sh.origin_address,''), COALESCE(sh.origin_city,''), COALESCE(sh.destination_address,''),
		COALESCE(sh.destination_city,''), COALESCE(sh.external_party_name,''), COALESCE(sh.external_party_address,''),
		COALESCE(sh.external_party_phone,''), sh.shipped_at, sh.delivered_at,
		COALESCE(sh.total_weight_gram,0)::text, COALESCE(sh.total_volume_cubic_centimeter,0)::text,
		COALESCE(sh.total_packages,0), sh.created_at
		FROM delivery.shipments sh
		LEFT JOIN master.couriers cr ON cr.id = sh.courier_id
		WHERE sh.id::text = $1`, sourceRef).Scan(&number, &companyID, &sourceID, &targetID,
		&status, &notes, &trackingNumber, &courierID, &courierName, &driverName, &driverPhone, &plate, &vehicleType,
		&originAddr, &originCity, &destAddr, &destCity, &extName, &extAddr, &extPhone,
		&shippedAt, &deliveredAt, &totalWeight, &totalVolume, &totalPackages, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil delivery shipment: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outletID := sourceID
	if outletID == 0 {
		outletID = targetID
	}
	outlet := domain.PartyBlock{Name: company.Name, Address: originAddr}
	if outletID > 0 {
		if o, err := fetchOutlet(ctx, q, outletID); err == nil {
			outlet = o
		}
	}
	var counterparty *domain.PartyBlock
	if targetID > 0 {
		if o, err := fetchOutlet(ctx, q, targetID); err == nil {
			if destAddr != "" {
				o.Address = destAddr
			}
			counterparty = &o
		}
	}
	if counterparty == nil && (extName != "" || destAddr != "") {
		counterparty = &domain.PartyBlock{Name: extName, Address: destAddr, Phone: extPhone}
	}
	if destAddr == "" && counterparty != nil {
		destAddr = counterparty.Address
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(si.device_name,''), '-'),
		COALESCE(si.quantity_shipped,0)::text, COALESCE(si.quantity_received,0)::text,
		COALESCE(si.quantity_damaged,0)::text, COALESCE(un.symbol, un.code, '-')
		FROM delivery.shipment_items si
		LEFT JOIN master.products p ON p.id = si.product_id
		LEFT JOIN master.ingredients i ON i.id = si.ingredient_id
		LEFT JOIN master.units un ON un.id = si.unit_id
		WHERE si.shipment_id = $1::uuid
		ORDER BY si.created_at, si.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item shipment: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, qShipped, qRecv, qDmg, unit string
		if err := rows.Scan(&code, &name, &qShipped, &qRecv, &qDmg, &unit); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name,
			"quantity_shipped": formatQtyStr(qShipped), "quantity_received": formatQtyStr(qRecv),
			"quantity_damaged": formatQtyStr(qDmg), "unit": unit,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sourceName, targetName := outlet.Name, ""
	if sourceID > 0 {
		if o, err := fetchOutlet(ctx, q, sourceID); err == nil {
			sourceName = o.Name
		}
	}
	if targetID > 0 {
		if o, err := fetchOutlet(ctx, q, targetID); err == nil {
			targetName = o.Name
		}
	}
	if targetName == "" && extName != "" {
		targetName = extName
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   counterparty,
		MetaFields: []domain.LabelValue{
			lv("Kurir", courierName), lv("Pengemudi", driverName),
			lv("Plat Kendaraan", plate), lv("No Resi", trackingNumber),
			lv("Asal", sourceName), lv("Tujuan", targetName),
			lv("Alamat Tujuan", destAddr), lv("Kota Tujuan", destCity),
			lv("Status", statusLabel(status)), lv("Catatan", notes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"),
			col("quantity_shipped", "Dikirim", "right"), col("quantity_received", "Diterima", "right"),
			col("quantity_damaged", "Rusak", "right"), col("unit", "Satuan"),
		),
		Rows:  tableRows,
		Notes: notes,
		Signatories: map[string]string{
			"pengirim": fetchUserName(ctx, q, ""), "kurir": courierName, "penerima": "",
		},
		Placeholders: map[string]string{
			"courier_name": courierName, "driver_name": driverName,
			"vehicle_plate_number": plate, "tracking_number": trackingNumber,
			"source_outlet_name": sourceName, "target_outlet_name": targetName,
			"destination_address": destAddr, "destination_city": destCity,
			"shipped_at": formatDateShortPtr(shippedAt), "delivered_at": formatDateShortPtr(deliveredAt),
			"total_weight_gram": formatQtyStr(totalWeight), "total_packages": strconv.Itoa(totalPackages),
			"total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 11. STOCK_WRITE_OFF
// -----------------------------------------------------------------------------

type stockWriteOffProvider struct{}

func (stockWriteOffProvider) DocType() string            { return "STOCK_WRITE_OFF" }
func (stockWriteOffProvider) RequiredPermission() string { return "waste:write_off:read" }

func (stockWriteOffProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, reason, reasonNotes, evidenceURL, sourceDocNumber, sourceType, settlement string
	var companyID, outletID int
	var totalLoss, totalWeight string
	var requesterID, approverID string
	var approvedAt *time.Time
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT w.write_off_number, w.company_id, w.outlet_id,
		w.write_off_reason, COALESCE(w.reason_notes,''), COALESCE(w.evidence_photo_url,''),
		w.status, COALESCE(w.total_cost_of_goods_sold_loss,0)::text,
		COALESCE(w.total_estimated_weight_kilogram,0)::text,
		COALESCE(w.requested_by_user_id::text,''), COALESCE(w.approved_by_user_id::text,''),
		w.approved_at, COALESCE(w.source_type,''), COALESCE(w.source_document_number,''),
		COALESCE(w.settlement_scheme,''), w.created_at
		FROM waste.stock_write_offs w
		WHERE w.id::text = $1`, sourceRef).Scan(&number, &companyID, &outletID,
		&reason, &reasonNotes, &evidenceURL, &status, &totalLoss, &totalWeight,
		&requesterID, &approverID, &approvedAt, &sourceType, &sourceDocNumber,
		&settlement, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil stock write off: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	requesterName := fetchUserName(ctx, q, requesterID)
	approverName := fetchUserName(ctx, q, approverID)
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, '-'),
		COALESCE(p.name, i.name, NULLIF(dv.device_name,''), '-'),
		COALESCE(b.batch_number, '-'), COALESCE(swi.quantity_written_off,0)::text,
		COALESCE(un.symbol, un.code, '-'), COALESCE(swi.unit_cost_of_goods_sold,0)::text,
		COALESCE(swi.total_cost_of_goods_sold_loss,0)::text,
		COALESCE(swi.estimated_weight_kilogram,0)::text, COALESCE(swi.notes,'')
		FROM waste.stock_write_off_items swi
		LEFT JOIN master.products p ON p.id = swi.product_id
		LEFT JOIN master.ingredients i ON i.id = swi.ingredient_id
		LEFT JOIN master.units un ON un.id = swi.unit_id
		LEFT JOIN inventory.item_batches b ON b.id = swi.batch_id
		LEFT JOIN master.devices dv ON dv.id = swi.device_id
		WHERE swi.stock_write_off_id = $1::uuid
		ORDER BY swi.created_at, swi.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item write off: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, batch, qty, unit, unitCost, totalCost, weight, itemNotes string
		if err := rows.Scan(&code, &name, &batch, &qty, &unit, &unitCost, &totalCost, &weight, &itemNotes); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name, "batch_number": batch,
			"quantity_written_off": formatQtyStr(qty), "unit": unit,
			"unit_cost": formatIDR(dec(unitCost)), "total_cost": formatIDR(dec(totalCost)),
			"estimated_weight_kg": formatQtyStr(weight), "notes": itemNotes,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		PhotoRef:       evidenceURL,
		MetaFields: []domain.LabelValue{
			lv("Alasan", statusLabel(reason)), lv("Uraian Alasan", reasonNotes),
			lv("Pelapor", requesterName), lv("Penyetuju", approverName),
			lv("Tanggal Persetujuan", formatDateShortPtr(approvedAt)),
			lv("Sumber Dokumen", sourceDocNumber), lv("Tipe Sumber", statusLabel(sourceType)),
			lv("Skema Penyelesaian", statusLabel(settlement)), lv("Status", statusLabel(status)),
			lv("Catatan", reasonNotes),
		},
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"), col("batch_number", "Batch"),
			col("quantity_written_off", "Qty Musnah", "right"), col("unit", "Satuan"),
			col("unit_cost", "Nilai Satuan", "right"), col("total_cost", "Total Kerugian", "right"),
			col("estimated_weight_kg", "Berat (kg)", "right"), col("notes", "Catatan"),
		),
		Rows: tableRows,
		Totals: []domain.LabelValue{
			lv("Total Nilai Kerugian", formatIDR(dec(totalLoss))),
			lv("Total Estimasi Berat", formatQtyStr(totalWeight)+" kg"),
		},
		Notes: reasonNotes,
		Signatories: map[string]string{
			"pelapor": requesterName, "saksi": "", "penyetuju": approverName,
		},
		Placeholders: map[string]string{
			"write_off_reason": statusLabel(reason), "reason_notes": reasonNotes,
			"requester_name": requesterName, "approver_name": approverName,
			"approved_at": formatDateShortPtr(approvedAt),
			"total_loss": formatIDR(dec(totalLoss)), "total_weight": formatQtyStr(totalWeight) + " kg",
			"evidence_photo_url": evidenceURL, "total_items": strconv.Itoa(len(tableRows)),
		},
	}
	mergeCommon(data)
	return data, nil
}

func mergeCommon(data *domain.NormalizedDocumentData) {
	if data.Placeholders == nil {
		data.Placeholders = map[string]string{}
	}
	counterparty := ""
	if data.Counterparty != nil {
		counterparty = data.Counterparty.Name
	}
	for k, v := range commonPlaceholders(data, counterparty) {
		if _, exists := data.Placeholders[k]; !exists {
			data.Placeholders[k] = v
		}
	}
	if data.Signatories == nil {
		data.Signatories = map[string]string{}
	}
}

var _ = strings.TrimSpace
