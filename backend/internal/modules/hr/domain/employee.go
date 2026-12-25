package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Core Employee & PII (SSOT)
type Employee struct {
	ID               string    `json:"id"`
	EmployeeNumber   string    `json:"employee_number"`
	UserID           *string   `json:"user_id"`
	Username         *string   `json:"username,omitempty"`
	CompanyID        int       `json:"company_id"`
	CompanyName      *string   `json:"company_name,omitempty"`
	HomeOutletID     *int      `json:"home_outlet_id"`
	HomeOutletCode   *string   `json:"home_outlet_code,omitempty"`
	HomeOutletName   *string   `json:"home_outlet_name,omitempty"`
	FullName         string    `json:"full_name"`
	LegalName        *string   `json:"legal_name"`
	Nickname         *string   `json:"nickname"`
	BirthDate        *string   `json:"birth_date"`
	Gender           *string   `json:"gender"`
	MaritalStatus    *string   `json:"marital_status"`
	PhotoURL         *string   `json:"photo_url"`
	ImageURLPerson   *string   `json:"image_url_person"`
	Email            *string   `json:"email"`
	PhoneNumber      *string   `json:"phone_number"`
	EmploymentStatus string    `json:"employment_status"`
	JoinedAt         *string   `json:"joined_at"`
	ResignedAt       *string   `json:"resigned_at"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type EmployeePersonalDetail struct {
	ID                    string    `json:"id"`
	EmployeeID            string    `json:"employee_id"`
	NIK                   *string   `json:"nik"`
	NPWP                  *string   `json:"npwp"`
	BPJSKesehatanNo       *string   `json:"bpjs_kesehatan_no"`
	BPJSKetenagakerjaanNo *string   `json:"bpjs_ketenagakerjaan_no"`
	BankID                *int      `json:"bank_id"`
	BankName              *string   `json:"bank_name,omitempty"`
	BankAccountNumber     *string   `json:"bank_account_number"`
	BankAccountName       *string   `json:"bank_account_name"`
	EmergencyContactName  *string   `json:"emergency_contact_name"`
	EmergencyContactPhone *string   `json:"emergency_contact_phone"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type EmployeeAddress struct {
	ID          string    `json:"id"`
	EmployeeID  string    `json:"employee_id"`
	AddressType string    `json:"address_type"`
	RegionID    *int      `json:"region_id"`
	RegionName  *string   `json:"region_name,omitempty"`
	Address     string    `json:"address"`
	PostalCode  *string   `json:"postal_code"`
	IsPrimary   bool      `json:"is_primary"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type EmployeeFamily struct {
	ID                 string    `json:"id"`
	EmployeeID         string    `json:"employee_id"`
	Relation           string    `json:"relation"`
	FullName           string    `json:"full_name"`
	BirthDate          *string   `json:"birth_date"`
	NIK                *string   `json:"nik"`
	Phone              *string   `json:"phone"`
	IsTaxDependent     bool      `json:"is_tax_dependent"`
	IsEmergencyContact bool      `json:"is_emergency_contact"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type JobPosition struct {
	ID             int       `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	DepartmentID   *int      `json:"department_id"`
	DepartmentName *string   `json:"department_name,omitempty"`
	JobCategory    string    `json:"job_category"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type JobLevel struct {
	ID         int       `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	LevelOrder int16     `json:"level_order"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type EmploymentType struct {
	ID              int       `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	IsContractBased bool      `json:"is_contract_based"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
}

type EmployeeAssignment struct {
	ID            string    `json:"id"`
	EmployeeID    string    `json:"employee_id"`
	OutletID      int       `json:"outlet_id"`
	OutletCode    *string   `json:"outlet_code,omitempty"`
	OutletName    *string   `json:"outlet_name,omitempty"`
	PositionID    int       `json:"position_id"`
	PositionName  *string   `json:"position_name,omitempty"`
	JobLevelID    *int      `json:"job_level_id"`
	JobLevelName  *string   `json:"job_level_name,omitempty"`
	IsPrimary     bool      `json:"is_primary"`
	EffectiveFrom string    `json:"effective_from"`
	EffectiveTo   *string   `json:"effective_to"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type EmployeeContract struct {
	ID                 string    `json:"id"`
	EmployeeID         string    `json:"employee_id"`
	EmployeeName       *string   `json:"employee_name,omitempty"`
	EmploymentTypeID   int       `json:"employment_type_id"`
	EmploymentTypeName *string   `json:"employment_type_name,omitempty"`
	ContractNumber     *string   `json:"contract_number"`
	StartDate          string    `json:"start_date"`
	EndDate            *string   `json:"end_date"`
	RenewalCount       int       `json:"renewal_count"`
	Status             string    `json:"status"`
	DocumentURL        *string   `json:"document_url"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Medical Compliance & Credentials
type MedicalComplianceFilter struct {
	Search string
	Status string
}

type MedicalPractitionerDetail struct {
	ID            string    `json:"id"`
	EmployeeID    string    `json:"employee_id"`
	EmployeeName  *string   `json:"employee_name,omitempty"`
	EmployeeNo    *string   `json:"employee_number,omitempty"`
	STRNumber     *string   `json:"str_number"`
	STRExpiryDate *string   `json:"str_expiry_date"`
	SIPNumber     *string   `json:"sip_number"`
	SIPExpiryDate *string   `json:"sip_expiry_date"`
	SpecialtyID   *int      `json:"specialty_id"`
	SpecialtyName *string   `json:"specialty_name,omitempty"`
	IsDoctor      bool      `json:"is_doctor"`
	IsTherapist   bool      `json:"is_therapist"`
	AlertLevel    string    `json:"alert_level,omitempty"`
	DaysUntilSIP  *int      `json:"days_until_sip,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type PractitionerScheduleConfig struct {
	ID             string           `json:"id"`
	EmployeeID     string           `json:"employee_id"`
	EmployeeName   *string          `json:"employee_name,omitempty"`
	OutletID       int              `json:"outlet_id"`
	OutletName     *string          `json:"outlet_name,omitempty"`
	MaxDailySlots  int              `json:"max_daily_slots"`
	MaxWeeklyHours *decimal.Decimal `json:"max_weekly_hours"`
	DayOfWeek      *int16           `json:"day_of_week"`
	StartTime      *string          `json:"start_time"`
	EndTime        *string          `json:"end_time"`
	IsActive       bool             `json:"is_active"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

type EmployeeCertification struct {
	ID                string    `json:"id"`
	EmployeeID        string    `json:"employee_id"`
	CertificateName   string    `json:"certificate_name"`
	Issuer            *string   `json:"issuer"`
	CertificateNumber *string   `json:"certificate_number"`
	IssuedAt          *string   `json:"issued_at"`
	ExpiryDate        *string   `json:"expiry_date"`
	DocumentURL       *string   `json:"document_url"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type EmployeeEducation struct {
	ID              string    `json:"id"`
	EmployeeID      string    `json:"employee_id"`
	InstitutionName string    `json:"institution_name"`
	Degree          *string   `json:"degree"`
	Major           *string   `json:"major"`
	StartYear       *int16    `json:"start_year"`
	EndYear         *int16    `json:"end_year"`
	IsGraduated     bool      `json:"is_graduated"`
	CreatedAt       time.Time `json:"created_at"`
}

type EmployeeWorkExperience struct {
	ID          string    `json:"id"`
	EmployeeID  string    `json:"employee_id"`
	CompanyName string    `json:"company_name"`
	Position    string    `json:"position_title"`
	StartDate   string    `json:"start_date"`
	EndDate     *string   `json:"end_date"`
	Description *string   `json:"notes,omitempty"`
	IsCurrent   bool      `json:"is_current"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type EmployeeScheduleConfig struct {
	ID               string           `json:"id"`
	EmployeeID       string           `json:"employee_id"`
	EmployeeName     *string          `json:"employee_name,omitempty"`
	OutletID         int              `json:"outlet_id"`
	OutletName       *string          `json:"outlet_name,omitempty"`
	WorkDaysPerWeek  int16            `json:"work_days_per_week"`
	WorkDays         []int16          `json:"work_days"`
	MaxWeeklyHours   *decimal.Decimal `json:"max_weekly_hours"`
	DefaultStartTime *string          `json:"default_start_time"`
	DefaultEndTime   *string          `json:"default_end_time"`
	IsFlexibleShift  bool             `json:"is_flexible_shift"`
	EffectiveFrom    string           `json:"effective_from"`
	EffectiveTo      *string          `json:"effective_to"`
	IsActive         bool             `json:"is_active"`
	Notes            *string          `json:"notes"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

type PractitionerEligibilityResult struct {
	Eligible        bool                         `json:"eligible"`
	Reason          string                       `json:"reason"`
	EmployeeID      string                       `json:"employee_id"`
	TargetDate      string                       `json:"target_date"`
	OutletID        *int                         `json:"outlet_id,omitempty"`
	SIPLegalStatus  string                       `json:"sip_legal_status"`
	OnLeave         bool                         `json:"on_leave"`
	ScheduledShifts []WorkSchedule               `json:"scheduled_shifts"`
	CapacityConfigs []PractitionerScheduleConfig `json:"capacity_configs"`
}

// Compensation, Performance & Offboarding
type SalaryGrade struct {
	ID           int             `json:"id"`
	Code         string          `json:"code"`
	PositionID   *int            `json:"position_id"`
	PositionName *string         `json:"position_name,omitempty"`
	JobLevelID   *int            `json:"job_level_id"`
	JobLevelName *string         `json:"job_level_name,omitempty"`
	MinSalary    decimal.Decimal `json:"min_salary"`
	MaxSalary    decimal.Decimal `json:"max_salary"`
	CurrencyID   *int            `json:"currency_id"`
	IsActive     bool            `json:"is_active"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type EmployeeSalary struct {
	ID            string          `json:"id"`
	EmployeeID    string          `json:"employee_id"`
	SalaryGradeID *int            `json:"salary_grade_id"`
	BasicSalary   decimal.Decimal `json:"basic_salary"`
	CurrencyID    *int            `json:"currency_id"`
	EffectiveFrom string          `json:"effective_from"`
	EffectiveTo   *string         `json:"effective_to"`
	IsActive      bool            `json:"is_active"`
	SoftWarning   *string         `json:"soft_warning,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type AllowanceType struct {
	ID                int       `json:"id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	AllowanceCategory string    `json:"allowance_category"`
	IsTaxable         bool      `json:"is_taxable"`
	IsActive          bool      `json:"is_active"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type EmployeeAllowance struct {
	ID                string          `json:"id"`
	EmployeeID        string          `json:"employee_id"`
	AllowanceTypeID   int             `json:"allowance_type_id"`
	AllowanceTypeCode *string         `json:"allowance_type_code,omitempty"`
	AllowanceTypeName *string         `json:"allowance_type_name,omitempty"`
	IsTaxable         bool            `json:"is_taxable"`
	Amount            decimal.Decimal `json:"amount"`
	CurrencyID        *int            `json:"currency_id"`
	EffectiveFrom     string          `json:"effective_from"`
	EffectiveTo       *string         `json:"effective_to"`
	IsActive          bool            `json:"is_active"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type CommissionEligibilityRule struct {
	ID              int             `json:"id"`
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	RoleType        string          `json:"role_type"`
	PositionID      *int            `json:"position_id"`
	PositionName    *string         `json:"position_name,omitempty"`
	MinTenureMonths int             `json:"min_tenure_months"`
	MinTargetAmount decimal.Decimal `json:"min_target_amount"`
	IsActive        bool            `json:"is_active"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type PerformanceAppraisal struct {
	ID                 string           `json:"id"`
	EmployeeID         string           `json:"employee_id"`
	ReviewerEmployeeID *string          `json:"reviewer_employee_id"`
	ReviewerName       *string          `json:"reviewer_name,omitempty"`
	AppraisalPeriod    string           `json:"appraisal_period"`
	Score              *decimal.Decimal `json:"score"`
	Rating             *string          `json:"rating"`
	Notes              *string          `json:"notes"`
	ReviewedAt         *time.Time       `json:"reviewed_at"`
	CreatedAt          time.Time        `json:"created_at"`
}

type DisciplinaryAction struct {
	ID                 string    `json:"id"`
	EmployeeID         string    `json:"employee_id"`
	ActionType         string    `json:"action_type"`
	Reason             string    `json:"reason"`
	ActionDate         string    `json:"action_date"`
	IssuedByEmployeeID *string   `json:"issued_by_employee_id"`
	IssuedByName       *string   `json:"issued_by_name,omitempty"`
	DocumentURL        *string   `json:"document_url"`
	CreatedAt          time.Time `json:"created_at"`
}

type TerminationReason struct {
	ID             int       `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	ReasonCategory string    `json:"reason_category"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

type EmployeeTermination struct {
	ID                  string          `json:"id"`
	EmployeeID          string          `json:"employee_id"`
	EmployeeName        *string         `json:"employee_name,omitempty"`
	TerminationReasonID int             `json:"termination_reason_id"`
	ReasonName          *string         `json:"reason_name,omitempty"`
	ReasonCategory      *string         `json:"reason_category,omitempty"`
	TerminationDate     string          `json:"termination_date"`
	LastWorkingDate     string          `json:"last_working_date"`
	SeveranceAmount     decimal.Decimal `json:"severance_amount"`
	HandoverNotes       *string         `json:"handover_notes"`
	ExitClearanceStatus string          `json:"exit_clearance_status"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

// Composite Employee Workspace View & Requests
type EmployeeProfileBundle struct {
	Employee                    Employee                     `json:"employee"`
	Personal                    *EmployeePersonalDetail      `json:"personal_detail"`
	Addresses                   []EmployeeAddress            `json:"addresses"`
	Families                    []EmployeeFamily             `json:"families"`
	RecommendedPTKP             string                       `json:"recommended_ptkp"`
	Assignments                 []EmployeeAssignment         `json:"assignments"`
	Contracts                   []EmployeeContract           `json:"contracts"`
	Medical                     *MedicalPractitionerDetail   `json:"medical_detail"`
	Certifications              []EmployeeCertification      `json:"certifications"`
	Educations                  []EmployeeEducation          `json:"educations"`
	WorkExperiences             []EmployeeWorkExperience     `json:"work_experiences"`
	EmployeeScheduleConfigs     []EmployeeScheduleConfig     `json:"employee_schedule_configs"`
	PractitionerScheduleConfigs []PractitionerScheduleConfig `json:"practitioner_schedule_configs"`
	ActiveSalary                *EmployeeSalary              `json:"active_salary"`
	Salaries                    []EmployeeSalary             `json:"salaries"`
	Allowances                  []EmployeeAllowance          `json:"allowances"`
	Appraisals                  []PerformanceAppraisal       `json:"appraisals"`
	Disciplinary                []DisciplinaryAction         `json:"disciplinary_actions"`
	Termination                 *EmployeeTermination         `json:"termination"`
}

type ListEmployeeFilter struct {
	Search           string
	CompanyID        *int
	OutletID         *int
	EmploymentStatus string
	IsActive         *bool
	JoinedFrom       string // YYYY-MM-DD
	JoinedTo         string // YYYY-MM-DD
	EndDateType      string // "CONTRACT" | "TERMINATION"
	EndFrom          string // YYYY-MM-DD
	EndTo            string // YYYY-MM-DD
	SortBy           string
	SortOrder        string
	Page             int
	Limit            int
}

type UpsertEmployeeRequest struct {
	EmployeeNumber   string  `json:"employee_number"`
	UserID           *string `json:"user_id"`
	CompanyID        int     `json:"company_id"`
	HomeOutletID     *int    `json:"home_outlet_id"`
	FullName         string  `json:"full_name"`
	LegalName        *string `json:"legal_name"`
	Nickname         *string `json:"nickname"`
	Email            *string `json:"email"`
	PhoneNumber      *string `json:"phone_number"`
	BirthDate        *string `json:"birth_date"`
	Gender           *string `json:"gender"`
	MaritalStatus    *string `json:"marital_status"`
	PhotoURL         *string `json:"photo_url"`
	ImageURLPerson   *string `json:"image_url_person"`
	EmploymentStatus string  `json:"employment_status"`
	JoinedAt         *string `json:"joined_at"`
	IsActive         *bool   `json:"is_active"`
}

type UpsertPersonalDetailRequest struct {
	NIK                   *string `json:"nik"`
	NPWP                  *string `json:"npwp"`
	BPJSKesehatanNo       *string `json:"bpjs_kesehatan_no"`
	BPJSKetenagakerjaanNo *string `json:"bpjs_ketenagakerjaan_no"`
	BankID                *int    `json:"bank_id"`
	BankAccountNumber     *string `json:"bank_account_number"`
	BankAccountName       *string `json:"bank_account_name"`
	EmergencyContactName  *string `json:"emergency_contact_name"`
	EmergencyContactPhone *string `json:"emergency_contact_phone"`
}

type UpsertAddressRequest struct {
	AddressType string  `json:"address_type"`
	RegionID    *int    `json:"region_id"`
	Address     string  `json:"address"`
	PostalCode  *string `json:"postal_code"`
	IsPrimary   bool    `json:"is_primary"`
}

type UpsertFamilyRequest struct {
	Relation           string  `json:"relation"`
	FullName           string  `json:"full_name"`
	BirthDate          *string `json:"birth_date"`
	NIK                *string `json:"nik"`
	Phone              *string `json:"phone"`
	IsTaxDependent     bool    `json:"is_tax_dependent"`
	IsEmergencyContact bool    `json:"is_emergency_contact"`
}

type UpsertJobPositionRequest struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	DepartmentID *int   `json:"department_id"`
	JobCategory  string `json:"job_category"`
	IsActive     *bool  `json:"is_active"`
}

type UpsertJobLevelRequest struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	LevelOrder int16  `json:"level_order"`
	IsActive   *bool  `json:"is_active"`
}

type UpsertEmploymentTypeRequest struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	IsContractBased bool   `json:"is_contract_based"`
	IsActive        *bool  `json:"is_active"`
}

type UpsertAssignmentRequest struct {
	OutletID      int     `json:"outlet_id"`
	PositionID    int     `json:"position_id"`
	JobLevelID    *int    `json:"job_level_id"`
	IsPrimary     bool    `json:"is_primary"`
	EffectiveFrom string  `json:"effective_from"`
	EffectiveTo   *string `json:"effective_to"`
	IsActive      *bool   `json:"is_active"`
}

type UpsertContractRequest struct {
	EmploymentTypeID int     `json:"employment_type_id"`
	ContractNumber   *string `json:"contract_number"`
	StartDate        string  `json:"start_date"`
	EndDate          *string `json:"end_date"`
	Status           string  `json:"status"`
	DocumentURL      *string `json:"document_url"`
	RenewFromID      *string `json:"renew_from_id"`
}

type UpsertMedicalDetailRequest struct {
	STRNumber     *string `json:"str_number"`
	STRExpiryDate *string `json:"str_expiry_date"`
	SIPNumber     *string `json:"sip_number"`
	SIPExpiryDate *string `json:"sip_expiry_date"`
	SpecialtyID   *int    `json:"specialty_id"`
	IsDoctor      bool    `json:"is_doctor"`
	IsTherapist   bool    `json:"is_therapist"`
}

type UpsertScheduleConfigRequest struct {
	EmployeeID     string           `json:"employee_id"`
	OutletID       int              `json:"outlet_id"`
	MaxDailySlots  int              `json:"max_daily_slots"`
	MaxWeeklyHours *decimal.Decimal `json:"max_weekly_hours"`
	DayOfWeek      *int16           `json:"day_of_week"`
	StartTime      *string          `json:"start_time"`
	EndTime        *string          `json:"end_time"`
	IsActive       *bool            `json:"is_active"`
}

type UpsertCertificationRequest struct {
	CertificateName   string  `json:"certificate_name"`
	Issuer            *string `json:"issuer"`
	CertificateNumber *string `json:"certificate_number"`
	IssuedAt          *string `json:"issued_at"`
	ExpiryDate        *string `json:"expiry_date"`
	DocumentURL       *string `json:"document_url"`
}

type UpsertEducationRequest struct {
	InstitutionName string  `json:"institution_name"`
	Degree          *string `json:"degree"`
	Major           *string `json:"major"`
	StartYear       *int16  `json:"start_year"`
	EndYear         *int16  `json:"end_year"`
	IsGraduated     *bool   `json:"is_graduated"`
}

type UpsertWorkExperienceRequest struct {
	CompanyName string  `json:"company_name"`
	Position    string  `json:"position_title"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date"`
	Description *string `json:"notes"`
	IsCurrent   bool    `json:"is_current"`
}

type UpsertEmployeeScheduleConfigRequest struct {
	EmployeeID       string           `json:"employee_id"`
	OutletID         int              `json:"outlet_id"`
	WorkDaysPerWeek  int16            `json:"work_days_per_week"`
	WorkDays         []int16          `json:"work_days"`
	MaxWeeklyHours   *decimal.Decimal `json:"max_weekly_hours"`
	DefaultStartTime *string          `json:"default_start_time"`
	DefaultEndTime   *string          `json:"default_end_time"`
	IsFlexibleShift  bool             `json:"is_flexible_shift"`
	EffectiveFrom    string           `json:"effective_from"`
	EffectiveTo      *string          `json:"effective_to"`
	IsActive         *bool            `json:"is_active"`
	Notes            *string          `json:"notes"`
}

type UpsertSalaryGradeRequest struct {
	Code       string          `json:"code"`
	PositionID *int            `json:"position_id"`
	JobLevelID *int            `json:"job_level_id"`
	MinSalary  decimal.Decimal `json:"min_salary"`
	MaxSalary  decimal.Decimal `json:"max_salary"`
	CurrencyID *int            `json:"currency_id"`
	IsActive   *bool           `json:"is_active"`
}

type UpsertEmployeeSalaryRequest struct {
	SalaryGradeID *int            `json:"salary_grade_id"`
	BasicSalary   decimal.Decimal `json:"basic_salary"`
	CurrencyID    *int            `json:"currency_id"`
	EffectiveFrom string          `json:"effective_from"`
	EffectiveTo   *string         `json:"effective_to"`
	IsActive      *bool           `json:"is_active"`
}

type UpsertAllowanceTypeRequest struct {
	Code              string `json:"code"`
	Name              string `json:"name"`
	AllowanceCategory string `json:"allowance_category"`
	IsTaxable         *bool  `json:"is_taxable"`
	IsActive          *bool  `json:"is_active"`
}

type UpsertEmployeeAllowanceRequest struct {
	AllowanceTypeID int             `json:"allowance_type_id"`
	Amount          decimal.Decimal `json:"amount"`
	CurrencyID      *int            `json:"currency_id"`
	EffectiveFrom   string          `json:"effective_from"`
	EffectiveTo     *string         `json:"effective_to"`
	IsActive        *bool           `json:"is_active"`
}

type UpsertCommissionRuleRequest struct {
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	RoleType        string          `json:"role_type"`
	PositionID      *int            `json:"position_id"`
	MinTenureMonths int             `json:"min_tenure_months"`
	MinTargetAmount decimal.Decimal `json:"min_target_amount"`
	IsActive        *bool           `json:"is_active"`
}

type CreateAppraisalRequest struct {
	ReviewerEmployeeID *string          `json:"reviewer_employee_id"`
	AppraisalPeriod    string           `json:"appraisal_period"`
	Score              *decimal.Decimal `json:"score"`
	Rating             *string          `json:"rating"`
	Notes              *string          `json:"notes"`
}

type CreateDisciplinaryRequest struct {
	ActionType         string  `json:"action_type"`
	Reason             string  `json:"reason"`
	ActionDate         string  `json:"action_date"`
	IssuedByEmployeeID *string `json:"issued_by_employee_id"`
	DocumentURL        *string `json:"document_url"`
}

type UpsertTerminationReasonRequest struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	ReasonCategory string `json:"reason_category"`
	IsActive       *bool  `json:"is_active"`
}

type UpsertTerminationRequest struct {
	TerminationReasonID int             `json:"termination_reason_id"`
	TerminationDate     string          `json:"termination_date"`
	LastWorkingDate     string          `json:"last_working_date"`
	SeveranceAmount     decimal.Decimal `json:"severance_amount"`
	HandoverNotes       *string         `json:"handover_notes"`
	ExitClearanceStatus string          `json:"exit_clearance_status"`
}

type EmployeeStatusSummary struct {
	Total      int64 `json:"total"`
	Active     int64 `json:"active"`
	Probation  int64 `json:"probation"`
	OnLeave    int64 `json:"on_leave"`
	Resigned   int64 `json:"resigned"`
	Terminated int64 `json:"terminated"`
	Retired    int64 `json:"retired"`
}