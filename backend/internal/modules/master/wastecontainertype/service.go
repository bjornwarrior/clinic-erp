package wastecontainertype

import (
	"context"
	"strings"
)

type WasteContainerTypeService struct {
	repo *Repository
}

func NewService(repo *Repository) *WasteContainerTypeService {
	return &WasteContainerTypeService{repo: repo}
}

func (s *WasteContainerTypeService) Create(ctx context.Context, req CreateWasteContainerTypeRequest) (*WasteContainerType, error) {
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	return s.repo.Create(ctx, req)
}

func (s *WasteContainerTypeService) GetByID(ctx context.Context, id int) (*WasteContainerType, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *WasteContainerTypeService) List(ctx context.Context, filter ListWasteContainerTypeFilter) (*ListWasteContainerTypeResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListWasteContainerTypeResponse{
		Items: items,
		Total: total,
		Page:  filter.Page,
		Limit: filter.Limit,
	}, nil
}

func (s *WasteContainerTypeService) Update(ctx context.Context, id int, req UpdateWasteContainerTypeRequest) (*WasteContainerType, error) {
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	return s.repo.Update(ctx, id, req)
}

func (s *WasteContainerTypeService) Delete(ctx context.Context, id int) error {
	return s.repo.Delete(ctx, id)
}
