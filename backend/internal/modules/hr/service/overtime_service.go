package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/repository"
)

type OvertimeService struct {
	repo *repository.OvertimeRepository
}

func NewOvertimeService(repo *repository.OvertimeRepository) *OvertimeService {
	return &OvertimeService{repo: repo}
}

func (s *OvertimeService) ListOvertimeRequests(ctx context.Context, employeeID *string) ([]domain.OvertimeRequest, error) {
	return s.repo.ListOvertimeRequests(ctx, employeeID)
}

func (s *OvertimeService) CreateOvertimeRequest(ctx context.Context, req domain.CreateOvertimeRequest) (*domain.OvertimeRequest, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || req.RequestedMinutes <= 0 || strings.TrimSpace(req.Reason) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_OVERTIME_REQ", "Karyawan, durasi lembur (> 0 menit), dan alasan wajib diisi")
	}
	if _, err := time.Parse("2006-01-02", req.WorkDate); err != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATE", "Format work_date harus YYYY-MM-DD")
	}
	otNo := fmt.Sprintf("SPKL-%s-%04d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	return s.repo.CreateOvertimeRequest(ctx, otNo, req)
}

func (s *OvertimeService) DecideOvertimeRequest(ctx context.Context, id string, req domain.DecideOvertimeRequest) error {
	if req.Decision != "APPROVED" && req.Decision != "REJECTED" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_DECISION", "Decision SPKL harus APPROVED atau REJECTED")
	}
	return s.repo.DecideOvertimeRequest(ctx, id, req)
}

func (s *OvertimeService) ListOvertimeLogs(ctx context.Context, employeeID *string) ([]domain.OvertimeLog, error) {
	return s.repo.ListOvertimeLogs(ctx, employeeID)
}

func (s *OvertimeService) LogOvertime(ctx context.Context, req domain.LogOvertimeRequest) (*domain.OvertimeLog, error) {
	startT, err1 := time.Parse(time.RFC3339, strings.TrimSpace(req.StartTime))
	endT, err2 := time.Parse(time.RFC3339, strings.TrimSpace(req.EndTime))
	if err1 != nil || err2 != nil || !endT.After(startT) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_OVERTIME_WINDOW", "start_time dan end_time harus RFC3339 dengan end_time > start_time")
	}
	actualMinutes := int(endT.Sub(startT).Minutes())
	if actualMinutes <= 0 {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_MINUTES", "Durasi lembur aktual harus lebih dari 0 menit")
	}
	if req.Multiplier.LessThan(decimal.NewFromInt(1)) {
		req.Multiplier = decimal.NewFromFloat(1.5)
	}
	return s.repo.CreateOvertimeLog(ctx, req, startT, endT, actualMinutes)
}

func (s *OvertimeService) VerifyOvertimeLog(ctx context.Context, id string, verifierID *string) error {
	return s.repo.VerifyOvertimeLog(ctx, id, verifierID)
}
