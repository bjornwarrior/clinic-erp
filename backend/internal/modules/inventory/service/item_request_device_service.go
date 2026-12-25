package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/username/project-erp/backend/internal/modules/inventory/domain"
)

// ListTriageDeviceUnits resolves one triage line and returns every spare
// perangkat unit of the requested source warehouse that satisfies the line's
// specification, ordered by device code so the physical unit picker renders a
// stable sequence. An unresolvable line maps to ErrNotFound (HTTP 404).
func (s *Service) ListTriageDeviceUnits(ctx context.Context, lineID string, sourceOutletID int, search string) ([]domain.TriageDeviceUnit, error) {
	lineID = strings.TrimSpace(lineID)
	if lineID == "" {
		return nil, fmt.Errorf("%w: baris triage wajib dipilih", ErrNotFound)
	}
	if _, err := uuid.Parse(lineID); err != nil {
		return nil, fmt.Errorf("%w: baris triage tidak ditemukan", ErrNotFound)
	}
	lines, err := s.repo.TriageLinesByIDs(ctx, nil, []string{lineID})
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: baris triage tidak ditemukan", ErrNotFound)
	}
	line := lines[0]
	if !strings.EqualFold(strings.TrimSpace(line.ItemType), "DEVICE") {
		return []domain.TriageDeviceUnit{}, nil
	}
	source := sourceOutletID
	if source <= 0 {
		if line.DefaultSourceOutletID != nil && *line.DefaultSourceOutletID > 0 {
			source = *line.DefaultSourceOutletID
		} else if line.SourceOutletID != nil {
			source = *line.SourceOutletID
		}
	}
	if source <= 0 {
		return nil, fmt.Errorf("%w: cabang sumber perangkat belum ditetapkan", ErrInvalidRequest)
	}
	return s.repo.ListTriageDeviceUnits(ctx, nil, line, source, strings.TrimSpace(search))
}
