package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	"github.com/username/project-erp/backend/internal/modules/supplychain/repository"
)

var ErrNotFound = repository.ErrNotFound
var ErrInvalidInput = fmt.Errorf("permintaan alur dokumen tidak valid")

type Service struct{ repo *repository.Repository }

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }

// -----------------------------------------------------------------------------
// PENCARIAN DOKUMEN
// -----------------------------------------------------------------------------

func (s *Service) SearchDocuments(ctx context.Context, query string, limit int) ([]domain.SearchResult, error) {
	return s.SearchDocumentsFiltered(ctx, query, "", limit)
}

// SearchDocumentsFiltered menjalankan pencarian AJAX dengan filter jenis dokumen
// opsional. Nilai "ALL" atau kosong berarti seluruh jenis dokumen.
func (s *Service) SearchDocumentsFiltered(ctx context.Context, query, documentType string, limit int) ([]domain.SearchResult, error) {
	documentTypes, err := resolveDocumentTypes(documentType)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.SearchDocuments(ctx, s.repo.DB(), strings.TrimSpace(query), documentTypes, limit)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].DocumentTypeLabel = documentTypeLabel(rows[i].DocumentType)
		rows[i].StatusLabel = statusLabel(rows[i].Status)
		rows[i].StatusTone = statusTone(rows[i].Status)
	}
	return rows, nil
}

func resolveDocumentTypes(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "ALL") {
		return nil, nil
	}
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		value := strings.ToUpper(strings.TrimSpace(part))
		if value == "" || value == "ALL" {
			continue
		}
		if !supportedTypes[value] {
			return nil, fmt.Errorf("%w: jenis dokumen %s tidak dikenal", ErrInvalidInput, value)
		}
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// -----------------------------------------------------------------------------
// LABEL & WARNA
// -----------------------------------------------------------------------------

var documentTypeLabels = map[string]string{
	"ITEM_REQUEST":     "Permintaan Barang",
	"PURCHASE_REQUEST": "Permintaan Pembelian",
	"PURCHASE_ORDER":   "Pesanan Pembelian",
	"GOODS_RECEIPT":    "Penerimaan Barang",
	"STOCK_TRANSFER":   "Transfer Stok",
	"SHIPMENT":         "Surat Jalan",
	"VENDOR_BILL":      "Faktur Pemasok",
	"DEBIT_NOTE":       "Nota Debit",
	"STOCK_WRITE_OFF":  "Pemusnahan Stok",
	"WASTE_MANIFEST":   "Manifest Pengangkutan B3",
	"STOCK_OPNAME":     "Stock Opname",
}

func documentTypeLabel(value string) string {
	if label, ok := documentTypeLabels[strings.ToUpper(strings.TrimSpace(value))]; ok {
		return label
	}
	return "Dokumen"
}

var statusLabelMap = map[string]string{
	"DRAFT":                "Draf",
	"SUBMITTED":            "Diajukan",
	"VALIDATED_BY_MANAGER": "Divalidasi Manajer",
	"APPROVED":             "Disetujui",
	"PROCESSING":           "Diproses",
	"PARTIALLY_FULFILLED":  "Terpenuhi Sebagian",
	"FULFILLED":            "Terpenuhi",
	"REJECTED":             "Ditolak",
	"CANCELLED":            "Dibatalkan",
	"REQUESTED":            "Diminta",
	"IN_TRANSIT":           "Dalam Perjalanan",
	"PARTIALLY_RECEIVED":   "Diterima Sebagian",
	"COMPLETED":            "Selesai",
	"DELIVERED":            "Terkirim",
	"PARTIALLY_ORDERED":    "Dipesan Sebagian",
	"ORDERED":              "Dipesan",
	"RECEIVED":             "Diterima",
	"PAID":                 "Lunas",
	"PARTIALLY_PAID":       "Dibayar Sebagian",
	"UNPAID":               "Belum Dibayar",
	"MATCHED":              "Cocok",
	"PENDING":              "Menunggu",
	"DISCREPANCY":          "Selisih",
	"FORCE_APPROVED":       "Disetujui Paksa",
	"PENDING_APPROVAL":     "Menunggu Persetujuan",
	"HANDED_OVER":          "Diserahterimakan",
	"CERTIFIED_DESTROYED":  "Sertifikat Dimusnahkan",
	"DISPATCHED":           "Diberangkatkan",
	"RETURNED_PARTIAL":     "Diretur Sebagian",
	"INSPECTED":            "Diinspeksi",
	"OPEN":                 "Terbuka",
	"CLOSED":               "Ditutup",
}

func statusLabel(value string) string {
	key := strings.ToUpper(strings.TrimSpace(value))
	if label, ok := statusLabelMap[key]; ok {
		return label
	}
	return strings.Title(strings.ToLower(strings.ReplaceAll(key, "_", " ")))
}

func statusTone(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "FULFILLED", "COMPLETED", "DELIVERED", "RECEIVED", "PAID", "MATCHED", "APPROVED", "FORCE_APPROVED",
		"HANDED_OVER", "CERTIFIED_DESTROYED", "CLOSED", "INSPECTED":
		return "success"
	case "REJECTED", "CANCELLED", "DISCREPANCY", "FAILED":
		return "danger"
	case "SUBMITTED", "PENDING", "PENDING_APPROVAL", "IN_TRANSIT", "PROCESSING", "PARTIALLY_FULFILLED",
		"PARTIALLY_RECEIVED", "PARTIALLY_ORDERED", "PARTIALLY_PAID", "UNPAID", "REQUESTED", "ORDERED",
		"RETURNED_PARTIAL", "OPEN":
		return "warning"
	default:
		return "neutral"
	}
}

var supportedTypes = map[string]bool{
	"ITEM_REQUEST": true, "PURCHASE_REQUEST": true, "PURCHASE_ORDER": true,
	"GOODS_RECEIPT": true, "STOCK_TRANSFER": true, "SHIPMENT": true,
	"VENDOR_BILL": true, "DEBIT_NOTE": true,
	"STOCK_WRITE_OFF": true, "WASTE_MANIFEST": true, "STOCK_OPNAME": true,
}

// -----------------------------------------------------------------------------
// DEFINISI DELAPAN TAHAP ALUR
// -----------------------------------------------------------------------------

const (
	stageItemRequest         = "STAGE_1_ITEM_REQUEST"
	stageInternalTransit     = "STAGE_2_INTERNAL_TRANSIT"
	stagePurchaseRequest     = "STAGE_3_PURCHASE_REQUEST"
	stagePurchaseOrder       = "STAGE_4_PURCHASE_ORDER"
	stageDeliveryReceipt     = "STAGE_5_DELIVERY_AND_RECEIPT"
	stageBilling             = "STAGE_6_BILLING_AND_DEBIT_NOTE"
	stagePostGRNDistribution = "STAGE_7_POST_GRN_DISTRIBUTION"
	stageWaste               = "STAGE_8_WASTE_AND_WRITE_OFF"
)

type stageDefinition struct {
	Key      string
	Title    string
	Subtitle string
}

var lineageStages = []stageDefinition{
	{stageItemRequest, "Item Request (IR)", "Permintaan barang dari cabang"},
	{stageInternalTransit, "Item Transit (Internal)", "Terpenuhi Stok Pusat — Tanpa PR"},
	{stagePurchaseRequest, "Purchase Request (PR)", "Kebutuhan yang diteruskan ke pengadaan"},
	{stagePurchaseOrder, "Purchase Order (PO)", "Jangkar #1 Three-Way Matching"},
	{stageDeliveryReceipt, "DO & GRN (1:1 Kirim)", "Jangkar #2 Three-Way Matching"},
	{stageBilling, "Faktur & Nota Debit", "Jangkar #3 Three-Way Matching"},
	{stagePostGRNDistribution, "Distribusi Pasca-GRN", "Transfer stok ke cabang tujuan"},
	{stageWaste, "Limbah B3 & Write-Off", "Pemusnahan stok dan manifest B3"},
}

// -----------------------------------------------------------------------------
// ALUR DOKUMEN UTAMA
// -----------------------------------------------------------------------------

func (s *Service) Lineage(ctx context.Context, f domain.LineageFilter) (*domain.LineageResult, error) {
	documentType := strings.ToUpper(strings.TrimSpace(f.DocumentType))
	documentID := strings.TrimSpace(f.DocumentID)
	if !supportedTypes[documentType] {
		return nil, fmt.Errorf("%w: jenis dokumen tidak dikenal", ErrInvalidInput)
	}
	if documentID == "" {
		return nil, fmt.Errorf("%w: dokumen wajib dipilih", ErrInvalidInput)
	}
	db := s.repo.DB()
	root, err := s.repo.LoadNode(ctx, db, documentType, documentID)
	if err != nil {
		return nil, err
	}
	root.IsRoot = true

	nodes, order, edges := s.collectGraph(ctx, root)
	postGRNTransfers := postGRNTransferKeys(nodes, edges)
	lanes := buildLanes(nodes, order, postGRNTransfers)
	stageOf := map[string]int{}
	for index, lane := range lanes {
		for _, doc := range lane.Documents {
			stageOf[doc.NodeKey] = index
		}
	}
	edges = normalizeEdges(edges, stageOf, nodes)

	poIDs := docIDsByType(nodes, order, "PURCHASE_ORDER")
	dnIDs := docIDsByType(nodes, order, "DEBIT_NOTE")
	irIDs := docIDsByType(nodes, order, "ITEM_REQUEST")
	allIDs := make([]string, 0, len(order))
	for _, key := range order {
		allIDs = append(allIDs, nodes[key].DocumentID)
	}

	threeWayRows, err := s.repo.LoadThreeWayItemRows(ctx, db, poIDs)
	if err != nil {
		return nil, err
	}
	billRows, err := s.repo.LoadBillRows(ctx, db, poIDs)
	if err != nil {
		return nil, err
	}
	debitRows, err := s.repo.LoadDebitNoteItemRows(ctx, db, dnIDs)
	if err != nil {
		return nil, err
	}
	transferRows, err := s.repo.LoadTransferDestinationRows(ctx, db, poIDs)
	if err != nil {
		return nil, err
	}
	branchRows, err := s.repo.LoadBranchFulfillmentRows(ctx, db, irIDs)
	if err != nil {
		return nil, err
	}
	auditRows, err := s.repo.LoadAuditRows(ctx, db, allIDs)
	if err != nil {
		return nil, err
	}

	nodeList := make([]*domain.Node, 0, len(order))
	for _, key := range order {
		nodeList = append(nodeList, nodes[key])
	}
	threeWayItems := buildThreeWayItems(threeWayRows, billRows, debitRows, transferRows)
	branchItems := buildBranchFulfillmentItems(branchRows)
	auditEvents := buildAuditEvents(auditRows, nodeList)

	return &domain.LineageResult{
		Root:             *root,
		Nodes:            dereferenceNodes(nodeList),
		Edges:            edges,
		Timeline:         buildTimeline(nodeList),
		FocalNode:        buildFocalNode(root),
		Summary:          buildSummary(nodeList, billRows, threeWayItems),
		ThreeWayMatching: buildAnchors(nodeList),
		Lanes:            lanes,
		ItemMatrices: domain.ItemMatrices{
			ThreeWayItems:          threeWayItems,
			BranchFulfillmentItems: branchItems,
			AuditEvents:            auditEvents,
		},
	}, nil
}

func (s *Service) collectGraph(ctx context.Context, root *domain.Node) (map[string]*domain.Node, []string, []domain.Edge) {
	db := s.repo.DB()
	nodes := map[string]*domain.Node{root.Key: root}
	order := []string{root.Key}
	edges := make([]domain.Edge, 0)
	edgeSeen := map[string]bool{}
	visited := map[string]bool{root.Key: true}
	depth := map[string]int{root.Key: 0}

	type queueItem struct {
		documentType string
		id           string
		key          string
	}
	queue := []queueItem{{documentType: root.DocumentType, id: root.DocumentID, key: root.Key}}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if depth[current.key] >= 8 || len(nodes) >= 120 {
			continue
		}
		neighbors, err := s.repo.Neighbors(ctx, db, current.documentType, current.id)
		if err != nil {
			continue
		}
		for _, neighbor := range neighbors {
			neighborType := strings.ToUpper(strings.TrimSpace(neighbor.DocumentType))
			if !supportedTypes[neighborType] || strings.TrimSpace(neighbor.ID) == "" {
				continue
			}
			key := neighborType + ":" + neighbor.ID
			edgeKey := current.key + "->" + key + ":" + neighbor.Relation
			if !edgeSeen[edgeKey] {
				edgeSeen[edgeKey] = true
				edges = append(edges, domain.Edge{
					FromID:        current.key,
					ToID:          key,
					RelationType:  relationTypeCode(neighbor.Relation),
					RelationLabel: neighbor.Relation,
				})
			}
			if visited[key] {
				continue
			}
			node, err := s.repo.LoadNode(ctx, db, neighborType, neighbor.ID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					continue
				}
				continue
			}
			visited[key] = true
			depth[key] = depth[current.key] + 1
			nodes[key] = node
			order = append(order, key)
			queue = append(queue, queueItem{documentType: neighborType, id: neighbor.ID, key: key})
		}
	}
	return nodes, order, edges
}

func normalizeEdges(edges []domain.Edge, stageOf map[string]int, nodes map[string]*domain.Node) []domain.Edge {
	seen := map[string]bool{}
	out := make([]domain.Edge, 0, len(edges))
	endpointType := func(key string) string {
		if node, ok := nodes[key]; ok {
			return node.DocumentType
		}
		if index := strings.Index(key, ":"); index > 0 {
			return key[:index]
		}
		return ""
	}
	for _, edge := range edges {
		from, to := edge.FromID, edge.ToID
		if from == "" || to == "" || from == to {
			continue
		}
		fromStage, okFrom := stageOf[from]
		toStage, okTo := stageOf[to]
		if okFrom && okTo && fromStage > toStage {
			from, to = to, from
		} else if (!okFrom || !okTo) && from > to {
			from, to = to, from
		}
		key := from + "|" + to
		if from > to {
			key = to + "|" + from
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		relationType := edge.RelationType
		if relationType == "PROCUREMENT" {
			for _, endpoint := range []string{endpointType(from), endpointType(to)} {
				switch endpoint {
				case "STOCK_TRANSFER", "SHIPMENT":
					relationType = "INTERNAL_TRANSFER"
				case "DEBIT_NOTE", "STOCK_WRITE_OFF", "WASTE_MANIFEST", "STOCK_OPNAME":
					relationType = "WASTE_OR_RETURN"
				}
			}
		}
		out = append(out, domain.Edge{FromID: from, ToID: to, RelationType: relationType, RelationLabel: edge.RelationLabel})
	}
	return out
}

func relationTypeCode(label string) string {
	lower := strings.ToLower(strings.TrimSpace(label))
	switch {
	case strings.Contains(lower, "limbah"), strings.Contains(lower, "manifest"), strings.Contains(lower, "pemusnahan"),
		strings.Contains(lower, "rusak"), strings.Contains(lower, "kedaluwarsa"), strings.Contains(lower, "retur"),
		strings.Contains(lower, "dikreditkan"):
		return "WASTE_OR_RETURN"
	case strings.Contains(lower, "transfer"):
		return "INTERNAL_TRANSFER"
	case strings.Contains(lower, "faktur"), strings.Contains(lower, "nota debit"), strings.Contains(lower, "tagih"),
		strings.Contains(lower, "kredit"):
		return "BILLING"
	default:
		return "PROCUREMENT"
	}
}

// -----------------------------------------------------------------------------
// LANE & KARTU DOKUMEN
// -----------------------------------------------------------------------------

// postGRNTransferKeys menandai transfer yang terhubung ke penerimaan barang
// lewat edge GOODS_RECEIPT <-> STOCK_TRANSFER (baik dari goods_receipt_id
// maupun unit perangkat), sehingga selalu tampil pada Lajur 7.
func postGRNTransferKeys(nodes map[string]*domain.Node, edges []domain.Edge) map[string]bool {
	keys := map[string]bool{}
	for _, edge := range edges {
		from, to := nodes[edge.FromID], nodes[edge.ToID]
		if from == nil || to == nil {
			continue
		}
		if from.DocumentType == "GOODS_RECEIPT" && to.DocumentType == "STOCK_TRANSFER" {
			keys[to.Key] = true
		}
		if to.DocumentType == "GOODS_RECEIPT" && from.DocumentType == "STOCK_TRANSFER" {
			keys[from.Key] = true
		}
	}
	return keys
}

func classifyStage(node *domain.Node, byKey map[string]*domain.Node, postGRNTransfers map[string]bool) string {
	switch node.DocumentType {
	case "ITEM_REQUEST":
		return stageItemRequest
	case "PURCHASE_REQUEST":
		return stagePurchaseRequest
	case "PURCHASE_ORDER":
		return stagePurchaseOrder
	case "GOODS_RECEIPT":
		return stageDeliveryReceipt
	case "VENDOR_BILL", "DEBIT_NOTE":
		return stageBilling
	case "STOCK_OPNAME", "STOCK_WRITE_OFF", "WASTE_MANIFEST":
		return stageWaste
	case "STOCK_TRANSFER":
		if strings.TrimSpace(node.SourcePurchaseOrderID) != "" ||
			strings.TrimSpace(node.SourceGoodsReceiptID) != "" ||
			postGRNTransfers[node.Key] {
			return stagePostGRNDistribution
		}
		return stageInternalTransit
	case "SHIPMENT":
		switch strings.ToUpper(strings.TrimSpace(node.ReferenceType)) {
		case "GOODS_RECEIPT", "PURCHASE_ORDER":
			return stageDeliveryReceipt
		case "STOCK_TRANSFER":
			transferKey := "STOCK_TRANSFER:" + node.ReferenceID
			if postGRNTransfers[transferKey] || strings.TrimSpace(node.SourceGoodsReceiptID) != "" {
				return stagePostGRNDistribution
			}
			if transfer, ok := byKey[transferKey]; ok &&
				(strings.TrimSpace(transfer.SourcePurchaseOrderID) != "" || strings.TrimSpace(transfer.SourceGoodsReceiptID) != "") {
				return stagePostGRNDistribution
			}
			return stageInternalTransit
		default:
			return stageInternalTransit
		}
	}
	return ""
}

func buildLanes(nodes map[string]*domain.Node, order []string, postGRNTransfers map[string]bool) []domain.LineageLane {
	keyByNumber := map[string]string{}
	for _, key := range order {
		keyByNumber[nodes[key].DocumentNumber] = key
	}
	buckets := map[string][]domain.LineageDocument{}
	for _, key := range order {
		node := nodes[key]
		stage := classifyStage(node, nodes, postGRNTransfers)
		if stage == "" {
			continue
		}
		buckets[stage] = append(buckets[stage], toLineageDocument(node, keyByNumber))
	}
	lanes := make([]domain.LineageLane, 0, len(lineageStages))
	for _, def := range lineageStages {
		documents := buckets[def.Key]
		if documents == nil {
			documents = make([]domain.LineageDocument, 0)
		}
		sort.SliceStable(documents, func(i, j int) bool {
			left, right := "", ""
			if documents[i].DocumentDate != nil {
				left = *documents[i].DocumentDate
			}
			if documents[j].DocumentDate != nil {
				right = *documents[j].DocumentDate
			}
			if left == right {
				return documents[i].DocumentNumber < documents[j].DocumentNumber
			}
			return left < right
		})
		lanes = append(lanes, domain.LineageLane{StageKey: def.Key, Title: def.Title, Subtitle: def.Subtitle, Documents: documents})
	}
	return lanes
}

func toLineageDocument(node *domain.Node, keyByNumber map[string]string) domain.LineageDocument {
	document := domain.LineageDocument{
		NodeKey:              node.Key,
		DocumentType:         node.DocumentType,
		DocumentTypeLabel:    documentTypeLabel(node.DocumentType),
		DocumentID:           node.DocumentID,
		DocumentNumber:       node.DocumentNumber,
		Status:               node.Status,
		StatusLabel:          statusLabel(node.Status),
		StatusTone:           statusTone(node.Status),
		CounterpartyName:     firstNonEmpty(node.VendorName, node.OutletName),
		OutletName:           node.OutletName,
		DocumentDate:         dateString(node.DocumentDate),
		TotalAmount:          node.Amount,
		Description:          node.Description,
		Badge:                documentBadge(node),
		IsFocal:              node.IsRoot,
		ItemCount:            node.ItemCount,
		DeliverySequence:     node.DeliverySequence,
		PairedDocumentNumber: node.PairedDocumentNumber,
		PairGroup:            node.PairGroup,
		SourceOutletName:     node.SourceOutletName,
		TargetOutletName:     node.TargetOutletName,
		RelatedDocument:      node.RelatedDocument,
	}
	if key, ok := keyByNumber[node.PairedDocumentNumber]; ok {
		document.PairedDocumentID = key
	}
	return document
}

func documentBadge(node *domain.Node) string {
	switch node.DocumentType {
	case "PURCHASE_ORDER":
		return "Jangkar #1"
	case "GOODS_RECEIPT":
		if node.DeliverySequence > 1 {
			return fmt.Sprintf("Jangkar #2 · Kirim ke-%d", node.DeliverySequence)
		}
		return "Jangkar #2"
	case "VENDOR_BILL":
		return "Jangkar #3"
	case "DEBIT_NOTE":
		return "Potong Tagihan"
	case "STOCK_TRANSFER":
		if strings.TrimSpace(node.TargetOutletName) != "" {
			return "→ " + node.TargetOutletName
		}
		return statusLabel(node.Status)
	case "WASTE_MANIFEST":
		return "Manifest B3"
	case "STOCK_WRITE_OFF":
		return "Pemusnahan"
	default:
		return statusLabel(node.Status)
	}
}

func buildFocalNode(node *domain.Node) domain.FocalNode {
	return domain.FocalNode{
		DocumentType:      node.DocumentType,
		DocumentTypeLabel: documentTypeLabel(node.DocumentType),
		DocumentID:        node.DocumentID,
		DocumentNumber:    node.DocumentNumber,
		Status:            node.Status,
		StatusLabel:       statusLabel(node.Status),
		StatusTone:        statusTone(node.Status),
		CounterpartyName:  firstNonEmpty(node.VendorName, node.OutletName),
		OutletName:        node.OutletName,
		DocumentDate:      dateString(node.DocumentDate),
		TotalAmount:       node.Amount,
	}
}

func buildTimeline(nodes []*domain.Node) []domain.TimelineEvent {
	timeline := make([]domain.TimelineEvent, 0)
	for _, node := range nodes {
		if node.DocumentDate == nil {
			continue
		}
		timeline = append(timeline, domain.TimelineEvent{
			DocumentType:   node.DocumentType,
			DocumentNumber: node.DocumentNumber,
			Status:         node.Status,
			OccurredAt:     *node.DocumentDate,
			Description:    node.Description,
		})
	}
	sort.SliceStable(timeline, func(i, j int) bool {
		return timeline[i].OccurredAt.Before(timeline[j].OccurredAt)
	})
	return timeline
}

// -----------------------------------------------------------------------------
// RINGKASAN KPI
// -----------------------------------------------------------------------------

func buildSummary(nodes []*domain.Node, billRows []repository.BillRow, items []domain.ThreeWayItem) domain.LineageSummary {
	summary := domain.LineageSummary{ConnectedDocumentsCount: len(nodes)}
	counts := map[string]int{}
	destinations := map[string]bool{}
	totalProcurement := decimal.Zero
	debitTotal := decimal.Zero
	writeOffTotal := decimal.Zero
	for _, node := range nodes {
		counts[node.DocumentType]++
		switch node.DocumentType {
		case "PURCHASE_ORDER":
			totalProcurement = totalProcurement.Add(node.Amount)
		case "DEBIT_NOTE":
			debitTotal = debitTotal.Add(node.Amount)
		case "STOCK_WRITE_OFF":
			writeOffTotal = writeOffTotal.Add(node.Amount)
		}
		if strings.TrimSpace(node.TargetOutletName) != "" {
			destinations[node.TargetOutletName] = true
		}
	}
	summary.ConnectedBreakdownLabel = breakdownLabel(counts)
	summary.TotalProcurementAmount = totalProcurement
	summary.DebitNoteTotalAmount = debitTotal
	summary.WriteOffTotalAmount = writeOffTotal
	summary.DestinationOutletsCount = len(destinations)

	status := "PENDING"
	if len(billRows) > 0 {
		allMatched := true
		hasDiscrepancy := false
		for _, bill := range billRows {
			switch strings.ToUpper(strings.TrimSpace(bill.MatchStatus)) {
			case "DISCREPANCY":
				hasDiscrepancy = true
				allMatched = false
			case "MATCHED":
			default:
				allMatched = false
			}
		}
		if hasDiscrepancy {
			status = "DISCREPANCY"
		} else if allMatched {
			status = "MATCHED"
		}
	}
	summary.ThreeWayMatchStatus = status
	switch status {
	case "MATCHED":
		summary.ThreeWayMatchLabel = "Three-Way Matching Cocok"
		summary.ThreeWayMatchSubtitle = "PO, GRN, dan faktur selaras"
	case "DISCREPANCY":
		summary.ThreeWayMatchLabel = "Three-Way Matching Selisih"
		summary.ThreeWayMatchSubtitle = "Terdapat perbedaan antara PO, GRN, dan faktur"
	default:
		summary.ThreeWayMatchLabel = "Three-Way Matching Menunggu"
		summary.ThreeWayMatchSubtitle = "Faktur pemasok belum diterbitkan atau belum dicocokkan"
	}
	summary.MatchPercentage = matchPercentage(items)
	summary.BillingStatusLabel = billingStatusLabel(billRows)
	return summary
}

func matchPercentage(items []domain.ThreeWayItem) int {
	if len(items) == 0 {
		return 0
	}
	matched := 0
	for _, item := range items {
		if item.MatchStatus == "MATCHED" {
			matched++
		}
	}
	return int(float64(matched)/float64(len(items))*100 + 0.5)
}

func billingStatusLabel(bills []repository.BillRow) string {
	if len(bills) == 0 {
		return "Belum Ditagih"
	}
	allPaid := true
	hasUnpaid := false
	hasPartial := false
	for _, bill := range bills {
		switch strings.ToUpper(strings.TrimSpace(bill.PaymentStatus)) {
		case "PAID":
		case "UNPAID":
			hasUnpaid = true
			allPaid = false
		case "PARTIALLY_PAID":
			hasPartial = true
			allPaid = false
		default:
			allPaid = false
		}
	}
	if allPaid {
		return "Faktur Lunas"
	}
	if hasUnpaid {
		return "Faktur Belum Dibayar"
	}
	if hasPartial {
		return "Dibayar Sebagian"
	}
	return "Menunggu Pembayaran"
}

func breakdownLabel(counts map[string]int) string {
	order := []string{
		"ITEM_REQUEST", "STOCK_TRANSFER", "PURCHASE_REQUEST", "PURCHASE_ORDER", "SHIPMENT",
		"GOODS_RECEIPT", "VENDOR_BILL", "DEBIT_NOTE", "STOCK_OPNAME", "STOCK_WRITE_OFF", "WASTE_MANIFEST",
	}
	short := map[string]string{
		"ITEM_REQUEST": "IR", "STOCK_TRANSFER": "Transfer", "PURCHASE_REQUEST": "PR",
		"PURCHASE_ORDER": "PO", "SHIPMENT": "Surat Jalan", "GOODS_RECEIPT": "Penerimaan",
		"VENDOR_BILL": "Faktur", "DEBIT_NOTE": "Nota Debit", "STOCK_OPNAME": "Opname",
		"STOCK_WRITE_OFF": "Pemusnahan", "WASTE_MANIFEST": "Manifest",
	}
	parts := make([]string, 0, len(order))
	for _, documentType := range order {
		if count := counts[documentType]; count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count, short[documentType]))
		}
	}
	if len(parts) == 0 {
		return "Tidak ada dokumen terhubung"
	}
	return strings.Join(parts, " · ")
}

func buildAnchors(nodes []*domain.Node) domain.ThreeWayMatching {
	return domain.ThreeWayMatching{
		PurchaseOrderNumbers: uniqueNumbers(nodes, "PURCHASE_ORDER"),
		GoodsReceiptNumbers:  uniqueNumbers(nodes, "GOODS_RECEIPT"),
		VendorBillNumbers:    uniqueNumbers(nodes, "VENDOR_BILL"),
	}
}

func uniqueNumbers(nodes []*domain.Node, documentType string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, node := range nodes {
		if node.DocumentType != documentType {
			continue
		}
		if node.DocumentNumber == "" || seen[node.DocumentNumber] {
			continue
		}
		seen[node.DocumentNumber] = true
		out = append(out, node.DocumentNumber)
	}
	sort.Strings(out)
	return out
}

// -----------------------------------------------------------------------------
// MATRIKS ITEM THREE-WAY MATCHING
// -----------------------------------------------------------------------------

type threeWayAggregate struct {
	itemType     string
	productID    *int
	ingredientID *int
	code         string
	name         string
	unit         string
	irNumbers    map[string]bool
	prNumbers    map[string]bool
	grnNumbers   map[string]bool
	poIDs        map[string]bool
	poQuantity   decimal.Decimal
	poAmount     decimal.Decimal
	grnQuantity  decimal.Decimal
	grnAmount    decimal.Decimal
	deviceCodes  map[string]bool
	deviceSerial map[string]bool
}

func itemKey(itemType string, productID, ingredientID *int, name string) string {
	if strings.EqualFold(itemType, "PRODUCT") && productID != nil {
		return "PRODUCT:" + intToString(*productID)
	}
	if strings.EqualFold(itemType, "INGREDIENT") && ingredientID != nil {
		return "INGREDIENT:" + intToString(*ingredientID)
	}
	if strings.EqualFold(itemType, "DEVICE") {
		// Device lines are identified by their specification name because each
		// unit carries its own generated DEV- code but many units share a line.
		return "DEVICE:" + strings.ToLower(strings.TrimSpace(name))
	}
	return strings.ToUpper(strings.TrimSpace(itemType)) + ":0"
}

func intToString(value int) string { return fmt.Sprintf("%d", value) }

func buildThreeWayItems(rows []repository.ThreeWayItemRow, bills []repository.BillRow, debitRows []repository.DebitNoteItemRow, transferRows []repository.TransferDestinationRow) []domain.ThreeWayItem {
	if len(rows) == 0 {
		return []domain.ThreeWayItem{}
	}
	billByPO := map[string]bool{}
	for _, bill := range bills {
		billByPO[bill.PurchaseOrderID] = true
	}

	aggregates := map[string]*threeWayAggregate{}
	order := make([]string, 0)
	for _, row := range rows {
		key := itemKey(row.ItemType, row.ProductID, row.IngredientID, row.ItemName)
		aggregate, ok := aggregates[key]
		if !ok {
			aggregate = &threeWayAggregate{
				itemType: row.ItemType, productID: row.ProductID, ingredientID: row.IngredientID,
				code: row.ItemCode, name: row.ItemName, unit: row.UnitCode,
				irNumbers: map[string]bool{}, prNumbers: map[string]bool{}, grnNumbers: map[string]bool{}, poIDs: map[string]bool{},
				deviceCodes: map[string]bool{}, deviceSerial: map[string]bool{},
			}
			aggregates[key] = aggregate
			order = append(order, key)
		}
		for _, code := range row.DeviceCodes {
			if strings.TrimSpace(code) != "" {
				aggregate.deviceCodes[code] = true
			}
		}
		for _, serial := range row.DeviceSerials {
			if strings.TrimSpace(serial) != "" {
				aggregate.deviceSerial[serial] = true
			}
		}
		if row.IRNumber != "" {
			aggregate.irNumbers[row.IRNumber] = true
		}
		if row.PRNumber != "" {
			aggregate.prNumbers[row.PRNumber] = true
		}
		for _, number := range row.GRNNumbers {
			if number != "" {
				aggregate.grnNumbers[number] = true
			}
		}
		aggregate.poIDs[row.POID] = true
		aggregate.poQuantity = aggregate.poQuantity.Add(row.POQuantity)
		aggregate.poAmount = aggregate.poAmount.Add(row.POAmount)
		aggregate.grnQuantity = aggregate.grnQuantity.Add(row.GRNQuantity)
		aggregate.grnAmount = aggregate.grnAmount.Add(row.GRNAmount)
	}

	debitByItem := map[string]struct {
		numbers map[string]bool
		amount  decimal.Decimal
	}{}
	for _, row := range debitRows {
		key := itemKey(row.ItemType, row.ProductID, row.IngredientID, row.ItemName)
		entry := debitByItem[key]
		if entry.numbers == nil {
			entry.numbers = map[string]bool{}
		}
		entry.numbers[row.DebitNoteNumber] = true
		entry.amount = entry.amount.Add(row.Amount)
		debitByItem[key] = entry
	}

	destinationsByItem := map[string][]domain.PostGRNDestination{}
	for _, row := range transferRows {
		key := itemKey(row.ItemType, row.ProductID, row.IngredientID, row.ItemName)
		destinationsByItem[key] = append(destinationsByItem[key], domain.PostGRNDestination{
			DocumentNumber: row.TransferNumber,
			OutletName:     row.OutletName,
			Quantity:       row.Quantity,
		})
	}

	items := make([]domain.ThreeWayItem, 0, len(order))
	for _, key := range order {
		aggregate := aggregates[key]
		hasBill := false
		for poID := range aggregate.poIDs {
			if billByPO[poID] {
				hasBill = true
				break
			}
		}
		billQuantity := decimal.Zero
		billAmount := decimal.Zero
		if hasBill {
			billQuantity = aggregate.grnQuantity
			billAmount = aggregate.grnAmount
		}
		debit := debitByItem[key]
		debitNumbers := make([]string, 0, len(debit.numbers))
		for number := range debit.numbers {
			debitNumbers = append(debitNumbers, number)
		}
		sort.Strings(debitNumbers)

		status, label := itemMatchStatus(hasBill, aggregate.poQuantity, aggregate.grnQuantity, debit.amount)
		itemTypeLabel := "Produk"
		if strings.EqualFold(aggregate.itemType, "INGREDIENT") {
			itemTypeLabel = "Bahan"
		}
		if strings.EqualFold(aggregate.itemType, "DEVICE") {
			itemTypeLabel = "Perangkat"
		}
		destinations := destinationsByItem[key]
		if destinations == nil {
			destinations = []domain.PostGRNDestination{}
		}
		items = append(items, domain.ThreeWayItem{
			ItemCode:            aggregate.code,
			ItemName:            aggregate.name,
			ItemTypeLabel:       itemTypeLabel,
			UnitCode:            aggregate.unit,
			DeviceCodes:         sortedKeys(aggregate.deviceCodes),
			DeviceSerials:       sortedKeys(aggregate.deviceSerial),
			SourceIRNumbers:     sortedKeys(aggregate.irNumbers),
			SourcePRNumbers:     sortedKeys(aggregate.prNumbers),
			POQuantity:          aggregate.poQuantity,
			POAmount:            aggregate.poAmount,
			GRNQuantity:         aggregate.grnQuantity,
			GRNAmount:           aggregate.grnAmount,
			GRNDeliveryCount:    len(aggregate.grnNumbers),
			BillQuantity:        billQuantity,
			BillAmount:          billAmount,
			MatchStatus:         status,
			MatchStatusLabel:    label,
			DebitNoteNumber:     strings.Join(debitNumbers, ", "),
			DebitNoteAmount:     debit.amount,
			PostGRNDestinations: destinations,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ItemName == items[j].ItemName {
			return items[i].ItemCode < items[j].ItemCode
		}
		return items[i].ItemName < items[j].ItemName
	})
	return items
}

func itemMatchStatus(hasBill bool, poQuantity, grnQuantity, debitAmount decimal.Decimal) (string, string) {
	switch {
	case !hasBill:
		return "UNBILLED", "Belum Ditagih"
	case grnQuantity.IsZero():
		return "PENDING", "Menunggu Penerimaan"
	case debitAmount.GreaterThan(decimal.Zero):
		return "DISCREPANCY", "Selisih"
	case poQuantity.Sub(grnQuantity).Abs().GreaterThan(decimal.NewFromFloat(0.0001)):
		return "DISCREPANCY", "Selisih"
	default:
		return "MATCHED", "Cocok"
	}
}

func sortedKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

// -----------------------------------------------------------------------------
// RINCIAN PEMENUHAN CABANG
// -----------------------------------------------------------------------------

func buildBranchFulfillmentItems(rows []repository.BranchFulfillmentRow) []domain.BranchFulfillmentItem {
	items := make([]domain.BranchFulfillmentItem, 0, len(rows))
	for _, row := range rows {
		viaTransfer := row.ItemTransferred
		if viaTransfer.IsZero() {
			viaTransfer = row.ViaTransfer
		}
		viaPR := row.ItemPurchased
		if viaPR.IsZero() {
			viaPR = row.ViaPR
		}
		delivered := row.ItemDelivered
		if delivered.IsZero() && !row.TransferReceived.IsZero() {
			delivered = row.TransferReceived
		}
		items = append(items, domain.BranchFulfillmentItem{
			IRNumber:                     row.IRNumber,
			OutletName:                   row.OutletName,
			ItemName:                     row.ItemName,
			ItemCode:                     row.ItemCode,
			UnitCode:                     row.UnitCode,
			RequestedQuantity:            row.Requested,
			FulfilledViaTransferQuantity: viaTransfer,
			FulfilledViaPRQuantity:       viaPR,
			DeliveredQuantity:            delivered,
			FulfillmentStatusLabel:       fulfillmentStatusLabel(row.Requested, delivered, viaTransfer, viaPR),
		})
	}
	return items
}

func fulfillmentStatusLabel(requested, delivered, viaTransfer, viaPR decimal.Decimal) string {
	if requested.IsZero() {
		return "Tidak Diminta"
	}
	progress := "Menunggu Pemenuhan"
	switch {
	case delivered.GreaterThanOrEqual(requested):
		progress = "Terpenuhi"
	case delivered.GreaterThan(decimal.Zero):
		progress = "Terpenuhi Sebagian"
	case viaTransfer.GreaterThan(decimal.Zero) || viaPR.GreaterThan(decimal.Zero):
		progress = "Dalam Proses"
	}
	basis := ""
	switch {
	case viaTransfer.GreaterThan(decimal.Zero) && viaPR.GreaterThan(decimal.Zero):
		basis = "Transfer + Pengadaan"
	case viaTransfer.GreaterThan(decimal.Zero):
		basis = "Transfer"
	case viaPR.GreaterThan(decimal.Zero):
		basis = "Pengadaan"
	}
	if basis == "" {
		return progress
	}
	return progress + " · " + basis
}

// -----------------------------------------------------------------------------
// JEJAK AUDIT
// -----------------------------------------------------------------------------

var auditActionLabels = map[string]string{
	"CREATED":                     "Dibuat",
	"UPDATED":                     "Diperbarui",
	"APPROVED":                    "Disetujui",
	"REJECTED":                    "Ditolak",
	"SUBMITTED":                   "Diajukan",
	"SUBMIT":                      "Diajukan",
	"VALIDATED":                   "Divalidasi",
	"POSTED":                      "Diposting",
	"RECEIVED":                    "Diterima",
	"SHIPPED":                     "Dikirim",
	"DELIVERED":                   "Terkirim",
	"DISPATCHED":                  "Diberangkatkan",
	"MATCHED":                     "Dicocokkan",
	"REMATCHED":                   "Dicocokkan Ulang",
	"DISCREPANCY":                 "Selisih",
	"FULFILLED":                   "Dipenuhi",
	"CANCELLED":                   "Dibatalkan",
	"ACTIVATED":                   "Diaktifkan",
	"DEACTIVATED":                 "Dinonaktifkan",
	"TRIAGED_TO_PURCHASE_REQUEST": "Ditriase ke Permintaan Pembelian",
	"CREATED_FROM_TRIAGE":         "Dibuat dari Triase",
	"AUTO_DRAFTED":                "Draf Otomatis",
	"FREIGHT_ADDED":               "Ongkos Kirim Ditambahkan",
	"ALLOCATION_APPLIED":          "Alokasi Diterapkan",
	"MANIFESTED":                  "Dimanifestkan",
	"ISSUED_TO_VENDOR":            "Diserahkan ke Vendor",
	"ACCEPTED_BY_VENDOR":          "Diterima Vendor",
	"RESERVED":                    "Direservasi",
	"RELEASED":                    "Dilepas",
	"FORWARDED":                   "Diteruskan",
}

func buildAuditEvents(rows []repository.AuditRow, nodes []*domain.Node) []domain.AuditEvent {
	idToNode := map[string]*domain.Node{}
	for _, node := range nodes {
		idToNode[node.DocumentID] = node
	}
	events := make([]domain.AuditEvent, 0, len(rows))
	for _, row := range rows {
		node := idToNode[row.EntityID]
		documentType := documentTypeFromEntity(row.EntityType)
		documentNumber := ""
		if node != nil {
			documentType = node.DocumentType
			documentNumber = node.DocumentNumber
		}
		label := auditActionLabel(row.Action)
		summary := fmt.Sprintf("%s · %s", label, documentTypeLabel(documentType))
		if documentNumber != "" {
			summary += " " + documentNumber
		}
		if strings.TrimSpace(row.Reason) != "" {
			summary += " · " + strings.TrimSpace(row.Reason)
		}
		events = append(events, domain.AuditEvent{
			OccurredAt:        row.OccurredAt,
			ActorName:         firstNonEmpty(row.ActorName, "Sistem"),
			DocumentType:      documentType,
			DocumentTypeLabel: documentTypeLabel(documentType),
			DocumentNumber:    documentNumber,
			Action:            row.Action,
			ActionLabel:       label,
			Summary:           summary,
			StatusTone:        auditActionTone(row.Action),
		})
	}
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].OccurredAt.After(events[j].OccurredAt)
	})
	return events
}

func documentTypeFromEntity(entityType string) string {
	switch strings.ToUpper(strings.TrimSpace(entityType)) {
	case "ITEM_REQUEST":
		return "ITEM_REQUEST"
	case "PURCHASE_REQUEST":
		return "PURCHASE_REQUEST"
	case "PURCHASE_ORDER":
		return "PURCHASE_ORDER"
	case "GOODS_RECEIPT":
		return "GOODS_RECEIPT"
	case "STOCK_TRANSFER":
		return "STOCK_TRANSFER"
	case "SHIPMENT":
		return "SHIPMENT"
	case "VENDOR_BILL":
		return "VENDOR_BILL"
	case "DEBIT_NOTE":
		return "DEBIT_NOTE"
	case "STOCK_COUNT":
		return "STOCK_OPNAME"
	case "STOCK_WRITE_OFF":
		return "STOCK_WRITE_OFF"
	case "WASTE_MANIFEST":
		return "WASTE_MANIFEST"
	default:
		return "PURCHASE_ORDER"
	}
}

func auditActionLabel(action string) string {
	key := strings.ToUpper(strings.TrimSpace(action))
	if label, ok := auditActionLabels[key]; ok {
		return label
	}
	return strings.Title(strings.ToLower(strings.ReplaceAll(key, "_", " ")))
}

func auditActionTone(action string) string {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case "REJECTED", "CANCELLED", "DISCREPANCY":
		return "danger"
	case "MATCHED", "APPROVED", "RECEIVED", "DELIVERED", "FULFILLED", "POSTED":
		return "success"
	case "SUBMITTED", "SUBMIT", "PENDING", "VALIDATED", "DISPATCHED", "SHIPPED":
		return "warning"
	default:
		return "neutral"
	}
}

// -----------------------------------------------------------------------------
// UTILITAS KECIL
// -----------------------------------------------------------------------------

func docIDsByType(nodes map[string]*domain.Node, order []string, documentType string) []string {
	out := make([]string, 0)
	for _, key := range order {
		if nodes[key].DocumentType == documentType {
			out = append(out, nodes[key].DocumentID)
		}
	}
	return out
}

func dereferenceNodes(nodes []*domain.Node) []domain.Node {
	out := make([]domain.Node, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, *node)
	}
	return out
}

func dateString(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format("2006-01-02")
	return &formatted
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
