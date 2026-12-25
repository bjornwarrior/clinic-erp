package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/shared/dbtx"
)

const vendorBillOutletExpr = `COALESCE(po.destination_outlet_id,
	(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
	 FROM purchasing.vendor_bill_shipments vbs
	 JOIN delivery.shipments s ON s.id = vbs.shipment_id
	 WHERE vbs.vendor_bill_id = vb.id AND vbs.is_active = TRUE
	 ORDER BY vbs.created_at LIMIT 1),
	(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
	 FROM purchasing.vendor_bill_shipments vbs
	 JOIN delivery.shipments s ON s.id = vbs.shipment_id
	 WHERE vbs.vendor_bill_id = vb.id
	 ORDER BY vbs.created_at DESC LIMIT 1), 1)`

// -----------------------------------------------------------------------------
// 6 & 7. VENDOR_BILL_GOODS / VENDOR_BILL_FREIGHT
// -----------------------------------------------------------------------------

type vendorBillGoodsProvider struct{}

func (vendorBillGoodsProvider) DocType() string            { return "VENDOR_BILL_GOODS" }
func (vendorBillGoodsProvider) RequiredPermission() string { return "purchasing:bill:read" }

func (vendorBillGoodsProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	return fetchVendorBill(ctx, q, sourceRef, false)
}

type vendorBillFreightProvider struct{}

func (vendorBillFreightProvider) DocType() string            { return "VENDOR_BILL_FREIGHT" }
func (vendorBillFreightProvider) RequiredPermission() string { return "purchasing:bill:read" }

func (vendorBillFreightProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	return fetchVendorBill(ctx, q, sourceRef, true)
}

func fetchVendorBill(ctx context.Context, q dbtx.DBTX, sourceRef string, freight bool) (*domain.NormalizedDocumentData, error) {
	var number, invoiceNumber, poNumber, status, paymentStatus, billDateRaw, dueDateRaw string
	var vendorID, companyID, outletID int
	var subtotal, tax, shippingFee, total, credited, paid, remaining string
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT vb.vendor_bill_number, COALESCE(vb.vendor_invoice_number,''),
		COALESCE(po.purchase_order_number,''), COALESCE(vb.bill_type,'GOODS'),
		vb.vendor_id, vb.buyer_company_id, `+vendorBillOutletExpr+`,
		vb.bill_date::text, vb.due_date::text, vb.payment_status,
		vb.subtotal_amount::text, vb.tax_amount::text, vb.shipping_fee_amount::text,
		vb.total_amount::text, vb.credited_amount::text, vb.paid_amount::text,
		CASE WHEN vb.payment_status = 'CANCELLED' THEN 0::numeric
			ELSE GREATEST(vb.total_amount - vb.credited_amount - vb.paid_amount, 0) END::text,
		vb.created_at
		FROM purchasing.vendor_bills vb
		LEFT JOIN purchasing.purchase_orders po ON po.id = vb.purchase_order_id
		WHERE vb.id::text = $1`, sourceRef).Scan(&number, &invoiceNumber, &poNumber, &status,
		&vendorID, &companyID, &outletID, &billDateRaw, &dueDateRaw, &paymentStatus,
		&subtotal, &tax, &shippingFee, &total, &credited, &paid, &remaining, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil vendor bill: %w", err)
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
	tableRows := make([]map[string]any, 0)
	var columns []domain.ColumnDef
	shipmentNumbers := make([]string, 0)
	if freight {
		rows, err := q.Query(ctx, `SELECT COALESCE(sh.shipment_number,'-'), COALESCE(sh.reference_type,''),
			COALESCE(cr.name, sh.driver_name, '-'), COALESCE(vbs.accrued_amount,0)::text,
			COALESCE(vbs.billed_amount,0)::text,
			(COALESCE(vbs.billed_amount,0) - COALESCE(vbs.accrued_amount,0))::text
			FROM purchasing.vendor_bill_shipments vbs
			JOIN delivery.shipments sh ON sh.id = vbs.shipment_id
			LEFT JOIN master.couriers cr ON cr.id = sh.courier_id
			WHERE vbs.vendor_bill_id = $1::uuid AND vbs.is_active = TRUE
			ORDER BY vbs.created_at, vbs.id`, sourceRef)
		if err != nil {
			return nil, fmt.Errorf("ambil pengiriman faktur ekspedisi: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var shNumber, refType, courier, accrued, billed, variance string
			if err := rows.Scan(&shNumber, &refType, &courier, &accrued, &billed, &variance); err != nil {
				return nil, err
			}
			shipmentNumbers = append(shipmentNumbers, shNumber)
			tableRows = append(tableRows, map[string]any{
				"shipment_number":  shNumber,
				"reference_number": statusLabel(refType),
				"courier_name":     courier,
				"accrued_amount":   formatIDR(dec(accrued)),
				"billed_amount":    formatIDR(dec(billed)),
				"variance_amount":  formatIDR(dec(variance)),
			})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		columns = mapColumns(
			col("shipment_number", "No Pengiriman"),
			col("reference_number", "Referensi"),
			col("courier_name", "Kurir"),
			col("accrued_amount", "Akrual", "right"),
			col("billed_amount", "Ditagihkan", "right"),
			col("variance_amount", "Selisih", "right"),
		)
	} else {
		rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, CASE WHEN poi.item_type = 'DEVICE' THEN 'DEV' ELSE '-' END),
			COALESCE(p.name, i.name, NULLIF(poi.device_name,''), '-'),
			poi.quantity_ordered::text, COALESCE(un.symbol, un.code, '-'),
			poi.unit_price::text, COALESCE(poi.discount_amount,0)::text,
			COALESCE(poi.tax_amount,0)::text, COALESCE(poi.subtotal_amount,0)::text
			FROM purchasing.purchase_order_items poi
			LEFT JOIN master.products p ON p.id = poi.product_id
			LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
			LEFT JOIN master.units un ON un.id = poi.unit_id
			WHERE poi.purchase_order_id = (
				SELECT purchase_order_id FROM purchasing.vendor_bills WHERE id = $1::uuid
			)
			ORDER BY COALESCE(p.name, i.name, poi.device_name), poi.created_at`, sourceRef)
		if err != nil {
			return nil, fmt.Errorf("ambil item faktur barang: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var code, name, qty, unit, price, disc, taxAmt, sub string
			if err := rows.Scan(&code, &name, &qty, &unit, &price, &disc, &taxAmt, &sub); err != nil {
				return nil, err
			}
			tableRows = append(tableRows, map[string]any{
				"item_code": code, "item_name": name,
				"quantity": formatQtyStr(qty), "unit": unit,
				"unit_price": formatIDR(dec(price)), "discount_amount": formatIDR(dec(disc)),
				"tax_amount": formatIDR(dec(taxAmt)), "subtotal_amount": formatIDR(dec(sub)),
			})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		columns = mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"),
			col("quantity", "Qty", "right"), col("unit", "Satuan"),
			col("unit_price", "Harga Satuan", "right"), col("discount_amount", "Diskon", "right"),
			col("tax_amount", "Pajak", "right"), col("subtotal_amount", "Subtotal", "right"),
		)
	}
	meta := []domain.LabelValue{
		lv("Vendor", vendor.Name), lv("No Invoice Vendor", invoiceNumber),
		lv("Tanggal Faktur", formatDateString(billDateRaw)),
		lv("Jatuh Tempo", formatDateString(dueDateRaw)),
		lv("Status Pembayaran", statusLabel(paymentStatus)),
		lv("Status", statusLabel(status)), lv("Catatan", ""),
	}
	if !freight {
		meta = append([]domain.LabelValue{lv("No PO", poNumber)}, meta...)
	}
	totals := []domain.LabelValue{
		lv("Subtotal", formatIDR(dec(subtotal))),
		lv("Pajak", formatIDR(dec(tax))),
		lv("Ongkos Kirim", formatIDR(dec(shippingFee))),
		lv("Total", formatIDR(dec(total))),
		lv("Dibayar", formatIDR(dec(paid))),
		lv("Sisa Tagihan", formatIDR(dec(remaining))),
	}
	ph := map[string]string{
		"vendor_name": vendor.Name, "vendor_invoice_number": invoiceNumber,
		"purchase_order_number": poNumber,
		"bill_date":             formatDateString(billDateRaw),
		"due_date":              formatDateString(dueDateRaw),
		"subtotal_amount":       formatIDR(dec(subtotal)),
		"tax_amount":            formatIDR(dec(tax)),
		"shipping_fee_amount":   formatIDR(dec(shippingFee)),
		"total_amount":          formatIDR(dec(total)),
		"paid_amount":           formatIDR(dec(paid)),
		"remaining_amount":      formatIDR(dec(remaining)),
		"payment_status":        statusLabel(paymentStatus),
		"shipment_numbers":      strings.Join(shipmentNumbers, ", "),
		"total_items":           strconv.Itoa(len(tableRows)),
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(paymentStatus),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   &vendor,
		MetaFields:     meta,
		Columns:        columns,
		Rows:           tableRows,
		Totals:         totals,
		SummaryAmount:  formatIDR(dec(total)),
		Placeholders:   ph,
		Signatories: map[string]string{
			"admin_keuangan": "", "manajer_keuangan": "",
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 8. VENDOR_BILL_PAYMENT
// -----------------------------------------------------------------------------

type vendorBillPaymentProvider struct{}

func (vendorBillPaymentProvider) DocType() string            { return "VENDOR_BILL_PAYMENT" }
func (vendorBillPaymentProvider) RequiredPermission() string { return "purchasing:bill:read" }

func (vendorBillPaymentProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, paymentDateRaw, reference, notes, billNumber, methodName, bankName, voidReason string
	var companyID, outletID, vendorID int
	var amount string
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT p.payment_number, p.company_id, p.outlet_id, p.vendor_id,
		p.status, p.payment_date::text, p.amount::text, COALESCE(p.reference_number,''),
		COALESCE(p.notes,''), COALESCE(vb.vendor_bill_number,''),
		COALESCE(pm.name,''), COALESCE(b.name,''), COALESCE(p.void_reason,''), p.created_at
		FROM purchasing.vendor_bill_payments p
		LEFT JOIN purchasing.vendor_bills vb ON vb.id = p.vendor_bill_id
		LEFT JOIN master.payment_methods pm ON pm.id = p.payment_method_id
		LEFT JOIN master.banks b ON b.id = p.bank_id
		WHERE p.id::text = $1`, sourceRef).Scan(&number, &companyID, &outletID, &vendorID,
		&status, &paymentDateRaw, &amount, &reference, &notes, &billNumber,
		&methodName, &bankName, &voidReason, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pembayaran faktur: %w", err)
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
	meta := []domain.LabelValue{
		lv("Vendor", vendor.Name), lv("Nomor Faktur", billNumber),
		lv("Tanggal Bayar", formatDateString(paymentDateRaw)),
		lv("Metode Pembayaran", methodName), lv("Bank", bankName),
		lv("No Referensi", reference), lv("Status", statusLabel(status)),
		lv("Catatan", notes),
	}
	if voidReason != "" {
		meta = append(meta, lv("Alasan Pembatalan", voidReason))
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   &vendor,
		MetaFields:     meta,
		Totals: []domain.LabelValue{
			lv("Jumlah Dibayar", formatIDR(dec(amount))),
		},
		SummaryAmount: formatIDR(dec(amount)),
		Notes:         notes,
		Placeholders: map[string]string{
			"vendor_name": vendor.Name, "vendor_bill_number": billNumber,
			"payment_date": formatDateString(paymentDateRaw),
			"amount":       formatIDR(dec(amount)),
			"payment_method": methodName, "bank_name": bankName,
			"reference_number": reference,
		},
		Signatories: map[string]string{
			"kasir_finance": "", "verifikator": "",
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 9. DEBIT_NOTE
// -----------------------------------------------------------------------------

type debitNoteProvider struct{}

func (debitNoteProvider) DocType() string            { return "DEBIT_NOTE" }
func (debitNoteProvider) RequiredPermission() string { return "purchasing:return:read" }

func (debitNoteProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, returnReason, notes, grnNumber, billNumber, rejectionReason string
	var companyID, outletID, vendorID int
	var total, tax string
	var createdAt time.Time
	err := q.QueryRow(ctx, `SELECT dn.debit_note_number, dn.buyer_company_id, dn.outlet_id, dn.vendor_id,
		dn.status, dn.return_reason, COALESCE(dn.notes,''), COALESCE(gr.goods_receipt_number,''),
		COALESCE(vb.vendor_bill_number,''), dn.total_amount::text, dn.tax_amount::text,
		COALESCE(dn.rejection_reason,''), dn.created_at
		FROM purchasing.debit_notes dn
		LEFT JOIN purchasing.goods_receipts gr ON gr.id = dn.goods_receipt_id
		LEFT JOIN purchasing.vendor_bills vb ON vb.id = dn.vendor_bill_id
		WHERE dn.id::text = $1`, sourceRef).Scan(&number, &companyID, &outletID, &vendorID,
		&status, &returnReason, &notes, &grnNumber, &billNumber, &total, &tax,
		&rejectionReason, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil debit note: %w", err)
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
	rows, err := q.Query(ctx, `SELECT COALESCE(p.sku, i.code, CASE WHEN dni.item_type = 'DEVICE' THEN 'DEV' ELSE '-' END),
		COALESCE(p.name, i.name, NULLIF(dni.device_name,''), '-'),
		COALESCE(dni.batch_number, b.batch_number, '-'),
		COALESCE(dni.quantity_returned,0)::text, COALESCE(un.symbol, un.code, '-'),
		COALESCE(dni.unit_price,0)::text, COALESCE(dni.subtotal_amount,0)::text,
		COALESCE(dni.notes,'')
		FROM purchasing.debit_note_items dni
		LEFT JOIN master.products p ON p.id = dni.product_id
		LEFT JOIN master.ingredients i ON i.id = dni.ingredient_id
		LEFT JOIN master.units un ON un.id = dni.unit_id
		LEFT JOIN inventory.item_batches b ON b.id = dni.batch_id
		WHERE dni.debit_note_id = $1::uuid
		ORDER BY dni.created_at, dni.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil item debit note: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, batch, qty, unit, price, sub, itemNotes string
		if err := rows.Scan(&code, &name, &batch, &qty, &unit, &price, &sub, &itemNotes); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"item_code": code, "item_name": name, "batch_number": batch,
			"quantity_returned": formatQtyStr(qty), "unit": unit,
			"unit_price": formatIDR(dec(price)), "subtotal_amount": formatIDR(dec(sub)),
			"notes": itemNotes,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	subtotal := dec(total).Sub(dec(tax))
	meta := []domain.LabelValue{
		lv("Vendor", vendor.Name), lv("Nomor GRN", grnNumber),
		lv("Nomor Faktur", billNumber), lv("Alasan Retur", returnReason),
		lv("Status", statusLabel(status)), lv("Catatan", notes),
	}
	if rejectionReason != "" {
		meta = append(meta, lv("Alasan Penolakan", rejectionReason))
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		Counterparty:   &vendor,
		MetaFields:     meta,
		Columns: mapColumns(
			col("item_code", "Kode"), col("item_name", "Nama Barang"), col("batch_number", "Batch"),
			col("quantity_returned", "Qty Retur", "right"), col("unit", "Satuan"),
			col("unit_price", "Harga Satuan", "right"), col("subtotal_amount", "Subtotal", "right"),
			col("notes", "Catatan"),
		),
		Rows: tableRows,
		Totals: []domain.LabelValue{
			lv("Subtotal", formatIDR(subtotal)),
			lv("Pajak", formatIDR(dec(tax))),
			lv("Total", formatIDR(dec(total))),
		},
		SummaryAmount: formatIDR(dec(total)),
		Notes:         notes,
		Placeholders: map[string]string{
			"vendor_name": vendor.Name, "goods_receipt_number": grnNumber,
			"vendor_bill_number": billNumber, "return_reason": returnReason,
			"subtotal_amount": formatIDR(subtotal), "tax_amount": formatIDR(dec(tax)),
			"total_amount": formatIDR(dec(total)),
			"total_items":  strconv.Itoa(len(tableRows)),
		},
		Signatories: map[string]string{
			"purchasing": "", "finance": "", "persetujuan_vendor": "",
		},
	}
	mergeCommon(data)
	return data, nil
}

// -----------------------------------------------------------------------------
// 12. JOURNAL_ENTRY
// -----------------------------------------------------------------------------

type journalEntryProvider struct{}

func (journalEntryProvider) DocType() string            { return "JOURNAL_ENTRY" }
func (journalEntryProvider) RequiredPermission() string { return "accounting:journal:read" }

func (journalEntryProvider) FetchDocument(ctx context.Context, q dbtx.DBTX, sourceRef string, _ domain.ActorContext) (*domain.NormalizedDocumentData, error) {
	var number, status, entryType, sourceModule, sourceDocNumber, eventType, description string
	var txnDateRaw, postingDateRaw, reversalReason string
	var companyID, outletID int
	var totalDebit, totalCredit string
	var createdAt time.Time
	var periodMonth int
	err := q.QueryRow(ctx, `SELECT je.journal_number, je.company_id,
		COALESCE((SELECT jel.outlet_id FROM accounting.journal_entry_lines jel
			WHERE jel.journal_entry_id = je.id AND jel.outlet_id IS NOT NULL
			ORDER BY jel.line_number LIMIT 1), 1),
		je.status, je.entry_type, COALESCE(je.source_module,''),
		COALESCE(je.source_document_number,''), COALESCE(je.event_type,''),
		COALESCE(je.description,''), je.transaction_date::text, je.posting_date::text,
		je.total_debit_amount::text, je.total_credit_amount::text,
		COALESCE(je.reversal_reason,''), je.created_at, COALESCE(ap.period_month,0)
		FROM accounting.journal_entries je
		LEFT JOIN accounting.accounting_periods ap ON ap.id = je.period_id
		WHERE je.id::text = $1`, sourceRef).Scan(&number, &companyID, &outletID,
		&status, &entryType, &sourceModule, &sourceDocNumber, &eventType,
		&description, &txnDateRaw, &postingDateRaw, &totalDebit, &totalCredit,
		&reversalReason, &createdAt, &periodMonth)
	periodName := ""
	if periodMonth >= 1 && periodMonth <= 12 {
		periodName = monthNames[periodMonth-1]
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil jurnal: %w", err)
	}
	company, err := fetchCompany(ctx, q, companyID)
	if err != nil {
		return nil, err
	}
	outlet, err := fetchOutlet(ctx, q, outletID)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT COALESCE(coa.account_code,'-'), COALESCE(coa.account_name,'-'),
		COALESCE(jel.memo,''), jel.debit_amount::text, jel.credit_amount::text
		FROM accounting.journal_entry_lines jel
		JOIN master.chart_of_accounts coa ON coa.id = jel.account_id
		WHERE jel.journal_entry_id = $1::uuid
		ORDER BY jel.line_number, jel.id`, sourceRef)
	if err != nil {
		return nil, fmt.Errorf("ambil baris jurnal: %w", err)
	}
	defer rows.Close()
	tableRows := make([]map[string]any, 0)
	for rows.Next() {
		var code, name, memo, debit, credit string
		if err := rows.Scan(&code, &name, &memo, &debit, &credit); err != nil {
			return nil, err
		}
		tableRows = append(tableRows, map[string]any{
			"account_code": code, "account_name": name, "memo": memo,
			"debit_amount": formatIDR(dec(debit)), "credit_amount": formatIDR(dec(credit)),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	meta := []domain.LabelValue{
		lv("Tanggal Transaksi", formatDateString(txnDateRaw)),
		lv("Tanggal Posting", formatDateString(postingDateRaw)),
		lv("Periode", periodName), lv("Jenis Jurnal", statusLabel(entryType)),
		lv("Modul Sumber", statusLabel(sourceModule)),
		lv("Dokumen Sumber", sourceDocNumber),
		lv("Jenis Peristiwa", statusLabel(eventType)),
		lv("Status", statusLabel(status)),
	}
	if reversalReason != "" {
		meta = append(meta, lv("Alasan Reversal", reversalReason))
	}
	data := &domain.NormalizedDocumentData{
		DocumentNumber: number,
		DocumentDate:   createdAt,
		StatusLabel:    statusLabel(status),
		CompanyID:      companyID,
		OutletID:       outletID,
		Company:        company,
		Outlet:         outlet,
		MetaFields:     meta,
		Columns: mapColumns(
			col("account_code", "Kode Akun"), col("account_name", "Nama Akun"),
			col("memo", "Keterangan"),
			col("debit_amount", "Debit", "right"), col("credit_amount", "Kredit", "right"),
		),
		Rows: tableRows,
		Totals: []domain.LabelValue{
			lv("Total Debit", formatIDR(dec(totalDebit))),
			lv("Total Kredit", formatIDR(dec(totalCredit))),
		},
		Notes: description,
		Placeholders: map[string]string{
			"description": description, "source_document_number": sourceDocNumber,
			"event_type": statusLabel(eventType),
			"transaction_date": formatDateString(txnDateRaw),
			"posting_date":     formatDateString(postingDateRaw),
			"total_debit":      formatIDR(dec(totalDebit)),
			"total_credit":     formatIDR(dec(totalCredit)),
			"total_lines":      strconv.Itoa(len(tableRows)),
		},
		Signatories: map[string]string{
			"penyusun": "", "pemeriksa": "",
		},
	}
	mergeCommon(data)
	return data, nil
}

var _ = decimal.Zero
