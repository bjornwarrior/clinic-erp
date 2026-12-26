package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/username/project-erp/backend/internal/modules/documents/domain"
)

func decodeList[T any](t *testing.T, out map[string]any) []T {
	t.Helper()
	b, err := json.Marshal(out["data"])
	if err != nil {
		t.Fatalf("marshal list: %v", err)
	}
	var items []T
	if err := json.Unmarshal(b, &items); err != nil {
		t.Fatalf("unmarshal list: %v (raw=%s)", err, string(b))
	}
	return items
}

func metaMap(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	m, ok := out["meta"].(map[string]any)
	if !ok {
		t.Fatalf("meta tidak ditemukan: %v", out)
	}
	return m
}

func sigBySlot(sigs []domain.SignatureRecord) map[string]domain.SignatureRecord {
	res := make(map[string]domain.SignatureRecord, len(sigs))
	for _, s := range sigs {
		res[s.SlotKey] = s
	}
	return res
}

func TestDocumentsFase2ASignerSearchAssignmentDualModeAndLock(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	mayaTok, cleanMaya := issueTokenForUsername(t, env.pool, "maya.anggraini")
	defer cleanMaya()
	citraTok, cleanCitra := issueTokenForUsername(t, env.pool, "citra.halimah")
	defer cleanCitra()

	var mayaUserID, mayaEmpID, citraUserID, citraEmpID string
	if err := env.pool.QueryRow(ctx, `SELECT e.user_id::text, e.id::text FROM hr.employees e WHERE e.employee_number = 'EMP-2026-100'`).Scan(&mayaUserID, &mayaEmpID); err != nil {
		t.Fatalf("cari Maya: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT e.user_id::text, e.id::text FROM hr.employees e WHERE e.employee_number = 'EMP-2026-103'`).Scan(&citraUserID, &citraEmpID); err != nil {
		t.Fatalf("cari Citra: %v", err)
	}

	const discID = "22222222-0012-4000-8000-000000000001"
	recSnap, outSnap := doJSON(t, env.e, http.MethodPost, "/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/snapshot", superTok, nil)
	if recSnap.Code != http.StatusOK {
		t.Fatalf("snapshot surat disipliner = %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "DISCIPLINARY_LETTER", discID)
	snapResp := decodeRenderResponse(t, outSnap)
	if snapResp.SnapshotMeta == nil {
		t.Fatal("snapshot meta kosong")
	}
	snapshotID := snapResp.SnapshotMeta.ID
	verifyToken := tokenFromVerificationURL(snapResp.VerificationURL)
	var contentHash string
	if err := env.pool.QueryRow(ctx, `SELECT content_sha256 FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&contentHash); err != nil {
		t.Fatalf("baca content_sha256: %v", err)
	}

	// 1. Snapshot initializes PENDING slots per template_signatories, with safe
	// provider prefill (HRD resolved, WITNESS empty).
	initialSigs := sigBySlot(snapResp.Signatures)
	if len(initialSigs) != 3 {
		t.Fatalf("slot PENDING awal = %d, ingin 3: %+v", len(initialSigs), snapResp.Signatures)
	}
	for key, sig := range initialSigs {
		if sig.SignatureStatus != "PENDING" {
			t.Fatalf("slot %s awal harus PENDING, dapat %s", key, sig.SignatureStatus)
		}
	}
	if got := initialSigs["hrd"].SignerName; got != "Maya Anggraini" {
		t.Fatalf("prefill HRD = %q, ingin Maya Anggraini", got)
	}
	if got := initialSigs["saksi"].SignerName; got != "" {
		t.Fatalf("prefill WITNESS harus kosong, dapat %q", got)
	}
	if snapResp.PendingCount != 3 || snapResp.SignedCount != 0 || snapResp.RefusedCount != 0 || snapResp.RequiredRemaining != 2 || snapResp.CompletionStatus != "PENDING" {
		t.Fatalf("ringkasan kelengkapan awal tidak sesuai: %+v", snapResp.CompletionSummary)
	}
	if snapResp.CompletionSummary == nil || snapResp.CompletionSummary.PendingCount != 3 {
		t.Fatalf("completion_summary awal tidak sesuai: %+v", snapResp.CompletionSummary)
	}

	// 2. Signer search endpoint: auth required, compact payload, strict HRD
	// default, relaxed strict_role opt-in, pagination caps.
	recUnauth, _ := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/signers/search?signer_source=HRD", "", nil)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("search tanpa token seharusnya 401, dapat %d", recUnauth.Code)
	}
	recSearch, outSearch := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/signers/search?signer_source=HRD&company_id=1&outlet_id=1&limit=100", mayaTok, nil)
	if recSearch.Code != http.StatusOK {
		t.Fatalf("search HRD = %d body=%s", recSearch.Code, recSearch.Body.String())
	}
	searchItems := decodeList[domain.SignerOption](t, outSearch)
	if len(searchItems) == 0 || len(searchItems) > 50 {
		t.Fatalf("jumlah hasil search HRD tidak valid: %d", len(searchItems))
	}
	searchMeta := metaMap(t, outSearch)
	if int(searchMeta["limit"].(float64)) != 50 {
		t.Fatalf("limit maksimum search harus 50, dapat %v", searchMeta["limit"])
	}
	foundMaya := false
	for _, item := range searchItems {
		if !item.IsActive {
			t.Fatalf("hasil search memuat karyawan nonaktif: %+v", item)
		}
		if item.EmployeeID == "" || item.FullName == "" || item.RoleBadge == "" {
			t.Fatalf("payload search tidak lengkap: %+v", item)
		}
		if item.EmployeeID == mayaEmpID {
			foundMaya = true
			if item.UserID == nil || *item.UserID != mayaUserID || !item.HasERPAccount {
				t.Fatalf("Maya seharusnya punya akun ERP: %+v", item)
			}
		}
	}
	if !foundMaya {
		t.Fatalf("hasil search HRD seharusnya memuat Maya: %+v", searchItems)
	}
	searchRaw := strings.ToLower(recSearch.Body.String())
	for _, forbidden := range []string{"nik", "npwp", "phone", "salary", "gaji", "3271065407980006"} {
		if strings.Contains(searchRaw, forbidden) {
			t.Fatalf("payload search membocorkan data berlebih %q: %s", forbidden, truncate(recSearch.Body.String(), 600))
		}
	}
	recStrict, outStrict := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/signers/search?signer_source=HRD&strict_role=true&q="+url.QueryEscape("Hendra"), mayaTok, nil)
	if recStrict.Code != http.StatusOK {
		t.Fatalf("search strict Hendra = %d body=%s", recStrict.Code, recStrict.Body.String())
	}
	for _, item := range decodeList[domain.SignerOption](t, outStrict) {
		if strings.Contains(item.FullName, "Hendra") {
			t.Fatalf("dokter/non-HRD seharusnya tidak muncul pada strict_role=true: %+v", item)
		}
	}
	recRelaxed, outRelaxed := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/signers/search?signer_source=HRD&strict_role=false&q="+url.QueryEscape("Hendra"), mayaTok, nil)
	if recRelaxed.Code != http.StatusOK {
		t.Fatalf("search longgar Hendra = %d body=%s", recRelaxed.Code, recRelaxed.Body.String())
	}
	if len(decodeList[domain.SignerOption](t, outRelaxed)) == 0 {
		t.Fatal("strict_role=false seharusnya dapat menemukan kandidat lintas jabatan")
	}

	// 3. Assignment endpoint: authorization, slot validation, internal vs
	// manual external, audit SIGNER_ASSIGNED, content hash unchanged.
	recForbidden, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/hrd", citraTok,
		map[string]any{"employee_id": citraEmpID, "signer_name": "Ns. Citra Halimah, S.Kep", "signer_role": "Terapis"})
	if recForbidden.Code != http.StatusForbidden {
		t.Fatalf("pengguna tanpa hak assign seharusnya 403, dapat %d body=%s", recForbidden.Code, recForbidden.Body.String())
	}
	recBadSlot, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/tidak_ada", mayaTok,
		map[string]any{"signer_name": "X"})
	if recBadSlot.Code != http.StatusBadRequest {
		t.Fatalf("slot tidak dikenal seharusnya 400, dapat %d", recBadSlot.Code)
	}
	recAssignHRD, outAssignHRD := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/hrd", mayaTok,
		map[string]any{"employee_id": mayaEmpID, "assigned_user_id": mayaUserID, "signer_name": "Maya Anggraini", "signer_role": "HR & People Operations Manager"})
	if recAssignHRD.Code != http.StatusOK {
		t.Fatalf("assign HRD = %d body=%s", recAssignHRD.Code, recAssignHRD.Body.String())
	}
	var assignedHRD domain.SignatureRecord
	decodeData(t, outAssignHRD, &assignedHRD)
	if assignedHRD.AssignedUserID == nil || *assignedHRD.AssignedUserID != mayaUserID || assignedHRD.SignatureStatus != "PENDING" {
		t.Fatalf("hasil assign HRD tidak sesuai: %+v", assignedHRD)
	}
	recAssignWitness, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/saksi", mayaTok,
		map[string]any{"signer_name": "Saksi Eksternal", "signer_role": "Saksi"})
	if recAssignWitness.Code != http.StatusOK {
		t.Fatalf("assign saksi manual = %d body=%s", recAssignWitness.Code, recAssignWitness.Body.String())
	}
	recAssignEmp, outAssignEmp := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/karyawan", mayaTok,
		map[string]any{"employee_id": citraEmpID})
	if recAssignEmp.Code != http.StatusOK {
		t.Fatalf("assign karyawan internal = %d body=%s", recAssignEmp.Code, recAssignEmp.Body.String())
	}
	var assignedEmp domain.SignatureRecord
	decodeData(t, outAssignEmp, &assignedEmp)
	if assignedEmp.AssignedUserID == nil || *assignedEmp.AssignedUserID != citraUserID || assignedEmp.SignerName != "Ns. Citra Halimah, S.Kep" {
		t.Fatalf("assign karyawan seharusnya menyimpan user_id & nama karyawan: %+v", assignedEmp)
	}
	var assignAuditCount int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs
		WHERE snapshot_id=$1::uuid AND action='SIGNER_ASSIGNED'`, snapshotID).Scan(&assignAuditCount); err != nil {
		t.Fatalf("hitung audit SIGNER_ASSIGNED: %v", err)
	}
	if assignAuditCount < 3 {
		t.Fatalf("audit SIGNER_ASSIGNED = %d, ingin minimal 3", assignAuditCount)
	}
	var hashAfterAssign string
	if err := env.pool.QueryRow(ctx, `SELECT content_sha256 FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&hashAfterAssign); err != nil {
		t.Fatalf("baca hash setelah assign: %v", err)
	}
	if hashAfterAssign != contentHash {
		t.Fatalf("content_sha256 berubah setelah assign: %s -> %s", contentHash, hashAfterAssign)
	}

	// 4. Pending inbox: assigned user only, ACTIVE snapshot only, anti-leak
	// metadata allowlist and filters.
	recInbox, outInbox := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/pending-signatures?module=hr&doc_type=DISCIPLINARY_LETTER&q=Citra", citraTok, nil)
	if recInbox.Code != http.StatusOK {
		t.Fatalf("inbox Citra = %d body=%s", recInbox.Code, recInbox.Body.String())
	}
	inboxItems := decodeList[domain.PendingSignatureItem](t, outInbox)
	foundInbox := false
	for _, item := range inboxItems {
		if item.SnapshotID == snapshotID && item.SlotKey == "karyawan" {
			foundInbox = true
			if item.DocumentTypeCode != "DISCIPLINARY_LETTER" || item.Module != "hr" || item.DocumentNumber == "" {
				t.Fatalf("metadata inbox tidak lengkap: %+v", item)
			}
			if item.SlotLabel == "" || item.CompanyName == "" {
				t.Fatalf("label slot/perusahaan inbox kosong: %+v", item)
			}
		}
	}
	if !foundInbox {
		t.Fatalf("inbox Citra seharusnya memuat slot karyawan: %+v", inboxItems)
	}
	inboxRaw := strings.ToLower(recInbox.Body.String())
	for _, forbidden := range []string{"rendered_data", "keterlambatan", "pelanggaran", "nik", "hpp", "margin"} {
		if strings.Contains(inboxRaw, forbidden) {
			t.Fatalf("inbox membocorkan %q: %s", forbidden, truncate(recInbox.Body.String(), 600))
		}
	}
	recInboxMaya, outInboxMaya := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/pending-signatures", mayaTok, nil)
	if recInboxMaya.Code != http.StatusOK {
		t.Fatalf("inbox Maya = %d body=%s", recInboxMaya.Code, recInboxMaya.Body.String())
	}
	foundMayaSlot := false
	for _, item := range decodeList[domain.PendingSignatureItem](t, outInboxMaya) {
		if item.SnapshotID == snapshotID && item.SlotKey == "hrd" {
			foundMayaSlot = true
		}
		if item.SnapshotID == snapshotID && item.SlotKey == "saksi" {
			t.Fatal("slot manual tanpa assigned_user_id tidak boleh muncul di inbox")
		}
	}
	if !foundMayaSlot {
		t.Fatal("inbox Maya seharusnya memuat slot hrd yang ditugaskan")
	}

	// 5. Assigned signer can open the document preview via bypass and execute
	// SELF_DEVICE signing; other users are rejected with 403.
	recCitraRender, outCitraRender := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/render", citraTok, nil)
	if recCitraRender.Code != http.StatusOK {
		t.Fatalf("penanda tangan tertugaskan seharusnya dapat membuka dokumen: %d body=%s", recCitraRender.Code, recCitraRender.Body.String())
	}
	citraRender := decodeRenderResponse(t, outCitraRender)
	if len(citraRender.Signatures) != 3 || citraRender.PendingCount != 3 {
		t.Fatalf("render untuk penanda tangan tidak memuat 3 slot pending: %+v", citraRender.CompletionSummary)
	}
	recSelfOther, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", superTok,
		map[string]any{"slot_key": "hrd", "signature_status": "SIGNED", "signing_mode": "SELF_DEVICE", "consent_accepted": true})
	if recSelfOther.Code != http.StatusForbidden {
		t.Fatalf("SELF_DEVICE oleh akun selain assigned_user_id seharusnya 403, dapat %d body=%s", recSelfOther.Code, recSelfOther.Body.String())
	}
	recSelf, outSelf := doMultipartSignature(t, env.e, snapshotID, citraTok,
		map[string]string{
			"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SELF_DEVICE",
			"capture_method": "DRAW", "consent_accepted": "true", "notes": "Saya memahami isi surat.",
		}, "tanda-tangan.png", testSignaturePNG(t))
	if recSelf.Code != http.StatusOK {
		t.Fatalf("SELF_DEVICE karyawan = %d body=%s", recSelf.Code, recSelf.Body.String())
	}
	var selfRec domain.SignatureRecord
	decodeData(t, outSelf, &selfRec)
	if selfRec.SigningMode != "SELF_DEVICE" || selfRec.SignerUserID == nil || *selfRec.SignerUserID != citraUserID ||
		selfRec.CapturedByUserID == nil || *selfRec.CapturedByUserID != citraUserID ||
		selfRec.CaptureMethod == nil || *selfRec.CaptureMethod != "DRAW" ||
		!selfRec.HasImage || selfRec.SignatureSHA256 == nil || len(*selfRec.SignatureSHA256) != 64 ||
		selfRec.ConsentAccepted != true {
		t.Fatalf("record SELF_DEVICE tidak sesuai: %+v", selfRec)
	}
	var dbImageKey *string
	var dbCaptureMethod, dbMode string
	var dbActorIP *string
	if err := env.pool.QueryRow(ctx, `SELECT signature_image_key, capture_method, signing_mode, actor_ip_hash::text
		FROM documents.document_signatures WHERE snapshot_id=$1::uuid AND slot_key='karyawan'`, snapshotID).
		Scan(&dbImageKey, &dbCaptureMethod, &dbMode, &dbActorIP); err != nil {
		t.Fatalf("baca signature DB: %v", err)
	}
	if dbImageKey == nil || !strings.HasPrefix(*dbImageKey, "signatures/") || dbCaptureMethod != "DRAW" || dbMode != "SELF_DEVICE" || dbActorIP == nil || len(*dbActorIP) != 64 {
		t.Fatalf("kolom signature DB tidak sesuai: image=%v method=%s mode=%s ip=%v", dbImageKey, dbCaptureMethod, dbMode, dbActorIP)
	}
	var sigAuditCount int
	if err := env.pool.QueryRow(ctx, `SELECT count(*) FROM documents.document_access_logs
		WHERE snapshot_id=$1::uuid AND action='SIGNATURE_RECORD' AND actor_user_id=$2::uuid`, snapshotID, citraUserID).Scan(&sigAuditCount); err != nil {
		t.Fatalf("hitung audit SIGNATURE_RECORD: %v", err)
	}
	if sigAuditCount < 1 {
		t.Fatal("audit SIGNATURE_RECORD SELF_DEVICE tidak ditemukan")
	}

	// Lock terminal slot: overwrite must fail (409/422).
	recLock, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", superTok,
		map[string]any{"slot_key": "karyawan", "signature_status": "SIGNED", "signing_mode": "SHARED_DEVICE", "consent_accepted": true})
	if recLock.Code != http.StatusConflict && recLock.Code != http.StatusUnprocessableEntity {
		t.Fatalf("menimpa slot SIGNED seharusnya 409/422, dapat %d body=%s", recLock.Code, recLock.Body.String())
	}
	recAssignLocked, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/karyawan", mayaTok,
		map[string]any{"signer_name": "Orang Lain"})
	if recAssignLocked.Code != http.StatusConflict && recAssignLocked.Code != http.StatusUnprocessableEntity {
		t.Fatalf("mengubah penanda tangan slot SIGNED seharusnya 409/422, dapat %d body=%s", recAssignLocked.Code, recAssignLocked.Body.String())
	}

	// 6. SHARED_DEVICE: operator (admin) records refusal on HRD slot assigned
	// to Maya; captured_by_user_id differs from signer_user_id, signer_name
	// stays Maya (not operator), notes required, IP hash stored.
	recSharedForbidden, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", citraTok,
		map[string]any{"slot_key": "hrd", "signature_status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE", "notes": "tidak berwenang"})
	if recSharedForbidden.Code != http.StatusForbidden {
		t.Fatalf("SHARED_DEVICE oleh operator tanpa hak seharusnya 403, dapat %d body=%s", recSharedForbidden.Code, recSharedForbidden.Body.String())
	}
	recRefuseNoNotes, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", superTok,
		map[string]any{"slot_key": "hrd", "signature_status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE"})
	if recRefuseNoNotes.Code != http.StatusBadRequest {
		t.Fatalf("REFUSED_TO_SIGN tanpa notes seharusnya 400, dapat %d body=%s", recRefuseNoNotes.Code, recRefuseNoNotes.Body.String())
	}
	recRefuse, outRefuse := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", superTok,
		map[string]any{"slot_key": "hrd", "signature_status": "REFUSED_TO_SIGN", "signing_mode": "SHARED_DEVICE", "notes": "Menolak menandatangani karena keberatan isi."})
	if recRefuse.Code != http.StatusOK {
		t.Fatalf("SHARED_DEVICE REFUSED_TO_SIGN = %d body=%s", recRefuse.Code, recRefuse.Body.String())
	}
	var sharedRec domain.SignatureRecord
	decodeData(t, outRefuse, &sharedRec)
	if sharedRec.SigningMode != "SHARED_DEVICE" || sharedRec.SignerUserID == nil || *sharedRec.SignerUserID != mayaUserID ||
		sharedRec.CapturedByUserID == nil || *sharedRec.CapturedByUserID != env.admin ||
		sharedRec.SignerName != "Maya Anggraini" || sharedRec.AssignedUserID == nil || *sharedRec.AssignedUserID != mayaUserID {
		t.Fatalf("record SHARED_DEVICE tidak sesuai: %+v", sharedRec)
	}
	if sharedRec.SignerName == "Super Administrator" {
		t.Fatal("nama operator tidak boleh menimpa nama penanda tangan")
	}
	if sharedRec.Notes == "" || sharedRec.CaptureMethod == nil || *sharedRec.CaptureMethod != "NONE" {
		t.Fatalf("field SHARED_DEVICE tidak lengkap: %+v", sharedRec)
	}
	var dbSharedIP *string
	if err := env.pool.QueryRow(ctx, `SELECT actor_ip_hash::text FROM documents.document_signatures
		WHERE snapshot_id=$1::uuid AND slot_key='hrd'`, snapshotID).Scan(&dbSharedIP); err != nil {
		t.Fatalf("baca actor_ip_hash SHARED_DEVICE: %v", err)
	}
	if dbSharedIP == nil || len(strings.TrimSpace(*dbSharedIP)) != 64 {
		t.Fatalf("actor_ip_hash SHARED_DEVICE harus 64 hex: %v", dbSharedIP)
	}
	recLockSelf, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", mayaTok,
		map[string]any{"slot_key": "hrd", "signature_status": "SIGNED", "signing_mode": "SELF_DEVICE", "consent_accepted": true})
	if recLockSelf.Code != http.StatusConflict && recLockSelf.Code != http.StatusUnprocessableEntity {
		t.Fatalf("menimpa slot REFUSED_TO_SIGN seharusnya 409/422, dapat %d body=%s", recLockSelf.Code, recLockSelf.Body.String())
	}

	// Optional witness slot can be signed by operator without changing the
	// external signer name; completion summary reflects final slot state.
	recWitness, outWitness := doMultipartSignature(t, env.e, snapshotID, mayaTok,
		map[string]string{"slot_key": "saksi", "status": "SIGNED", "signing_mode": "SHARED_DEVICE", "capture_method": "UPLOAD"},
		"saksi.png", testSignaturePNG(t))
	if recWitness.Code != http.StatusOK {
		t.Fatalf("SHARED_DEVICE saksi = %d body=%s", recWitness.Code, recWitness.Body.String())
	}
	var witnessRec domain.SignatureRecord
	decodeData(t, outWitness, &witnessRec)
	if witnessRec.SignerName != "Saksi Eksternal" || witnessRec.SignerUserID != nil || witnessRec.CapturedByUserID == nil || *witnessRec.CapturedByUserID != mayaUserID {
		t.Fatalf("record saksi eksternal tidak sesuai: %+v", witnessRec)
	}
	recFinalRender, outFinalRender := doJSON(t, env.e, http.MethodGet,
		"/api/v1/documents/DISCIPLINARY_LETTER/"+discID+"/render?mode=archive", superTok, nil)
	if recFinalRender.Code != http.StatusOK {
		t.Fatalf("render akhir = %d body=%s", recFinalRender.Code, recFinalRender.Body.String())
	}
	finalResp := decodeRenderResponse(t, outFinalRender)
	if finalResp.PendingCount != 0 || finalResp.SignedCount != 2 || finalResp.RefusedCount != 1 || finalResp.RequiredRemaining != 1 || finalResp.CompletionStatus != "PARTIAL" {
		t.Fatalf("ringkasan kelengkapan akhir tidak sesuai: %+v", finalResp.CompletionSummary)
	}
	var hashAfterSign string
	if err := env.pool.QueryRow(ctx, `SELECT content_sha256 FROM documents.document_snapshots WHERE id=$1::uuid`, snapshotID).Scan(&hashAfterSign); err != nil {
		t.Fatalf("baca hash setelah signing: %v", err)
	}
	if hashAfterSign != contentHash {
		t.Fatalf("content_sha256 berubah setelah signing: %s -> %s", contentHash, hashAfterSign)
	}

	// Signed/refused slots disappear from the assignee inbox.
	for _, token := range []string{citraTok, mayaTok} {
		rec, out := doJSON(t, env.e, http.MethodGet, "/api/v1/documents/pending-signatures", token, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("inbox setelah tanda tangan = %d body=%s", rec.Code, rec.Body.String())
		}
		for _, item := range decodeList[domain.PendingSignatureItem](t, out) {
			if item.SnapshotID == snapshotID {
				t.Fatalf("slot terminal masih muncul di inbox: %+v", item)
			}
		}
	}

	// 7. Revoke: not assignable/signable, gone from inbox, public QR REVOKED,
	// MINIMAL_LETTER stays masked and exposes no new columns.
	if err := env.svc.RevokeSnapshot(ctx, nil, "DISCIPLINARY_LETTER", discID, "Uji pembatalan 2A", env.admin); err != nil {
		t.Fatalf("revoke snapshot: %v", err)
	}
	recRevokedRender, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", mayaTok,
		map[string]any{"slot_key": "saksi", "signature_status": "PENDING", "signing_mode": "SHARED_DEVICE"})
	if recRevokedRender.Code != http.StatusUnprocessableEntity {
		t.Fatalf("signature pada snapshot REVOKED seharusnya 422, dapat %d", recRevokedRender.Code)
	}
	recRevokedAssign, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/saksi", mayaTok,
		map[string]any{"signer_name": "Saksi Baru"})
	if recRevokedAssign.Code != http.StatusUnprocessableEntity {
		t.Fatalf("assign pada snapshot REVOKED seharusnya 422, dapat %d", recRevokedAssign.Code)
	}
	recPub, outPub := doJSON(t, env.e, http.MethodGet, "/api/v1/public/verify/"+verifyToken, "", nil)
	if recPub.Code != http.StatusOK {
		t.Fatalf("verifikasi publik revoked = %d body=%s", recPub.Code, recPub.Body.String())
	}
	dto := decodePublicResponse(t, outPub)
	if dto.VerificationStatus != "REVOKED" {
		t.Fatalf("status verifikasi publik seharusnya REVOKED, dapat %+v", dto)
	}
	if dto.DocumentTypeName != "Surat Resmi" || len(dto.Signatories) != 0 || dto.OutletName != "" {
		t.Fatalf("MINIMAL_LETTER harus tetap menyembunyikan metadata: %+v", dto)
	}
	pubRaw := strings.ToLower(recPub.Body.String())
	for _, forbidden := range []string{
		"assigned_user_id", "captured_by_user_id", "actor_ip_hash", "signing_mode",
		"signatories", "dewi anggraini", "maya anggraini", "saksi eksternal", "keterlambatan", "pelanggaran",
	} {
		if strings.Contains(pubRaw, forbidden) {
			t.Fatalf("respons publik membocorkan %q: %s", forbidden, truncate(recPub.Body.String(), 600))
		}
	}
}

func TestDocumentsFase2AConsentRequiredWhenTemplateNeedsConsent(t *testing.T) {
	env := newDocsTestEnv(t)
	ctx := context.Background()
	superTok, cleanSuper := issueTestToken(t, env.pool, "SUPER_ADMIN")
	defer cleanSuper()
	citraTok, cleanCitra := issueTokenForUsername(t, env.pool, "citra.halimah")
	defer cleanCitra()

	const leaveID = "10568f8c-eb7d-4a40-915b-2c623d5c4a8e"
	recSnap, outSnap := doJSON(t, env.e, http.MethodPost, "/api/v1/documents/LEAVE_REQUEST/"+leaveID+"/snapshot", superTok, nil)
	if recSnap.Code != http.StatusOK {
		t.Fatalf("snapshot cuti = %d body=%s", recSnap.Code, recSnap.Body.String())
	}
	registerSnapshotCleanup(t, env.pool, "LEAVE_REQUEST", leaveID)
	resp := decodeRenderResponse(t, outSnap)
	if resp.SnapshotMeta == nil {
		t.Fatal("snapshot meta kosong")
	}
	snapshotID := resp.SnapshotMeta.ID
	// Mark the frozen template as requiring explicit consent and assign the
	// employee slot to Citra, then verify consent validation.
	if _, err := env.pool.Exec(ctx, `UPDATE documents.document_snapshots
		SET rendered_template = jsonb_set(rendered_template, '{is_need_consent}', 'true'::jsonb)
		WHERE id = $1::uuid`, snapshotID); err != nil {
		t.Fatalf("aktifkan is_need_consent: %v", err)
	}
	var citraUserID, citraEmpID string
	if err := env.pool.QueryRow(ctx, `SELECT user_id::text, id::text FROM hr.employees WHERE employee_number='EMP-2026-103'`).Scan(&citraUserID, &citraEmpID); err != nil {
		t.Fatalf("cari Citra: %v", err)
	}
	recAssign, _ := doJSON(t, env.e, http.MethodPut,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatories/karyawan", superTok,
		map[string]any{"employee_id": citraEmpID})
	if recAssign.Code != http.StatusOK {
		t.Fatalf("assign karyawan cuti = %d body=%s", recAssign.Code, recAssign.Body.String())
	}
	recNoConsent, _ := doJSON(t, env.e, http.MethodPost,
		"/api/v1/documents/snapshots/"+snapshotID+"/signatures", citraTok,
		map[string]any{"slot_key": "karyawan", "signature_status": "SIGNED", "signing_mode": "SELF_DEVICE", "consent_accepted": false})
	if recNoConsent.Code != http.StatusBadRequest {
		t.Fatalf("SIGNED tanpa consent saat is_need_consent=true seharusnya 400, dapat %d body=%s", recNoConsent.Code, recNoConsent.Body.String())
	}
	recConsent, outConsent := doMultipartSignature(t, env.e, snapshotID, citraTok,
		map[string]string{"slot_key": "karyawan", "status": "SIGNED", "signing_mode": "SELF_DEVICE", "capture_method": "DRAW", "consent_accepted": "true"},
		"persetujuan.png", testSignaturePNG(t))
	if recConsent.Code != http.StatusOK {
		t.Fatalf("SIGNED dengan consent = %d body=%s", recConsent.Code, recConsent.Body.String())
	}
	var sig domain.SignatureRecord
	decodeData(t, outConsent, &sig)
	if !sig.ConsentAccepted || sig.CapturedByUserID == nil || *sig.CapturedByUserID != citraUserID {
		t.Fatalf("record consent tidak sesuai: %+v", sig)
	}
}
