package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/hr/domain"
	"github.com/username/project-erp/backend/internal/modules/hr/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type MedicalHandler struct {
	svc *service.MedicalService
}

func NewMedicalHandler(svc *service.MedicalService) *MedicalHandler {
	return &MedicalHandler{svc: svc}
}

func (h *MedicalHandler) ListMedicalDetails(c echo.Context) error {
	status := strings.ToUpper(strings.TrimSpace(c.QueryParam("status")))
	switch status {
	case "", "VALID", "ACTIVE", "EXPIRING_SOON", "EXPIRED", "MISSING", "INCOMPLETE":
	default:
		return response.Error(c, http.StatusBadRequest, "Parameter status STR/SIP tidak valid", "INVALID_FILTER")
	}

	items, err := h.svc.ListMedicalDetails(c.Request().Context(), domain.MedicalComplianceFilter{
		Search: c.QueryParam("search"),
		Status: status,
	})
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Daftar legalitas STR/SIP tenaga medis berhasil dimuat", items)
}

func (h *MedicalHandler) UpsertMedicalDetail(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertMedicalDetailRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON legalitas medis tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpsertMedicalDetail(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data legalitas STR/SIP berhasil disimpan", res)
}

func (h *MedicalHandler) CheckPractitionerEligibility(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	targetDate := strings.TrimSpace(c.QueryParam("target_date"))
	if targetDate == "" {
		targetDate = time.Now().Format("2006-01-02")
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}

	res, err := h.svc.CheckPractitionerEligibility(c.Request().Context(), id, targetDate, outletID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Hasil pengecekan kelayakan praktik tenaga medis", res)
}

func (h *MedicalHandler) ListScheduleConfigs(c echo.Context) error {
	empID, err := parseOptionalUUIDQuery(c, "employee_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter employee_id harus UUID valid", "INVALID_UUID")
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "Parameter outlet_id harus bilangan positif", "INVALID_FILTER")
	}
	items, err := h.svc.ListScheduleConfigs(c.Request().Context(), empID, outletID)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Konfigurasi kuota praktik berhasil dimuat", items)
}

func (h *MedicalHandler) CreateScheduleConfig(c echo.Context) error {
	var req domain.UpsertScheduleConfigRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kuota praktik tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateScheduleConfig(service.WithActor(c.Request().Context(), actorFrom(c)), req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Aturan kuota praktik berhasil disimpan", item)
}

func (h *MedicalHandler) UpdateScheduleConfig(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID konfigurasi jadwal harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertScheduleConfigRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON konfigurasi jadwal tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateScheduleConfig(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Konfigurasi kuota praktik berhasil diperbarui", item)
}

func (h *MedicalHandler) DeleteScheduleConfig(c echo.Context) error {
	cfgID, err := parseUUIDParam(c, "configId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID konfigurasi harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteScheduleConfig(service.WithActor(c.Request().Context(), actorFrom(c)), cfgID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Aturan kuota praktik berhasil dihapus", nil)
}

func (h *MedicalHandler) CreateCertification(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertCertificationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON sertifikasi tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateCertification(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Sertifikat keahlian berhasil ditambahkan", item)
}

func (h *MedicalHandler) CreateEducation(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEducationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pendidikan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateEducation(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Riwayat pendidikan berhasil ditambahkan", item)
}

func (h *MedicalHandler) DeleteMedicalDetail(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteMedicalDetail(service.WithActor(c.Request().Context(), actorFrom(c)), empID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data medis praktisi berhasil dihapus", nil)
}

func (h *MedicalHandler) UpdateCertification(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	certID, err := parseUUIDParam(c, "certId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID sertifikasi harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertCertificationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON sertifikasi tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateCertification(service.WithActor(c.Request().Context(), actorFrom(c)), empID, certID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Sertifikasi berhasil diperbarui", item)
}
func (h *MedicalHandler) DeleteCertification(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	certID, err := parseUUIDParam(c, "certId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID sertifikasi harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteCertification(service.WithActor(c.Request().Context(), actorFrom(c)), empID, certID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Sertifikasi berhasil dihapus", nil)
}
func (h *MedicalHandler) UpdateEducation(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	eduID, err := parseUUIDParam(c, "eduId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pendidikan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEducationRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON pendidikan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateEducation(service.WithActor(c.Request().Context(), actorFrom(c)), empID, eduID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pendidikan berhasil diperbarui", item)
}
func (h *MedicalHandler) DeleteEducation(c echo.Context) error {
	empID, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	eduID, err := parseUUIDParam(c, "eduId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID pendidikan harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteEducation(service.WithActor(c.Request().Context(), actorFrom(c)), empID, eduID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Pendidikan berhasil dihapus", nil)
}
