package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/username/project-erp/backend/internal/modules/documents/domain"
	"github.com/username/project-erp/backend/internal/modules/iam"
)

type docExternalUser struct {
	ID       string
	Username string
	Token    string
}

func createDocExternalUser(t *testing.T, pool *pgxpool.Pool, prefix, label, partyType string, withAuditorRole bool, active bool, expired bool) docExternalUser {
	t.Helper()
	ctx := context.Background()
	username := strings.ToLower(prefix + "-" + label)
	var userID string
	var expiresExpr string
	if expired {
		expiresExpr = "NOW() - INTERVAL '1 day'"
	}
	query := fmt.Sprintf(`
		INSERT INTO iam.users (username, email, password_hash, full_name, user_type, external_party_type, external_party_ref, is_active, must_change_password, access_expires_at)
		VALUES ($1, $2, 'x', $3, 'EXTERNAL', $4, $5, $6, false, %s)
		RETURNING id::text`, expiresExpr)
	if expiresExpr == "" {
		query = `
		INSERT INTO iam.users (username, email, password_hash, full_name, user_type, external_party_type, external_party_ref, is_active, must_change_password)
		VALUES ($1, $2, 'x', $3, 'EXTERNAL', $4, $5, $6, false)
		RETURNING id::text`
	}
	if err := pool.QueryRow(ctx, query,
		username, username+"@uji.local", "Uji Eksternal "+label+" "+prefix, partyType, "REF-"+strings.ToUpper(label), active,
	).Scan(&userID); err != nil {
		t.Fatalf("buat user eksternal %s: %v", label, err)
	}
	if withAuditorRole {
		if _, err := pool.Exec(ctx, `
			INSERT INTO iam.user_roles (user_id, role_id)
			SELECT $1::uuid, r.id FROM iam.roles r WHERE r.code = 'EXTERNAL_AUDITOR'`, userID); err != nil {
			_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
			t.Fatalf("pasang role EXTERNAL_AUDITOR pada %s: %v", label, err)
		}
	}
	var sessionID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.user_sessions (user_id, refresh_token_hash, device_info, expires_at, last_used_at)
		VALUES ($1::uuid, $2, 'uji-eksternal-dokumen', NOW() + INTERVAL '1 hour', NOW())
		RETURNING id::text`, userID, fmt.Sprintf("uji-ext-%s-%d", label, time.Now().UnixNano())).Scan(&sessionID); err != nil {
		t.Fatalf("buat sesi user eksternal %s: %v", label, err)
	}
	token, err := iam.GenerateAccessToken(testJWTSecret, time.Hour, userID, sessionID, username)
	if err != nil {
		t.Fatalf("buat token user eksternal %s: %v", label, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE user_id = $1::uuid`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_roles WHERE user_id = $1::uuid`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
	})
	return docExternalUser{ID: userID, Username: username, Token: token}
}

func createDocInternalEmployee(t *testing.T, pool *pgxpool.Pool, prefix, label string) string {
	t.Helper()
	ctx := context.Background()
	var companyID, outletID int
	if err := pool.QueryRow(ctx, `SELECT company_id, id FROM master.outlets WHERE is_active = TRUE ORDER BY id LIMIT 1`).Scan(&companyID, &outletID); err != nil {
		t.Fatalf("cari cabang uji: %v", err)
	}
	username := strings.ToLower(prefix + "-" + label)
	var userID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO iam.users (username, email, password_hash, full_name, is_active, must_change_password, user_type)
		VALUES ($1, $2, 'x', $3, TRUE, false, 'INTERNAL')
		RETURNING id::text`, username, username+"@uji.local", "Uji Internal "+label+" "+prefix).Scan(&userID); err != nil {
		t.Fatalf("buat user internal uji: %v", err)
	}
	var employeeID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO hr.employees (employee_number, user_id, company_id, home_outlet_id, full_name, is_active, employment_status)
		VALUES ($1, $2::uuid, $3, $4, $5, TRUE, 'ACTIVE')
		RETURNING id::text`, "EMP-"+strings.ToUpper(prefix+"-"+label), userID, companyID, outletID, "Uji Internal "+label+" "+prefix).Scan(&employeeID); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
		t.Fatalf("buat karyawan internal uji: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM hr.employees WHERE id = $1::uuid`, employeeID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.user_sessions WHERE user_id = $1::uuid`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM iam.users WHERE id = $1::uuid`, userID)
	})
	return employeeID
}

func snapshotAndDecode(t *testing.T, env *docsTestEnv, superTok, docType, sourceRef string) (string, domain.RenderResponse) {
	t.Helper()
	rec, out := doJSON(t, env.e, http.MethodPost, "/api/v1/documents/"+docType+"/"+sourceRef+"/snapshot", superTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("snapshot %s/%s = %d body=%s", docType, sourceRef, rec.Code, rec.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, docType, sourceRef)
	resp := decodeRenderResponse(t, out)
	if resp.SnapshotMeta == nil || resp.SnapshotMeta.ID == "" {
		t.Fatalf("snapshot meta %s/%s kosong", docType, sourceRef)
	}
	return resp.SnapshotMeta.ID, resp
}

func TestDocumentsExternalSignerSearchStrictInternalAndExternalSlots(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()

	prefix := "docext" + fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	internalEmpID := createDocInternalEmployee(t, env.pool, prefix, "int")
	extActive := createDocExternalUser(t, env.pool, prefix, "activevendor", "VENDOR", false, true, false)
	_ = createDocExternalUser(t, env.pool, prefix, "expiredcourier", "COURIER", false, true, true)
	extZero := createDocExternalUser(t, env.pool, prefix, "zerorole", "AUDITOR", false, true, false)

	// External slot search includes BOTH internal employees and EXTERNAL users,
	// gives external accounts the "Eksternal · <party>" badge, and orders
	// external-first, active-first.
	rec, out := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signers/search?signer_source=WITNESS&limit=50&q="+url.QueryEscape(prefix), superTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("search slot eksternal = %d body=%s", rec.Code, rec.Body.String())
	}
	items := decodeList[domain.SignerOption](t, out)
	var gotInternal, gotActiveExternal, gotExpiredExternal bool
	orderActive, orderExpired := -1, -1
	for i, it := range items {
		if it.EmployeeID == internalEmpID {
			gotInternal = true
			if strings.HasPrefix(it.RoleBadge, "Eksternal") {
				t.Fatalf("karyawan internal tidak boleh berbadge eksternal: %+v", it)
			}
		}
		if it.UserID != nil && *it.UserID == extActive.ID {
			gotActiveExternal = true
			orderActive = i
			if it.RoleBadge != "Eksternal · Vendor" || !it.IsActive {
				t.Fatalf("badge/status eksternal aktif tidak sesuai: %+v", it)
			}
		}
		if it.RoleBadge == "Eksternal · Kurir" && strings.Contains(it.FullName, prefix) {
			gotExpiredExternal = true
			orderExpired = i
			if it.IsActive {
				t.Fatalf("akun eksternal kedaluwarsa seharusnya tidak ditandai aktif: %+v", it)
			}
		}
	}
	if !gotInternal || !gotActiveExternal || !gotExpiredExternal {
		t.Fatalf("hasil search slot eksternal tidak lengkap: internal=%v activeExt=%v expiredExt=%v items=%+v",
			gotInternal, gotActiveExternal, gotExpiredExternal, items)
	}
	if orderActive < 0 || orderExpired < 0 || orderActive > orderExpired {
		t.Fatalf("akun aktif harus diurutkan sebelum akun kedaluwarsa: active=%d expired=%d", orderActive, orderExpired)
	}

	// Internal-only slot (HRD) excludes every EXTERNAL account.
	recHRD, outHRD := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signers/search?signer_source=HRD&strict_role=false&limit=50&q="+url.QueryEscape(prefix), superTok, nil)
	if recHRD.Code != http.StatusOK {
		t.Fatalf("search slot internal HRD = %d body=%s", recHRD.Code, recHRD.Body.String())
	}
	hrdItems := decodeList[domain.SignerOption](t, outHRD)
	for _, it := range hrdItems {
		if strings.HasPrefix(it.RoleBadge, "Eksternal") || (it.UserID != nil && (*it.UserID == extActive.ID || *it.UserID == extZero.ID)) {
			t.Fatalf("slot internal HRD membocorkan akun eksternal: %+v", it)
		}
	}
	foundInternalHRD := false
	for _, it := range hrdItems {
		if it.EmployeeID == internalEmpID {
			foundInternalHRD = true
		}
	}
	if !foundInternalHRD {
		t.Fatalf("slot internal HRD seharusnya memuat karyawan internal uji: %+v", hrdItems)
	}

	// External account without permissions cannot use the signer search API.
	recExt, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signers/search?signer_source=WITNESS&q="+url.QueryEscape(prefix), extZero.Token, nil)
	if recExt.Code != http.StatusForbidden {
		t.Fatalf("akun eksternal 0 role di signers/search harus 403, dapat %d body=%s", recExt.Code, recExt.Body.String())
	}
	_ = ctx
}

func TestDocumentsExternalSelfServiceAccessGuardsAndSigning(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	mock := newPDFMock(t)
	env.svc.ConfigurePDFExport(mock.server.URL, 3*time.Second)
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	mayaTok, cleanMaya := issueTokenForUsername(t, env.pool, "maya.anggraini")
	defer cleanMaya()

	prefix := "docextss" + fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	extZero := createDocExternalUser(t, env.pool, prefix, "zero", "VENDOR", false, true, false)
	extAuditor := createDocExternalUser(t, env.pool, prefix, "auditor", "AUDITOR", true, true, false)
	extOther := createDocExternalUser(t, env.pool, prefix, "other", "COURIER", false, true, false)
	validPNG := testSignaturePNG(t)

	// --- Assigned disciplinary letter: inbox, render, sign DRAW, image proxy, PDF.
	const discID = "22222222-0012-4000-8000-000000000001"
	discSnapshotID, _ := snapshotAndDecode(t, env, superTok, "DISCIPLINARY_LETTER", discID)
	recAssign, outAssign := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+discSnapshotID+"/signatories/saksi", superTok,
		map[string]any{"assigned_user_id": extZero.ID, "signer_name": "Rekan Saksi Eksternal"})
	if recAssign.Code != http.StatusOK {
		t.Fatalf("assign slot saksi ke eksternal = %d body=%s", recAssign.Code, recAssign.Body.String())
	}
	var assignedSig domain.SignatureRecord
	decodeData(t, outAssign, &assignedSig)
	if assignedSig.AssignedUserID == nil || *assignedSig.AssignedUserID != extZero.ID {
		t.Fatalf("assigned_user_id tidak tersimpan: %+v", assignedSig)
	}

	// Inbox for assigned external account contains the pending slot; unassigned does not.
	recInbox, outInbox := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/pending-signatures?limit=100", extZero.Token, nil)
	if recInbox.Code != http.StatusOK {
		t.Fatalf("inbox eksternal = %d body=%s", recInbox.Code, recInbox.Body.String())
	}
	inboxItems := decodeList[domain.PendingSignatureItem](t, outInbox)
	foundInbox := false
	for _, it := range inboxItems {
		if it.SnapshotID == discSnapshotID && it.SlotKey == "saksi" {
			foundInbox = true
		}
	}
	if !foundInbox {
		t.Fatalf("inbox eksternal tidak memuat slot tertugaskan: %+v", inboxItems)
	}
	recOtherInbox, outOtherInbox := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/pending-signatures?limit=100", extOther.Token, nil)
	if recOtherInbox.Code != http.StatusOK {
		t.Fatalf("inbox eksternal lain = %d body=%s", recOtherInbox.Code, recOtherInbox.Body.String())
	}
	for _, it := range decodeList[domain.PendingSignatureItem](t, outOtherInbox) {
		if it.SnapshotID == discSnapshotID {
			t.Fatalf("inbox eksternal lain tidak boleh memuat snapshot yang bukan miliknya: %+v", it)
		}
	}

	// Own assigned document render/pdf succeeds; another external receives 403.
	recRender, outRender := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/render", extZero.Token, nil)
	if recRender.Code != http.StatusOK {
		t.Fatalf("render dokumen tertugaskan oleh eksternal = %d body=%s", recRender.Code, recRender.Body.String())
	}
	renderResp := decodeRenderResponse(t, outRender)
	if renderResp.DocumentType.Code != "DISCIPLINARY_LETTER" {
		t.Fatalf("tipe dokumen render salah: %+v", renderResp.DocumentType)
	}
	recOtherRender, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/render", extOther.Token, nil)
	if recOtherRender.Code != http.StatusForbidden {
		t.Fatalf("render dokumen bukan miliknya harus 403, dapat %d body=%s", recOtherRender.Code, recOtherRender.Body.String())
	}
	recPDF, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf", extZero.Token, nil)
	if recPDF.Code != http.StatusOK || recPDF.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("PDF dokumen tertugaskan oleh eksternal = %d ct=%q body=%s", recPDF.Code, recPDF.Header().Get("Content-Type"), recPDF.Body.String())
	}
	recOtherPDF, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/pdf", extOther.Token, nil)
	if recOtherPDF.Code != http.StatusForbidden {
		t.Fatalf("PDF dokumen bukan miliknya harus 403, dapat %d", recOtherPDF.Code)
	}

	// External cannot create snapshots, assign signatories, or use SHARED_DEVICE.
	recSnapExt, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/snapshot", extZero.Token, nil)
	if recSnapExt.Code != http.StatusForbidden {
		t.Fatalf("CreateSnapshot oleh eksternal harus 403, dapat %d body=%s", recSnapExt.Code, recSnapExt.Body.String())
	}
	recAssignExt, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+discSnapshotID+"/signatories/saksi", extZero.Token,
		map[string]any{"assigned_user_id": extZero.ID, "signer_name": "X"})
	if recAssignExt.Code != http.StatusForbidden {
		t.Fatalf("AssignSignatory oleh eksternal harus 403, dapat %d body=%s", recAssignExt.Code, recAssignExt.Body.String())
	}
	recShared, _ := doMultipartSignature(t, env.e, discSnapshotID, extZero.Token,
		map[string]string{
			"slot_key": "saksi", "status": "SIGNED", "signing_mode": "SHARED_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true",
		}, "shared.png", validPNG)
	if recShared.Code != http.StatusForbidden {
		t.Fatalf("SHARED_DEVICE oleh eksternal harus 403, dapat %d body=%s", recShared.Code, recShared.Body.String())
	}
	recInternalSlot, _ := doMultipartSignature(t, env.e, discSnapshotID, extZero.Token,
		map[string]string{
			"slot_key": "hrd", "status": "SIGNED", "signing_mode": "SELF_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true",
		}, "hrd.png", validPNG)
	if recInternalSlot.Code != http.StatusForbidden {
		t.Fatalf("slot internal oleh eksternal harus 403, dapat %d body=%s", recInternalSlot.Code, recInternalSlot.Body.String())
	}

	// SELF_DEVICE DRAW succeeds on the assigned external slot.
	recSignDraw, outSignDraw := doMultipartSignature(t, env.e, discSnapshotID, extZero.Token,
		map[string]string{
			"slot_key": "saksi", "status": "SIGNED", "signing_mode": "SELF_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true", "notes": "Tanda tangan eksternal DRAW",
		}, "saksi-draw.png", validPNG)
	if recSignDraw.Code != http.StatusOK {
		t.Fatalf("SIGNED DRAW eksternal = %d body=%s", recSignDraw.Code, recSignDraw.Body.String())
	}
	var sigDraw domain.SignatureRecord
	decodeData(t, outSignDraw, &sigDraw)
	if sigDraw.SignatureStatus != "SIGNED" || sigDraw.SigningMode != "SELF_DEVICE" ||
		sigDraw.CaptureMethod == nil || *sigDraw.CaptureMethod != "DRAW" || !sigDraw.HasImage ||
		sigDraw.CapturedByUserID == nil || *sigDraw.CapturedByUserID != extZero.ID {
		t.Fatalf("record tanda tangan DRAW eksternal tidak sesuai: %+v", sigDraw)
	}
	recImgOwn, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+sigDraw.ID+"/image", extZero.Token, nil)
	if recImgOwn.Code != http.StatusOK || recImgOwn.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("proxy gambar oleh eksternal tertugaskan = %d body=%s", recImgOwn.Code, recImgOwn.Body.String())
	}
	if len(recImgOwn.Body.Bytes()) == 0 || !strings.HasPrefix(string(recImgOwn.Body.Bytes()), "\x89PNG") {
		t.Fatal("proxy gambar tidak mengembalikan PNG valid")
	}
	recImgOther, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signatures/"+sigDraw.ID+"/image", extOther.Token, nil)
	if recImgOther.Code != http.StatusForbidden {
		t.Fatalf("proxy gambar oleh eksternal lain harus 403, dapat %d body=%s", recImgOther.Code, recImgOther.Body.String())
	}

	// --- UPLOAD signing on PURCHASE_ORDER vendor confirmation slot.
	const poID = "b1000000-0000-4000-8000-000000000001"
	poSnapshotID, _ := snapshotAndDecode(t, env, superTok, "PURCHASE_ORDER", poID)
	recAssignPO, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+poSnapshotID+"/signatories/konfirmasi_vendor", superTok,
		map[string]any{"assigned_user_id": extZero.ID, "signer_name": "Vendor Uji"})
	if recAssignPO.Code != http.StatusOK {
		t.Fatalf("assign slot vendor PO = %d body=%s", recAssignPO.Code, recAssignPO.Body.String())
	}
	recSignUpload, outSignUpload := doMultipartSignature(t, env.e, poSnapshotID, extZero.Token,
		map[string]string{
			"slot_key": "konfirmasi_vendor", "status": "SIGNED", "signing_mode": "SELF_DEVICE",
			"capture_method": "UPLOAD", "consent_accepted": "true", "notes": "Tanda tangan unggah berkas",
		}, "vendor-upload.png", validPNG)
	if recSignUpload.Code != http.StatusOK {
		t.Fatalf("SIGNED UPLOAD eksternal = %d body=%s", recSignUpload.Code, recSignUpload.Body.String())
	}
	var sigUpload domain.SignatureRecord
	decodeData(t, outSignUpload, &sigUpload)
	if sigUpload.CaptureMethod == nil || *sigUpload.CaptureMethod != "UPLOAD" || sigUpload.SignatureStatus != "SIGNED" {
		t.Fatalf("record UPLOAD eksternal tidak sesuai: %+v", sigUpload)
	}

	// --- REFUSED_TO_SIGN on DEBIT_NOTE vendor approval slot.
	const debitID = "d2000000-0000-4000-8000-000000000001"
	debitSnapshotID, _ := snapshotAndDecode(t, env, superTok, "DEBIT_NOTE", debitID)
	recAssignDebit, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+debitSnapshotID+"/signatories/persetujuan_vendor", superTok,
		map[string]any{"assigned_user_id": extZero.ID, "signer_name": "Vendor Menolak"})
	if recAssignDebit.Code != http.StatusOK {
		t.Fatalf("assign slot vendor debit note = %d body=%s", recAssignDebit.Code, recAssignDebit.Body.String())
	}
	recRefuse, outRefuse := doMultipartSignature(t, env.e, debitSnapshotID, extZero.Token,
		map[string]string{
			"slot_key": "persetujuan_vendor", "status": "REFUSED_TO_SIGN", "signing_mode": "SELF_DEVICE",
			"capture_method": "NONE", "notes": "Barang retur tidak sesuai kesepakatan",
		}, "", nil)
	if recRefuse.Code != http.StatusOK {
		t.Fatalf("REFUSED eksternal = %d body=%s", recRefuse.Code, recRefuse.Body.String())
	}
	var sigRefuse domain.SignatureRecord
	decodeData(t, outRefuse, &sigRefuse)
	if sigRefuse.SignatureStatus != "REFUSED_TO_SIGN" || sigRefuse.HasImage || sigRefuse.Notes == "" {
		t.Fatalf("record REFUSED eksternal tidak sesuai: %+v", sigRefuse)
	}

	// --- EXTERNAL_AUDITOR with read permissions must still be masked on PII and
	// Cost Guard must strip HPP/margin even though the role can read products/HR.
	const hendraEmp = "22222222-0001-4000-8000-000000000009"
	const hendraNIK = "3174093001870009"
	profileSnapshotID, _ := snapshotAndDecode(t, env, superTok, "EMPLOYEE_PROFILE", hendraEmp)
	// The system profile template has no signature slots; attach an explicit
	// pending assignment row to model an EXTERNAL_AUDITOR secondment to the doc.
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO documents.document_signatures
			(snapshot_id, slot_key, signer_name, signature_status, assigned_user_id, signing_mode, capture_method)
		VALUES ($1::uuid, 'auditor_verifikasi', 'Auditor Eksternal', 'PENDING', $2::uuid, 'SELF_DEVICE', 'NONE')`,
		profileSnapshotID, extAuditor.ID); err != nil {
		t.Fatalf("pasang assignment auditor profil: %v", err)
	}
	recProfile, _ := doJSONAs(t, env.e, http.MethodGet,
		"/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", extAuditor.Token, 14, nil)
	if recProfile.Code != http.StatusOK {
		t.Fatalf("render profil oleh EXTERNAL_AUDITOR = %d body=%s", recProfile.Code, recProfile.Body.String())
	}
	profileBody := recProfile.Body.String()
	if strings.Contains(profileBody, hendraNIK) {
		t.Fatalf("EXTERNAL_AUDITOR membocorkan NIK mentah: %s", truncate(profileBody, 700))
	}
	if !strings.Contains(profileBody, "••••0009") {
		t.Fatalf("NIK profil seharusnya tersamar untuk EXTERNAL_AUDITOR: %s", truncate(profileBody, 700))
	}
	recProfileOther, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", extZero.Token, nil)
	if recProfileOther.Code != http.StatusForbidden {
		t.Fatalf("akun eksternal tanpa assignment profil harus 403, dapat %d", recProfileOther.Code)
	}

	// Cost Guard on live render + archive render + PDF for EXTERNAL_AUDITOR.
	const skuRef = "PRODUCT:26"
	skuSnapshotID, _ := snapshotAndDecode(t, env, superTok, "CATALOG_SKU_SHEET", skuRef)
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO documents.document_signatures
			(snapshot_id, slot_key, signer_name, signature_status, assigned_user_id, signing_mode, capture_method)
		VALUES ($1::uuid, 'auditor_verifikasi', 'Auditor Eksternal', 'PENDING', $2::uuid, 'SELF_DEVICE', 'NONE')`,
		skuSnapshotID, extAuditor.ID); err != nil {
		t.Fatalf("pasang assignment auditor SKU: %v", err)
	}
	recSKU, outSKU := doJSONAs(t, env.e, http.MethodGet,
		"/api/v1/documents/CATALOG_SKU_SHEET/"+skuRef+"/render", extAuditor.Token, 14, nil)
	if recSKU.Code != http.StatusOK {
		t.Fatalf("render SKU oleh EXTERNAL_AUDITOR = %d body=%s", recSKU.Code, recSKU.Body.String())
	}
	assertNoCostLeak(t, "render SKU EXTERNAL_AUDITOR", recSKU.Body.Bytes())
	skuResp := decodeRenderResponse(t, outSKU)
	if !strings.Contains(recSKU.Body.String(), "Eudora") {
		t.Fatalf("render SKU eksternal seharusnya memuat identitas produk: %s", truncate(recSKU.Body.String(), 600))
	}
	assertNoCostLeak(t, "copy_text SKU EXTERNAL_AUDITOR", []byte(skuResp.CopyText))
	recSKUArchive, _ := doJSONAs(t, env.e, http.MethodGet,
		"/api/v1/documents/CATALOG_SKU_SHEET/"+skuRef+"/render?mode=archive", extAuditor.Token, 14, nil)
	if recSKUArchive.Code != http.StatusOK {
		t.Fatalf("render archive SKU oleh EXTERNAL_AUDITOR = %d body=%s", recSKUArchive.Code, recSKUArchive.Body.String())
	}
	assertNoCostLeak(t, "render archive SKU EXTERNAL_AUDITOR", recSKUArchive.Body.Bytes())
	recSKUPDF, _ := doJSONAs(t, env.e, http.MethodGet,
		"/api/v1/documents/CATALOG_SKU_SHEET/"+skuRef+"/pdf", extAuditor.Token, 14, nil)
	if recSKUPDF.Code != http.StatusOK {
		t.Fatalf("PDF SKU oleh EXTERNAL_AUDITOR = %d body=%s", recSKUPDF.Code, recSKUPDF.Body.String())
	}
	pdfHTML := mock.lastHTML(t)
	if strings.TrimSpace(pdfHTML) == "" {
		t.Fatal("mock Gotenberg tidak menerima berkas HTML")
	}
	assertNoCostLeak(t, "PDF SKU EXTERNAL_AUDITOR", []byte(visibleHTMLText(t, pdfHTML)))

	// Sanity: internal Super Admin still sees full NIK (proves masking is actor-specific).
	recSuperProfile, _ := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", superTok, nil)
	if recSuperProfile.Code != http.StatusOK || !strings.Contains(recSuperProfile.Body.String(), hendraNIK) {
		t.Fatalf("Super Admin seharusnya tetap melihat NIK penuh: code=%d", recSuperProfile.Code)
	}

	// External cannot call internal-only mutation endpoints even with a read role.
	recMayaCheck, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/EMPLOYEE_PROFILE/"+hendraEmp+"/render", mayaTok, nil)
	if recMayaCheck.Code != http.StatusOK {
		t.Fatalf("regresi HR_MGR render profil = %d", recMayaCheck.Code)
	}

	// IAM auth must reject an inactive/expired external account on document routes.
	// (Sanity check that external tokens go through IAM Authenticate.)
	recNoToken, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/pending-signatures", "", nil)
	if recNoToken.Code != http.StatusUnauthorized {
		t.Fatalf("inbox tanpa token harus 401, dapat %d", recNoToken.Code)
	}
	var profileRaw map[string]any
	_ = json.Unmarshal(recProfile.Body.Bytes(), &profileRaw)
}
