package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/username/project-erp/backend/internal/modules/supplychain/domain"
	"github.com/username/project-erp/backend/internal/modules/supplychain/repository"
)

var ErrNotFound = repository.ErrNotFound
var ErrInvalidInput = fmt.Errorf("permintaan alur dokumen tidak valid")

type Service struct{ repo *repository.Repository }

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }

func (s *Service) SearchDocuments(ctx context.Context, query string, limit int) ([]domain.SearchResult, error) {
	rows, err := s.repo.SearchDocuments(ctx, s.repo.DB(), strings.TrimSpace(query), limit)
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
	"DRAFT":               "Draf",
	"SUBMITTED":           "Diajukan",
	"VALIDATED_BY_MANAGER": "Divalidasi Manajer",
	"APPROVED":            "Disetujui",
	"PROCESSING":          "Diproses",
	"PARTIALLY_FULFILLED": "Terpenuhi Sebagian",
	"FULFILLED":           "Terpenuhi",
	"REJECTED":            "Ditolak",
	"CANCELLED":           "Dibatalkan",
	"REQUESTED":           "Diminta",
	"IN_TRANSIT":          "Dalam Perjalanan",
	"PARTIALLY_RECEIVED":  "Diterima Sebagian",
	"COMPLETED":           "Selesai",
	"DELIVERED":           "Terkirim",
	"PARTIALLY_ORDERED":   "Dipesan Sebagian",
	"ORDERED":             "Dipesan",
	"RECEIVED":            "Diterima",
	"PAID":                "Lunas",
	"PARTIALLY_PAID":      "Dibayar Sebagian",
	"UNPAID":              "Belum Dibayar",
	"MATCHED":             "Cocok",
	"PENDING":             "Menunggu",
	"DISCREPANCY":         "Selisih",
	"FORCE_APPROVED":      "Disetujui Paksa",
	"PENDING_APPROVAL":    "Menunggu Persetujuan",
	"HANDED_OVER":         "Diserahterimakan",
	"CERTIFIED_DESTROYED": "Sertifikat Dimusnahkan",
}

func statusLabel(value string) string {
	key := strings.ToUpper(strings.TrimSpace(value))
	if label, ok := statusLabelMap[key]; ok {
		return label
	}
	return strings.ReplaceAll(strings.Title(strings.ToLower(strings.ReplaceAll(key, "_", " "))), " ", " ")
}

func statusTone(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "FULFILLED", "COMPLETED", "DELIVERED", "RECEIVED", "PAID", "MATCHED", "APPROVED", "FORCE_APPROVED",
		"HANDED_OVER", "CERTIFIED_DESTROYED":
		return "emerald"
	case "REJECTED", "CANCELLED", "DISCREPANCY", "FAILED":
		return "rose"
	case "SUBMITTED", "PENDING", "PENDING_APPROVAL", "IN_TRANSIT", "PROCESSING", "PARTIALLY_FULFILLED",
		"PARTIALLY_RECEIVED", "PARTIALLY_ORDERED", "PARTIALLY_PAID", "UNPAID", "REQUESTED", "ORDERED":
		return "amber"
	default:
		return "slate"
	}
}

var supportedTypes = map[string]bool{
	"ITEM_REQUEST": true, "PURCHASE_REQUEST": true, "PURCHASE_ORDER": true,
	"GOODS_RECEIPT": true, "STOCK_TRANSFER": true, "SHIPMENT": true,
	"VENDOR_BILL": true, "DEBIT_NOTE": true,
	"STOCK_WRITE_OFF": true, "WASTE_MANIFEST": true, "STOCK_OPNAME": true,
}

func (s *Service) Lineage(ctx context.Context, f domain.LineageFilter) (*domain.LineageResult, error) {
	documentType := strings.ToUpper(strings.TrimSpace(f.DocumentType))
	documentID := strings.TrimSpace(f.DocumentID)
	if !supportedTypes[documentType] {
		return nil, fmt.Errorf("%w: jenis dokumen tidak dikenal", ErrInvalidInput)
	}
	if documentID == "" {
		return nil, fmt.Errorf("%w: dokumen wajib dipilih", ErrInvalidInput)
	}
	root, err := s.repo.LoadNode(ctx, s.repo.DB(), documentType, documentID)
	if err != nil {
		return nil, err
	}
	root.IsRoot = true
	result := &domain.LineageResult{Root: *root, Nodes: []domain.Node{*root}, Edges: []domain.Edge{}, Timeline: []domain.TimelineEvent{}}
	visited := map[string]bool{root.Key: true}
	edgeSeen := map[string]bool{}
	depth := map[string]int{root.Key: 0}
	type queueItem struct {
		documentType string
		id           string
		key          string
	}
	queue := []queueItem{{documentType: documentType, id: documentID, key: root.Key}}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if depth[current.key] >= 8 || len(result.Nodes) >= 120 {
			continue
		}
		neighbors, err := s.repo.Neighbors(ctx, s.repo.DB(), current.documentType, current.id)
		if err != nil {
			return nil, err
		}
		for _, neighbor := range neighbors {
			key := strings.ToUpper(neighbor.DocumentType) + ":" + neighbor.ID
			edgeKey := current.key + "->" + key + ":" + neighbor.Relation
			if !edgeSeen[edgeKey] {
				edgeSeen[edgeKey] = true
				result.Edges = append(result.Edges, domain.Edge{FromKey: current.key, ToKey: key, Relation: neighbor.Relation})
			}
			if visited[key] {
				continue
			}
			node, err := s.repo.LoadNode(ctx, s.repo.DB(), neighbor.DocumentType, neighbor.ID)
			if err != nil {
				if err == repository.ErrNotFound {
					continue
				}
				return nil, err
			}
			visited[key] = true
			depth[key] = depth[current.key] + 1
			result.Nodes = append(result.Nodes, *node)
			queue = append(queue, queueItem{documentType: neighbor.DocumentType, id: neighbor.ID, key: key})
		}
	}

	for _, node := range result.Nodes {
		if node.DocumentDate == nil {
			continue
		}
		result.Timeline = append(result.Timeline, domain.TimelineEvent{
			DocumentType:   node.DocumentType,
			DocumentNumber: node.DocumentNumber,
			Status:         node.Status,
			OccurredAt:     *node.DocumentDate,
			Description:    node.Description,
		})
	}
	sort.SliceStable(result.Timeline, func(i, j int) bool {
		return result.Timeline[i].OccurredAt.Before(result.Timeline[j].OccurredAt)
	})
	return result, nil
}
