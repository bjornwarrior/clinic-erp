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

var supportedTypes = map[string]bool{
	"ITEM_REQUEST": true, "PURCHASE_REQUEST": true, "PURCHASE_ORDER": true,
	"GOODS_RECEIPT": true, "STOCK_TRANSFER": true, "SHIPMENT": true,
	"VENDOR_BILL": true, "DEBIT_NOTE": true,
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
