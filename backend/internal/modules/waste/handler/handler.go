package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/shopspring/decimal"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/modules/waste/domain"
	"github.com/username/project-erp/backend/internal/modules/waste/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct{ service *service.Service }

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

// ResourceDefinitions merges waste permissions into IAM's registry.
func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "waste",
			Resource: "category",
			Label:    "Kategori Limbah B3",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Kategori Limbah B3", Description: "Melihat master klasifikasi limbah medis B3"},
				{Action: "manage", Name: "Kelola Kategori Limbah B3", Description: "Membuat dan mengubah klasifikasi limbah medis B3"},
			},
		},
		{
			Module:   "waste",
			Resource: "write_off",
			Label:    "Pemusnahan Stok",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Pemusnahan Stok", Description: "Melihat daftar dan detail pemusnahan stok (WOF)"},
				{Action: "create", Name: "Buat Pemusnahan Stok", Description: "Membuat draf dan mengajukan pemusnahan stok"},
				{Action: "approve", Name: "Setujui Pemusnahan Stok", Description: "Menyetujui atau menolak pemusnahan stok"},
			},
		},
		{
			Module:   "waste",
			Resource: "log",
			Label:    "Buku TPS Limbah",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Buku TPS Limbah", Description: "Melihat buku catatan timbulan limbah TPS cabang"},
				{Action: "create", Name: "Catat Timbulan Limbah TPS", Description: "Mencatat timbulan limbah medis B3 ke TPS cabang"},
			},
		},
		{
			Module:   "waste",
			Resource: "manifest",
			Label:    "Manifest Pengangkutan B3",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Manifest Pengangkutan B3", Description: "Melihat manifest pengangkutan limbah B3"},
				{Action: "create", Name: "Buat Manifest Pengangkutan B3", Description: "Membuat draf manifest pengangkutan limbah B3"},
				{Action: "handover", Name: "Serah Terima Manifest B3", Description: "Mencatat serah terima limbah ke transporter berizin"},
				{Action: "certify", Name: "Unggah Sertifikat Pemusnahan", Description: "Mengunggah sertifikat pemusnahan akhir B3"},
			},
		},
		{
			Module:   "waste",
			Resource: "reconciliation",
			Label:    "Rekonsiliasi Vial Bekas",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Rekonsiliasi Vial Bekas", Description: "Melihat rekonsiliasi vial dan kemasan bekas"},
				{Action: "create", Name: "Buat Rekonsiliasi Vial Bekas", Description: "Mencatat rekonsiliasi vial dan kemasan bekas"},
			},
		},
		{
			Module:   "waste",
			Resource: "audit",
			Label:    "Audit Limbah Medis",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Audit Limbah Medis", Description: "Melihat jejak audit modul limbah medis"},
			},
		},
	}
}

func (h *Handler) actor(c echo.Context) (string, *int) {
	if auth, ok := iam.GetAuthContext(c); ok && auth != nil {
		return auth.UserID, auth.OutletID
	}
	return "", nil
}

func (h *Handler) writeError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return response.JSON(c, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, service.ErrDuplicate):
		return response.JSON(c, http.StatusConflict, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidState):
		return response.JSON(c, http.StatusUnprocessableEntity, err.Error(), nil)
	case errors.Is(err, service.ErrInvalidInput):
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	default:
		return response.JSON(c, http.StatusInternalServerError, fallback, nil)
	}
}

func applyOutletScope(filter **int, scope *int) {
	if *filter == nil && scope != nil {
		*filter = scope
	}
}

func (h *Handler) Options(c echo.Context) error {
	data, err := h.service.Options(c.Request().Context())
	if err != nil {
		return h.writeError(c, err, "gagal memuat pilihan modul limbah")
	}
	_, scope := h.actor(c)
	if scope != nil {
		data.OutletID = scope
	}
	return response.JSON(c, http.StatusOK, "pilihan modul limbah berhasil dimuat", data)
}

func (h *Handler) ListCategories(c echo.Context) error {
	items, err := h.service.Categories(c.Request().Context())
	if err != nil {
		return h.writeError(c, err, "gagal memuat kategori limbah")
	}
	return response.JSON(c, http.StatusOK, "kategori limbah berhasil dimuat", items)
}

func (h *Handler) SaveCategory(c echo.Context) error {
	var input domain.WasteCategoryInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data kategori limbah tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	id := c.Param("id")
	savedID, err := h.service.SaveCategory(c.Request().Context(), id, input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal menyimpan kategori limbah")
	}
	return response.JSON(c, http.StatusOK, "kategori limbah berhasil disimpan", map[string]string{"id": savedID})
}

func (h *Handler) ListWriteOffs(c echo.Context) error {
	var f domain.StockWriteOffFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar pemusnahan tidak valid", nil)
	}
	_, scope := h.actor(c)
	applyOutletScope(&f.OutletID, scope)
	result, err := h.service.ListWriteOffs(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal memuat daftar pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "daftar pemusnahan stok berhasil dimuat", result)
}

func (h *Handler) GetWriteOff(c echo.Context) error {
	row, err := h.service.GetWriteOff(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "detail pemusnahan stok berhasil dimuat", row)
}

func (h *Handler) BatchOptions(c echo.Context) error {
	outletID, _ := strconv.Atoi(c.QueryParam("outlet_id"))
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if outletID <= 0 {
		_, scope := h.actor(c)
		if scope != nil {
			outletID = *scope
		}
	}
	items, err := h.service.BatchOptions(c.Request().Context(), outletID, c.QueryParam("q"), limit)
	if err != nil {
		return h.writeError(c, err, "gagal mencari batch pemusnahan")
	}
	return response.JSON(c, http.StatusOK, "batch pemusnahan berhasil dimuat", items)
}

func (h *Handler) CreateWriteOff(c echo.Context) error {
	var input domain.StockWriteOffInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data pemusnahan stok tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	if input.OutletID <= 0 && scope != nil {
		input.OutletID = *scope
	}
	id, err := h.service.CreateWriteOff(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal membuat pemusnahan stok")
	}
	return response.JSON(c, http.StatusCreated, "pemusnahan stok berhasil dibuat", map[string]string{"id": id})
}

func (h *Handler) UpdateWriteOff(c echo.Context) error {
	var input domain.StockWriteOffInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data pemusnahan stok tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.UpdateWriteOff(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal memperbarui pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "pemusnahan stok berhasil diperbarui", nil)
}

func (h *Handler) SubmitWriteOff(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.SubmitWriteOff(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal mengajukan pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "pemusnahan stok berhasil diajukan dan Real ATP terkunci", nil)
}

func (h *Handler) ApproveWriteOff(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.ApproveWriteOff(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal menyetujui pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "pemusnahan stok disetujui, stok dipotong, dan timbulan TPS dicatat", nil)
}

func (h *Handler) RejectWriteOff(c echo.Context) error {
	var payload struct {
		Reason string `json:"reason"`
	}
	_ = c.Bind(&payload)
	actorID, _ := h.actor(c)
	if err := h.service.RejectWriteOff(c.Request().Context(), c.Param("id"), actorID, payload.Reason); err != nil {
		return h.writeError(c, err, "gagal menolak pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "pemusnahan stok ditolak dan kunci stok dilepas", nil)
}

func (h *Handler) CancelWriteOff(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.CancelWriteOff(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal membatalkan pemusnahan stok")
	}
	return response.JSON(c, http.StatusOK, "pemusnahan stok berhasil dibatalkan", nil)
}

func (h *Handler) ListClinicalLogs(c echo.Context) error {
	var f domain.ClinicalWasteLogFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar timbulan tidak valid", nil)
	}
	_, scope := h.actor(c)
	applyOutletScope(&f.OutletID, scope)
	result, err := h.service.ListClinicalLogs(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal memuat buku TPS limbah")
	}
	return response.JSON(c, http.StatusOK, "buku TPS limbah berhasil dimuat", result)
}

func (h *Handler) GetClinicalLog(c echo.Context) error {
	row, err := h.service.GetClinicalLog(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail timbulan limbah")
	}
	return response.JSON(c, http.StatusOK, "detail timbulan limbah berhasil dimuat", row)
}

func (h *Handler) CreateClinicalLog(c echo.Context) error {
	var input domain.ClinicalWasteLogInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data timbulan limbah tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	if input.OutletID <= 0 && scope != nil {
		input.OutletID = *scope
	}
	id, err := h.service.CreateClinicalLog(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal mencatat timbulan limbah")
	}
	return response.JSON(c, http.StatusCreated, "timbulan limbah berhasil dicatat", map[string]string{"id": id})
}

func (h *Handler) UpdateClinicalLog(c echo.Context) error {
	var input domain.ClinicalWasteLogInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data timbulan limbah tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.UpdateClinicalLog(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal memperbarui timbulan limbah")
	}
	return response.JSON(c, http.StatusOK, "timbulan limbah berhasil diperbarui", nil)
}

func (h *Handler) DeleteClinicalLog(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.DeleteClinicalLog(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal menghapus timbulan limbah")
	}
	return response.JSON(c, http.StatusOK, "timbulan limbah berhasil dihapus", nil)
}

func (h *Handler) AvailableLogs(c echo.Context) error {
	outletID, _ := strconv.Atoi(c.QueryParam("outlet_id"))
	_, scope := h.actor(c)
	if outletID <= 0 && scope != nil {
		outletID = *scope
	}
	items, err := h.service.AvailableLogs(c.Request().Context(), outletID)
	if err != nil {
		return h.writeError(c, err, "gagal memuat timbulan siap angkut")
	}
	return response.JSON(c, http.StatusOK, "timbulan siap angkut berhasil dimuat", items)
}

func (h *Handler) ListManifests(c echo.Context) error {
	var f domain.WasteManifestFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar manifest tidak valid", nil)
	}
	_, scope := h.actor(c)
	applyOutletScope(&f.OutletID, scope)
	result, err := h.service.ListManifests(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal memuat manifest pengangkutan B3")
	}
	return response.JSON(c, http.StatusOK, "manifest pengangkutan B3 berhasil dimuat", result)
}

func (h *Handler) GetManifest(c echo.Context) error {
	row, err := h.service.GetManifest(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail manifest B3")
	}
	return response.JSON(c, http.StatusOK, "detail manifest B3 berhasil dimuat", row)
}

func (h *Handler) CreateManifest(c echo.Context) error {
	var input domain.WasteManifestInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data manifest B3 tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	if input.OutletID <= 0 && scope != nil {
		input.OutletID = *scope
	}
	id, err := h.service.CreateManifest(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal membuat manifest B3")
	}
	return response.JSON(c, http.StatusCreated, "manifest B3 berhasil dibuat", map[string]string{"id": id})
}

func (h *Handler) HandoverManifest(c echo.Context) error {
	var input domain.WasteManifestHandoverInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data serah terima manifest tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.HandoverManifest(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal mencatat serah terima manifest")
	}
	return response.JSON(c, http.StatusOK, "serah terima limbah B3 berhasil dicatat", nil)
}

func (h *Handler) CertifyManifest(c echo.Context) error {
	var input domain.WasteManifestCertifyInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data sertifikat pemusnahan tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.CertifyManifest(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal menyimpan sertifikat pemusnahan")
	}
	return response.JSON(c, http.StatusOK, "sertifikat pemusnahan berhasil disimpan", nil)
}

func (h *Handler) CancelManifest(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.CancelManifest(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal membatalkan manifest B3")
	}
	return response.JSON(c, http.StatusOK, "manifest B3 berhasil dibatalkan", nil)
}

func (h *Handler) ListReconciliations(c echo.Context) error {
	var f domain.EmptyContainerReconciliationFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar rekonsiliasi tidak valid", nil)
	}
	_, scope := h.actor(c)
	applyOutletScope(&f.OutletID, scope)
	result, err := h.service.ListReconciliations(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal memuat rekonsiliasi vial bekas")
	}
	return response.JSON(c, http.StatusOK, "rekonsiliasi vial bekas berhasil dimuat", result)
}

func (h *Handler) GetReconciliation(c echo.Context) error {
	row, err := h.service.GetReconciliation(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail rekonsiliasi vial")
	}
	return response.JSON(c, http.StatusOK, "detail rekonsiliasi vial berhasil dimuat", row)
}

func (h *Handler) VialItems(c echo.Context) error {
	items, err := h.service.VialItems(c.Request().Context())
	if err != nil {
		return h.writeError(c, err, "gagal memuat daftar item vial")
	}
	return response.JSON(c, http.StatusOK, "daftar item vial berhasil dimuat", items)
}

func (h *Handler) PreviewExpectedConsumption(c echo.Context) error {
	payload := domain.EmptyContainerReconciliationInput{
		ItemType:        c.QueryParam("item_type"),
		PeriodStartDate: c.QueryParam("period_start_date"),
		PeriodEndDate:   c.QueryParam("period_end_date"),
	}
	payload.OutletID, _ = strconv.Atoi(c.QueryParam("outlet_id"))
	if payload.OutletID <= 0 {
		_, scope := h.actor(c)
		if scope != nil {
			payload.OutletID = *scope
		}
	}
	if v := c.QueryParam("product_id"); v != "" {
		id, _ := strconv.Atoi(v)
		payload.ProductID = &id
	}
	if v := c.QueryParam("ingredient_id"); v != "" {
		id, _ := strconv.Atoi(v)
		payload.IngredientID = &id
	}
	if v := c.QueryParam("expected_consumed_quantity"); strings.TrimSpace(v) != "" {
		payload.ExpectedConsumedQuantity, _ = decimal.NewFromString(v)
	}
	result, err := h.service.PreviewExpectedConsumption(c.Request().Context(), payload)
	if err != nil {
		return h.writeError(c, err, "gagal menghitung pemakaian vial")
	}
	return response.JSON(c, http.StatusOK, "perkiraan pemakaian vial berhasil dihitung", result)
}

func (h *Handler) CreateReconciliation(c echo.Context) error {
	var input domain.EmptyContainerReconciliationInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data rekonsiliasi vial tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	if input.OutletID <= 0 && scope != nil {
		input.OutletID = *scope
	}
	id, err := h.service.CreateReconciliation(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal mencatat rekonsiliasi vial")
	}
	return response.JSON(c, http.StatusCreated, "rekonsiliasi vial berhasil dicatat", map[string]string{"id": id})
}

func (h *Handler) ListAuditLogs(c echo.Context) error {
	var f domain.AuditLogFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter audit limbah tidak valid", nil)
	}
	_, scope := h.actor(c)
	applyOutletScope(&f.OutletID, scope)
	result, err := h.service.ListAuditLogs(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal memuat audit limbah medis")
	}
	return response.JSON(c, http.StatusOK, "audit limbah medis berhasil dimuat", result)
}
