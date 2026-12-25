package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/username/project-erp/backend/internal/modules/iam"
	"github.com/username/project-erp/backend/internal/modules/purchasing/domain"
	"github.com/username/project-erp/backend/internal/modules/purchasing/service"
	"github.com/username/project-erp/backend/internal/shared/response"
)

type Handler struct {
	service *service.Service
}

func NewHandler(s *service.Service) *Handler { return &Handler{service: s} }

// ResourceDefinitions merges purchasing permissions into IAM's registry.
func ResourceDefinitions() []iam.ResourceDef {
	return []iam.ResourceDef{
		{
			Module:   "purchasing",
			Resource: "request",
			Label:    "Permintaan Pembelian",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Permintaan Pembelian", Description: "Melihat daftar dan detail permintaan pembelian (PR)"},
				{Action: "create", Name: "Buat Permintaan Pembelian", Description: "Membuat, mengubah, dan mengajukan permintaan pembelian"},
				{Action: "approve_l1", Name: "Setujui PR Level 1", Description: "Menyetujui atau menolak PR pada tingkat persetujuan pertama"},
				{Action: "approve_l2", Name: "Setujui PR Level 2", Description: "Menyetujui PR pada tingkat persetujuan kedua (final)"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "order",
			Label:    "Pesanan Pembelian",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Pesanan Pembelian", Description: "Melihat daftar dan detail pesanan pembelian (PO)"},
				{Action: "create", Name: "Buat Pesanan Pembelian", Description: "Membuat PO langsung atau konversi dari PR yang disetujui"},
				{Action: "approve", Name: "Setujui Pesanan Pembelian", Description: "Menyetujui, membatalkan, dan menutup pesanan pembelian"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "receipt",
			Label:    "Penerimaan Barang",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Penerimaan Barang", Description: "Melihat daftar dan detail penerimaan barang (GRN)"},
				{Action: "create", Name: "Buat Penerimaan Barang", Description: "Membuat draf penerimaan fisik dan kontrol kualitas"},
				{Action: "post", Name: "Posting Penerimaan Barang", Description: "Memposting GRN secara atomik ke batch, saldo, valuasi, dan serial"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "bill",
			Label:    "Faktur Pemasok",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Faktur Pemasok", Description: "Melihat daftar dan detail faktur pemasok beserta hasil Three-Way Matching"},
				{Action: "create", Name: "Catat Faktur Pemasok", Description: "Mencatat faktur pemasok dan menjalankan evaluasi Three-Way Matching"},
				{Action: "force_approve", Name: "Setujui Paksa Faktur Selisih", Description: "Menyetujui paksa faktur berstatus Selisih disertai catatan wajib"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "bill_payment",
			Label:    "Pembayaran Faktur Pemasok",
			Permissions: []iam.PermissionDef{
				{Action: "create", Name: "Catat Pembayaran Faktur Vendor", Description: "Mencatat pelunasan penuh atau sebagian faktur pemasok"},
				{Action: "void", Name: "Batalkan Pembayaran Faktur Vendor", Description: "Membatalkan pembayaran faktur pemasok dan membalik jurnalnya"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "return",
			Label:    "Nota Debit / Retur Pembelian",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Nota Debit", Description: "Melihat daftar dan detail retur pembelian"},
				{Action: "create", Name: "Buat Nota Debit", Description: "Membuat draf nota debit retur pembelian"},
				{Action: "approve", Name: "Terbitkan Nota Debit", Description: "Menerbitkan nota debit dan memotong stok/tagihan secara atomik"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "audit",
			Label:    "Audit Pengadaan",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Audit Pengadaan", Description: "Melihat jejak audit pengadaan dalam Bahasa Indonesia"},
			},
		},
		{
			Module:   "purchasing",
			Resource: "discount",
			Label:    "Aturan Diskon Vendor",
			Permissions: []iam.PermissionDef{
				{Action: "read", Name: "Lihat Aturan Diskon Vendor", Description: "Melihat aturan diskon item, kuantitas, nilai belanja, dan termin pembayaran"},
				{Action: "create", Name: "Buat Aturan Diskon Vendor", Description: "Membuat dan mengubah aturan diskon vendor"},
				{Action: "toggle", Name: "Aktifkan/Nonaktifkan Diskon", Description: "Mengaktifkan atau menonaktifkan aturan diskon vendor"},
			},
		},
	}
}

func (h *Handler) actor(c echo.Context) (userID string, outletScope *int) {
	if auth, ok := iam.GetAuthContext(c); ok && auth != nil {
		return auth.UserID, auth.OutletID
	}
	return "", nil
}

func (h *Handler) actorUUID(c echo.Context) (string, *int, error) {
	userID, scope := h.actor(c)
	if userID == "" {
		return "", scope, errors.New("sesi pengguna tidak ditemukan")
	}
	if _, err := uuid.Parse(userID); err != nil {
		return "", scope, errors.New("identitas pengguna tidak valid")
	}
	return userID, scope, nil
}

func (h *Handler) writeServiceError(c echo.Context, err error, fallback string) error {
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

func totalPages(total int64, limit int) int {
	if limit <= 0 {
		return 0
	}
	return int((total + int64(limit) - 1) / int64(limit))
}

func (h *Handler) pageMeta(total int64, page, limit int, summary any) response.PaginationMeta {
	return response.PaginationMeta{Page: page, Limit: limit, TotalItems: total, TotalPages: totalPages(total, limit), Summary: summary}
}

// --- Shared -----------------------------------------------------------------

func (h *Handler) Options(c echo.Context) error {
	userID, _ := h.actor(c)
	res, err := h.service.Options(c.Request().Context(), userID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pilihan data pengadaan")
	}
	return response.JSON(c, http.StatusOK, "pilihan data pengadaan", res)
}

// --- Purchase Requests ------------------------------------------------------

func (h *Handler) ListPurchaseRequests(c echo.Context) error {
	var f domain.PurchaseRequestFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListPurchaseRequests(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat permintaan pembelian")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar permintaan pembelian", res.Items,
		h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}

func (h *Handler) GetPurchaseRequest(c echo.Context) error {
	res, err := h.service.GetPurchaseRequest(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "detail permintaan pembelian", res)
}

func (h *Handler) CreatePurchaseRequest(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload permintaan pembelian tidak valid", nil)
	}
	id, err := h.service.CreatePurchaseRequest(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan permintaan pembelian")
	}
	return response.JSON(c, http.StatusCreated, "permintaan pembelian berhasil dibuat", map[string]any{"id": id})
}

func (h *Handler) UpdatePurchaseRequest(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload permintaan pembelian tidak valid", nil)
	}
	if err := h.service.UpdatePurchaseRequest(c.Request().Context(), c.Param("id"), input, actorID, scope); err != nil {
		return h.writeServiceError(c, err, "gagal mengubah permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian berhasil diubah", nil)
}

func (h *Handler) SubmitPurchaseRequest(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.SubmitPurchaseRequest(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal mengajukan permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian berhasil diajukan", nil)
}

func (h *Handler) ApprovePurchaseRequestLevel1(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.ApprovePurchaseRequestLevel1(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian disetujui tingkat pertama", nil)
}

func (h *Handler) ApprovePurchaseRequestLevel2(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.ApprovePurchaseRequestLevel2(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian disetujui penuh", nil)
}

func (h *Handler) RejectPurchaseRequest(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestActionInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload penolakan tidak valid", nil)
	}
	if err := h.service.RejectPurchaseRequest(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal menolak permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian ditolak", nil)
}

func (h *Handler) CancelPurchaseRequest(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestActionInput
	_ = c.Bind(&input)
	if err := h.service.CancelPurchaseRequest(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan permintaan pembelian")
	}
	return response.JSON(c, http.StatusOK, "permintaan pembelian dibatalkan", nil)
}

func (h *Handler) ApprovedPurchaseRequests(c echo.Context) error {
	_, scope := h.actor(c)
	res, err := h.service.ApprovedPurchaseRequests(c.Request().Context(), scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat PR siap PO")
	}
	return response.JSON(c, http.StatusOK, "PR siap dikonversi", res)
}

// --- Purchase Orders --------------------------------------------------------

func (h *Handler) ListPurchaseOrders(c echo.Context) error {
	var f domain.PurchaseOrderFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListPurchaseOrders(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pesanan pembelian")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar pesanan pembelian", res.Items,
		h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}

func (h *Handler) GetPurchaseOrder(c echo.Context) error {
	res, err := h.service.GetPurchaseOrder(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "detail pesanan pembelian", res)
}

func (h *Handler) CreatePurchaseOrder(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseOrderInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pesanan pembelian tidak valid", nil)
	}
	id, err := h.service.CreatePurchaseOrder(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan pesanan pembelian")
	}
	return response.JSON(c, http.StatusCreated, "pesanan pembelian berhasil dibuat", map[string]any{"id": id})
}

func (h *Handler) UpdatePurchaseOrder(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseOrderInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pesanan pembelian tidak valid", nil)
	}
	if err := h.service.UpdatePurchaseOrder(c.Request().Context(), c.Param("id"), input, actorID, scope); err != nil {
		return h.writeServiceError(c, err, "gagal mengubah pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "pesanan pembelian berhasil diubah", nil)
}

func (h *Handler) SubmitPurchaseOrder(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.SubmitPurchaseOrder(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal mengajukan pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "pesanan pembelian berhasil diajukan", nil)
}

func (h *Handler) ApprovePurchaseOrder(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.ApprovePurchaseOrder(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "pesanan pembelian disetujui", nil)
}

func (h *Handler) CancelPurchaseOrder(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestActionInput
	_ = c.Bind(&input)
	if err := h.service.CancelPurchaseOrder(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "pesanan pembelian dibatalkan", nil)
}

func (h *Handler) ClosePurchaseOrder(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.ClosePurchaseOrder(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal menutup pesanan pembelian")
	}
	return response.JSON(c, http.StatusOK, "pesanan pembelian ditutup", nil)
}

func effectiveOptionOutletScope(c echo.Context, headerScope *int) *int {
	if headerScope != nil {
		return headerScope
	}
	if raw := c.QueryParam("outlet_id"); raw != "" {
		if val, err := strconv.Atoi(raw); err == nil && val > 0 {
			return &val
		}
	}
	return nil
}

func (h *Handler) AvailablePurchaseOrders(c echo.Context) error {
	_, headerScope := h.actor(c)
	scope := effectiveOptionOutletScope(c, headerScope)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	res, err := h.service.PurchaseOrderOptions(c.Request().Context(), scope, c.QueryParam("q"), limit)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat PO siap terima")
	}
	return response.JSON(c, http.StatusOK, "PO siap diterima", res)
}

// --- Goods Receipts ---------------------------------------------------------

func (h *Handler) ListGoodsReceipts(c echo.Context) error {
	var f domain.GoodsReceiptFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListGoodsReceipts(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat penerimaan barang")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar penerimaan barang", res.Items,
		h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}

func (h *Handler) GetGoodsReceipt(c echo.Context) error {
	res, err := h.service.GetGoodsReceipt(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat penerimaan barang")
	}
	return response.JSON(c, http.StatusOK, "detail penerimaan barang", res)
}

func (h *Handler) PreviewGoodsReceiptAllocation(c echo.Context) error {
	var input domain.GoodsReceiptInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload penerimaan barang tidak valid", nil)
	}
	res, err := h.service.PreviewGoodsReceiptAllocation(c.Request().Context(), input)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menghitung alokasi biaya")
	}
	return response.JSON(c, http.StatusOK, "pratinjau alokasi biaya", res)
}

func (h *Handler) CreateGoodsReceipt(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.GoodsReceiptInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload penerimaan barang tidak valid", nil)
	}
	id, err := h.service.CreateGoodsReceipt(c.Request().Context(), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan penerimaan barang")
	}
	return response.JSON(c, http.StatusCreated, "penerimaan barang berhasil dibuat", map[string]any{"id": id})
}

func (h *Handler) CancelGoodsReceipt(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.PurchaseRequestActionInput
	_ = c.Bind(&input)
	if err := h.service.CancelGoodsReceipt(c.Request().Context(), c.Param("id"), actorID, input.Reason); err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan penerimaan barang")
	}
	return response.JSON(c, http.StatusOK, "penerimaan barang berhasil dibatalkan", nil)
}

func (h *Handler) PostGoodsReceipt(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.PostGoodsReceipt(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal memposting penerimaan barang")
	}
	return response.JSON(c, http.StatusOK, "penerimaan barang berhasil diposting", nil)
}

// DestroyOnSite records rejected QC goods destroyed before entering stock.
func (h *Handler) DestroyOnSite(c echo.Context) error {
	actorID, scope, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.DestroyOnSiteInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pemusnahan di tempat tidak valid", nil)
	}
	res, err := h.service.DestroyOnSite(c.Request().Context(), c.Param("id"), input, actorID, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memusnahkan barang ditolak di tempat")
	}
	return response.JSON(c, http.StatusCreated, "barang ditolak berhasil dimusnahkan di tempat", res)
}

// --- Vendor Bills & Three-Way Matching --------------------------------------

func (h *Handler) ListVendorBills(c echo.Context) error {
	var f domain.VendorBillFilter
	if err := c.Bind(&f); err != nil {
		return response.JSON(c, http.StatusBadRequest, "parameter filter tidak valid", nil)
	}
	_, scope := h.actor(c)
	res, err := h.service.ListVendorBills(c.Request().Context(), f, scope)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat faktur pemasok")
	}
	return response.JSONWithMeta(c, http.StatusOK, "daftar faktur pemasok", res.Items,
		h.pageMeta(res.Total, res.Page, res.Limit, res.Summary))
}

func (h *Handler) GetVendorBill(c echo.Context) error {
	res, err := h.service.GetVendorBill(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "detail faktur pemasok", res)
}

func (h *Handler) BillingOptions(c echo.Context) error {
	_, headerScope := h.actor(c)
	scope := effectiveOptionOutletScope(c, headerScope)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	res, err := h.service.BillingOptions(c.Request().Context(), scope, c.QueryParam("q"), limit)
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat pesanan siap ditagih")
	}
	return response.JSON(c, http.StatusOK, "pesanan siap ditagih", res)
}

func (h *Handler) SearchBillsForReturn(c echo.Context) error {
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	var vendorID *int
	if raw := strings.TrimSpace(c.QueryParam("vendor_id")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			vendorID = &parsed
		}
	}
	var goodsReceiptID *string
	if raw := strings.TrimSpace(c.QueryParam("goods_receipt_id")); raw != "" {
		goodsReceiptID = &raw
	}
	items, err := h.service.SearchBillsForReturn(c.Request().Context(), c.QueryParam("q"), vendorID, goodsReceiptID, limit)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencari faktur pemasok untuk retur")
	}
	return response.JSON(c, http.StatusOK, "faktur pemasok untuk retur berhasil dimuat", items)
}

func (h *Handler) CreateVendorBill(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.VendorBillInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload faktur pemasok tidak valid", nil)
	}
	id, err := h.service.CreateVendorBill(c.Request().Context(), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal menyimpan faktur pemasok")
	}
	return response.JSON(c, http.StatusCreated, "faktur pemasok berhasil dicatat", map[string]any{"id": id})
}

func (h *Handler) CancelVendorBill(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.CancelVendorBillInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pembatalan faktur pemasok tidak valid", nil)
	}
	if err := h.service.CancelVendorBill(c.Request().Context(), c.Param("id"), input, actorID); err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "faktur pemasok berhasil dibatalkan", nil)
}

func (h *Handler) RematchVendorBill(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	if err := h.service.RematchVendorBill(c.Request().Context(), c.Param("id"), actorID); err != nil {
		return h.writeServiceError(c, err, "gagal mencocokkan ulang faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "faktur pemasok berhasil dicocokkan ulang", nil)
}

func (h *Handler) ListVendorBillPayments(c echo.Context) error {
	res, err := h.service.ListVendorBillPayments(c.Request().Context(), c.Param("id"))
	if err != nil {
		return h.writeServiceError(c, err, "gagal memuat riwayat pembayaran faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "riwayat pembayaran faktur pemasok", res)
}

func (h *Handler) CreateVendorBillPayment(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.VendorBillPaymentInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pembayaran faktur pemasok tidak valid", nil)
	}
	res, err := h.service.CreateVendorBillPayment(c.Request().Context(), c.Param("id"), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal mencatat pembayaran faktur pemasok")
	}
	return response.JSON(c, http.StatusCreated, "pembayaran faktur pemasok berhasil dicatat", res)
}

func (h *Handler) VoidVendorBillPayment(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.VoidBillPaymentInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload pembatalan pembayaran tidak valid", nil)
	}
	res, err := h.service.VoidVendorBillPayment(c.Request().Context(), c.Param("id"), c.Param("payment_id"), input, actorID)
	if err != nil {
		return h.writeServiceError(c, err, "gagal membatalkan pembayaran faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "pembayaran faktur pemasok berhasil dibatalkan", res)
}

func (h *Handler) ForceApproveVendorBill(c echo.Context) error {
	actorID, _, err := h.actorUUID(c)
	if err != nil {
		return response.JSON(c, http.StatusUnauthorized, err.Error(), nil)
	}
	var input domain.ForceApproveInput
	if err := c.Bind(&input); err != nil {
		return response.JSON(c, http.StatusBadRequest, "payload persetujuan selisih tidak valid", nil)
	}
	if err := h.service.ForceApproveVendorBill(c.Request().Context(), c.Param("id"), actorID, input); err != nil {
		return h.writeServiceError(c, err, "gagal menyetujui paksa faktur pemasok")
	}
	return response.JSON(c, http.StatusOK, "faktur pemasok disetujui paksa dengan catatan selisih", nil)
}
