import { execFileSync } from 'node:child_process'
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test'

/**
 * E2E verification for PRD-019 Fase 2A (signer selection & dual-mode).
 *
 * Skenario:
 *  1. DISCIPLINARY_LETTER: slot HRD bebas dokter, WITNESS kosong, AJAX
 *     Searchable Select (debounce 300ms, ≤15 opsi, 2 baris + badge, keyboard).
 *  2. Penugasan HRD & WITNESS (serta Karyawan) persisten setelah dibuka ulang,
 *     audit SIGNER_ASSIGNED tercatat, content_sha256 tidak berubah.
 *  3. SELF_DEVICE oleh assigned_user_id via inbox "Tanda Tangan Saya"; akun lain
 *     yang tidak ditugaskan mendapat HTTP 403.
 *  4. SHARED_DEVICE oleh operator: captured_by_user_id berbeda dari penanda
 *     tangan, slot terkunci, dan hilang dari inbox penerima.
 *  5. Lock penimpaan slot SIGNED/REFUSED_TO_SIGN ditolak 409/422; RevokeSnapshot
 *     menghilangkan dokumen dari inbox dan QR publik menampilkan REVOKED.
 *  6. /verify/doc/:token MINIMAL_LETTER bebas nama/slot/metadata baru; nol
 *     pageerror, console error, HTTP 500, underscore/UUID mentah/raw JSON, dan
 *     tidak ada scroll horizontal.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'

const SUPER_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const SUPER_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const MAYA_IDENTIFIER = 'maya.anggraini'
const MAYA_PASSWORD = 'Glory@2026'
const CITRA_IDENTIFIER = 'citra.halimah'
const CITRA_PASSWORD = 'Glory@2026'

const EMP_DEWI = '22222222-0001-4000-8000-000000000006'
const EMP_CITRA = '11111111-2026-4000-8000-000000000103'
const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

interface HealthTracker {
  pageErrors: string[]
  consoleErrors: string[]
  serverErrors: Array<{ path: string; status: number }>
}

type ApiResult = { status: number; body: any }

let superToken = ''
let mayaToken = ''
let citraToken = ''
let mayaUserId = ''
let citraUserId = ''
let superUserId = ''

let actionId = ''
let actionReason = ''
let snapshotId = ''
let verificationToken = ''
let contentHash = ''

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function cleanupSourceRef(ref: string) {
  if (!ref) return
  try {
    psql(
      `BEGIN;
       DELETE FROM documents.document_signatures
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots
           WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${ref}'
         );
       DELETE FROM documents.document_access_logs
         WHERE source_document_ref='${ref}'
            OR snapshot_id IN (
              SELECT id FROM documents.document_snapshots
              WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${ref}'
            );
       DELETE FROM documents.document_snapshots
         WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${ref}';
       DELETE FROM hr.disciplinary_actions WHERE id='${ref}';
       DELETE FROM logs.hr_audit_logs
         WHERE entity_type='DISCIPLINARY_ACTION' AND entity_id='${ref}';
       COMMIT;`,
    )
  } catch {
    // Database may not be reachable from the test host; nothing else to do.
  }
}

async function loginApi(request: APIRequestContext, identifier: string, password: string): Promise<string> {
  const res = await request.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier, password, force_takeover: true },
  })
  if (!res.ok()) {
    throw new Error(`Login API ${identifier} gagal: ${res.status()} ${await res.text()}`)
  }
  const body = await res.json()
  const token: string | undefined = body?.data?.access_token
  expect(token, `access token ${identifier} tidak ditemukan`).toBeTruthy()
  return token as string
}

async function apiRequest(
  request: APIRequestContext,
  method: 'GET' | 'POST' | 'PUT' | 'DELETE',
  path: string,
  token?: string,
  data?: unknown,
): Promise<ApiResult> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await request.fetch(`${API_BASE_URL}${path}`, {
    method,
    headers,
    data: data === undefined ? undefined : data,
  })
  let body: any = null
  const text = await res.text()
  try {
    body = text ? JSON.parse(text) : null
  } catch {
    body = text
  }
  return { status: res.status(), body }
}

function tokenFromVerificationUrl(url: string | undefined): string {
  if (!url) return ''
  return url.split('/').filter(Boolean).pop() || ''
}

/** Injects a cached JWT before the SPA boots (avoids repeated login calls). */
async function injectToken(page: Page, token: string) {
  await page.addInitScript(
    ([key, value]) => window.localStorage.setItem(key, value),
    [ACCESS_TOKEN_KEY, token] as [string, string],
  )
}

function trackHealth(page: Page): HealthTracker {
  const health: HealthTracker = { pageErrors: [], consoleErrors: [], serverErrors: [] }
  page.on('pageerror', (error) => health.pageErrors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') health.consoleErrors.push(message.text())
  })
  page.on('response', (response) => {
    if (response.status() >= 500) {
      health.serverErrors.push({ path: new URL(response.url()).pathname, status: response.status() })
    }
  })
  return health
}

async function assertHealthy(health: HealthTracker) {
  expect(health.pageErrors, `pageerror: ${JSON.stringify(health.pageErrors)}`).toEqual([])
  expect(health.consoleErrors, `console error: ${JSON.stringify(health.consoleErrors)}`).toEqual([])
  expect(health.serverErrors, `HTTP 5xx: ${JSON.stringify(health.serverErrors)}`).toEqual([])
}

async function assertNoHorizontalScroll(page: Page, label: string) {
  const overflow = await page.evaluate(() => ({
    documentScroll: document.documentElement.scrollWidth,
    documentClient: document.documentElement.clientWidth,
    bodyScroll: document.body.scrollWidth,
    bodyClient: document.body.clientWidth,
  }))
  expect(
    overflow.documentScroll <= overflow.documentClient + 1,
    `${label}: scroll horizontal dokumen (${overflow.documentScroll} > ${overflow.documentClient})`,
  ).toBe(true)
  expect(
    overflow.bodyScroll <= overflow.bodyClient + 1,
    `${label}: scroll horizontal body (${overflow.bodyScroll} > ${overflow.bodyClient})`,
  ).toBe(true)
}

function assertCleanVisibleText(text: string, label: string) {
  // Token verifikasi publik memakai base64url (boleh mengandung "-" / "_").
  const normalized = text.replace(/https?:\/\/\S+\/verify\/doc\/[A-Za-z0-9_-]{43}/g, '<tautan-verifikasi>')
  expect(normalized, `${label}: mengandung underscore`).not.toContain('_')
  expect(normalized, `${label}: mengandung UUID mentah`).not.toMatch(UUID_RE)
  expect(normalized, `${label}: mengandung key JSON mentah`).not.toMatch(
    /"(snapshot_id|slot_key|assigned_user_id|captured_by_user_id|signer_user_id|signer_name|rendered_data|content_sha256)"\s*:/,
  )
  expect(normalized, `${label}: mengandung dump objek JSON`).not.toContain('{"')
  expect(normalized, `${label}: mengandung placeholder mentah`).not.toMatch(/\{\{[^}]+\}\}/)
}

/** Opens /hr/employees, searches Dewi, opens detail, then the document preview. */
async function openDisciplinaryDocument(page: Page, reason: string) {
  await page.goto('/hr/employees')
  const searchInput = page.getByPlaceholder('Cari nama / NIP / email / no. HP...')
  await expect(searchInput).toBeVisible()
  await searchInput.fill('Dewi Anggraini')
  const employeeRow = page.locator('table tbody tr', { hasText: 'Dewi Anggraini' }).first()
  await expect(employeeRow).toBeVisible()
  await employeeRow.click()

  await expect(page.getByRole('heading', { name: 'Dewi Anggraini' }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Kompensasi & Kinerja' }).click()
  await clickActionPreview(page, reason)
}

async function clickActionPreview(page: Page, reason: string) {
  const row = page
    .locator('div')
    .filter({ hasText: reason })
    .filter({ has: page.getByTestId('document-action-menu-trigger') })
    .last()
  await expect(row, `baris tindakan disipliner ${reason} tidak ditemukan`).toBeVisible()
  await row.getByTestId('document-action-menu-trigger').click()
  await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
  await expect(page.getByTestId('document-preview-modal')).toBeVisible()
}

async function closePreview(page: Page) {
  await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
  await expect(page.getByTestId('document-preview-modal')).toBeHidden()
}

async function drawSignatureOnCanvas(page: Page) {
  const canvas = page.getByTestId('signature-canvas')
  await expect(canvas).toBeVisible()
  const box = await canvas.boundingBox()
  expect(box, 'kanvas tanda tangan tidak memiliki ukuran').not.toBeNull()
  const { x, y, width, height } = box!
  await page.mouse.move(x + width * 0.15, y + height * 0.55)
  await page.mouse.down()
  for (let i = 1; i <= 24; i += 1) {
    const px = x + width * (0.15 + (0.65 * i) / 24)
    const py = y + height * (0.55 + 0.2 * Math.sin(i / 2))
    await page.mouse.move(px, py)
    await page.waitForTimeout(12)
  }
  await page.mouse.up()
}

async function refreshSnapshotMeta(request: APIRequestContext, token: string) {
  const render = await apiRequest(
    request,
    'GET',
    `/documents/DISCIPLINARY_LETTER/${actionId}/render`,
    token,
  )
  expect(render.status, `render dokumen gagal: ${JSON.stringify(render.body)}`).toBe(200)
  const meta = render.body?.data?.snapshot_meta
  expect(meta, 'snapshot_meta tidak ditemukan pada respons render').toBeTruthy()
  snapshotId = meta.id
  contentHash = meta.content_sha256
  verificationToken = tokenFromVerificationUrl(meta.verification_url)
  return render.body.data
}

async function assertOptionBadgesAndLines(option: Locator, expectedName: string) {
  await expect(option).toContainText(expectedName)
  await expect(option).toContainText('HRD')
  await expect(option).toContainText('Punya Akun ERP')
  // Baris pertama: nama + badge. Baris kedua: NIP, jabatan, cabang.
  const text = await option.innerText()
  const lines = text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
  expect(lines.length, `opsi harus memuat dua baris informasi: ${text}`).toBeGreaterThanOrEqual(2)
  expect(text).toMatch(/EMP-\d{4}-\d{3}/)
}

test.describe.serial('PRD-019 Fase 2A — penanda tangan & dual-mode', () => {
  test.beforeAll(async ({ request }) => {
    superToken = await loginApi(request, SUPER_IDENTIFIER, SUPER_PASSWORD)
    mayaToken = await loginApi(request, MAYA_IDENTIFIER, MAYA_PASSWORD)
    citraToken = await loginApi(request, CITRA_IDENTIFIER, CITRA_PASSWORD)

    const meSuper = await apiRequest(request, 'GET', '/auth/me', superToken)
    const meMaya = await apiRequest(request, 'GET', '/auth/me', mayaToken)
    const meCitra = await apiRequest(request, 'GET', '/auth/me', citraToken)
    superUserId = meSuper.body?.data?.profile?.id
    mayaUserId = meMaya.body?.data?.profile?.id
    citraUserId = meCitra.body?.data?.profile?.id
    expect(superUserId && mayaUserId && citraUserId, 'user id seed tidak lengkap').toBeTruthy()

    actionReason = `E2E-2A-${Date.now().toString(36)}`
    const created = await apiRequest(
      request,
      'POST',
      `/hr/employees/${EMP_DEWI}/disciplinary-actions`,
      superToken,
      {
        action_type: 'SP1',
        reason: actionReason,
        action_date: '2026-12-26',
      },
    )
    expect(created.status, `buat tindakan disipliner: ${JSON.stringify(created.body)}`).toBe(201)
    actionId = created.body?.data?.id
    expect(actionId).toBeTruthy()
  })

  test.afterAll(() => {
    cleanupSourceRef(actionId)
  })

  test('Skenario 1 — HRD bukan dokter, WITNESS kosong, AJAX Select sesuai DESIGN.md', async ({ page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openDisciplinaryDocument(page, actionReason)

    // Dokumen belum ber-snapshot -> alur terbitkan snapshot jelas.
    await expect(page.getByTestId('issue-snapshot-button')).toBeVisible()
    await page.getByTestId('issue-snapshot-button').click()
    await expect(page.getByTestId('signature-completion-summary')).toBeVisible()
    await expect(page.getByTestId('signature-slot-hrd')).toBeVisible()

    const render = await refreshSnapshotMeta(page.request, superToken)
    expect(render.snapshot_meta.verification_status).toBe('ACTIVE')
    expect(verificationToken).toMatch(/^[A-Za-z0-9_-]{43}$/)

    // Slot HRD bukan dokter/manajemen literal; WITNESS kosong sebelum ditetapkan.
    const hrdSlot = page.getByTestId('signature-slot-hrd')
    await expect(hrdSlot).toContainText('Maya Anggraini')
    await expect(hrdSlot).not.toContainText(/dr\.|Dokter|Nadya/i)
    const witnessSlot = page.getByTestId('signature-slot-saksi')
    await expect(witnessSlot).toContainText('Nama penanda tangan belum tersedia')
    await expect(witnessSlot).toContainText('Menunggu')

    // Buka pemilih penanda tangan AJAX.
    const signerRequests: URL[] = []
    page.on('request', (request) => {
      if (request.method() !== 'GET') return
      const url = new URL(request.url())
      if (url.pathname === '/api/v1/documents/signers/search') signerRequests.push(url)
    })

    await page.getByTestId('assign-signatory-hrd').click()
    await expect(page.getByTestId('assign-panel-hrd')).toBeVisible()

    const selectRoot = page.getByTestId('signer-select-hrd')
    const combobox = selectRoot.getByRole('combobox')
    await combobox.click()

    const listbox = page.getByRole('listbox', { name: 'Pilih penanda tangan untuk slot HRD' })
    await expect(listbox).toBeVisible()
    const options = listbox.getByRole('option')
    await expect(options.first()).toBeVisible()
    const optionCount = await options.count()
    expect(optionCount, 'initial quick list harus 1..15').toBeGreaterThan(0)
    expect(optionCount).toBeLessThanOrEqual(15)

    // Default strict_role=true: tidak ada dokter pada daftar HRD.
    const optionsText = await options.allInnerTexts()
    for (const text of optionsText) {
      expect(text, 'slot HRD tidak boleh menampilkan dokter').not.toMatch(/dr\.|Dokter|Nadya/i)
    }
    await assertOptionBadgesAndLines(options.first(), 'Maya Anggraini')
    const strictToggle = page.getByTestId('signer-strict-toggle').locator('input[type="checkbox"]')
    await expect(strictToggle).not.toBeChecked()

    // Escape menutup dropdown.
    await combobox.press('Escape')
    await expect(listbox).toBeHidden()
    await combobox.click()
    await expect(listbox).toBeVisible()

    // Debounce 300ms: rangkaian ketikan hanya memicu satu request q=Maya.
    await combobox.fill('')
    const beforeType = signerRequests.length
    await combobox.pressSequentially('Maya', { delay: 40 })
    const typedAt = Date.now()
    await expect
      .poll(() => signerRequests.filter((u) => u.searchParams.get('q') === 'Maya').length, { timeout: 5000 })
      .toBe(1)
    const debouncedRequest = signerRequests.find((u) => u.searchParams.get('q') === 'Maya')!
    expect(Date.now() - typedAt, 'request harus tertunda sekitar 300ms').toBeGreaterThanOrEqual(180)
    const partialQueries = signerRequests
      .slice(beforeType)
      .map((u) => u.searchParams.get('q'))
      .filter((q): q is string => Boolean(q))
    expect(partialQueries).toEqual(['Maya'])

    await expect(listbox.getByRole('option', { name: /Maya Anggraini/ })).toBeVisible()
    await combobox.fill('')
    await expect(listbox.getByRole('option')).toHaveCount(2)

    // Keyboard: ArrowDown -> opsi kedua, ArrowUp -> opsi pertama, Enter memilih.
    await combobox.press('ArrowDown')
    await combobox.press('ArrowUp')
    await combobox.press('Enter')
    await expect(listbox).toBeHidden()
    await expect(selectRoot).toContainText('Maya Anggraini')

    await page.getByTestId('save-assign-signatory-hrd').click()
    await expect(page.getByTestId('assign-panel-hrd')).toBeHidden()
    await expect(hrdSlot).toContainText('Maya Anggraini')

    assertCleanVisibleText(await page.getByTestId('document-preview-modal').innerText(), 'modal dokumen')
    await assertNoHorizontalScroll(page, 'modal dokumen')
    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 2 — penugasan HRD & WITNESS persisten, audit SIGNER_ASSIGNED, hash tetap', async ({ page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openDisciplinaryDocument(page, actionReason)
    await expect(page.getByTestId('signature-slot-hrd')).toBeVisible()

    // HRD hasil penugasan sebelumnya tetap ada setelah dokumen dibuka ulang.
    await expect(page.getByTestId('signature-slot-hrd')).toContainText('Maya Anggraini')

    // WITNESS eksternal via input manual.
    await page.getByTestId('assign-signatory-saksi').click()
    await expect(page.getByTestId('assign-panel-saksi')).toBeVisible()
    await page.getByTestId('assign-manual-toggle-saksi').click()
    await page.getByTestId('manual-signer-name-saksi').fill('Saksi Eksternal E2E')
    await page.getByTestId('manual-signer-role-saksi').fill('Saksi Perusahaan')
    await page.getByTestId('save-assign-signatory-saksi').click()
    await expect(page.getByTestId('assign-panel-saksi')).toBeHidden()
    const witnessSlot = page.getByTestId('signature-slot-saksi')
    await expect(witnessSlot).toContainText('Saksi Eksternal E2E')

    // Karyawan penerima ditugaskan ke Citra (akun ERP outlet lain) lewat API
    // agar inbox & SHARED_DEVICE lintas akun dapat diuji pada skenario 3/4.
    const assignKaryawan = await apiRequest(
      page.request,
      'PUT',
      `/documents/snapshots/${snapshotId}/signatories/karyawan`,
      superToken,
      {
        employee_id: EMP_CITRA,
        signer_name: 'Ns. Citra Halimah, S.Kep',
        signer_role: 'Aesthetic Clinical Therapist',
      },
    )
    expect(assignKaryawan.status, `assign karyawan: ${JSON.stringify(assignKaryawan.body)}`).toBe(200)

    // Tutup dan buka ulang modal: data penugasan tetap persisten.
    await closePreview(page)
    await clickActionPreview(page, actionReason)
    await expect(page.getByTestId('signature-slot-hrd')).toContainText('Maya Anggraini')
    await expect(page.getByTestId('signature-slot-saksi')).toContainText('Saksi Eksternal E2E')
    await expect(page.getByTestId('signature-slot-karyawan')).toContainText('Citra Halimah')

    const render = await refreshSnapshotMeta(page.request, superToken)
    expect(render.snapshot_meta.content_sha256, 'content_sha256 tidak boleh berubah').toBe(contentHash)
    const signatures = render.signatures || []
    const bySlot = Object.fromEntries(signatures.map((sig: any) => [sig.slot_key, sig]))
    expect(bySlot.hrd.assigned_user_id).toBe(mayaUserId)
    expect(bySlot.saksi.signer_name).toBe('Saksi Eksternal E2E')
    expect(bySlot.karyawan.assigned_user_id).toBe(citraUserId)

    // Audit SIGNER_ASSIGNED tercatat untuk ketiga slot pada snapshot ini.
    const auditCount = Number(
      psql(
        `SELECT COUNT(*) FROM documents.document_access_logs
         WHERE snapshot_id='${snapshotId}' AND action='SIGNER_ASSIGNED'`,
      ),
    )
    expect(auditCount).toBeGreaterThanOrEqual(3)
    const hashInDb = psql(
      `SELECT content_sha256 FROM documents.document_snapshots WHERE id='${snapshotId}'`,
    )
    expect(hashInDb).toBe(contentHash)

    // Regresi public verify ACTIVE: MINIMAL_LETTER menyembunyikan nama/isi/signatory.
    const pub = await apiRequest(page.request, 'GET', `/public/verify/${verificationToken}`)
    expect(pub.status).toBe(200)
    expect(pub.body?.data?.verification_status).toBe('ACTIVE')
    expect(pub.body?.data?.document_type_name).toBe('Surat Resmi')
    expect(pub.body?.data?.signatories ?? null).toBeNull()
    const pubRaw = JSON.stringify(pub.body?.data)
    for (const forbidden of [
      'Dewi Anggraini',
      actionReason,
      'Maya Anggraini',
      'Saksi Eksternal E2E',
      'assigned_user_id',
      'captured_by_user_id',
      'signer_user_id',
      'actor_ip_hash',
      'signing_mode',
    ]) {
      expect(pubRaw, `public verify membocorkan ${forbidden}`).not.toContain(forbidden)
    }

    assertCleanVisibleText(await page.getByTestId('document-preview-modal').innerText(), 'modal penugasan')
    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 3 — inbox Tanda Tangan Saya & SELF_DEVICE (akun lain 403)', async ({ page, request }) => {
    const health = trackHealth(page)

    // Akun lain yang tidak ditugaskan ditolak 403 pada mode SELF_DEVICE.
    const forbidden = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${snapshotId}/signatures`,
      citraToken,
      {
        slot_key: 'hrd',
        signature_status: 'SIGNED',
        signing_mode: 'SELF_DEVICE',
        consent_accepted: true,
      },
    )
    expect(forbidden.status, `SELF_DEVICE akun lain harus 403: ${JSON.stringify(forbidden.body)}`).toBe(403)

    await injectToken(page, mayaToken)
    await page.goto('/documents/pending-signatures')
    await expect(page.getByRole('heading', { name: 'Tanda Tangan Saya', level: 1 })).toBeVisible()
    await expect(page.locator('a[href="/documents/pending-signatures"]').first()).toBeVisible()

    const inboxRow = page.getByTestId(`pending-signature-row-${snapshotId}-hrd`)
    await expect(inboxRow).toBeVisible()
    await expect(inboxRow).toContainText('Surat Disipliner / Peringatan')
    await expect(inboxRow).toContainText('HRD')
    await expect(inboxRow).toContainText('Maya Anggraini')

    // Responsif mobile tanpa horizontal scroll.
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(inboxRow).toBeVisible()
    await assertNoHorizontalScroll(page, 'inbox mobile')
    const inboxText = await page.locator('main').innerText()
    assertCleanVisibleText(inboxText, 'inbox tanda tangan')
    expect(inboxText).not.toContain('rendered_data')
    await page.setViewportSize({ width: 1280, height: 900 })

    await page.getByTestId(`open-pending-signature-${snapshotId}-hrd`).click()
    const modal = page.getByTestId('document-preview-modal')
    await expect(modal).toBeVisible()
    const hrdSlot = page.getByTestId('signature-slot-hrd')
    await expect(hrdSlot).toBeVisible()
    const selfButton = page.getByTestId('record-signed-signature-hrd')
    await expect(selfButton).toHaveAttribute('data-signing-mode', 'SELF_DEVICE')
    await selfButton.click()
    const padModal = page.getByTestId('signature-pad-modal')
    await expect(padModal).toBeVisible()
    await expect(padModal).toContainText('Tanda Tangan Dokumen')
    await expect(padModal).toContainText('Perangkat Sendiri')
    await expect(padModal).toContainText('hanya berlaku untuk 1 dokumen')
    await drawSignatureOnCanvas(page)
    await page.getByTestId('signature-notes').fill('Disetujui secara elektronik oleh HRD')
    await page.getByTestId('signature-submit').click()
    await expect(padModal).toBeHidden()

    await expect(hrdSlot).toContainText('Ditandatangani')
    await expect(hrdSlot).toContainText('Perangkat Sendiri')
    await expect(page.getByTestId('record-signed-signature-hrd')).toHaveCount(0)

    const signedDb = psql(
      `SELECT signature_status || '|' || signing_mode || '|' || COALESCE(signer_user_id::text,'') || '|' ||
              COALESCE(captured_by_user_id::text,'') || '|' || COALESCE(capture_method,'') || '|' ||
              COALESCE(signature_image_key,'NULL') || '|' || length(actor_ip_hash)
       FROM documents.document_signatures
       WHERE snapshot_id='${snapshotId}' AND slot_key='hrd'`,
    )
    const signedParts = signedDb.split('|')
    expect(signedParts.slice(0, 5)).toEqual([
      'SIGNED',
      'SELF_DEVICE',
      mayaUserId,
      mayaUserId,
      'DRAW',
    ])
    expect(signedParts[5]).toMatch(/^signatures\/\d{4}\/\d{2}\/[0-9a-f-]+\.png$/)
    expect(signedParts[6]).toBe('64')

    await closePreview(page)
    await expect(page.getByTestId(`pending-signature-row-${snapshotId}-hrd`)).toHaveCount(0)

    const mayaPending = await apiRequest(request, 'GET', '/documents/pending-signatures', mayaToken)
    expect(
      (mayaPending.body?.data || []).some(
        (item: any) => item.snapshot_id === snapshotId && item.slot_key === 'hrd',
      ),
    ).toBe(false)

    await assertHealthy(health)
  })

  test('Skenario 4 — SHARED_DEVICE operator, captured_by berbeda, lock & keluar dari inbox', async ({ page, request }) => {
    const health = trackHealth(page)

    // Citra melihat slot karyawan di inbox sebelum direkam operator.
    const before = await apiRequest(request, 'GET', '/documents/pending-signatures', citraToken)
    expect(
      (before.body?.data || []).some(
        (item: any) => item.snapshot_id === snapshotId && item.slot_key === 'karyawan',
      ),
      'slot karyawan harus muncul di inbox Citra sebelum ditandatangani',
    ).toBe(true)

    await injectToken(page, superToken)
    await openDisciplinaryDocument(page, actionReason)
    await expect(page.getByTestId('signature-slot-hrd')).toContainText('Ditandatangani')
    await expect(page.getByTestId('signature-slot-karyawan')).toContainText('Citra Halimah')

    const refuseButton = page.getByTestId('record-refuse-signature-karyawan')
    await expect(refuseButton).toHaveAttribute('data-signing-mode', 'SHARED_DEVICE')
    await expect(page.getByTestId('signature-slot-karyawan')).toContainText('Atas nama: Ns. Citra Halimah')
    await refuseButton.click()

    const padModal = page.getByTestId('signature-pad-modal')
    await expect(padModal).toBeVisible()
    await expect(padModal).toContainText('Perangkat Bersama')
    await expect(padModal).toContainText('Merekam atas nama')
    await expect(padModal).toContainText('Citra Halimah')
    await expect(page.getByTestId('signature-refuse-panel')).toBeVisible()

    // Alasan penolakan wajib diisi.
    await page.getByTestId('signature-submit').click()
    await expect(padModal).toContainText('Alasan penolakan wajib diisi.')

    await page
      .getByTestId('signature-notes')
      .fill('Penanda tangan menolak menandatangani karena sedang cuti panjang')
    await page.getByTestId('signature-submit').click()
    await expect(padModal).toBeHidden()

    const karyawanSlot = page.getByTestId('signature-slot-karyawan')
    await expect(karyawanSlot).toContainText('Menolak Menandatangani')
    await expect(karyawanSlot).toContainText('Perangkat Bersama')
    await expect(karyawanSlot).toContainText('Dicatat oleh: Super Administrator')
    await expect(page.getByTestId('record-refuse-signature-karyawan')).toHaveCount(0)

    const refuseDb = psql(
      `SELECT signature_status || '|' || signing_mode || '|' || COALESCE(signer_user_id::text,'') || '|' ||
              COALESCE(captured_by_user_id::text,'') || '|' || signer_name || '|' ||
              COALESCE(capture_method,'') || '|' || COALESCE(signature_image_key,'NULL') || '|' ||
              length(actor_ip_hash)
       FROM documents.document_signatures
       WHERE snapshot_id='${snapshotId}' AND slot_key='karyawan'`,
    )
    expect(refuseDb).toBe(
      `REFUSED_TO_SIGN|SHARED_DEVICE|${citraUserId}|${superUserId}|Ns. Citra Halimah, S.Kep|NONE|NULL|64`,
    )

    const after = await apiRequest(request, 'GET', '/documents/pending-signatures', citraToken)
    expect(
      (after.body?.data || []).some(
        (item: any) => item.snapshot_id === snapshotId && item.slot_key === 'karyawan',
      ),
      'slot karyawan harus hilang dari inbox Citra setelah terkunci',
    ).toBe(false)

    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 5 — lock penimpaan 409/422 & RevokeSnapshot menghapus dari inbox', async ({ request }) => {
    const overwriteSigned = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${snapshotId}/signatures`,
      superToken,
      {
        slot_key: 'hrd',
        signature_status: 'SIGNED',
        signing_mode: 'SHARED_DEVICE',
        consent_accepted: true,
      },
    )
    expect([409, 422], 'penimpaan slot SIGNED harus ditolak').toContain(overwriteSigned.status)

    const overwriteRefused = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${snapshotId}/signatures`,
      superToken,
      {
        slot_key: 'karyawan',
        signature_status: 'SIGNED',
        signing_mode: 'SHARED_DEVICE',
        consent_accepted: true,
      },
    )
    expect([409, 422], 'penimpaan slot REFUSED_TO_SIGN harus ditolak').toContain(overwriteRefused.status)

    const reassignLocked = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${snapshotId}/signatories/hrd`,
      superToken,
      { signer_name: 'Pengganti Tidak Sah', signer_role: 'HRD' },
    )
    expect([409, 422], 'penggantian penanda tangan slot terkunci harus ditolak').toContain(reassignLocked.status)

    // RevokeSnapshot melalui penghapusan tindakan disipliner (hook HR transaksional).
    const deleted = await apiRequest(
      request,
      'DELETE',
      `/hr/employees/${EMP_DEWI}/disciplinary-actions/${actionId}`,
      superToken,
    )
    expect(deleted.status, `hapus tindakan disipliner: ${JSON.stringify(deleted.body)}`).toBe(200)

    const status = psql(
      `SELECT verification_status FROM documents.document_snapshots WHERE id='${snapshotId}'`,
    )
    expect(status).toBe('REVOKED')

    const mayaPending = await apiRequest(request, 'GET', '/documents/pending-signatures', mayaToken)
    expect(
      (mayaPending.body?.data || []).some((item: any) => item.source_document_ref === actionId),
    ).toBe(false)
    const citraPending = await apiRequest(request, 'GET', '/documents/pending-signatures', citraToken)
    expect(
      (citraPending.body?.data || []).some((item: any) => item.source_document_ref === actionId),
    ).toBe(false)

    const pub = await apiRequest(request, 'GET', `/public/verify/${verificationToken}`)
    expect(pub.status).toBe(200)
    expect(pub.body?.data?.verification_status).toBe('REVOKED')
    expect(pub.body?.data?.status_label).toBe('Telah Dibatalkan')
    expect(pub.body?.data?.signatories ?? null).toBeNull()
    const pubRaw = JSON.stringify(pub.body?.data)
    for (const forbidden of [
      'Dewi Anggraini',
      actionReason,
      'assigned_user_id',
      'captured_by_user_id',
      'actor_ip_hash',
      'signing_mode',
    ]) {
      expect(pubRaw, `public verify revoked membocorkan ${forbidden}`).not.toContain(forbidden)
    }
  })

  test('Skenario 6 — QR publik MINIMAL_LETTER & kebersihan UI', async ({ page, request }) => {
    // Kontrak API publik: allowlist ketat, tanpa kolom/metadata baru.
    const pub = await apiRequest(request, 'GET', `/public/verify/${verificationToken}`)
    expect(pub.status).toBe(200)
    const data = pub.body?.data
    expect(data.verification_status).toBe('REVOKED')
    expect(data.document_type_name).toBe('Surat Resmi')
    for (const forbiddenKey of [
      'assigned_user_id',
      'captured_by_user_id',
      'signer_user_id',
      'actor_ip_hash',
      'signing_mode',
      'capture_method',
      'signature_sha256',
      'signatories',
      'snapshot_id',
    ]) {
      expect(Object.prototype.hasOwnProperty.call(data, forbiddenKey), `key ${forbiddenKey} tidak boleh ada`).toBe(
        false,
      )
    }

    const health = trackHealth(page)
    await page.goto(`/verify/doc/${verificationToken}`)
    await expect(page.getByRole('heading', { name: 'Verifikasi Keaslian Dokumen Digital' })).toBeVisible()
    await expect(page.getByText('Telah Dibatalkan').first()).toBeVisible()
    await expect(page.getByText('Surat Resmi').first()).toBeVisible()

    const bodyText = await page.locator('body').innerText()
    for (const forbidden of [
      'Dewi Anggraini',
      actionReason,
      'Maya Anggraini',
      'Saksi Eksternal E2E',
      'Ns. Citra Halimah',
      'assigned_user_id',
      'captured_by_user_id',
      'signer_user_id',
      'actor_ip_hash',
      'signing_mode',
    ]) {
      expect(bodyText, `halaman QR publik tidak boleh menampilkan ${forbidden}`).not.toContain(forbidden)
    }
    expect(bodyText).not.toMatch(UUID_RE)
    expect(bodyText).not.toContain('_')
    await assertNoHorizontalScroll(page, 'QR publik desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'QR publik mobile')
    await page.setViewportSize({ width: 1280, height: 900 })

    // Inbox kosong setelah revoke tetap rapi, bersih, dan tanpa scroll horizontal.
    await injectToken(page, mayaToken)
    await page.goto('/documents/pending-signatures')
    await expect(page.getByRole('heading', { name: 'Tanda Tangan Saya', level: 1 })).toBeVisible()
    await expect(page.getByText('Belum ada tanda tangan yang menunggu')).toBeVisible()
    const inboxText = await page.locator('main').innerText()
    assertCleanVisibleText(inboxText, 'inbox kosong')
    await assertNoHorizontalScroll(page, 'inbox desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'inbox mobile')
    await page.setViewportSize({ width: 1280, height: 900 })

    await assertHealthy(health)
  })
})
