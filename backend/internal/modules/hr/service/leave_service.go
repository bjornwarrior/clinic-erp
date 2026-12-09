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

type LeaveService struct {
	repo *repository.LeaveRepository
}

func NewLeaveService(repo *repository.LeaveRepository) *LeaveService {
	return &LeaveService{repo: repo}
}

func (s *LeaveService) ListLeaveTypes(ctx context.Context) ([]domain.LeaveType, error) {
	return s.repo.ListLeaveTypes(ctx)
}

func (s *LeaveService) CreateLeaveType(ctx context.Context, req domain.UpsertLeaveTypeRequest) (*domain.LeaveType, error) {
	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.Name) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_LEAVE_TYPE", "Kode dan nama jenis cuti wajib diisi")
	}
	return s.repo.CreateLeaveType(ctx, req)
}

func (s *LeaveService) ListLeaveBalances(ctx context.Context, employeeID *string, year *int16) ([]domain.LeaveBalance, error) {
	return s.repo.ListLeaveBalances(ctx, employeeID, year)
}

func (s *LeaveService) UpsertLeaveBalance(ctx context.Context, req domain.UpsertLeaveBalanceRequest) (*domain.LeaveBalance, error) {
	if strings.TrimSpace(req.EmployeeID) == "" || strings.TrimSpace(req.LeaveTypeID) == "" || req.PeriodYear < 2000 || req.EntitledDays.LessThan(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_LEAVE_BALANCE", "Data kuota cuti tidak valid")
	}
	return s.repo.UpsertLeaveBalance(ctx, req)
}

func (s *LeaveService) ListLeaveRequests(ctx context.Context, employeeID *string, status string) ([]domain.LeaveRequest, error) {
	return s.repo.ListLeaveRequests(ctx, employeeID, status)
}

func (s *LeaveService) CreateLeaveRequest(ctx context.Context, req domain.CreateLeaveRequest) (*domain.LeaveRequest, error) {
	startTime, err1 := time.Parse("2006-01-02", req.StartDate)
	endTime, err2 := time.Parse("2006-01-02", req.EndDate)
	if err1 != nil || err2 != nil {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATES", "Format tanggal mulai/selesai cuti harus YYYY-MM-DD")
	}
	if endTime.Before(startTime) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DATES", "end_date tidak boleh lebih awal dari start_date")
	}
	if req.DaysRequested.LessThanOrEqual(decimal.Zero) {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_DAYS", "Jumlah hari cuti harus lebih besar dari 0")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return nil, domain.NewAppError(domain.ErrValidation, "INVALID_REASON", "Alasan cuti wajib diisi")
	}
	leaveNumber := fmt.Sprintf("LV-%s-%04d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	return s.repo.CreateLeaveRequest(ctx, leaveNumber, req, int16(startTime.Year()))
}

func (s *LeaveService) DecideLeaveRequest(ctx context.Context, leaveID string, req domain.DecideLeaveRequest) error {
	if strings.TrimSpace(req.ApproverEmployeeID) == "" {
		return domain.NewAppError(domain.ErrValidation, "INVALID_APPROVER", "approver_employee_id wajib diisi")
	}
	return s.repo.DecideLeaveRequest(ctx, leaveID, req)
}
