package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type EmployeeHandler struct {
	svc *service.EmployeeService
}

func NewEmployeeHandler(svc *service.EmployeeService) *EmployeeHandler {
	return &EmployeeHandler{svc: svc}
}

func (h *EmployeeHandler) ListEmployees(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	compID, err := parseOptionalIntQuery(c, "company_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter company_id harus bilangan positif", "INVALID_FILTER")
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	// If outlet header is set and no explicit outlet_id filter is provided, honor OUTLET/SELF scope.
	if outletID == nil {
		if authCtx, ok := iam.GetAuthContext(c); ok && authCtx.EffectiveScope != iam.ScopeGlobal && authCtx.OutletID != nil {
			outletID = authCtx.OutletID
		}
	}

	var isActivePtr *bool
	if raw := strings.TrimSpace(c.QueryParam("is_active")); raw != "" {
		b, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return response.Error(c, http.StatusBadRequest, "Parameter is_active harus true/false", "INVALID_FILTER")
		}
		isActivePtr = &b
	}

	items, meta, err := h.svc.ListEmployees(c.Request().Context(), domain.ListEmployeeFilter{
		Search:           c.QueryParam("search"),
		CompanyID:        compID,
		OutletID:         outletID,
		EmploymentStatus: c.QueryParam("employment_status"),
		IsActive:         isActivePtr,
		SortBy:           c.QueryParam("sort_by"),
		SortOrder:        c.QueryParam("sort_order"),
		Page:             page,
		Limit:            limit,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar karyawan berhasil dimuat", items, meta)
}

func (h *EmployeeHandler) GetEmployeeProfile(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	bundle, err := h.svc.GetEmployeeProfileBundle(c.Request().Context(), id)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Profil lengkap karyawan berhasil dimuat", bundle)
}

func (h *EmployeeHandler) CreateEmployee(c echo.Context) error {
	var req domain.UpsertEmployeeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON karyawan tidak valid", "INVALID_JSON")
	}
	emp, err := h.svc.CreateEmployee(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Karyawan baru berhasil didaftarkan", emp)
}

func (h *EmployeeHandler) UpdateEmployee(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON update karyawan tidak valid", "INVALID_JSON")
	}
	emp, err := h.svc.UpdateEmployee(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data karyawan berhasil diperbarui", emp)
}

func (h *EmployeeHandler) UpsertPersonalDetail(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertPersonalDetailRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON PII tidak valid", "INVALID_JSON")
	}
	detail, err := h.svc.UpsertPersonalDetail(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data PII & rekening bank karyawan berhasil disimpan", detail)
}

func (h *EmployeeHandler) CreateAddress(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertAddressRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON alamat tidak valid", "INVALID_JSON")
	}
	addr, err := h.svc.CreateAddress(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Alamat karyawan berhasil ditambahkan", addr)
}


func (h *EmployeeHandler) UpdateAddress(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil { return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID") }
	addressID, err := parseUUIDParam(c, "addressId")
	if err != nil { return response.Error(c, http.StatusBadRequest, "ID alamat harus UUID valid", "INVALID_UUID") }
	var req domain.UpsertAddressRequest
	if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON alamat tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateAddress(service.WithActor(c.Request().Context(), actorFrom(c)), id, addressID, req)
	if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Alamat karyawan berhasil diperbarui", res)
}
func (h *EmployeeHandler) DeleteAddress(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	addrID, err := parseUUIDParam(c, "addressId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID alamat harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteAddress(c.Request().Context(), empID, addrID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Alamat karyawan berhasil dihapus", nil)
}

func (h *EmployeeHandler) CreateFamily(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertFamilyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keluarga tidak valid", "INVALID_JSON")
	}
	fam, err := h.svc.CreateFamily(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Anggota keluarga berhasil ditambahkan", fam)
}


func (h *EmployeeHandler) UpdateFamily(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil { return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID") }
	familyID, err := parseUUIDParam(c, "familyId")
	if err != nil { return response.Error(c, http.StatusBadRequest, "ID keluarga harus UUID valid", "INVALID_UUID") }
	var req domain.UpsertFamilyRequest
	if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON keluarga tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateFamily(service.WithActor(c.Request().Context(), actorFrom(c)), id, familyID, req)
	if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Data keluarga karyawan berhasil diperbarui", res)
}
func (h *EmployeeHandler) DeleteFamily(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	famID, err := parseUUIDParam(c, "familyId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID anggota keluarga harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteFamily(c.Request().Context(), empID, famID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data keluarga berhasil dihapus", nil)
}

func (h *EmployeeHandler) ListJobPositions(c echo.Context) error {
	items, err := h.svc.ListJobPositions(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar posisi jabatan berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateJobPosition(c echo.Context) error {
	var req domain.UpsertJobPositionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON posisi tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateJobPosition(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Posisi jabatan berhasil ditambahkan", item)
}

func (h *EmployeeHandler) ListJobLevels(c echo.Context) error {
	items, err := h.svc.ListJobLevels(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar level kepangkatan berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateJobLevel(c echo.Context) error {
	var req domain.UpsertJobLevelRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON level tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateJobLevel(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Level kepangkatan berhasil ditambahkan", item)
}

func (h *EmployeeHandler) ListEmploymentTypes(c echo.Context) error {
	items, err := h.svc.ListEmploymentTypes(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar ikatan kerja berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateEmploymentType(c echo.Context) error {
	var req domain.UpsertEmploymentTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON ikatan kerja tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateEmploymentType(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jenis ikatan kerja berhasil ditambahkan", item)
}

func (h *EmployeeHandler) CreateAssignment(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertAssignmentRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON penugasan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateAssignment(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Penugasan cabang karyawan berhasil disimpan", item)
}

func (h *EmployeeHandler) ListContracts(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	expDays, err := parseOptionalIntQuery(c, "expiring_within_days")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter expiring_within_days harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.ListContracts(c.Request().Context(), empID, expDays)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar kontrak kerja berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateContract(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertContractRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kontrak tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateContract(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Kontrak kerja berhasil disimpan", item)
}

func (h *EmployeeHandler) ListSalaryGrades(c echo.Context) error {
	items, err := h.svc.ListSalaryGrades(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Matriks grade gaji berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateSalaryGrade(c echo.Context) error {
	var req domain.UpsertSalaryGradeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON grade gaji tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateSalaryGrade(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Grade gaji berhasil ditambahkan", item)
}

func (h *EmployeeHandler) CreateEmployeeSalary(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeSalaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON gaji pokok tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateEmployeeSalary(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Gaji pokok karyawan berhasil ditetapkan", item)
}

func (h *EmployeeHandler) ListAllowanceTypes(c echo.Context) error {
	items, err := h.svc.ListAllowanceTypes(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Katalog jenis tunjangan berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateAllowanceType(c echo.Context) error {
	var req domain.UpsertAllowanceTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON jenis tunjangan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateAllowanceType(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Jenis tunjangan berhasil ditambahkan", item)
}

func (h *EmployeeHandler) CreateEmployeeAllowance(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeAllowanceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON tunjangan karyawan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateEmployeeAllowance(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Tunjangan karyawan berhasil ditambahkan", item)
}

func (h *EmployeeHandler) ListCommissionRules(c echo.Context) error {
	items, err := h.svc.ListCommissionRules(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Aturan kelayakan komisi berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateCommissionRule(c echo.Context) error {
	var req domain.UpsertCommissionRuleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON aturan komisi tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateCommissionRule(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Aturan kelayakan komisi berhasil disimpan", item)
}

func (h *EmployeeHandler) CreateAppraisal(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.CreateAppraisalRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON evaluasi KPI tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateAppraisal(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Evaluasi kinerja KPI berhasil disimpan", item)
}

func (h *EmployeeHandler) CreateDisciplinaryAction(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.CreateDisciplinaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON sanksi disiplin tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateDisciplinaryAction(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Catatan sanksi disiplin berhasil disimpan", item)
}

func (h *EmployeeHandler) ListTerminationReasons(c echo.Context) error {
	items, err := h.svc.ListTerminationReasons(c.Request().Context())
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar alasan berhenti berhasil dimuat", items)
}

func (h *EmployeeHandler) CreateTerminationReason(c echo.Context) error {
	var req domain.UpsertTerminationReasonRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON alasan berhenti tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateTerminationReason(c.Request().Context(), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Alasan berhenti berhasil ditambahkan", item)
}

func (h *EmployeeHandler) UpsertTermination(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertTerminationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON offboarding tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpsertTermination(c.Request().Context(), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data offboarding karyawan berhasil diproses", item)
}

func (h *EmployeeHandler) UpdateJobPosition(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID posisi tidak valid", "INVALID_ID") }
	var req domain.UpsertJobPositionRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON posisi tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateJobPosition(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Posisi berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateJobLevel(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID level tidak valid", "INVALID_ID") }
	var req domain.UpsertJobLevelRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON level tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateJobLevel(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Level jabatan berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateEmploymentType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID ikatan kerja tidak valid", "INVALID_ID") }
	var req domain.UpsertEmploymentTypeRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON ikatan kerja tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateEmploymentType(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Ikatan kerja berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateTerminationReason(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID alasan terminasi tidak valid", "INVALID_ID") }
	var req domain.UpsertTerminationReasonRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON alasan terminasi tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateTerminationReason(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Alasan terminasi berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateSalaryGrade(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID grade gaji tidak valid", "INVALID_ID") }
	var req domain.UpsertSalaryGradeRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON grade gaji tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateSalaryGrade(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Grade gaji berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateAllowanceType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID tipe tunjangan tidak valid", "INVALID_ID") }
	var req domain.UpsertAllowanceTypeRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON tipe tunjangan tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateAllowanceType(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Tipe tunjangan berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateCommissionRule(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id")); if err != nil || id <= 0 { return response.Error(c, http.StatusBadRequest, "ID aturan komisi tidak valid", "INVALID_ID") }
	var req domain.UpsertCommissionRuleRequest; if err := c.Bind(&req); err != nil { return response.Error(c, http.StatusBadRequest, "Format JSON aturan komisi tidak valid", "INVALID_JSON") }
	res, err := h.svc.UpdateCommissionRule(service.WithActor(c.Request().Context(), actorFrom(c)), id, req); if err != nil { return handleError(c, err) }
	return response.JSON(c, http.StatusOK, "Aturan komisi berhasil diperbarui", res)
}
