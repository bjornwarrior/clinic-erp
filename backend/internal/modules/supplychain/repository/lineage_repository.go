package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
)

var ErrNotFound = errors.New("dokumen alur tidak ditemukan")

type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DB() DBTX { return r.db }

func keyOf(documentType, id string) string { return strings.ToUpper(documentType) + ":" + id }

func dec(raw string) decimal.Decimal {
	value, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero
	}
	return value
}

type NeighborQuery struct {
	DocumentType string
	ID           string
	Relation     string
}

func (r *Repository) SearchDocuments(ctx context.Context, exec DBTX, query string, limit int) ([]domain.SearchResult, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := exec.Query(ctx, `
		WITH docs AS (
			SELECT 'ITEM_REQUEST' AS document_type, ir.id, ir.item_request_number AS document_number, ir.status,
			       ir.created_at AS document_date, o.name AS counterparty_name, 0::numeric AS total_amount
			FROM inventory.item_requests ir JOIN master.outlets o ON o.id = ir.requesting_outlet_id
			UNION ALL
			SELECT 'PURCHASE_REQUEST', pr.id, pr.purchase_request_number, pr.status,
			       pr.created_at, o.name, 0
			FROM purchasing.purchase_requests pr JOIN master.outlets o ON o.id = pr.destination_outlet_id
			UNION ALL
			SELECT 'PURCHASE_ORDER', po.id, po.purchase_order_number, po.status,
			       po.created_at, v.name, po.total_amount
			FROM purchasing.purchase_orders po JOIN master.vendors v ON v.id = po.vendor_id
			UNION ALL
			SELECT 'GOODS_RECEIPT', gr.id, gr.goods_receipt_number, gr.status,
			       gr.received_at, v.name, 0
			FROM purchasing.goods_receipts gr
			JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
			JOIN master.vendors v ON v.id = po.vendor_id
			UNION ALL
			SELECT 'STOCK_TRANSFER', st.id, st.transfer_number, st.status,
			       st.requested_at, so.name, 0
			FROM inventory.stock_transfers st JOIN master.outlets so ON so.id = st.source_outlet_id
			UNION ALL
			SELECT 'SHIPMENT', s.id, s.shipment_number, s.status,
			       s.created_at, COALESCE(so.name, to2.name, cr.name, ''), 0
			FROM delivery.shipments s
			JOIN master.couriers cr ON cr.id = s.courier_id
			LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
			LEFT JOIN master.outlets to2 ON to2.id = s.target_outlet_id
			UNION ALL
			SELECT 'VENDOR_BILL', vb.id, vb.vendor_bill_number, vb.payment_status,
			       vb.created_at, v.name, vb.total_amount
			FROM purchasing.vendor_bills vb JOIN master.vendors v ON v.id = vb.vendor_id
			UNION ALL
			SELECT 'DEBIT_NOTE', dn.id, dn.debit_note_number, dn.status,
			       dn.created_at, v.name, dn.total_amount
			FROM purchasing.debit_notes dn JOIN master.vendors v ON v.id = dn.vendor_id
			UNION ALL
			SELECT 'STOCK_WRITE_OFF', w.id, w.write_off_number, w.status,
			       w.created_at, o.name, w.total_cost_of_goods_sold_loss
			FROM waste.stock_write_offs w JOIN master.outlets o ON o.id = w.outlet_id
			UNION ALL
			SELECT 'WASTE_MANIFEST', m.id, m.manifest_number, m.status,
			       m.created_at, v.name, m.total_weight_kilogram
			FROM waste.waste_manifests m JOIN master.vendors v ON v.id = m.transporter_vendor_id
		)
		SELECT document_type, id::text, document_number, status,
		       to_char(document_date, 'YYYY-MM-DD'), COALESCE(counterparty_name, ''), total_amount::text
		FROM docs
		WHERE ($1 = '' OR document_number ILIKE '%' || $1 || '%' OR COALESCE(counterparty_name, '') ILIKE '%' || $1 || '%')
		ORDER BY document_date DESC NULLS LAST
		LIMIT $2`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("cari dokumen rantai pasok: %w", err)
	}
	defer rows.Close()
	out := make([]domain.SearchResult, 0)
	for rows.Next() {
		var it domain.SearchResult
		var date *string
		var amount string
		if err := rows.Scan(&it.DocumentType, &it.DocumentID, &it.DocumentNumber, &it.Status, &date, &it.CounterpartyName, &amount); err != nil {
			return nil, err
		}
		it.DocumentDate = date
		it.TotalAmount = decAmount(amount)
		out = append(out, it)
	}
	return out, rows.Err()
}

func decAmount(value string) decimal.Decimal {
	parsed, err := decimal.NewFromString(strings.TrimSpace(value))
	if err != nil {
		return decimal.Zero
	}
	return parsed
}
// LoadNode resolves one document header into the graph vocabulary.
func (r *Repository) LoadNode(ctx context.Context, exec DBTX, documentType, id string) (*domain.Node, error) {
	documentType = strings.ToUpper(strings.TrimSpace(documentType))
	node := &domain.Node{DocumentType: documentType, DocumentID: id, Key: keyOf(documentType, id)}
	var amount string
	var err error
	switch documentType {
	case "ITEM_REQUEST":
		err = exec.QueryRow(ctx, `SELECT ir.item_request_number, ir.status, ir.created_at, o.name, '', 0::text,
			CASE ir.purpose
				WHEN 'OUTLET_REPLENISHMENT' THEN 'Penambahan Stok Cabang'
				WHEN 'CLINICAL_SERVICE' THEN 'Kebutuhan Layanan Klinis'
				WHEN 'CAMPAIGN_EVENT' THEN 'Kampanye atau Acara'
				WHEN 'URGENT_SHORTAGE' THEN 'Kekurangan Mendesak'
				ELSE 'Lainnya' END || ' / ' ||
			CASE ir.urgency
				WHEN 'URGENT' THEN 'Mendesak'
				WHEN 'EMERGENCY' THEN 'Darurat'
				ELSE 'Normal' END
			FROM inventory.item_requests ir JOIN master.outlets o ON o.id = ir.requesting_outlet_id
			WHERE ir.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "PURCHASE_REQUEST":
		err = exec.QueryRow(ctx, `SELECT pr.purchase_request_number, pr.status, pr.created_at, o.name, '', 0::text,
			CASE pr.purpose
				WHEN 'STOCK_REPLENISHMENT' THEN 'Penambahan Stok'
				WHEN 'OUTLET_REQUISITION' THEN 'Permintaan Cabang'
				WHEN 'PROJECT' THEN 'Proyek'
				WHEN 'MAINTENANCE' THEN 'Pemeliharaan'
				ELSE 'Lainnya' END || ' / ' ||
			CASE pr.urgency
				WHEN 'URGENT' THEN 'Mendesak'
				WHEN 'EMERGENCY' THEN 'Darurat'
				ELSE 'Normal' END
			FROM purchasing.purchase_requests pr JOIN master.outlets o ON o.id = pr.destination_outlet_id
			WHERE pr.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "PURCHASE_ORDER":
		err = exec.QueryRow(ctx, `SELECT po.purchase_order_number, po.status, po.created_at, o.name, v.name,
			po.total_amount::text, 'Pesanan pembelian'
			FROM purchasing.purchase_orders po
			JOIN master.outlets o ON o.id = po.destination_outlet_id
			JOIN master.vendors v ON v.id = po.vendor_id
			WHERE po.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "GOODS_RECEIPT":
		err = exec.QueryRow(ctx, `SELECT gr.goods_receipt_number, gr.status, gr.received_at, o.name, v.name,
			0::text, 'Penerimaan barang'
			FROM purchasing.goods_receipts gr
			JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
			JOIN master.outlets o ON o.id = gr.destination_outlet_id
			JOIN master.vendors v ON v.id = po.vendor_id
			WHERE gr.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "STOCK_TRANSFER":
		err = exec.QueryRow(ctx, `SELECT st.transfer_number, st.status, st.requested_at, so.name, '', 0::text,
			'Transfer antar-cabang'
			FROM inventory.stock_transfers st JOIN master.outlets so ON so.id = st.source_outlet_id
			WHERE st.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "SHIPMENT":
		err = exec.QueryRow(ctx, `SELECT s.shipment_number, s.status, s.created_at,
			COALESCE(so.name, to2.name, ''), cr.name,
			COALESCE((SELECT SUM(fc.amount) FROM delivery.freight_costs fc WHERE fc.shipment_id = s.id), 0)::text,
			COALESCE(s.tracking_number, 'Surat jalan')
			FROM delivery.shipments s
			JOIN master.couriers cr ON cr.id = s.courier_id
			LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
			LEFT JOIN master.outlets to2 ON to2.id = s.target_outlet_id
			WHERE s.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "VENDOR_BILL":
		err = exec.QueryRow(ctx, `SELECT vb.vendor_bill_number, vb.payment_status, vb.created_at, o.name, v.name,
			vb.total_amount::text, 'Faktur pemasok ' || vb.vendor_invoice_number
			FROM purchasing.vendor_bills vb
			JOIN purchasing.purchase_orders po ON po.id = vb.purchase_order_id
			JOIN master.outlets o ON o.id = po.destination_outlet_id
			JOIN master.vendors v ON v.id = vb.vendor_id
			WHERE vb.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "DEBIT_NOTE":
		err = exec.QueryRow(ctx, `SELECT dn.debit_note_number, dn.status, dn.created_at, o.name, v.name,
			dn.total_amount::text, 'Nota debit / retur ' || dn.return_reason
			FROM purchasing.debit_notes dn
			JOIN master.outlets o ON o.id = dn.outlet_id
			JOIN master.vendors v ON v.id = dn.vendor_id
			WHERE dn.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "STOCK_WRITE_OFF":
		err = exec.QueryRow(ctx, `SELECT w.write_off_number, w.status, w.created_at, o.name, '', 0::text,
			'Pemusnahan stok - ' || w.write_off_reason
			FROM waste.stock_write_offs w JOIN master.outlets o ON o.id = w.outlet_id
			WHERE w.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "STOCK_OPNAME":
		err = exec.QueryRow(ctx, `SELECT c.count_number, c.status, COALESCE(c.counted_at, c.created_at), o.name, '', 0::text,
			'Stock opname ' || c.count_type
			FROM inventory.stock_counts c JOIN master.outlets o ON o.id = c.outlet_id
			WHERE c.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	case "WASTE_MANIFEST":
		err = exec.QueryRow(ctx, `SELECT m.manifest_number, m.status, m.created_at, o.name, v.name,
			m.total_weight_kilogram::text, COALESCE(m.festronik_manifest_number, 'Manifest pengangkutan B3')
			FROM waste.waste_manifests m
			JOIN master.outlets o ON o.id = m.outlet_id
			JOIN master.vendors v ON v.id = m.transporter_vendor_id
			WHERE m.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.VendorName, &amount, &node.Description)
	default:
		return nil, fmt.Errorf("%w: jenis dokumen %s belum didukung", ErrNotFound, documentType)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("muat dokumen alur: %w", err)
	}
	node.Amount = dec(amount)
	return node, nil
}

// Neighbors returns directly related documents with a human-readable relation
// label. It never exposes raw UUIDs to the UI.
func (r *Repository) Neighbors(ctx context.Context, exec DBTX, documentType, id string) ([]NeighborQuery, error) {
	documentType = strings.ToUpper(strings.TrimSpace(documentType))
	out := make([]NeighborQuery, 0)
	add := func(docType, docID, relation string) {
		if strings.TrimSpace(docID) == "" {
			return
		}
		out = append(out, NeighborQuery{DocumentType: docType, ID: docID, Relation: relation})
	}
	switch documentType {
	case "ITEM_REQUEST":
		rows, err := exec.Query(ctx, `SELECT COALESCE(stock_transfer_id::text, ''), COALESCE(purchase_request_id::text, '')
			FROM inventory.item_request_fulfillments WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var transferID, prID string
			if err := rows.Scan(&transferID, &prID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_TRANSFER", transferID, "Dipenuhi melalui transfer")
			add("PURCHASE_REQUEST", prID, "Dipenuhi melalui pembelian")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text, purchase_request_number FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var prID, number string
			if err := rows.Scan(&prID, &number); err != nil {
				rows.Close()
				return nil, err
			}
			add("PURCHASE_REQUEST", prID, "Permintaan pembelian turunan")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text, transfer_number FROM inventory.stock_transfers WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var transferID, number string
			if err := rows.Scan(&transferID, &number); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_TRANSFER", transferID, "Transfer otomatis FIFO")
		}
		rows.Close()
	case "PURCHASE_REQUEST":
		var itemRequestID *string
		if err := exec.QueryRow(ctx, `SELECT item_request_id::text FROM purchasing.purchase_requests WHERE id = $1::uuid`, id).Scan(&itemRequestID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if itemRequestID != nil {
			add("ITEM_REQUEST", *itemRequestID, "Berasal dari permintaan barang")
		}
		rows, err := exec.Query(ctx, `SELECT DISTINCT po.id::text
			FROM purchasing.purchase_request_items pri
			JOIN purchasing.purchase_order_items poi ON poi.purchase_request_item_id = pri.id
			JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
			WHERE pri.purchase_request_id = $1::uuid
			UNION
			SELECT purchase_order_id::text FROM purchasing.purchase_request_order_links WHERE purchase_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var poID string
			if err := rows.Scan(&poID); err != nil {
				rows.Close()
				return nil, err
			}
			add("PURCHASE_ORDER", poID, "Dikonversi menjadi PO")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT item_request_id::text FROM inventory.item_request_fulfillments
			WHERE purchase_request_id = $1::uuid AND item_request_id IS NOT NULL`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var irID string
			if err := rows.Scan(&irID); err != nil {
				rows.Close()
				return nil, err
			}
			add("ITEM_REQUEST", irID, "Memenuhi permintaan barang")
		}
		rows.Close()
	case "PURCHASE_ORDER":
		rows, err := exec.Query(ctx, `SELECT DISTINCT pr.id::text
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
			JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
			WHERE poi.purchase_order_id = $1::uuid
			UNION
			SELECT purchase_request_id::text FROM purchasing.purchase_request_order_links WHERE purchase_order_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var prID string
			if err := rows.Scan(&prID); err != nil {
				rows.Close()
				return nil, err
			}
			add("PURCHASE_REQUEST", prID, "Berasal dari PR")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM purchasing.goods_receipts WHERE purchase_order_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("GOODS_RECEIPT", childID, "Diterima melalui GRN")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM purchasing.vendor_bills WHERE purchase_order_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("VENDOR_BILL", childID, "Ditagihkan melalui faktur")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM delivery.shipments WHERE reference_type = 'PURCHASE_ORDER' AND reference_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("SHIPMENT", childID, "Dikirimkan melalui surat jalan")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM inventory.stock_transfers WHERE source_purchase_order_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_TRANSFER", childID, "Menerbitkan transfer otomatis")
		}
		rows.Close()
	case "GOODS_RECEIPT":
		var poID string
		if err := exec.QueryRow(ctx, `SELECT purchase_order_id::text FROM purchasing.goods_receipts WHERE id = $1::uuid`, id).Scan(&poID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		} else if poID != "" {
			add("PURCHASE_ORDER", poID, "Menerima PO")
		}
		rows, err := exec.Query(ctx, `SELECT id::text FROM delivery.shipments WHERE reference_type = 'GOODS_RECEIPT' AND reference_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("SHIPMENT", childID, "Surat jalan penerimaan")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM purchasing.debit_notes WHERE goods_receipt_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("DEBIT_NOTE", childID, "Retur dari penerimaan")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT DISTINCT w.id::text
			FROM purchasing.goods_receipt_items gri
			JOIN waste.stock_write_off_items swi ON swi.batch_id = gri.batch_id
			JOIN waste.stock_write_offs w ON w.id = swi.stock_write_off_id
			WHERE gri.goods_receipt_id = $1::uuid
			UNION
			SELECT w.id::text FROM waste.stock_write_offs w
			WHERE w.source_type IN ('GOODS_RECEIPT_REJECTION', 'DELIVERY_POD')
			  AND w.source_document_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var childID string
			if err := rows.Scan(&childID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_WRITE_OFF", childID, "Dimusnahkan melalui pemusnahan stok")
		}
		rows.Close()
	case "STOCK_TRANSFER":
		var itemRequestID, poID, shipmentID *string
		if err := exec.QueryRow(ctx, `SELECT item_request_id::text, source_purchase_order_id::text, shipment_id::text
			FROM inventory.stock_transfers WHERE id = $1::uuid`, id).Scan(&itemRequestID, &poID, &shipmentID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if itemRequestID != nil {
			add("ITEM_REQUEST", *itemRequestID, "Memenuhi permintaan barang")
		}
		if poID != nil {
			add("PURCHASE_ORDER", *poID, "Berasal dari PO pusat")
		}
		if shipmentID != nil {
			add("SHIPMENT", *shipmentID, "Dikirim melalui surat jalan")
		}
		rows, err := exec.Query(ctx, `SELECT id::text FROM delivery.shipments WHERE reference_type = 'STOCK_TRANSFER' AND reference_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var shipment string
			if err := rows.Scan(&shipment); err != nil {
				rows.Close()
				return nil, err
			}
			add("SHIPMENT", shipment, "Surat jalan transfer")
		}
		rows.Close()
	case "SHIPMENT":
		var referenceType, referenceID string
		if err := exec.QueryRow(ctx, `SELECT reference_type, reference_id::text FROM delivery.shipments WHERE id = $1::uuid`, id).Scan(&referenceType, &referenceID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if referenceID != "" {
			add(referenceType, referenceID, "Mengirim dokumen referensi")
		}
		wofRows, err := exec.Query(ctx, `SELECT id::text FROM waste.stock_write_offs
			WHERE source_type = 'DELIVERY_POD' AND source_document_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for wofRows.Next() {
			var wofID string
			if err := wofRows.Scan(&wofID); err != nil {
				wofRows.Close()
				return nil, err
			}
			add("STOCK_WRITE_OFF", wofID, "Barang rusak dalam perjalanan")
		}
		wofRows.Close()
	case "STOCK_OPNAME":
		rows, err := exec.Query(ctx, `SELECT id::text FROM waste.stock_write_offs
			WHERE source_type = 'STOCK_OPNAME' AND source_document_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var wofID string
			if err := rows.Scan(&wofID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_WRITE_OFF", wofID, "Temuan rusak atau kedaluwarsa")
		}
		rows.Close()
	case "VENDOR_BILL":
		var poID string
		var grID *string
		if err := exec.QueryRow(ctx, `SELECT purchase_order_id::text FROM purchasing.vendor_bills WHERE id = $1::uuid`, id).Scan(&poID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err := exec.QueryRow(ctx, `SELECT goods_receipt_id::text FROM purchasing.three_way_matches
			WHERE vendor_bill_id = $1::uuid AND goods_receipt_id IS NOT NULL ORDER BY created_at DESC LIMIT 1`, id).Scan(&grID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if poID != "" {
			add("PURCHASE_ORDER", poID, "Menagih PO")
		}
		if grID != nil {
			add("GOODS_RECEIPT", *grID, "Menagih penerimaan")
		}
		rows, err := exec.Query(ctx, `SELECT id::text FROM purchasing.debit_notes WHERE vendor_bill_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var debitID string
			if err := rows.Scan(&debitID); err != nil {
				rows.Close()
				return nil, err
			}
			add("DEBIT_NOTE", debitID, "Dikreditkan melalui nota debit")
		}
		rows.Close()
	case "DEBIT_NOTE":
		var grID, billID *string
		if err := exec.QueryRow(ctx, `SELECT goods_receipt_id::text, vendor_bill_id::text FROM purchasing.debit_notes WHERE id = $1::uuid`, id).Scan(&grID, &billID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if grID != nil {
			add("GOODS_RECEIPT", *grID, "Meretur penerimaan")
		}
		if billID != nil {
			add("VENDOR_BILL", *billID, "Mengurangi faktur")
		}
	case "STOCK_WRITE_OFF":
		var sourceType, sourceID *string
		if err := exec.QueryRow(ctx, `SELECT source_type, source_document_id::text
			FROM waste.stock_write_offs WHERE id = $1::uuid`, id).Scan(&sourceType, &sourceID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if sourceID != nil {
			switch strings.ToUpper(strings.TrimSpace(stringValuePtr(sourceType))) {
			case "STOCK_OPNAME":
				add("STOCK_OPNAME", *sourceID, "Berasal dari stock opname")
			case "DELIVERY_POD":
				add("SHIPMENT", *sourceID, "Berasal dari bukti terima pengiriman")
			case "GOODS_RECEIPT_REJECTION":
				add("GOODS_RECEIPT", *sourceID, "Berasal dari penolakan QC penerimaan")
			}
			if strings.EqualFold(stringValuePtr(sourceType), "GOODS_RECEIPT_REJECTION") {
				debitRows, err := exec.Query(ctx, `SELECT id::text FROM purchasing.debit_notes WHERE goods_receipt_id = $1::uuid`, *sourceID)
				if err != nil {
					return nil, err
				}
				for debitRows.Next() {
					var debitID string
					if err := debitRows.Scan(&debitID); err != nil {
						debitRows.Close()
						return nil, err
					}
					add("DEBIT_NOTE", debitID, "Dikreditkan melalui nota debit")
				}
				debitRows.Close()
			}
		}
		rows, err := exec.Query(ctx, `SELECT DISTINCT gr.id::text
			FROM waste.stock_write_off_items swi
			JOIN purchasing.goods_receipt_items gri ON gri.batch_id = swi.batch_id
			JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
			WHERE swi.stock_write_off_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var grID string
			if err := rows.Scan(&grID); err != nil {
				rows.Close()
				return nil, err
			}
			add("GOODS_RECEIPT", grID, "Berasal dari penerimaan barang")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT DISTINCT m.id::text
			FROM waste.clinical_waste_logs l
			JOIN waste.waste_manifest_items mi ON mi.clinical_waste_log_id = l.id
			JOIN waste.waste_manifests m ON m.id = mi.waste_manifest_id
			WHERE l.source_document_id = $1::uuid AND l.source_type = 'STOCK_WRITE_OFF'`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var manifestID string
			if err := rows.Scan(&manifestID); err != nil {
				rows.Close()
				return nil, err
			}
			add("WASTE_MANIFEST", manifestID, "Diangkut melalui manifest B3")
		}
		rows.Close()
	case "WASTE_MANIFEST":
		rows, err := exec.Query(ctx, `SELECT DISTINCT l.source_document_id::text
			FROM waste.waste_manifest_items mi
			JOIN waste.clinical_waste_logs l ON l.id = mi.clinical_waste_log_id
			WHERE mi.waste_manifest_id = $1::uuid AND l.source_type = 'STOCK_WRITE_OFF'
			  AND l.source_document_id IS NOT NULL`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var wofID string
			if err := rows.Scan(&wofID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_WRITE_OFF", wofID, "Mengangkut timbulan pemusnahan stok")
		}
		rows.Close()
	}
	return out, nil
}

func stringValuePtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
