package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/delivery/domain"
	"github.com/username/project-erp/backend/internal/modules/delivery/service"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct{ service *service.Service }

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

// ResourceDefinitions merges delivery permissions into IAM's registry.
func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "delivery",
			Resource: "shipment",
			Label:    "Pengiriman & Surat Jalan",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Pengiriman & Surat Jalan", Description: "Melihat daftar dan detail pengiriman"},
				{Action: "create", Name: "Buat Pengiriman & Surat Jalan", Description: "Membuat draf surat jalan"},
				{Action: "manifest", Name: "Manifest Pengiriman", Description: "Menandai pengiriman siap berangkat"},
				{Action: "dispatch", Name: "Kirim Pengiriman", Description: "Memberangkatkan pengiriman"},
				{Action: "deliver", Name: "Konfirmasi Bukti Terima", Description: "Mencatat Proof of Delivery"},
				{Action: "cancel", Name: "Batalkan Pengiriman", Description: "Membatalkan pengiriman"},
			},
		},
		{
			Module:   "delivery",
			Resource: "freight",
			Label:    "Biaya Pengiriman",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Kelola Biaya Pengiriman", Description: "Menambah komponen ongkos kirim"},
			},
		},
		{
			Module:   "delivery",
			Resource: "allocation",
			Label:    "Alokasi Landed Cost",
			Permissions: []iam.PermissionDef{
				{Action: "manage", Name: "Kelola Alokasi Landed Cost", Description: "Menjalankan alokasi 4 metode ke HPP"},
			},
		},
		{
			Module:   "delivery",
			Resource: "audit",
			Label:    "Audit Pengiriman",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Audit Pengiriman", Description: "Melihat jejak audit pengiriman"},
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

func (h *Handler) ListShipments(c echo.Context) error {
	var f domain.ShipmentFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter daftar pengiriman tidak valid", nil)
	}
	_, scope := h.actor(c)
	result, err := h.service.ListShipments(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeError(c, err, "gagal memuat daftar pengiriman")
	}
	return response.JSON(c, http.StatusOK, "daftar pengiriman berhasil dimuat", result)
}

func (h *Handler) GetShipment(c echo.Context) error {
	row, err := h.service.GetShipment(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail pengiriman")
	}
	return response.JSON(c, http.StatusOK, "detail pengiriman berhasil dimuat", row)
}

func (h *Handler) Options(c echo.Context) error {
	data, err := h.service.Options(c.Request().Context())
	if err != nil {
		return h.writeError(c, err, "gagal memuat pilihan pengiriman")
	}
	return response.JSON(c, http.StatusOK, "pilihan pengiriman berhasil dimuat", data)
}

func (h *Handler) SearchReferences(c echo.Context) error {
	var f domain.ReferenceSearchFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter pencarian referensi tidak valid", nil)
	}
	items, err := h.service.SearchReferences(c.Request().Context(), f)
	if err != nil {
		return h.writeError(c, err, "gagal mencari dokumen referensi")
	}
	return response.JSON(c, http.StatusOK, "dokumen referensi berhasil dimuat", items)
}

func (h *Handler) GetReferenceDetail(c echo.Context) error {
	detail, err := h.service.GetReferenceDetail(c.Request().Context(), c.Param("reference_type"), c.Param("reference_id"))
	if err != nil {
		return h.writeError(c, err, "gagal memuat detail dokumen referensi")
	}
	return response.JSON(c, http.StatusOK, "detail dokumen referensi berhasil dimuat", detail)
}

func (h *Handler) CreateShipment(c echo.Context) error {
	var input domain.ShipmentInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data surat jalan tidak valid", nil)
	}
	actorID, scope := h.actor(c)
	id, err := h.service.CreateShipment(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeError(c, err, "gagal membuat surat jalan")
	}
	return response.JSON(c, http.StatusCreated, "surat jalan berhasil dibuat", map[string]string{"id": id})
}

func (h *Handler) AddFreightCost(c echo.Context) error {
	var input domain.FreightCostInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data biaya pengiriman tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.AddFreightCost(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal menambah biaya pengiriman")
	}
	return response.JSON(c, http.StatusOK, "biaya pengiriman berhasil ditambahkan", nil)
}

func (h *Handler) ManifestShipment(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.ManifestShipment(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal memanifest pengiriman")
	}
	return response.JSON(c, http.StatusOK, "pengiriman berhasil dimanifest", nil)
}

func (h *Handler) DispatchShipment(c echo.Context) error {
	actorID, _ := h.actor(c)
	if err := h.service.DispatchShipment(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeError(c, err, "gagal memberangkatkan pengiriman")
	}
	return response.JSON(c, http.StatusOK, "pengiriman berhasil diberangkatkan", nil)
}

func (h *Handler) DeliverShipment(c echo.Context) error {
	var input domain.DeliverInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "data bukti terima tidak valid", nil)
	}
	actorID, _ := h.actor(c)
	if err := h.service.DeliverShipment(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeError(c, err, "gagal menyimpan bukti terima")
	}
	return response.JSON(c, http.StatusOK, "bukti terima berhasil disimpan", nil)
}

func (h *Handler) CancelShipment(c echo.Context) error {
	var payload struct {
		Reason *string `json:"reason"`
	}
	_ = c.Bind(&payload)
	actorID, _ := h.actor(c)
	if err := h.service.CancelShipment(c.Request().Context(), c.Param("id"), actorID, payload.Reason); err != nil {
		return h.writeError(c, err, "gagal membatalkan pengiriman")
	}
	return response.JSON(c, http.StatusOK, "pengiriman berhasil dibatalkan", nil)
}

func (h *Handler) PreviewAllocation(c echo.Context) error {
	var input domain.AllocationRequest
	_ = c.Bind(&input)
	result, err := h.service.PreviewAllocation(c.Request().Context(), c.Param("id"), input)
	if err != nil {
		return h.writeError(c, err, "gagal menghitung pratinjau alokasi")
	}
	return response.JSON(c, http.StatusOK, "pratinjau alokasi berhasil dihitung", result)
}

func (h *Handler) ApplyAllocation(c echo.Context) error {
	var input domain.AllocationRequest
	_ = c.Bind(&input)
	actorID, _ := h.actor(c)
	result, err := h.service.ApplyAllocation(c.Request().Context(), c.Param("id"), input, actorID)
	if err != nil {
		return h.writeError(c, err, "gagal menerapkan alokasi biaya")
	}
	return response.JSON(c, http.StatusOK, "alokasi biaya berhasil diterapkan", result)
}

func (h *Handler) ListAuditLogs(c echo.Context) error {
	var f domain.AuditFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter audit tidak valid", nil)
	}
	_, scope := h.actor(c)
	result, err := h.service.ListAuditLogs(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeError(c, err, "gagal memuat audit pengiriman")
	}
	return response.JSON(c, http.StatusOK, "audit pengiriman berhasil dimuat", result)
}

// parseIntQuery is a small helper for optional integer filters supplied as text.
func parseIntQuery(value string) *int {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &parsed
}
