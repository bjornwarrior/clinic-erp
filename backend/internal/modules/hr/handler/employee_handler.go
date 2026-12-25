package handler

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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

func parsePositiveIntParam(c echo.Context, name string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(c.Param(name)))
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid int")
	}
	return v, nil
}

func parseOptionalDateQuery(c echo.Context, name string) (string, error) {
	v := strings.TrimSpace(c.QueryParam(name))
	if v == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", fmt.Errorf("Parameter %s harus berformat YYYY-MM-DD", name)
	}
	return v, nil
}

func parseEmployeeFilter(c echo.Context) (domain.ListEmployeeFilter, error) {
	compID, err := parseOptionalIntQuery(c, "company_id")
	if err != nil {
		return domain.ListEmployeeFilter{}, fmt.Errorf("Parameter company_id harus bilangan positif")
	}
	outletID, err := parseOptionalIntQuery(c, "outlet_id")
	if err != nil {
		return domain.ListEmployeeFilter{}, fmt.Errorf("Parameter outlet_id harus bilangan positif")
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
			return domain.ListEmployeeFilter{}, fmt.Errorf("Parameter is_active harus true/false")
		}
		isActivePtr = &b
	}

	joinedFrom, err := parseOptionalDateQuery(c, "joined_from")
	if err != nil {
		return domain.ListEmployeeFilter{}, err
	}
	joinedTo, err := parseOptionalDateQuery(c, "joined_to")
	if err != nil {
		return domain.ListEmployeeFilter{}, err
	}
	endFrom, err := parseOptionalDateQuery(c, "end_from")
	if err != nil {
		return domain.ListEmployeeFilter{}, err
	}
	endTo, err := parseOptionalDateQuery(c, "end_to")
	if err != nil {
		return domain.ListEmployeeFilter{}, err
	}

	endDateType := strings.ToUpper(strings.TrimSpace(c.QueryParam("end_date_type")))
	if endDateType != "" && endDateType != "CONTRACT" && endDateType != "TERMINATION" {
		return domain.ListEmployeeFilter{}, fmt.Errorf("Parameter end_date_type harus CONTRACT atau TERMINATION")
	}

	return domain.ListEmployeeFilter{
		Search:           strings.TrimSpace(c.QueryParam("search")),
		CompanyID:        compID,
		OutletID:         outletID,
		EmploymentStatus: strings.ToUpper(strings.TrimSpace(c.QueryParam("employment_status"))),
		IsActive:         isActivePtr,
		JoinedFrom:       joinedFrom,
		JoinedTo:         joinedTo,
		EndDateType:      endDateType,
		EndFrom:          endFrom,
		EndTo:            endTo,
	}, nil
}

func uploadPhotoError(c echo.Context, status int, message, code string) error {
	_ = response.Error(c, status, message, code)
	return fmt.Errorf("%s", message)
}

func saveUploadedHRPhoto(c echo.Context) (string, string, error) {
	photoType := strings.ToLower(strings.TrimSpace(c.FormValue("photo_type")))
	if photoType == "" {
		photoType = "avatar"
	}
	if photoType != "avatar" && photoType != "formal" {
		return "", "", uploadPhotoError(c, http.StatusBadRequest, "photo_type harus avatar atau formal", "INVALID_PHOTO_TYPE")
	}
	file, err := c.FormFile("file")
	if err != nil {
		return "", "", uploadPhotoError(c, http.StatusBadRequest, "File foto wajib diunggah (field: file)", "INVALID_FILE")
	}
	if file.Size > 5*1024*1024 {
		return "", "", uploadPhotoError(c, http.StatusBadRequest, "Ukuran foto maksimal 5MB", "FILE_TOO_LARGE")
	}
	src, err := file.Open()
	if err != nil {
		return "", "", uploadPhotoError(c, http.StatusBadRequest, "Gagal membaca file foto", "INVALID_FILE")
	}
	defer src.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	head = head[:n]
	contentType := http.DetectContentType(head)
	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	default:
		lower := strings.ToLower(filepath.Ext(file.Filename))
		if lower == ".webp" {
			ext = ".webp"
			contentType = "image/webp"
		} else if lower == ".jpg" || lower == ".jpeg" {
			ext = ".jpg"
			contentType = "image/jpeg"
		} else if lower == ".png" {
			ext = ".png"
			contentType = "image/png"
		}
	}
	if ext == "" || (contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/webp") {
		return "", "", uploadPhotoError(c, http.StatusBadRequest, "Format foto harus JPG, PNG, atau WEBP", "INVALID_FILE_TYPE")
	}
	if _, err := src.Seek(0, 0); err != nil {
		return "", "", uploadPhotoError(c, http.StatusInternalServerError, "Gagal memproses file foto", "FILE_READ_ERROR")
	}
	dir := filepath.Join("uploads", "hr", "photos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", uploadPhotoError(c, http.StatusInternalServerError, "Gagal menyiapkan folder upload", "UPLOAD_DIR_ERROR")
	}
	name := fmt.Sprintf("%s_%d%s", photoType, time.Now().UnixNano(), ext)
	dstPath := filepath.Join(dir, name)
	dst, err := os.Create(dstPath)
	if err != nil {
		return "", "", uploadPhotoError(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return "", "", uploadPhotoError(c, http.StatusInternalServerError, "Gagal menyimpan file foto", "UPLOAD_SAVE_ERROR")
	}
	return photoType, "/uploads/hr/photos/" + name, nil
}

func (h *EmployeeHandler) UploadHRPhoto(c echo.Context) error {
	_, url, err := saveUploadedHRPhoto(c)
	if err != nil {
		return err
	}
	return response.JSON(c, http.StatusOK, "Foto berhasil diunggah", map[string]any{"url": url})
}

func (h *EmployeeHandler) UploadEmployeePhoto(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	photoType, url, err := saveUploadedHRPhoto(c)
	if err != nil {
		return err
	}
	updated, svcErr := h.svc.UploadEmployeePhoto(service.WithActor(c.Request().Context(), actorFrom(c)), id, photoType, url)
	if svcErr != nil {
		_ = os.Remove(filepath.Join(".", strings.TrimPrefix(url, "/")))
		return handleError(c, svcErr)
	}
	return response.JSON(c, http.StatusOK, "Foto karyawan berhasil diunggah", map[string]any{"photo_type": photoType, "url": url, "employee": updated})
}

func (h *EmployeeHandler) ListEmployees(c echo.Context) error {
	f, err := parseEmployeeFilter(c)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, err.Error(), "INVALID_FILTER")
	}

	page, _ := strconv.Atoi(c.QueryParam("page"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	f.SortBy = c.QueryParam("sort_by")
	f.SortOrder = c.QueryParam("sort_order")
	f.Page = page
	f.Limit = limit

	items, meta, err := h.svc.ListEmployees(c.Request().Context(), f)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSONWithMeta(c, http.StatusOK, "Daftar karyawan berhasil dimuat", items, meta)
}

func (h *EmployeeHandler) GetEmployeeSummary(c echo.Context) error {
	f, err := parseEmployeeFilter(c)
	if err != nil {
		return response.Error(c, http.StatusBadRequest, err.Error(), "INVALID_FILTER")
	}

	summary, err := h.svc.GetEmployeeSummary(c.Request().Context(), f)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Ringkasan karyawan berhasil dimuat", summary)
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
	emp, err := h.svc.CreateEmployee(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	emp, err := h.svc.UpdateEmployee(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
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
	detail, err := h.svc.UpsertPersonalDetail(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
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
	addr, err := h.svc.CreateAddress(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Alamat karyawan berhasil ditambahkan", addr)
}

func (h *EmployeeHandler) UpdateAddress(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	addressID, err := parseUUIDParam(c, "addressId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID alamat harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertAddressRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON alamat tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateAddress(service.WithActor(c.Request().Context(), actorFrom(c)), id, addressID, req)
	if err != nil {
		return handleError(c, err)
	}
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
	if err := h.svc.DeleteAddress(service.WithActor(c.Request().Context(), actorFrom(c)), empID, addrID); err != nil {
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
	fam, err := h.svc.CreateFamily(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Anggota keluarga berhasil ditambahkan", fam)
}

func (h *EmployeeHandler) UpdateFamily(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	familyID, err := parseUUIDParam(c, "familyId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID keluarga harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertFamilyRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON keluarga tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateFamily(service.WithActor(c.Request().Context(), actorFrom(c)), id, familyID, req)
	if err != nil {
		return handleError(c, err)
	}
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
	if err := h.svc.DeleteFamily(service.WithActor(c.Request().Context(), actorFrom(c)), empID, famID); err != nil {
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
	item, err := h.svc.CreateJobPosition(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateJobLevel(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateEmploymentType(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateAssignment(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Penugasan cabang karyawan berhasil disimpan", item)
}

func (h *EmployeeHandler) UpdateAssignment(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	assignmentID, err := parseUUIDParam(c, "assignmentId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID assignment harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertAssignmentRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON penugasan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateAssignment(service.WithActor(c.Request().Context(), actorFrom(c)), id, assignmentID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Penugasan cabang karyawan berhasil diperbarui", item)
}

func (h *EmployeeHandler) DeleteAssignment(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	assignmentID, err := parseUUIDParam(c, "assignmentId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID assignment harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteAssignment(service.WithActor(c.Request().Context(), actorFrom(c)), id, assignmentID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Penugasan cabang karyawan berhasil dihapus", nil)
}

func (h *EmployeeHandler) DeactivateJobPosition(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID posisi harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateJobPosition(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Posisi berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateJobLevel(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID level harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateJobLevel(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Level jabatan berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateEmploymentType(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID jenis ikatan kerja harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateEmploymentType(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Jenis ikatan kerja berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateSalaryGrade(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID grade gaji harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateSalaryGrade(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Grade gaji berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateAllowanceType(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tipe tunjangan harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateAllowanceType(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tipe tunjangan berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateCommissionRule(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID aturan komisi harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateCommissionRule(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Aturan komisi berhasil dinonaktifkan", nil)
}
func (h *EmployeeHandler) DeactivateTerminationReason(c echo.Context) error {
	id, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID alasan terminasi harus bilangan bulat positif", "INVALID_ID")
	}
	if err := h.svc.DeactivateTerminationReason(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Alasan terminasi berhasil dinonaktifkan", nil)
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
	item, err := h.svc.CreateContract(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Kontrak kerja berhasil disimpan", item)
}

func (h *EmployeeHandler) UpdateContract(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	contractID, err := parseUUIDParam(c, "contractId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID kontrak harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertContractRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON kontrak tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateContract(service.WithActor(c.Request().Context(), actorFrom(c)), id, contractID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kontrak kerja berhasil diperbarui", item)
}

func (h *EmployeeHandler) DeleteContract(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	contractID, err := parseUUIDParam(c, "contractId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID kontrak harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteContract(service.WithActor(c.Request().Context(), actorFrom(c)), id, contractID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Kontrak kerja berhasil dihapus", nil)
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
	item, err := h.svc.CreateSalaryGrade(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateEmployeeSalary(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Gaji pokok karyawan berhasil ditetapkan", item)
}

func (h *EmployeeHandler) UpdateEmployeeSalary(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	salaryID, err := parseUUIDParam(c, "salaryId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID gaji harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeSalaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON gaji pokok tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateEmployeeSalary(service.WithActor(c.Request().Context(), actorFrom(c)), id, salaryID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Gaji pokok karyawan berhasil diperbarui", item)
}

func (h *EmployeeHandler) DeleteEmployeeSalary(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	salaryID, err := parseUUIDParam(c, "salaryId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID gaji harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteEmployeeSalary(service.WithActor(c.Request().Context(), actorFrom(c)), id, salaryID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Gaji pokok karyawan berhasil dihapus", nil)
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
	item, err := h.svc.CreateAllowanceType(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateEmployeeAllowance(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Tunjangan karyawan berhasil ditambahkan", item)
}

func (h *EmployeeHandler) UpdateEmployeeAllowance(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	allowanceID, err := parseUUIDParam(c, "allowanceId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tunjangan harus UUID valid", "INVALID_UUID")
	}
	var req domain.UpsertEmployeeAllowanceRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON tunjangan karyawan tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateEmployeeAllowance(service.WithActor(c.Request().Context(), actorFrom(c)), id, allowanceID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tunjangan karyawan berhasil diperbarui", item)
}

func (h *EmployeeHandler) DeleteEmployeeAllowance(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	allowanceID, err := parseUUIDParam(c, "allowanceId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tunjangan harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteEmployeeAllowance(service.WithActor(c.Request().Context(), actorFrom(c)), id, allowanceID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tunjangan karyawan berhasil dihapus", nil)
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
	item, err := h.svc.CreateCommissionRule(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.CreateAppraisal(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusCreated, "Evaluasi kinerja KPI berhasil disimpan", item)
}

func (h *EmployeeHandler) UpdateAppraisal(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	appraisalID, err := parseUUIDParam(c, "appraisalId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID appraisal harus UUID valid", "INVALID_UUID")
	}
	var req domain.CreateAppraisalRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON appraisal tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateAppraisal(service.WithActor(c.Request().Context(), actorFrom(c)), id, appraisalID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data appraisal berhasil diperbarui", item)
}
func (h *EmployeeHandler) DeleteAppraisal(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	appraisalID, err := parseUUIDParam(c, "appraisalId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID appraisal harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteAppraisal(service.WithActor(c.Request().Context(), actorFrom(c)), id, appraisalID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data appraisal berhasil dihapus", nil)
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
	item, err := h.svc.CreateDisciplinaryAction(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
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

func (h *EmployeeHandler) UpdateDisciplinaryAction(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	actionID, err := parseUUIDParam(c, "actionId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tindakan disipliner harus UUID valid", "INVALID_UUID")
	}
	var req domain.CreateDisciplinaryRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON tindakan disipliner tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.UpdateDisciplinaryAction(service.WithActor(c.Request().Context(), actorFrom(c)), id, actionID, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tindakan disipliner berhasil diperbarui", item)
}
func (h *EmployeeHandler) DeleteDisciplinaryAction(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	actionID, err := parseUUIDParam(c, "actionId")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID tindakan disipliner harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteDisciplinaryAction(service.WithActor(c.Request().Context(), actorFrom(c)), id, actionID); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tindakan disipliner berhasil dihapus", nil)
}
func (h *EmployeeHandler) CreateTerminationReason(c echo.Context) error {
	var req domain.UpsertTerminationReasonRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON alasan berhenti tidak valid", "INVALID_JSON")
	}
	item, err := h.svc.CreateTerminationReason(service.WithActor(c.Request().Context(), actorFrom(c)), req)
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
	item, err := h.svc.UpsertTermination(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data offboarding karyawan berhasil diproses", item)
}

func (h *EmployeeHandler) UpdateJobPosition(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID posisi tidak valid", "INVALID_ID")
	}
	var req domain.UpsertJobPositionRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON posisi tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateJobPosition(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Posisi berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateJobLevel(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID level tidak valid", "INVALID_ID")
	}
	var req domain.UpsertJobLevelRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON level tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateJobLevel(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Level jabatan berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateEmploymentType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID ikatan kerja tidak valid", "INVALID_ID")
	}
	var req domain.UpsertEmploymentTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON ikatan kerja tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateEmploymentType(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Ikatan kerja berhasil diperbarui", res)
}

func (h *EmployeeHandler) DeleteTermination(c echo.Context) error {
	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "ID karyawan harus UUID valid", "INVALID_UUID")
	}
	if err := h.svc.DeleteTermination(service.WithActor(c.Request().Context(), actorFrom(c)), id); err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Data terminasi berhasil dihapus", nil)
}
func (h *EmployeeHandler) UpdateTerminationReason(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID alasan terminasi tidak valid", "INVALID_ID")
	}
	var req domain.UpsertTerminationReasonRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON alasan terminasi tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateTerminationReason(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Alasan terminasi berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateSalaryGrade(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID grade gaji tidak valid", "INVALID_ID")
	}
	var req domain.UpsertSalaryGradeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON grade gaji tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateSalaryGrade(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Grade gaji berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateAllowanceType(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID tipe tunjangan tidak valid", "INVALID_ID")
	}
	var req domain.UpsertAllowanceTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON tipe tunjangan tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateAllowanceType(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Tipe tunjangan berhasil diperbarui", res)
}
func (h *EmployeeHandler) UpdateCommissionRule(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		return response.Error(c, http.StatusBadRequest, "ID aturan komisi tidak valid", "INVALID_ID")
	}
	var req domain.UpsertCommissionRuleRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Format JSON aturan komisi tidak valid", "INVALID_JSON")
	}
	res, err := h.svc.UpdateCommissionRule(service.WithActor(c.Request().Context(), actorFrom(c)), id, req)
	if err != nil {
		return handleError(c, err)
	}
	return response.JSON(c, http.StatusOK, "Aturan komisi berhasil diperbarui", res)
}