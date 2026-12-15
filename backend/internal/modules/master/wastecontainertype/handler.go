package wastecontainertype

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct {
	service *WasteContainerTypeService
}

func NewHandler(service *WasteContainerTypeService) *Handler {
	return &Handler{service: service}
}

func RequiredPermissions() []string {
	return []string{
		"master:waste_type:create",
		"master:waste_type:read",
		"master:waste_type:update",
		"master:waste_type:delete",
	}
}

func ResourceDefinition() iam.ResourceDef {
	return iam.ResourceDef{
		Module:   "master",
		Resource: "waste_type",
		Label:    "Jenis Limbah B3 & Kemasan TPS",
		Permissions: []iam.PermissionDef{
			{Action: "create", Name: "Tambah Jenis Limbah B3 & Kemasan TPS", Description: "Membuat data jenis limbah B3 dan kemasan TPS"},
			{Action: "read", Name: "Lihat Jenis Limbah B3 & Kemasan TPS", Description: "Melihat daftar dan detail jenis limbah B3 dan kemasan TPS"},
			{Action: "update", Name: "Ubah Jenis Limbah B3 & Kemasan TPS", Description: "Memperbarui data jenis limbah B3 dan kemasan TPS"},
			{Action: "delete", Name: "Hapus Jenis Limbah B3 & Kemasan TPS", Description: "Menghapus data jenis limbah B3 dan kemasan TPS"},
		},
	}
}

func (h *Handler) RegisterRoutes(v1 *echo.Group, mw *iam.Middleware) {
	g := v1.Group("/master/waste-container-types", mw.Authenticate)
	g.POST("", h.Create, mw.RequireAnyPermission("master:waste_type:create", "master:waste_type:update", "waste:category:manage"))
	g.GET("", h.List, mw.RequireAnyPermission("master:waste_type:read", "waste:category:read"))
	g.GET("/:id", h.GetByID, mw.RequireAnyPermission("master:waste_type:read", "waste:category:read"))
	g.PUT("/:id", h.Update, mw.RequireAnyPermission("master:waste_type:update", "waste:category:manage"))
	g.DELETE("/:id", h.Delete, mw.RequireAnyPermission("master:waste_type:delete", "waste:category:manage"))
}

func (h *Handler) Create(c echo.Context) error {
	var req CreateWasteContainerTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.Create(c.Request().Context(), req)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return response.JSON(c, http.StatusConflict, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal membuat data kemasan TPS", nil)
	}
	return response.JSON(c, http.StatusCreated, "kemasan TPS berhasil dibuat", res)
}

func (h *Handler) List(c echo.Context) error {
	var filter ListWasteContainerTypeFilter
	if err := c.Bind(&filter); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	res, err := h.service.List(c.Request().Context(), filter)
	if err != nil {
		return response.JSON(c, http.StatusInternalServerError, "gagal memuat daftar kemasan TPS", nil)
	}
	totalPages := 0
	if res.Limit > 0 {
		totalPages = int((res.Total + int64(res.Limit) - 1) / int64(res.Limit))
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar kemasan TPS", res.Items, response.PaginationMeta{
		Page:       res.Page,
		Limit:      res.Limit,
		TotalItems: res.Total,
		TotalPages: totalPages,
	})
}

func (h *Handler) GetByID(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}
	res, err := h.service.GetByID(c.Request().Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal mengambil detail kemasan TPS", nil)
	}
	return response.JSON(c, http.StatusOK, "detail kemasan TPS", res)
}

func (h *Handler) Update(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}
	var req UpdateWasteContainerTypeRequest
	if err := c.Bind(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, "format payload tidak valid", nil)
	}
	if err := c.Validate(&req); err != nil {
		return response.JSON(c, http.StatusBadRequest, err.Error(), nil)
	}
	res, err := h.service.Update(c.Request().Context(), id, req)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		if errors.Is(err, ErrDuplicate) {
			return response.JSON(c, http.StatusConflict, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal memperbarui kemasan TPS", nil)
	}
	return response.JSON(c, http.StatusOK, "kemasan TPS berhasil diperbarui", res)
}

func (h *Handler) Delete(c echo.Context) error {
	id, err := parseID(c.Param("id"))
	if err != nil {
		return response.JSON(c, http.StatusBadRequest, "format id tidak valid", nil)
	}
	if err := h.service.Delete(c.Request().Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return response.JSON(c, http.StatusNotFound, err.Error(), nil)
		}
		return response.JSON(c, http.StatusInternalServerError, "gagal menghapus kemasan TPS", nil)
	}
	return response.JSON(c, http.StatusOK, "kemasan TPS berhasil dihapus", nil)
}

func parseID(raw string) (int, error) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
