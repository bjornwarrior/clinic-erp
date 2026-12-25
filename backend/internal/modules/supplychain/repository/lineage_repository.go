package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Zero
	}
	return value
}

func decAmount(value string) decimal.Decimal { return dec(value) }

type NeighborQuery struct {
	DocumentType string
	ID           string
	Relation     string
}

// -----------------------------------------------------------------------------
// GLOBAL AJAX SEARCH
// -----------------------------------------------------------------------------

// SearchDocuments returns the latest documents matching the keyword and the
// optional document-type filter. An empty keyword intentionally returns the
// latest 12-15 documents so the combobox is useful the moment it receives focus.
func (r *Repository) SearchDocuments(ctx context.Context, exec DBTX, query string, documentTypes []string, limit int) ([]domain.SearchResult, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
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
			SELECT 'STOCK_OPNAME', sc.id, sc.count_number, sc.status,
			       COALESCE(sc.counted_at, sc.created_at), o.name, 0
			FROM inventory.stock_counts sc JOIN master.outlets o ON o.id = sc.outlet_id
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
		WHERE (COALESCE(cardinality($2::text[]), 0) = 0 OR document_type = ANY($2::text[]))
		  AND ($1 = '' OR document_number ILIKE '%' || $1 || '%' OR COALESCE(counterparty_name, '') ILIKE '%' || $1 || '%')
		ORDER BY document_date DESC NULLS LAST, document_number DESC
		LIMIT $3`, strings.TrimSpace(query), documentTypes, limit)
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

// -----------------------------------------------------------------------------
// GRAPH NODE LOADERS
// -----------------------------------------------------------------------------

// LoadNode resolves one document header into the graph vocabulary with all the
// enrichment required by the swimlanes and matrices.
func (r *Repository) LoadNode(ctx context.Context, exec DBTX, documentType, id string) (*domain.Node, error) {
	documentType = strings.ToUpper(strings.TrimSpace(documentType))
	node := &domain.Node{DocumentType: documentType, DocumentID: id, Key: keyOf(documentType, id)}
	var amount string
	var err error
	switch documentType {
	case "ITEM_REQUEST":
		err = exec.QueryRow(ctx, `SELECT ir.item_request_number, ir.status, ir.created_at, o.name, o.code, '', 0::text,
			CASE ir.purpose
				WHEN 'OUTLET_REPLENISHMENT' THEN 'Penambahan Stok Cabang'
				WHEN 'TREATMENT_DEMAND' THEN 'Kebutuhan Layanan Klinis'
				WHEN 'NEW_CAMPAIGN' THEN 'Kampanye atau Acara'
				WHEN 'EMERGENCY_STOCK' THEN 'Kekurangan Mendesak'
				ELSE 'Lainnya' END || ' / ' ||
			CASE ir.urgency
				WHEN 'URGENT' THEN 'Mendesak'
				WHEN 'EMERGENCY' THEN 'Darurat'
				ELSE 'Normal' END,
			(SELECT COUNT(*) FROM inventory.item_request_items iri WHERE iri.item_request_id = ir.id)
			FROM inventory.item_requests ir JOIN master.outlets o ON o.id = ir.requesting_outlet_id
			WHERE ir.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount)
	case "PURCHASE_REQUEST":
		err = exec.QueryRow(ctx, `SELECT pr.purchase_request_number, pr.status, pr.created_at, o.name, o.code, '', 0::text,
			CASE pr.purpose
				WHEN 'STOCK_REPLENISHMENT' THEN 'Penambahan Stok'
				WHEN 'OUTLET_REQUISITION' THEN 'Permintaan Cabang'
				WHEN 'PROJECT' THEN 'Proyek'
				WHEN 'MAINTENANCE' THEN 'Pemeliharaan'
				ELSE 'Lainnya' END || ' / ' ||
			CASE pr.urgency
				WHEN 'URGENT' THEN 'Mendesak'
				WHEN 'EMERGENCY' THEN 'Darurat'
				ELSE 'Normal' END,
			(SELECT COUNT(*) FROM purchasing.purchase_request_items pri WHERE pri.purchase_request_id = pr.id),
			COALESCE(pr.item_request_id::text, '')
			FROM purchasing.purchase_requests pr JOIN master.outlets o ON o.id = pr.destination_outlet_id
			WHERE pr.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.ItemRequestID)
	case "PURCHASE_ORDER":
		err = exec.QueryRow(ctx, `SELECT po.purchase_order_number, po.status, po.created_at, o.name, o.code, v.name,
			po.total_amount::text, 'Pesanan pembelian',
			(SELECT COUNT(*) FROM purchasing.purchase_order_items poi WHERE poi.purchase_order_id = po.id),
			COALESCE((SELECT vb.id::text FROM purchasing.vendor_bills vb WHERE vb.purchase_order_id = po.id ORDER BY vb.created_at LIMIT 1), '')
			FROM purchasing.purchase_orders po
			JOIN master.outlets o ON o.id = po.destination_outlet_id
			JOIN master.vendors v ON v.id = po.vendor_id
			WHERE po.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.VendorBillID)
	case "GOODS_RECEIPT":
		err = exec.QueryRow(ctx, `SELECT gr.goods_receipt_number, gr.status, gr.received_at, o.name, o.code, v.name,
			COALESCE((SELECT SUM(gri.quantity_accepted * poi.unit_price)
				FROM purchasing.goods_receipt_items gri
				JOIN purchasing.purchase_order_items poi ON poi.id = gri.purchase_order_item_id
				WHERE gri.goods_receipt_id = gr.id), 0)::text,
			'Penerimaan barang',
			(SELECT COUNT(*) FROM purchasing.goods_receipt_items gri WHERE gri.goods_receipt_id = gr.id),
			gr.purchase_order_id::text,
			(SELECT COUNT(*) FROM purchasing.goods_receipts gr2
				WHERE gr2.purchase_order_id = gr.purchase_order_id
				  AND gr2.received_at <= gr.received_at AND gr2.status <> 'CANCELLED'),
			COALESCE((SELECT s.shipment_number FROM delivery.shipments s
				WHERE s.reference_type = 'GOODS_RECEIPT' AND s.reference_id = gr.id
				ORDER BY s.created_at LIMIT 1), '')
			FROM purchasing.goods_receipts gr
			JOIN purchasing.purchase_orders po ON po.id = gr.purchase_order_id
			JOIN master.outlets o ON o.id = gr.destination_outlet_id
			JOIN master.vendors v ON v.id = po.vendor_id
			WHERE gr.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.PurchaseOrderID, &node.DeliverySequence, &node.PairedDocumentNumber)
		if node.PairedDocumentNumber != "" {
			node.PairGroup = node.DocumentNumber
		}
	case "STOCK_TRANSFER":
		err = exec.QueryRow(ctx, `SELECT st.transfer_number, st.status, st.requested_at, so.name, so.code, '', 0::text,
			'Transfer antar-cabang',
			(SELECT COUNT(*) FROM inventory.stock_transfer_items sti WHERE sti.stock_transfer_id = st.id),
			COALESCE(st.source_purchase_order_id::text, ''),
			COALESCE(st.goods_receipt_id::text, ''),
			COALESCE(st.item_request_id::text, ''),
			COALESCE(st.shipment_id::text, ''),
			so.name, ta.name,
			COALESCE((SELECT s.shipment_number FROM delivery.shipments s
				WHERE s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = st.id
				ORDER BY s.created_at LIMIT 1), '')
			FROM inventory.stock_transfers st
			JOIN master.outlets so ON so.id = st.source_outlet_id
			JOIN master.outlets ta ON ta.id = st.target_outlet_id
			WHERE st.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.SourcePurchaseOrderID, &node.SourceGoodsReceiptID, &node.ItemRequestID, &node.ShipmentID,
			&node.SourceOutletName, &node.TargetOutletName, &node.RelatedDocument)
	case "SHIPMENT":
		err = exec.QueryRow(ctx, `SELECT s.shipment_number, s.status, s.created_at,
			COALESCE(so.name, ta.name, ''), COALESCE(so.code, ta.code, ''), cr.name,
			COALESCE((SELECT SUM(fc.amount) FROM delivery.freight_costs fc WHERE fc.shipment_id = s.id), 0)::text,
			COALESCE(NULLIF(s.tracking_number, ''), 'Surat jalan'),
			(SELECT COUNT(*) FROM delivery.shipment_items si WHERE si.shipment_id = s.id),
			s.reference_type, s.reference_id::text,
			COALESCE(so.name, ''), COALESCE(ta.name, ''),
			COALESCE(st.source_purchase_order_id::text, ''),
			COALESCE(st.goods_receipt_id::text, ''),
			COALESCE((CASE s.reference_type
				WHEN 'GOODS_RECEIPT' THEN (SELECT gr.goods_receipt_number FROM purchasing.goods_receipts gr WHERE gr.id = s.reference_id)
				WHEN 'PURCHASE_ORDER' THEN (SELECT gr.goods_receipt_number FROM purchasing.goods_receipts gr WHERE gr.purchase_order_id = s.reference_id ORDER BY gr.received_at DESC LIMIT 1)
				ELSE ''
			END), '')
			FROM delivery.shipments s
			JOIN master.couriers cr ON cr.id = s.courier_id
			LEFT JOIN master.outlets so ON so.id = s.source_outlet_id
			LEFT JOIN master.outlets ta ON ta.id = s.target_outlet_id
			LEFT JOIN inventory.stock_transfers st
				ON s.reference_type = 'STOCK_TRANSFER' AND st.id = s.reference_id
			WHERE s.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.ReferenceType, &node.ReferenceID, &node.SourceOutletName, &node.TargetOutletName,
			&node.SourcePurchaseOrderID, &node.SourceGoodsReceiptID, &node.PairedDocumentNumber)
		if node.ReferenceType == "PURCHASE_ORDER" {
			node.PurchaseOrderID = node.ReferenceID
		}
		if node.ReferenceType == "GOODS_RECEIPT" {
			node.GoodsReceiptID = node.ReferenceID
			node.PairGroup = node.PairedDocumentNumber
		}
	case "VENDOR_BILL":
		err = exec.QueryRow(ctx, `SELECT vb.vendor_bill_number, vb.payment_status, vb.created_at,
			COALESCE(o.name, ''), COALESCE(o.code, ''), v.name,
			vb.total_amount::text,
			CASE WHEN vb.bill_type = 'FREIGHT'
				THEN 'Faktur ekspedisi ' || vb.vendor_invoice_number
				ELSE 'Faktur pemasok ' || vb.vendor_invoice_number END,
			(SELECT COUNT(*) FROM purchasing.vendor_bill_shipments vbs
				WHERE vbs.vendor_bill_id = vb.id AND vbs.is_active = TRUE),
			COALESCE(vb.purchase_order_id::text, ''), vb.vendor_invoice_number,
			CASE WHEN vb.bill_type = 'FREIGHT' THEN 'FREIGHT'
				ELSE COALESCE(twm.match_status, 'PENDING') END,
			COALESCE(twm.goods_receipt_id::text, '')
			FROM purchasing.vendor_bills vb
			LEFT JOIN purchasing.purchase_orders po ON po.id = vb.purchase_order_id
			LEFT JOIN master.outlets o ON o.id = COALESCE(po.destination_outlet_id,
				(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
				 FROM purchasing.vendor_bill_shipments vbs
				 JOIN delivery.shipments s ON s.id = vbs.shipment_id
				 WHERE vbs.vendor_bill_id = vb.id AND vbs.is_active = TRUE
				 ORDER BY vbs.created_at LIMIT 1),
				(SELECT COALESCE(s.target_outlet_id, s.source_outlet_id, 1)
				 FROM purchasing.vendor_bill_shipments vbs
				 JOIN delivery.shipments s ON s.id = vbs.shipment_id
				 WHERE vbs.vendor_bill_id = vb.id
				 ORDER BY vbs.created_at DESC LIMIT 1), 1)
			JOIN master.vendors v ON v.id = vb.vendor_id
			LEFT JOIN purchasing.three_way_matches twm ON twm.vendor_bill_id = vb.id
			WHERE vb.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.PurchaseOrderID, &node.InvoiceNumber, &node.MatchStatus, &node.GoodsReceiptID)
	case "DEBIT_NOTE":
		err = exec.QueryRow(ctx, `SELECT dn.debit_note_number, dn.status, dn.created_at, o.name, o.code, v.name,
			dn.total_amount::text,
			'Nota debit / retur ' || CASE dn.return_reason
				WHEN 'DAMAGED_GOODS' THEN 'barang rusak'
				WHEN 'WRONG_ITEM' THEN 'salah kirim'
				WHEN 'OVER_BILLED' THEN 'kelebihan tagih'
				WHEN 'EXPIRED' THEN 'kedaluwarsa'
				ELSE 'lainnya' END,
			(SELECT COUNT(*) FROM purchasing.debit_note_items dni WHERE dni.debit_note_id = dn.id),
			COALESCE(dn.goods_receipt_id::text, ''), COALESCE(dn.vendor_bill_id::text, '')
			FROM purchasing.debit_notes dn
			JOIN master.outlets o ON o.id = dn.outlet_id
			JOIN master.vendors v ON v.id = dn.vendor_id
			WHERE dn.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.GoodsReceiptID, &node.VendorBillID)
	case "STOCK_WRITE_OFF":
		err = exec.QueryRow(ctx, `SELECT w.write_off_number, w.status, w.created_at, o.name, o.code, '', 
			w.total_cost_of_goods_sold_loss::text,
			'Pemusnahan stok - ' || CASE w.write_off_reason
				WHEN 'EXPIRED' THEN 'kedaluwarsa'
				WHEN 'DAMAGED_IN_STORAGE' THEN 'rusak di penyimpanan'
				WHEN 'CONTAMINATED' THEN 'terkontaminasi'
				WHEN 'OPENED_VIAL_LEFTOVER' THEN 'sisa vial terbuka'
				WHEN 'RECALLED_NON_RETURNABLE' THEN 'penarikan tidak dapat diretur'
				ELSE 'lainnya' END,
			(SELECT COUNT(*) FROM waste.stock_write_off_items swi WHERE swi.stock_write_off_id = w.id),
			COALESCE(w.source_type, ''), COALESCE(w.source_document_id::text, ''),
			COALESCE((SELECT m.manifest_number FROM waste.clinical_waste_logs l
				JOIN waste.waste_manifest_items mi ON mi.clinical_waste_log_id = l.id
				JOIN waste.waste_manifests m ON m.id = mi.waste_manifest_id
				WHERE l.source_type = 'STOCK_WRITE_OFF' AND l.source_document_id = w.id
				ORDER BY m.created_at DESC LIMIT 1), '')
			FROM waste.stock_write_offs w JOIN master.outlets o ON o.id = w.outlet_id
			WHERE w.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount,
			&node.ReferenceType, &node.ReferenceID, &node.RelatedDocument)
	case "STOCK_OPNAME":
		err = exec.QueryRow(ctx, `SELECT c.count_number, c.status, COALESCE(c.counted_at, c.created_at), o.name, o.code, '', 0::text,
			'Stock opname ' || CASE c.count_type
				WHEN 'FULL' THEN 'menyeluruh'
				WHEN 'CYCLE' THEN 'siklus'
				WHEN 'SPOT' THEN 'spot'
				ELSE 'lainnya' END,
			(SELECT COUNT(*) FROM inventory.stock_count_items sci WHERE sci.stock_count_id = c.id)
			FROM inventory.stock_counts c JOIN master.outlets o ON o.id = c.outlet_id
			WHERE c.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount)
	case "WASTE_MANIFEST":
		err = exec.QueryRow(ctx, `SELECT m.manifest_number, m.status, m.created_at, o.name, o.code, v.name,
			m.total_weight_kilogram::text,
			COALESCE(m.festronik_manifest_number, 'Manifest pengangkutan B3'),
			(SELECT COUNT(*) FROM waste.waste_manifest_items mi WHERE mi.waste_manifest_id = m.id)
			FROM waste.waste_manifests m
			JOIN master.outlets o ON o.id = m.outlet_id
			JOIN master.vendors v ON v.id = m.transporter_vendor_id
			WHERE m.id = $1::uuid`, id).Scan(&node.DocumentNumber, &node.Status, &node.DocumentDate,
			&node.OutletName, &node.OutletCode, &node.VendorName, &amount, &node.Description, &node.ItemCount)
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
	if node.PairGroup == "" && (documentType == "GOODS_RECEIPT" || documentType == "SHIPMENT") {
		node.PairGroup = node.DocumentNumber
	}
	return node, nil
}

// -----------------------------------------------------------------------------
// MANY-TO-MANY RELATIONS
// -----------------------------------------------------------------------------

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
		rows, err = exec.Query(ctx, `SELECT id::text FROM purchasing.purchase_requests WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var prID string
			if err := rows.Scan(&prID); err != nil {
				rows.Close()
				return nil, err
			}
			add("PURCHASE_REQUEST", prID, "Permintaan pembelian turunan")
		}
		rows.Close()
		// Triage massal hanya menulis pivot M:N (tanpa item_request_id pada
		// kepala PR maupun baris pemenuhan), jadi pivot ikut menjadi sumber
		// relasi agar rantai IR → PR tetap utuh.
		rows, err = exec.Query(ctx, `SELECT DISTINCT purchase_request_id::text
			FROM inventory.item_request_purchase_request_links
			WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var prID string
			if err := rows.Scan(&prID); err != nil {
				rows.Close()
				return nil, err
			}
			add("PURCHASE_REQUEST", prID, "Permintaan pembelian turunan")
		}
		rows.Close()
		rows, err = exec.Query(ctx, `SELECT id::text FROM inventory.stock_transfers WHERE item_request_id = $1::uuid`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var transferID string
			if err := rows.Scan(&transferID); err != nil {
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
		// Tiga jalur relasi PR ↔ PO: tautan langsung per baris item,
		// tautan kepala + kecocokan item PRODUK/BAHAN, dan tautan kepala +
		// kecocokan nama perangkat DEVICE — plus pivot relasi M:N.
		rows, err := exec.Query(ctx, `SELECT DISTINCT po.id::text
			FROM purchasing.purchase_request_items pri
			JOIN purchasing.purchase_order_items poi ON poi.purchase_request_item_id = pri.id
			JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
			WHERE pri.purchase_request_id = $1::uuid
			UNION
			SELECT DISTINCT po.id::text
			FROM purchasing.purchase_request_items pri
			JOIN purchasing.purchase_orders po ON po.purchase_request_id = pri.purchase_request_id
			JOIN purchasing.purchase_order_items poi ON poi.purchase_order_id = po.id
			WHERE pri.purchase_request_id = $1::uuid
			  AND ((poi.item_type = 'PRODUCT' AND pri.item_type = 'PRODUCT' AND poi.product_id = pri.product_id)
			    OR (poi.item_type = 'INGREDIENT' AND pri.item_type = 'INGREDIENT' AND poi.ingredient_id = pri.ingredient_id))
			UNION
			SELECT DISTINCT po.id::text
			FROM purchasing.purchase_request_items pri
			JOIN purchasing.purchase_orders po ON po.purchase_request_id = pri.purchase_request_id
			JOIN purchasing.purchase_order_items poi ON poi.purchase_order_id = po.id
			WHERE pri.purchase_request_id = $1::uuid
			  AND poi.item_type = 'DEVICE' AND pri.item_type = 'DEVICE'
			  AND LOWER(TRIM(poi.device_name)) = LOWER(TRIM(pri.device_name))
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
		// Sumber kedua: pivot M:N triase massal (kepala PR tanpa item_request_id).
		rows, err = exec.Query(ctx, `SELECT DISTINCT item_request_id::text
			FROM inventory.item_request_purchase_request_links
			WHERE purchase_request_id = $1::uuid`, id)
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
		// Tiga jalur relasi PO ↔ PR (kebalikan dari sisi PR): tautan langsung
		// per baris item, tautan kepala + kecocokan item PRODUK/BAHAN, dan
		// tautan kepala + kecocokan nama perangkat DEVICE — plus pivot M:N.
		rows, err := exec.Query(ctx, `SELECT DISTINCT pr.id::text
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_request_items pri ON pri.id = poi.purchase_request_item_id
			JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
			WHERE poi.purchase_order_id = $1::uuid
			UNION
			SELECT DISTINCT pr.id::text
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
			JOIN purchasing.purchase_requests pr ON pr.id = po.purchase_request_id
			JOIN purchasing.purchase_request_items pri ON pri.purchase_request_id = pr.id
			WHERE poi.purchase_order_id = $1::uuid
			  AND ((poi.item_type = 'PRODUCT' AND pri.item_type = 'PRODUCT' AND poi.product_id = pri.product_id)
			    OR (poi.item_type = 'INGREDIENT' AND pri.item_type = 'INGREDIENT' AND poi.ingredient_id = pri.ingredient_id))
			UNION
			SELECT DISTINCT pr.id::text
			FROM purchasing.purchase_order_items poi
			JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
			JOIN purchasing.purchase_requests pr ON pr.id = po.purchase_request_id
			JOIN purchasing.purchase_request_items pri ON pri.purchase_request_id = pr.id
			WHERE poi.purchase_order_id = $1::uuid
			  AND poi.item_type = 'DEVICE' AND pri.item_type = 'DEVICE'
			  AND LOWER(TRIM(poi.device_name)) = LOWER(TRIM(pri.device_name))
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
		rows, err = exec.Query(ctx, `SELECT DISTINCT st.id::text
			FROM inventory.stock_transfers st
			WHERE st.goods_receipt_id = $1::uuid
			   OR EXISTS (
				SELECT 1 FROM inventory.stock_transfer_items sti
				JOIN master.devices d ON d.id = sti.device_id
				WHERE sti.stock_transfer_id = st.id AND d.goods_receipt_id = $1::uuid
			   )`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var transferID string
			if err := rows.Scan(&transferID); err != nil {
				rows.Close()
				return nil, err
			}
			add("STOCK_TRANSFER", transferID, "Distribusi pasca-GRN")
		}
		rows.Close()
	case "STOCK_TRANSFER":
		var itemRequestID, poID, shipmentID, goodsReceiptID *string
		if err := exec.QueryRow(ctx, `SELECT item_request_id::text, source_purchase_order_id::text, shipment_id::text, goods_receipt_id::text
			FROM inventory.stock_transfers WHERE id = $1::uuid`, id).Scan(&itemRequestID, &poID, &shipmentID, &goodsReceiptID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if itemRequestID != nil {
			add("ITEM_REQUEST", *itemRequestID, "Memenuhi permintaan barang")
		}
		irRows, err := exec.Query(ctx, `SELECT DISTINCT item_request_id::text
			FROM inventory.item_request_fulfillments
			WHERE stock_transfer_id = $1::uuid AND item_request_id IS NOT NULL`, id)
		if err != nil {
			return nil, err
		}
		for irRows.Next() {
			var irID string
			if err := irRows.Scan(&irID); err != nil {
				irRows.Close()
				return nil, err
			}
			add("ITEM_REQUEST", irID, "Memenuhi permintaan barang")
		}
		irRows.Close()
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
		grnRows, err := exec.Query(ctx, `SELECT DISTINCT gr.id::text
			FROM purchasing.goods_receipts gr
			WHERE gr.id = $1::uuid
			   OR EXISTS (
				SELECT 1 FROM inventory.stock_transfer_items sti
				JOIN master.devices d ON d.id = sti.device_id
				WHERE sti.stock_transfer_id = $2::uuid AND d.goods_receipt_id = gr.id
			   )`, goodsReceiptID, id)
		if err != nil {
			return nil, err
		}
		for grnRows.Next() {
			var grnID string
			if err := grnRows.Scan(&grnID); err != nil {
				grnRows.Close()
				return nil, err
			}
			add("GOODS_RECEIPT", grnID, "Distribusi pasca-GRN")
		}
		grnRows.Close()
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
		billRows, err := exec.Query(ctx, `SELECT vb.id::text
			FROM purchasing.vendor_bill_shipments vbs
			JOIN purchasing.vendor_bills vb ON vb.id = vbs.vendor_bill_id
			WHERE vbs.shipment_id = $1::uuid AND vbs.is_active = TRUE
			  AND vb.payment_status <> 'CANCELLED'`, id)
		if err != nil {
			return nil, err
		}
		for billRows.Next() {
			var billID string
			if err := billRows.Scan(&billID); err != nil {
				billRows.Close()
				return nil, err
			}
			add("VENDOR_BILL", billID, "Ditagihkan melalui faktur ekspedisi")
		}
		billRows.Close()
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
		if err := exec.QueryRow(ctx, `SELECT COALESCE(purchase_order_id::text, '') FROM purchasing.vendor_bills WHERE id = $1::uuid`, id).Scan(&poID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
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
		shipRows, err := exec.Query(ctx, `SELECT vbs.shipment_id::text
			FROM purchasing.vendor_bill_shipments vbs
			WHERE vbs.vendor_bill_id = $1::uuid AND vbs.is_active = TRUE`, id)
		if err != nil {
			return nil, err
		}
		for shipRows.Next() {
			var shipmentID string
			if err := shipRows.Scan(&shipmentID); err != nil {
				shipRows.Close()
				return nil, err
			}
			add("SHIPMENT", shipmentID, "Menagih biaya pengiriman")
		}
		shipRows.Close()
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
			var grID2 string
			if err := rows.Scan(&grID2); err != nil {
				rows.Close()
				return nil, err
			}
			add("GOODS_RECEIPT", grID2, "Berasal dari penerimaan barang")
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

// -----------------------------------------------------------------------------
// ITEM-LEVEL MATRICES
// -----------------------------------------------------------------------------

type ThreeWayItemRow struct {
	POID                string
	PONumber            string
	PRID                string
	PRNumber            string
	IRID                string
	IRNumber            string
	ItemType            string
	ProductID           *int
	IngredientID        *int
	ItemCode            string
	ItemName            string
	UnitCode            string
	POQuantity          decimal.Decimal
	POUnitPrice         decimal.Decimal
	POAmount            decimal.Decimal
	GRNQuantity         decimal.Decimal
	GRNAmount           decimal.Decimal
	GRNNumbers          []string
	GRNRejectedQuantity decimal.Decimal
	DeviceCodes         []string
	DeviceSerials       []string
}

func (r *Repository) LoadThreeWayItemRows(ctx context.Context, exec DBTX, purchaseOrderIDs []string) ([]ThreeWayItemRow, error) {
	if len(purchaseOrderIDs) == 0 {
		return []ThreeWayItemRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT po.id::text, po.purchase_order_number,
		COALESCE(pr.id::text, ''), COALESCE(pr.purchase_request_number, ''),
		COALESCE(ir.id::text, ''), COALESCE(ir.item_request_number, ''),
		poi.item_type, poi.product_id, poi.ingredient_id,
		COALESCE(p.sku, i.code, CASE WHEN poi.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, poi.device_name), COALESCE(u.code, ''),
		poi.quantity_ordered::text, poi.unit_price::text, (poi.quantity_ordered * poi.unit_price)::text,
		COALESCE(g.grn_qty, 0)::text, COALESCE(g.grn_amount, 0)::text,
		COALESCE(g.grn_numbers, ARRAY[]::text[]), COALESCE(g.rejected_qty, 0)::text,
		COALESCE((SELECT array_agg(dv.device_code ORDER BY dv.device_code)
			FROM purchasing.goods_receipt_items gri
			JOIN master.devices dv ON dv.id = ANY(gri.created_device_ids)
			WHERE gri.purchase_order_item_id = poi.id), ARRAY[]::text[]),
		COALESCE((SELECT array_agg(dv.serial_number ORDER BY dv.serial_number)
			FROM purchasing.goods_receipt_items gri
			JOIN master.devices dv ON dv.id = ANY(gri.created_device_ids)
			WHERE gri.purchase_order_item_id = poi.id AND dv.serial_number IS NOT NULL), ARRAY[]::text[])
		FROM purchasing.purchase_order_items poi
		JOIN purchasing.purchase_orders po ON po.id = poi.purchase_order_id
		LEFT JOIN purchasing.purchase_request_items pri
			ON pri.id = poi.purchase_request_item_id
			OR (po.purchase_request_id IS NOT NULL
			    AND pri.purchase_request_id = po.purchase_request_id
			    AND poi.item_type = 'DEVICE' AND pri.item_type = 'DEVICE'
			    AND LOWER(TRIM(poi.device_name)) = LOWER(TRIM(pri.device_name)))
		LEFT JOIN purchasing.purchase_requests pr ON pr.id = pri.purchase_request_id
		LEFT JOIN inventory.item_requests ir ON ir.id = pr.item_request_id
		LEFT JOIN master.products p ON p.id = poi.product_id
		LEFT JOIN master.ingredients i ON i.id = poi.ingredient_id
		LEFT JOIN master.units u ON u.id = poi.unit_id
		LEFT JOIN (
			SELECT gri.purchase_order_item_id,
			       SUM(gri.quantity_accepted) AS grn_qty,
			       SUM(gri.quantity_accepted * poi2.unit_price) AS grn_amount,
			       ARRAY_AGG(DISTINCT gr.goods_receipt_number) AS grn_numbers,
			       SUM(gri.quantity_rejected) AS rejected_qty
			FROM purchasing.goods_receipt_items gri
			JOIN purchasing.goods_receipts gr ON gr.id = gri.goods_receipt_id
			JOIN purchasing.purchase_order_items poi2 ON poi2.id = gri.purchase_order_item_id
			WHERE gr.status IN ('RECEIVED', 'INSPECTED', 'RETURNED_PARTIAL')
			GROUP BY gri.purchase_order_item_id
		) g ON g.purchase_order_item_id = poi.id
		WHERE po.id = ANY($1::uuid[])
		ORDER BY po.purchase_order_number, COALESCE(p.name, i.name, poi.device_name)`, purchaseOrderIDs)
	if err != nil {
		return nil, fmt.Errorf("muat matriks item three-way: %w", err)
	}
	defer rows.Close()

	out := make([]ThreeWayItemRow, 0)
	for rows.Next() {
		var row ThreeWayItemRow
		var poQty, poPrice, poAmount, grnQty, grnAmount, rejected string
		if err := rows.Scan(&row.POID, &row.PONumber, &row.PRID, &row.PRNumber, &row.IRID, &row.IRNumber,
			&row.ItemType, &row.ProductID, &row.IngredientID, &row.ItemCode, &row.ItemName, &row.UnitCode,
			&poQty, &poPrice, &poAmount, &grnQty, &grnAmount, &row.GRNNumbers, &rejected,
			&row.DeviceCodes, &row.DeviceSerials); err != nil {
			return nil, err
		}
		row.POQuantity = dec(poQty)
		row.POUnitPrice = dec(poPrice)
		row.POAmount = dec(poAmount)
		row.GRNQuantity = dec(grnQty)
		row.GRNAmount = dec(grnAmount)
		row.GRNRejectedQuantity = dec(rejected)
		out = append(out, row)
	}
	return out, rows.Err()
}

type BillRow struct {
	PurchaseOrderID string
	BillNumber      string
	TotalAmount     decimal.Decimal
	CreditedAmount  decimal.Decimal
	PaymentStatus   string
	MatchStatus     string
}

func (r *Repository) LoadBillRows(ctx context.Context, exec DBTX, purchaseOrderIDs []string) ([]BillRow, error) {
	if len(purchaseOrderIDs) == 0 {
		return []BillRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT COALESCE(vb.purchase_order_id::text, ''), vb.vendor_bill_number,
		vb.total_amount::text, vb.credited_amount::text, vb.payment_status,
		CASE WHEN vb.bill_type = 'FREIGHT' THEN 'FREIGHT' ELSE COALESCE(twm.match_status, 'PENDING') END
		FROM purchasing.vendor_bills vb
		LEFT JOIN purchasing.three_way_matches twm ON twm.vendor_bill_id = vb.id
		WHERE vb.purchase_order_id = ANY($1::uuid[])
		   OR vb.id IN (
			SELECT vbs.vendor_bill_id
			FROM purchasing.vendor_bill_shipments vbs
			JOIN delivery.shipments s ON s.id = vbs.shipment_id
			WHERE vbs.is_active = TRUE
			  AND vbs.vendor_bill_id IS NOT NULL
			  AND (
				(s.reference_type = 'PURCHASE_ORDER' AND s.reference_id = ANY($1::uuid[]))
				OR (s.reference_type = 'GOODS_RECEIPT' AND s.reference_id IN (
					SELECT id FROM purchasing.goods_receipts WHERE purchase_order_id = ANY($1::uuid[])))
				OR (s.reference_type = 'STOCK_TRANSFER' AND s.reference_id IN (
					SELECT id FROM inventory.stock_transfers WHERE source_purchase_order_id = ANY($1::uuid[])))
				OR s.id IN (
					SELECT shipment_id FROM purchasing.purchase_orders
					WHERE id = ANY($1::uuid[]) AND shipment_id IS NOT NULL)
			  )
		   )
		ORDER BY vb.created_at`, purchaseOrderIDs)
	if err != nil {
		return nil, fmt.Errorf("muat faktur pemasok pada alur: %w", err)
	}
	defer rows.Close()
	out := make([]BillRow, 0)
	for rows.Next() {
		var row BillRow
		var total, credited string
		if err := rows.Scan(&row.PurchaseOrderID, &row.BillNumber, &total, &credited, &row.PaymentStatus, &row.MatchStatus); err != nil {
			return nil, err
		}
		row.TotalAmount = dec(total)
		row.CreditedAmount = dec(credited)
		out = append(out, row)
	}
	return out, rows.Err()
}

type DebitNoteItemRow struct {
	DebitNoteNumber string
	ItemType        string
	ProductID       *int
	IngredientID    *int
	ItemName        string
	Quantity        decimal.Decimal
	Amount          decimal.Decimal
}

func (r *Repository) LoadDebitNoteItemRows(ctx context.Context, exec DBTX, debitNoteIDs []string) ([]DebitNoteItemRow, error) {
	if len(debitNoteIDs) == 0 {
		return []DebitNoteItemRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT dn.debit_note_number, dni.item_type, dni.product_id, dni.ingredient_id,
		COALESCE(p.name, i.name, dni.device_name),
		SUM(dni.quantity_returned)::text, SUM(dni.subtotal_amount)::text
		FROM purchasing.debit_note_items dni
		JOIN purchasing.debit_notes dn ON dn.id = dni.debit_note_id
		LEFT JOIN master.products p ON p.id = dni.product_id
		LEFT JOIN master.ingredients i ON i.id = dni.ingredient_id
		WHERE dn.id = ANY($1::uuid[])
		GROUP BY dn.debit_note_number, dni.item_type, dni.product_id, dni.ingredient_id, p.name, i.name, dni.device_name`, debitNoteIDs)
	if err != nil {
		return nil, fmt.Errorf("muat item nota debit pada alur: %w", err)
	}
	defer rows.Close()
	out := make([]DebitNoteItemRow, 0)
	for rows.Next() {
		var row DebitNoteItemRow
		var qty, amount string
		if err := rows.Scan(&row.DebitNoteNumber, &row.ItemType, &row.ProductID, &row.IngredientID, &row.ItemName, &qty, &amount); err != nil {
			return nil, err
		}
		row.Quantity = dec(qty)
		row.Amount = dec(amount)
		out = append(out, row)
	}
	return out, rows.Err()
}

type TransferDestinationRow struct {
	PurchaseOrderID string
	TransferNumber  string
	OutletName      string
	ItemType        string
	ProductID       *int
	IngredientID    *int
	ItemName        string
	Quantity        decimal.Decimal
}

func (r *Repository) LoadTransferDestinationRows(ctx context.Context, exec DBTX, purchaseOrderIDs []string) ([]TransferDestinationRow, error) {
	if len(purchaseOrderIDs) == 0 {
		return []TransferDestinationRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT COALESCE(st.source_purchase_order_id, gr.purchase_order_id)::text, st.transfer_number, o.name,
		sti.item_type, sti.product_id, sti.ingredient_id,
		COALESCE(p.name, i.name, dv.device_name),
		sti.quantity_requested::text
		FROM inventory.stock_transfers st
		JOIN inventory.stock_transfer_items sti ON sti.stock_transfer_id = st.id
		JOIN master.outlets o ON o.id = st.target_outlet_id
		LEFT JOIN master.products p ON p.id = sti.product_id
		LEFT JOIN master.ingredients i ON i.id = sti.ingredient_id
		LEFT JOIN master.devices dv ON dv.id = sti.device_id
		LEFT JOIN purchasing.goods_receipts gr
			ON gr.id = COALESCE(st.goods_receipt_id, dv.goods_receipt_id)
		WHERE COALESCE(st.source_purchase_order_id, gr.purchase_order_id) = ANY($1::uuid[])
		ORDER BY st.transfer_number`, purchaseOrderIDs)
	if err != nil {
		return nil, fmt.Errorf("muat distribusi pasca-GRN: %w", err)
	}
	defer rows.Close()
	out := make([]TransferDestinationRow, 0)
	for rows.Next() {
		var row TransferDestinationRow
		var qty string
		if err := rows.Scan(&row.PurchaseOrderID, &row.TransferNumber, &row.OutletName, &row.ItemType,
			&row.ProductID, &row.IngredientID, &row.ItemName, &qty); err != nil {
			return nil, err
		}
		row.Quantity = dec(qty)
		out = append(out, row)
	}
	return out, rows.Err()
}

type BranchFulfillmentRow struct {
	IRID             string
	IRNumber         string
	OutletName       string
	OutletCode       string
	ItemType         string
	ProductID        *int
	IngredientID     *int
	ItemCode         string
	ItemName         string
	UnitCode         string
	Requested        decimal.Decimal
	ViaTransfer      decimal.Decimal
	ViaPR            decimal.Decimal
	TransferReceived decimal.Decimal
	ItemTransferred  decimal.Decimal
	ItemPurchased    decimal.Decimal
	ItemDelivered    decimal.Decimal
}

func (r *Repository) LoadBranchFulfillmentRows(ctx context.Context, exec DBTX, itemRequestIDs []string) ([]BranchFulfillmentRow, error) {
	if len(itemRequestIDs) == 0 {
		return []BranchFulfillmentRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT ir.id::text, ir.item_request_number, o.name, o.code,
		iri.item_type, iri.product_id, iri.ingredient_id,
		COALESCE(p.sku, i.code, CASE WHEN iri.item_type = 'DEVICE' THEN 'DEV' ELSE '' END),
		COALESCE(p.name, i.name, iri.device_name),
		COALESCE(u.code, CASE WHEN iri.item_type = 'DEVICE' THEN 'PCS' ELSE '' END),
		iri.quantity_requested::text,
		COALESCE(SUM(CASE WHEN f.fulfillment_channel = 'STOCK_TRANSFER' THEN f.allocated_quantity ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN f.fulfillment_channel = 'PURCHASE_REQUEST' THEN f.allocated_quantity ELSE 0 END), 0)::text,
		COALESCE(SUM(CASE WHEN f.fulfillment_channel = 'STOCK_TRANSFER' THEN COALESCE(sti.quantity_received, sti.quantity_sent, 0) ELSE 0 END), 0)::text,
		iri.quantity_transferred::text, iri.quantity_purchased::text, iri.quantity_delivered::text
		FROM inventory.item_request_items iri
		JOIN inventory.item_requests ir ON ir.id = iri.item_request_id
		JOIN master.outlets o ON o.id = ir.requesting_outlet_id
		LEFT JOIN master.products p ON p.id = iri.product_id
		LEFT JOIN master.ingredients i ON i.id = iri.ingredient_id
		LEFT JOIN master.units u ON u.id = iri.unit_id
		LEFT JOIN inventory.item_request_fulfillments f ON f.item_request_item_id = iri.id
		LEFT JOIN inventory.stock_transfer_items sti ON sti.id = f.stock_transfer_item_id
		WHERE ir.id = ANY($1::uuid[])
		GROUP BY ir.id, ir.item_request_number, o.name, o.code, iri.id, iri.item_type, iri.product_id, iri.ingredient_id,
		         p.sku, i.code, p.name, i.name, iri.device_name, u.code, iri.quantity_requested,
		         iri.quantity_transferred, iri.quantity_purchased, iri.quantity_delivered
		ORDER BY ir.item_request_number, COALESCE(p.name, i.name, iri.device_name)`, itemRequestIDs)
	if err != nil {
		return nil, fmt.Errorf("muat pemenuhan cabang: %w", err)
	}
	defer rows.Close()
	out := make([]BranchFulfillmentRow, 0)
	for rows.Next() {
		var row BranchFulfillmentRow
		var requested, viaTransfer, viaPR, received, itemTransferred, itemPurchased, itemDelivered string
		if err := rows.Scan(&row.IRID, &row.IRNumber, &row.OutletName, &row.OutletCode,
			&row.ItemType, &row.ProductID, &row.IngredientID, &row.ItemCode, &row.ItemName, &row.UnitCode,
			&requested, &viaTransfer, &viaPR, &received, &itemTransferred, &itemPurchased, &itemDelivered); err != nil {
			return nil, err
		}
		row.Requested = dec(requested)
		row.ViaTransfer = dec(viaTransfer)
		row.ViaPR = dec(viaPR)
		row.TransferReceived = dec(received)
		row.ItemTransferred = dec(itemTransferred)
		row.ItemPurchased = dec(itemPurchased)
		row.ItemDelivered = dec(itemDelivered)
		out = append(out, row)
	}
	return out, rows.Err()
}

type AuditRow struct {
	EntityID   string
	EntityType string
	Action     string
	ActorName  string
	OccurredAt time.Time
	Reason     string
}

func (r *Repository) LoadAuditRows(ctx context.Context, exec DBTX, entityIDs []string) ([]AuditRow, error) {
	if len(entityIDs) == 0 {
		return []AuditRow{}, nil
	}
	rows, err := exec.Query(ctx, `SELECT entity_id::text, entity_type, action,
		COALESCE(NULLIF(actor_name, ''), 'Sistem'), created_at, COALESCE(reason, '')
		FROM (
			SELECT entity_id::text AS entity_id, entity_type, action, actor_name, created_at, reason
			FROM purchasing.purchasing_audit_logs WHERE entity_id = ANY($1::uuid[])
			UNION ALL
			SELECT l.entity_id::text, l.entity_type::text, l.action, COALESCE(u.full_name, 'Sistem'), l.created_at, l.reason
			FROM inventory.inventory_audit_logs l LEFT JOIN iam.users u ON u.id = l.actor_user_id
			WHERE l.entity_id = ANY($1::uuid[])
			UNION ALL
			SELECT entity_id::text, entity_type, action, actor_name, created_at, reason
			FROM delivery.delivery_audit_logs WHERE entity_id = ANY($1::uuid[])
			UNION ALL
			SELECT entity_id::text, entity_type, action, actor_name, created_at, reason
			FROM waste.waste_audit_logs WHERE entity_id = ANY($1::text[])
		) logs
		ORDER BY created_at DESC
		LIMIT 150`, entityIDs)
	if err != nil {
		return nil, fmt.Errorf("muat jejak audit alur: %w", err)
	}
	defer rows.Close()
	out := make([]AuditRow, 0)
	for rows.Next() {
		var row AuditRow
		if err := rows.Scan(&row.EntityID, &row.EntityType, &row.Action, &row.ActorName, &row.OccurredAt, &row.Reason); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func stringValuePtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
