package service

import (
	"errors"
	"testing"
	"time"

	"github.com/username/project-erp/backend/internal/modules/hr/domain"
)

func strPtr(s string) *string { return &s }

func TestValidateSTRSIP(t *testing.T) {
	// 1. Lifetime STR (strExpiry == nil) with valid SIP date -> OK
	if err := ValidateSTRSIP(nil, strPtr("2028-12-31")); err != nil {
		t.Fatalf("expected lifetime STR with valid SIP to pass, got %v", err)
	}

	// 2. Termed STR with SIP <= STR -> OK
	if err := ValidateSTRSIP(strPtr("2030-01-01"), strPtr("2028-12-31")); err != nil {
		t.Fatalf("expected SIP <= STR to pass, got %v", err)
	}

	// 3. Termed STR with SIP > STR -> rejected
	if err := ValidateSTRSIP(strPtr("2027-01-01"), strPtr("2028-12-31")); err == nil {
		t.Fatal("expected error when SIP exceeds STR expiry date")
	}
}

func TestCheckPracticeLegalEligibility(t *testing.T) {
	target := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)

	// Expired SIP must be blocked
	expired := &domain.MedicalPractitionerDetail{
		IsDoctor:      true,
		SIPNumber:     strPtr("SIP-001"),
		SIPExpiryDate: strPtr("2026-12-01"),
		STRExpiryDate: nil, // lifetime STR
	}
	ok, _, code := CheckPracticeLegalEligibility(expired, target)
	if ok || code != "SIP_EXPIRED" {
		t.Fatalf("expected SIP_EXPIRED block, got ok=%v code=%s", ok, code)
	}

	// Active SIP with lifetime STR must pass
	validLifetime := &domain.MedicalPractitionerDetail{
		IsDoctor:      true,
		SIPNumber:     strPtr("SIP-002"),
		SIPExpiryDate: strPtr("2027-06-30"),
		STRExpiryDate: nil,
	}
	ok, _, code = CheckPracticeLegalEligibility(validLifetime, target)
	if !ok || code != "VALID" {
		t.Fatalf("expected VALID for lifetime STR + active SIP, got ok=%v code=%s", ok, code)
	}

	// Expired termed STR must be blocked even if SIP is missing/checked
	expiredSTR := &domain.MedicalPractitionerDetail{
		IsTherapist:   true,
		SIPNumber:     strPtr("SIP-003"),
		SIPExpiryDate: strPtr("2027-01-01"),
		STRExpiryDate: strPtr("2026-11-30"),
	}
	ok, _, code = CheckPracticeLegalEligibility(expiredSTR, target)
	if ok || code != "STR_EXPIRED" {
		t.Fatalf("expected STR_EXPIRED block, got ok=%v code=%s", ok, code)
	}
}

func TestShiftsOverlapCrossOutletAndOvernight(t *testing.T) {
	// Case 1: Same day overlapping shifts across Outlet 1 and Outlet 2 -> overlap!
	existing := []domain.WorkSchedule{
		{
			ID:          "sched-1",
			OutletID:    1,
			WorkDate:    "2026-12-10",
			ShiftStart:  strPtr("09:00:00"),
			ShiftEnd:    strPtr("17:00:00"),
			IsOvernight: false,
		},
	}
	candOverlap := domain.WorkSchedule{
		ID:          "sched-2",
		OutletID:    2,
		WorkDate:    "2026-12-10",
		ShiftStart:  strPtr("14:00:00"),
		ShiftEnd:    strPtr("21:00:00"),
		IsOvernight: false,
	}
	if err := CheckScheduleOverlap(candOverlap, existing); !errors.Is(err, domain.ErrShiftOverlap) {
		t.Fatalf("expected ErrShiftOverlap across outlets, got %v", err)
	}

	// Case 2: Adjacent non-overlapping shifts (09:00-13:00 and 13:00-18:00) -> allowed!
	morningOnly := []domain.WorkSchedule{
		{
			ID:         "sched-3",
			OutletID:   1,
			WorkDate:   "2026-12-10",
			ShiftStart: strPtr("09:00:00"),
			ShiftEnd:   strPtr("13:00:00"),
		},
	}
	afternoon := domain.WorkSchedule{
		ID:         "sched-4",
		OutletID:   2,
		WorkDate:   "2026-12-10",
		ShiftStart: strPtr("13:00:00"),
		ShiftEnd:   strPtr("18:00:00"),
	}
	if err := CheckScheduleOverlap(afternoon, morningOnly); err != nil {
		t.Fatalf("expected adjacent shift to be allowed, got %v", err)
	}

	// Case 3: Overnight shift on Dec 10 (22:00 -> 06:00 Dec 11) overlaps morning shift on Dec 11 (05:00 -> 12:00)
	overnight := []domain.WorkSchedule{
		{
			ID:          "sched-5",
			OutletID:    1,
			WorkDate:    "2026-12-10",
			ShiftStart:  strPtr("22:00:00"),
			ShiftEnd:    strPtr("06:00:00"),
			IsOvernight: true,
		},
	}
	nextMorning := domain.WorkSchedule{
		ID:         "sched-6",
		OutletID:   2,
		WorkDate:   "2026-12-11",
		ShiftStart: strPtr("05:00:00"),
		ShiftEnd:   strPtr("12:00:00"),
	}
	if err := CheckScheduleOverlap(nextMorning, overnight); !errors.Is(err, domain.ErrShiftOverlap) {
		t.Fatalf("expected ErrShiftOverlap with overnight shift, got %v", err)
	}
}

func TestComputeRecommendedPTKPAndGeofence(t *testing.T) {
	families := []domain.EmployeeFamily{
		{Relation: "SPOUSE", IsTaxDependent: true},
		{Relation: "CHILD", IsTaxDependent: true},
		{Relation: "CHILD", IsTaxDependent: true},
		{Relation: "CHILD", IsTaxDependent: true},
		{Relation: "CHILD", IsTaxDependent: true}, // 4th child capped at 3
	}
	if got := ComputeRecommendedPTKP("MARRIED", families); got != "K/3" {
		t.Fatalf("expected K/3, got %s", got)
	}
	if got := ComputeRecommendedPTKP("SINGLE", nil); got != "TK/0" {
		t.Fatalf("expected TK/0, got %s", got)
	}

	// Same coordinate -> 0m; ~111m per 0.001 deg latitude
	if d := HaversineMeters(-6.200000, 106.816666, -6.200000, 106.816666); d > 0.1 {
		t.Fatalf("expected ~0m distance, got %.2f", d)
	}
	if d := HaversineMeters(-6.200000, 106.816666, -6.201000, 106.816666); d < 100 || d > 120 {
		t.Fatalf("expected ~111m distance for 0.001 deg lat, got %.2f", d)
	}
}
