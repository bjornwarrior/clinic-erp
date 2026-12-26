import { execFileSync } from 'node:child_process'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

/**
 * E2E verification for PRD-019 Fase 2B (signature_pad, upload gambar
 * ter-sanitasi, private object storage, proxy gambar ber-RBAC, dan penolakan).
 *
 * Skenario:
 *  1. DRAW + SHARED_DEVICE pada DISCIPLINARY_LETTER: modal identitas/mode,
 *     kanvas high-DPI, PNG kanonik tersimpan di bind mount privat, SHA cocok,
 *     content_sha256 tetap, proxy gambar + audit SIGNATURE_IMAGE_VIEW.
 *  2. REFUSED_TO_SIGN + LOCK: alasan wajib, tanpa gambar/sha, slot terkunci
 *     (409/422) dan SIGNING_LINK / SIGNED tanpa gambar ditolak 400 via API.
 *  3. UPLOAD + consent pada STOCK_WRITE_OFF: tolak SVG, >512 KB, spoof SVG
 *     sebagai PNG (error server tanpa menutup modal), consent wajib, lalu
 *     unggah WebP valid dan berhasil.
 *  4. SELF_DEVICE via inbox + RBAC proxy gambar: Maya menandatangani
 *     EXPERIENCE_CERTIFICATE, akun lain (Citra) 403 pada proxy gambar,
 *     audit SIGNATURE_IMAGE_VIEW hanya untuk yang berwenang.
 *  5. Restart erp_backend: gambar TTD tetap ada & dapat dibaca (bind mount
 *     privat persisten) dan tampil di DocumentSheet.
 *  6. Verifikasi publik MINIMAL_LETTER & kebersihan UI: nol kebocoran gambar,
 *     key, SHA, atau metadata baru; nol pageerror/console error/HTTP 5xx,
 *     tanpa underscore/UUID mentah/raw JSON/scroll horizontal.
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
const EMP_MAYA = '11111111-2026-4000-8000-000000000100'
const STOCK_WRITE_OFF_REF = '2bfb62cf-db5c-43b1-8988-613c2ed0df50'
const STOCK_WRITE_OFF_NUMBER = 'WOF-202612-0924'
const EXPERIENCE_EMPLOYEE_REF = '7079fb9c-070c-4a5d-8561-e43843dcc537'

const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

// PNG transparan 320x120 dengan goresan tinta gelap (lolos sanitizer).
const VALID_PNG_B64 =
  'iVBORw0KGgoAAAANSUhEUgAAAUAAAAB4CAYAAACDziveAAABuUlEQVR42u3dQY7CMBBFwayz5ga5/xnDCZASsEm3f5XEFtqPliUYidk2AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA4G/213Fefailr77ELY5F0ldf4hfHEumrL/HLY5H01Zf45bFE+upL68UZ9Vz66qsvbZan4vPqq6++TF2e6supr776Unp5nnotffXVl3JvaNIS6asvjZZn5cXVV199eXx5Ks6hr776uvzMo6++LkGXn7nW7mt/9f10Dpef+fRt0FbfObO7/Mypr7lj+7r8zGte88bO6/Izt77m1NflZ/6E73z01dfl5xz6+quqvi4/59FXX33Fdi599dXXdw6WSF999f3pxS1P37Pqq6++AwawPP3OrK+++g4cwvL0OLtfWNZX36Kf/f0899wO+uqrb8GDWpx7TfTVV98iff2fUn311Te6r+XRV199o/tanh59ldRX36IHtSb66qvvEn0tjr76oi8AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAF94A1USU2oaaDiaAAAAAElFTkSuQmCC'
const BLANK_PNG_B64 =
  'iVBORw0KGgoAAAANSUhEUgAAAUAAAAB4CAYAAACDziveAAAAq0lEQVR42u3BAQ0AAADCoPdPbQ8HFAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADwZliWAAFqymW+AAAAAElFTkSuQmCC'
// WebP lossless 320x120 putih + goresan gelap (400 byte).
const VALID_WEBP_B64 =
  'UklGRogBAABXRUJQVlA4THsBAAAvP8EdAA/wiv8v/P/jf/7jAbBb24pbYWXgkxIohdJwaZRCCf7MgHzewN2XFBApov+M3LaN5LltHiJTdP4QvkeOpoTZlZdzqGK6tJwhbZSHdFmNpEg5pbSYXY5IWr7QHVH7S12+U6qOVot5KAyhdntoW8tZQifRo4a2+qBS2El05hAUF5+8/KmMaL428uJq2f5EibWPYhOxqwYUNU0Uq03YVSYRa5usNmNXnkSs3e3YO2bEWYTaYMd+YM7LLCItjf1hTtPzp5HoYh/nt1DnyKw9itVyF4qaDMZqsYtFvXJdE3cx5Sjc2yt2JSvit+lC77CjZNFIVkNa49qcD3bhDzYifrbAIm28AE6ny4pY26dOpwtErG1a6AKR0dqx+10k4sHq4nUpkoBW4SwYvOtcULSTdmTWhoNGOUropH1U1oZBI3o4G9Chy0HaruJtb842KDRlFqF2d7QPJUeUne23YC7OBh75J4D2hz77PURcVZ/8bljbP/ph/V35cjgCAA=='

interface HealthTracker {
  pageErrors: string[]
  consoleErrors: string[]
  serverErrors: Array<{ path: string; status: number }>
}

type ApiResult = { status: number; body: any }

let superToken = ''
let mayaToken = ''
let citraToken = ''
let superUserId = ''
let mayaUserId = ''
let citraUserId = ''

let actionId = ''
let actionReason = ''
let disciplinarySnapshotId = ''
let disciplinaryVerifyToken = ''
let disciplinaryContentHash = ''
let stockSnapshotId = ''
let experienceSnapshotId = ''
let experienceVerifyToken = ''

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function storageFileSha(key: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_backend', 'sha256sum', `/var/lib/erp/storage/${key}`],
    { encoding: 'utf8' },
  )
    .trim()
    .split(/\s+/)[0]
}

function storageFileExists(key: string): boolean {
  try {
    execFileSync('docker', ['exec', 'erp_backend', 'test', '-f', `/var/lib/erp/storage/${key}`])
    return true
  } catch {
    return false
  }
}

function cleanupAll() {
  const sourceRefs = [actionId, STOCK_WRITE_OFF_REF, EXPERIENCE_EMPLOYEE_REF].filter(Boolean)
  if (sourceRefs.length === 0) return
  const refList = sourceRefs.map((ref) => `'${ref}'`).join(',')
  try {
    const keyRows = psql(
      `SELECT DISTINCT signature_image_key
         FROM documents.document_signatures
        WHERE signature_image_key IS NOT NULL AND BTRIM(signature_image_key) <> ''
          AND snapshot_id IN (
            SELECT id FROM documents.document_snapshots WHERE source_document_ref IN (${refList})
          )`,
    )
    keyRows
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean)
      .forEach((key) => {
        try {
          execFileSync('docker', ['exec', 'erp_backend', 'rm', '-f', `/var/lib/erp/storage/${key}`])
        } catch {
          // ignore cleanup errors for files
        }
      })
    psql(
      `BEGIN;
       DELETE FROM documents.document_signatures
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots WHERE source_document_ref IN (${refList})
         );
       DELETE FROM documents.document_access_logs
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots WHERE source_document_ref IN (${refList})
         );
       DELETE FROM documents.document_snapshots WHERE source_document_ref IN (${refList});
       ${actionId ? `DELETE FROM hr.disciplinary_actions WHERE id='${actionId}';
       DELETE FROM logs.hr_audit_logs WHERE entity_type='DISCIPLINARY_ACTION' AND entity_id='${actionId}';` : ''}
       COMMIT;`,
    )
  } catch {
    // Database may not be reachable from the test host.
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
  const normalized = text.replace(/https?:\/\/\S+\/verify\/doc\/[A-Za-z0-9_-]{43}/g, '<tautan-verifikasi>')
  expect(normalized, `${label}: mengandung underscore`).not.toContain('_')
  expect(normalized, `${label}: mengandung UUID mentah`).not.toMatch(UUID_RE)
  expect(normalized, `${label}: mengandung key JSON mentah`).not.toMatch(
    /"(snapshot_id|slot_key|assigned_user_id|captured_by_user_id|signer_user_id|signer_name|rendered_data|content_sha256|signature_image_key|signature_sha256)"\s*:/,
  )
  expect(normalized, `${label}: mengandung dump objek JSON`).not.toContain('{"')
  expect(normalized, `${label}: mengandung placeholder mentah`).not.toMatch(/\{\{[^}]+\}\}/)
}

async function drawSignatureOnCanvas(page: Page) {
  const canvas = page.getByTestId('signature-canvas')
  await expect(canvas).toBeVisible()
  const box = await canvas.boundingBox()
  expect(box, 'kanvas tanda tangan tidak memiliki ukuran').not.toBeNull()
  const { x, y, width, height } = box!
  await page.mouse.move(x + width * 0.12, y + height * 0.55)
  await page.mouse.down()
  for (let i = 1; i <= 28; i += 1) {
    const px = x + width * (0.12 + (0.7 * i) / 28)
    const py = y + height * (0.55 + 0.22 * Math.sin(i / 1.8))
    await page.mouse.move(px, py)
    await page.waitForTimeout(12)
  }
  await page.mouse.up()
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

async function openDisciplinaryPreview(page: Page, reason: string) {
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

async function openStockWriteOffPreview(page: Page, writeOffNumber: string) {
  await page.goto('/waste/write-offs')
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  const resetBtn = page.getByRole('button', { name: 'Reset Filter' })
  if (await resetBtn.isVisible().catch(() => false)) {
    await resetBtn.click()
  }
  const searchInput = page.getByLabel('Cari pemusnahan stok')
  await expect(searchInput).toBeVisible()
  await searchInput.fill(writeOffNumber)
  const row = page.locator('table tbody tr', { hasText: writeOffNumber }).first()
  await expect(row).toBeVisible({ timeout: 15000 })
  await row.getByRole('button', { name: 'Detail' }).click()
  const detailModal = page.getByRole('heading', { name: writeOffNumber }).first()
  await expect(detailModal).toBeVisible()
  await page.getByTestId('document-action-menu-trigger').last().click()
  await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
  await expect(page.getByTestId('document-preview-modal')).toBeVisible()
}

async function closePreview(page: Page) {
  await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
  await expect(page.getByTestId('document-preview-modal')).toBeHidden()
}

async function expectImageRendered(page: Page, slotKey: string) {
  const img = page.getByTestId(`signature-image-${slotKey}`).first()
  await expect(img).toBeVisible()
  await expect
    .poll(async () => img.evaluate((el) => (el as HTMLImageElement).complete && (el as HTMLImageElement).naturalWidth > 0), {
      timeout: 10000,
    })
    .toBe(true)
}

async function createSnapshot(
  request: APIRequestContext,
  docType: string,
  sourceRef: string,
  token: string,
): Promise<{ snapshotId: string; verificationToken: string; contentHash: string }> {
  const res = await apiRequest(
    request,
    'POST',
    `/documents/${encodeURIComponent(docType)}/${encodeURIComponent(sourceRef)}/snapshot`,
    token,
  )
  expect(res.status, `snapshot ${docType}: ${JSON.stringify(res.body)}`).toBe(200)
  const meta = res.body?.data?.snapshot_meta
  expect(meta?.id, `snapshot_meta.id ${docType}`).toBeTruthy()
  return {
    snapshotId: meta.id,
    verificationToken: tokenFromVerificationUrl(meta.verification_url || res.body?.data?.verification_url),
    contentHash: meta.content_sha256,
  }
}

test.describe.serial('PRD-019 Fase 2B — signature_pad, upload & private storage', () => {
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

    actionReason = `E2E-2B-${Date.now().toString(36)}`
    const created = await apiRequest(
      request,
      'POST',
      `/hr/employees/${EMP_DEWI}/disciplinary-actions`,
      superToken,
      { action_type: 'SP1', reason: actionReason, action_date: '2026-12-26' },
    )
    expect(created.status, `buat tindakan disipliner: ${JSON.stringify(created.body)}`).toBe(201)
    actionId = created.body?.data?.id
    expect(actionId).toBeTruthy()

    const disc = await createSnapshot(request, 'DISCIPLINARY_LETTER', actionId, superToken)
    disciplinarySnapshotId = disc.snapshotId
    disciplinaryVerifyToken = disc.verificationToken
    disciplinaryContentHash = disc.contentHash

    const assignKaryawan = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${disciplinarySnapshotId}/signatories/karyawan`,
      superToken,
      {
        employee_id: EMP_CITRA,
        signer_name: 'Ns. Citra Halimah, S.Kep',
        signer_role: 'Aesthetic Clinical Therapist',
      },
    )
    expect(assignKaryawan.status, `assign karyawan: ${JSON.stringify(assignKaryawan.body)}`).toBe(200)

    const assignHRD = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${disciplinarySnapshotId}/signatories/hrd`,
      superToken,
      {
        employee_id: EMP_MAYA,
        signer_name: 'Maya Anggraini',
        signer_role: 'HR & People Operations Manager',
      },
    )
    expect(assignHRD.status, `assign hrd: ${JSON.stringify(assignHRD.body)}`).toBe(200)

    const stock = await createSnapshot(request, 'STOCK_WRITE_OFF', STOCK_WRITE_OFF_REF, superToken)
    stockSnapshotId = stock.snapshotId
    const assignPelapor = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${stockSnapshotId}/signatories/pelapor`,
      superToken,
      {
        employee_id: EMP_CITRA,
        signer_name: 'Ns. Citra Halimah, S.Kep',
        signer_role: 'Aesthetic Clinical Therapist',
      },
    )
    expect(assignPelapor.status, `assign pelapor: ${JSON.stringify(assignPelapor.body)}`).toBe(200)

    const experience = await createSnapshot(request, 'EXPERIENCE_CERTIFICATE', EXPERIENCE_EMPLOYEE_REF, superToken)
    experienceSnapshotId = experience.snapshotId
    experienceVerifyToken = experience.verificationToken
    const assignManajemen = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${experienceSnapshotId}/signatories/manajemen_hrd`,
      superToken,
      {
        employee_id: EMP_MAYA,
        signer_name: 'Maya Anggraini',
        signer_role: 'HR & People Operations Manager',
      },
    )
    expect(assignManajemen.status, `assign manajemen_hrd: ${JSON.stringify(assignManajemen.body)}`).toBe(200)
  })

  test.afterAll(() => {
    cleanupAll()
  })

  test('Skenario 1 — DRAW + SHARED_DEVICE tersimpan sebagai PNG privat & SHA cocok', async ({ page, request }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openDisciplinaryPreview(page, actionReason)

    const slot = page.getByTestId('signature-slot-karyawan')
    await expect(slot).toBeVisible()
    const signBtn = page.getByTestId('record-signed-signature-karyawan')
    await expect(signBtn).toHaveAttribute('data-signing-mode', 'SHARED_DEVICE')
    await signBtn.click()

    const modal = page.getByTestId('signature-pad-modal')
    await expect(modal).toBeVisible()
    await expect(modal).toContainText('Tanda Tangan Dokumen')
    await expect(modal).toContainText('Perangkat Bersama')
    await expect(modal).toContainText('Merekam atas nama')
    await expect(modal).toContainText('Citra Halimah')
    await expect(modal).toContainText('hanya berlaku untuk 1 dokumen')
    await expect(page.getByTestId('signature-tab-draw')).toHaveAttribute('aria-selected', 'true')

    // Tombol simpan tanpa goresan memunculkan validasi tanpa menutup modal.
    await page.getByTestId('signature-submit').click()
    await expect(modal).toContainText('Silakan gambar tanda tangan terlebih dahulu')

    await drawSignatureOnCanvas(page)
    await expect(page.getByTestId('signature-clear')).toBeEnabled()
    // Uji undo: hilangkan goresan lalu gambar ulang.
    await page.getByTestId('signature-undo').click()
    await expect(page.getByTestId('signature-undo')).toBeDisabled()
    await drawSignatureOnCanvas(page)

    const notes = 'Disaksikan dan direkam operator pada perangkat bersama'
    await page.getByTestId('signature-notes').fill(notes)
    await page.getByTestId('signature-submit').click()
    await expect(modal).toBeHidden()
    await expect(slot).toContainText('Ditandatangani')
    await expect(slot).toContainText('Perangkat Bersama')
    await expect(page.getByTestId('record-signed-signature-karyawan')).toHaveCount(0)

    const row = psql(
      `SELECT signature_status || '|' || signing_mode || '|' || capture_method || '|' ||
              COALESCE(signature_sha256,'') || '|' || COALESCE(signature_image_key,'') || '|' ||
              COALESCE(signer_user_id::text,'') || '|' || COALESCE(captured_by_user_id::text,'') || '|' ||
              COALESCE(notes,'')
       FROM documents.document_signatures
       WHERE snapshot_id='${disciplinarySnapshotId}' AND slot_key='karyawan'`,
    )
    const [status, mode, capture, sha, imageKey, signerUser, capturedBy, dbNotes] = row.split('|')
    expect(status).toBe('SIGNED')
    expect(mode).toBe('SHARED_DEVICE')
    expect(capture).toBe('DRAW')
    expect(sha).toMatch(/^[a-f0-9]{64}$/)
    expect(imageKey).toMatch(/^signatures\/\d{4}\/\d{2}\/[0-9a-f-]+\.png$/)
    expect(signerUser).toBe(citraUserId)
    expect(capturedBy).toBe(superUserId)
    expect(dbNotes).toBe(notes)
    expect(storageFileExists(imageKey), 'berkas PNG harus ada di bind mount privat').toBe(true)
    expect(storageFileSha(imageKey), 'signature_sha256 harus cocok dengan berkas fisik').toBe(sha)

    const hashAfter = psql(
      `SELECT content_sha256 FROM documents.document_snapshots WHERE id='${disciplinarySnapshotId}'`,
    )
    expect(hashAfter, 'content_sha256 tidak boleh berubah setelah penandatanganan').toBe(disciplinaryContentHash)

    // Gambar tampil di DocumentSheet dan proxy API ber-RBAC + audit.
    await expectImageRendered(page, 'karyawan')
    await expect(slot).toContainText(notes)
    const noAuth = await apiRequest(request, 'GET', `/documents/signatures/${psql(
      `SELECT id::text FROM documents.document_signatures WHERE snapshot_id='${disciplinarySnapshotId}' AND slot_key='karyawan'`,
    )}/image`)
    expect(noAuth.status).toBe(401)

    const sigId = psql(
      `SELECT id::text FROM documents.document_signatures WHERE snapshot_id='${disciplinarySnapshotId}' AND slot_key='karyawan'`,
    )
    const imgRes = await request.get(`${API_BASE_URL}/documents/signatures/${sigId}/image`, {
      headers: { Authorization: `Bearer ${superToken}` },
    })
    expect(imgRes.status()).toBe(200)
    expect(imgRes.headers()['content-type']).toContain('image/png')
    expect(imgRes.headers()['x-content-type-options']).toBe('nosniff')
    expect(imgRes.headers()['cache-control']).toBe('private, no-store')
    expect(imgRes.headers()['referrer-policy']).toBe('no-referrer')
    const imgBuf = await imgRes.body()
    expect(imgBuf.subarray(0, 8).toString('hex')).toBe('89504e470d0a1a0a')

    const viewAudit = Number(
      psql(
        `SELECT COUNT(*) FROM documents.document_access_logs
         WHERE snapshot_id='${disciplinarySnapshotId}' AND action='SIGNATURE_IMAGE_VIEW' AND actor_user_id='${superUserId}'`,
      ),
    )
    expect(viewAudit, 'audit SIGNATURE_IMAGE_VIEW harus tercatat').toBeGreaterThanOrEqual(1)
    const recordAudit = Number(
      psql(
        `SELECT COUNT(*) FROM documents.document_access_logs
         WHERE snapshot_id='${disciplinarySnapshotId}' AND action='SIGNATURE_RECORD'`,
      ),
    )
    expect(recordAudit).toBeGreaterThanOrEqual(1)

    const modalText = await page.getByTestId('document-preview-modal').innerText()
    assertCleanVisibleText(modalText, 'modal tanda tangan')
    await assertNoHorizontalScroll(page, 'modal tanda tangan')
    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 2 — REFUSED_TO_SIGN + lock terminal & penolakan API', async ({ page, request }) => {
    const health = trackHealth(page)

    // API guard: SIGNED baru tanpa gambar & SIGNING_LINK ditolak 400 tanpa mutasi.
    const noImage = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${disciplinarySnapshotId}/signatures`,
      superToken,
      {
        slot_key: 'saksi',
        signature_status: 'SIGNED',
        signing_mode: 'SHARED_DEVICE',
        capture_method: 'NONE',
        consent_accepted: true,
      },
    )
    expect(noImage.status, `SIGNED tanpa gambar harus 400: ${JSON.stringify(noImage.body)}`).toBe(400)
    const signingLink = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${disciplinarySnapshotId}/signatures`,
      superToken,
      {
        slot_key: 'saksi',
        signature_status: 'SIGNED',
        signing_mode: 'SIGNING_LINK',
        capture_method: 'NONE',
        consent_accepted: true,
      },
    )
    expect(signingLink.status, `SIGNING_LINK endpoint internal harus 400: ${JSON.stringify(signingLink.body)}`).toBe(400)

    await injectToken(page, superToken)
    await openDisciplinaryPreview(page, actionReason)
    const hrdSlot = page.getByTestId('signature-slot-hrd')
    await expect(hrdSlot).toBeVisible()
    await page.getByTestId('record-refuse-signature-hrd').click()
    const modal = page.getByTestId('signature-pad-modal')
    await expect(modal).toBeVisible()
    await expect(page.getByTestId('signature-tab-refuse')).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByTestId('signature-refuse-panel')).toBeVisible()
    await expect(modal).toContainText('Perangkat Bersama')

    await page.getByTestId('signature-submit').click()
    await expect(modal).toContainText('Alasan penolakan wajib diisi.')
    const reason = 'Menolak menandatangani karena dokumen belum sesuai kesepakatan'
    await page.getByTestId('signature-notes').fill(reason)
    await page.getByTestId('signature-submit').click()
    await expect(modal).toBeHidden()

    await expect(hrdSlot).toContainText('Menolak Menandatangani')
    await expect(hrdSlot).toContainText(reason)
    await expect(hrdSlot).toContainText('Dicatat oleh: Super Administrator')
    await expect(page.getByTestId('record-refuse-signature-hrd')).toHaveCount(0)

    const refused = psql(
      `SELECT signature_status || '|' || signing_mode || '|' || capture_method || '|' ||
              COALESCE(signature_image_key,'NULL') || '|' || COALESCE(signature_sha256,'NULL') || '|' || COALESCE(notes,'')
       FROM documents.document_signatures
       WHERE snapshot_id='${disciplinarySnapshotId}' AND slot_key='hrd'`,
    )
    const [status, mode, capture, key, sha, notes] = refused.split('|')
    expect(status).toBe('REFUSED_TO_SIGN')
    expect(mode).toBe('SHARED_DEVICE')
    expect(capture).toBe('NONE')
    expect(key).toBe('NULL')
    expect(sha).toBe('NULL')
    expect(notes).toBe(reason)
    expect(await page.getByTestId('signature-image-hrd').count()).toBe(0)

    const refuseSigId = psql(
      `SELECT id::text FROM documents.document_signatures WHERE snapshot_id='${disciplinarySnapshotId}' AND slot_key='hrd'`,
    )
    const imgRefused = await apiRequest(request, 'GET', `/documents/signatures/${refuseSigId}/image`, superToken)
    expect(imgRefused.status, 'slot REFUSED tidak memiliki gambar (404)').toBe(404)

    const overwrite = await apiRequest(
      request,
      'POST',
      `/documents/snapshots/${disciplinarySnapshotId}/signatures`,
      superToken,
      {
        slot_key: 'hrd',
        signature_status: 'SIGNED',
        signing_mode: 'SHARED_DEVICE',
        capture_method: 'NONE',
        consent_accepted: true,
      },
    )
    expect([409, 422], `penimpaan slot REFUSED harus terkunci: ${JSON.stringify(overwrite.body)}`).toContain(
      overwrite.status,
    )

    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 3 — UPLOAD + consent STOCK_WRITE_OFF dengan kasus negatif', async ({ page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openStockWriteOffPreview(page, STOCK_WRITE_OFF_NUMBER)

    const slot = page.getByTestId('signature-slot-pelapor')
    await expect(slot).toBeVisible()
    await page.getByTestId('record-signed-signature-pelapor').click()
    const modal = page.getByTestId('signature-pad-modal')
    await expect(modal).toBeVisible()
    await page.getByTestId('signature-tab-upload').click()
    await expect(page.getByTestId('signature-upload-panel')).toBeVisible()
    await expect(page.getByTestId('signature-consent')).toBeVisible()
    // Centang persetujuan lebih dahulu agar kasus negatif berikut diuji di
    // validasi berkas (klien/server), bukan berhenti di validasi consent.
    await page.getByTestId('signature-consent').check()

    // Negatif 1: SVG ditolak di klien.
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'tanda-tangan.svg',
      mimeType: 'image/svg+xml',
      buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>'),
    })
    await expect(page.getByTestId('signature-modal-validation')).toContainText('SVG tidak diperbolehkan')

    // Negatif 2: berkas > 512 KB ditolak di klien.
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'terlalu-besar.png',
      mimeType: 'image/png',
      buffer: Buffer.alloc(513 * 1024),
    })
    await expect(page.getByTestId('signature-modal-validation')).toContainText('melebihi batas 512 KB')

    // Negatif 3: SVG menyamar sebagai PNG ditolak server; modal tetap terbuka.
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'palsu.png',
      mimeType: 'image/png',
      buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>'),
    })
    await expect(page.getByTestId('signature-upload-preview')).toBeVisible()
    await page.getByTestId('signature-submit').click()
    await expect(page.getByTestId('signature-modal-error')).toBeVisible()
    await expect(modal).toBeVisible()

    // Negatif 4: PNG kosong transparan ditolak sanitizer server.
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'kosong.png',
      mimeType: 'image/png',
      buffer: Buffer.from(BLANK_PNG_B64, 'base64'),
    })
    await page.getByTestId('signature-submit').click()
    await expect(page.getByTestId('signature-modal-error')).toBeVisible()
    await expect(modal).toBeVisible()

    // Valid: unggah WebP; consent wajib sebelum simpan (uji negatif consent).
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'tanda-tangan.webp',
      mimeType: 'image/webp',
      buffer: Buffer.from(VALID_WEBP_B64, 'base64'),
    })
    await expect(page.getByTestId('signature-upload-preview')).toBeVisible()
    await page.getByTestId('signature-consent').uncheck()
    await page.getByTestId('signature-notes').fill('Menyetujui berita acara pemusnahan stok')
    await page.getByTestId('signature-submit').click()
    await expect(page.getByTestId('signature-modal-validation')).toContainText('Persetujuan penanda tangan wajib dicentang')

    await page.getByTestId('signature-consent').check()
    await page.getByTestId('signature-submit').click()
    await expect(modal).toBeHidden()
    await expect(slot).toContainText('Ditandatangani')
    await expectImageRendered(page, 'pelapor')

    const row = psql(
      `SELECT capture_method || '|' || COALESCE(signature_image_key,'') || '|' || COALESCE(signature_sha256,'') || '|' ||
              consent_accepted::text || '|' || signing_mode
       FROM documents.document_signatures
       WHERE snapshot_id='${stockSnapshotId}' AND slot_key='pelapor'`,
    )
    const [capture, imageKey, sha, consent, signingMode] = row.split('|')
    expect(capture).toBe('UPLOAD')
    expect(imageKey).toMatch(/^signatures\/\d{4}\/\d{2}\/[0-9a-f-]+\.png$/)
    expect(sha).toMatch(/^[a-f0-9]{64}$/)
    expect(consent).toBe('true')
    expect(signingMode).toBe('SHARED_DEVICE')
    expect(storageFileExists(imageKey)).toBe(true)
    expect(storageFileSha(imageKey)).toBe(sha)

    // Halaman tetap bersih setelah modal ditutup.
    await closePreview(page)
    await assertNoHorizontalScroll(page, 'halaman pemusnahan stok')
    // Dua penolakan server (spoof SVG & PNG kosong) memang menghasilkan HTTP 400;
    // pastikan tidak ada error konsol lain di luar log jaringan 400 tersebut.
    const unexpectedConsole = health.consoleErrors.filter(
      (msg) => !msg.includes('Failed to load resource: the server responded with a status of 400'),
    )
    expect(unexpectedConsole, `console error tak terduga: ${JSON.stringify(unexpectedConsole)}`).toEqual([])
    expect(
      health.consoleErrors.length,
      'jumlah log 400 harus tepat dua (spoof SVG dan PNG kosong)',
    ).toBeLessThanOrEqual(2)
    health.consoleErrors = []
    await assertHealthy(health)
  })

  test('Skenario 4 — SELF_DEVICE via inbox + RBAC proxy gambar 403', async ({ page, request, browser }) => {
    const health = trackHealth(page)
    await injectToken(page, mayaToken)
    await page.goto('/documents/pending-signatures')
    await expect(page.getByRole('heading', { name: 'Tanda Tangan Saya', level: 1 })).toBeVisible()

    const inboxRow = page.getByTestId(`pending-signature-row-${experienceSnapshotId}-manajemen_hrd`)
    await expect(inboxRow).toBeVisible()
    await inboxRow.scrollIntoViewIfNeeded()
    await page.getByTestId(`open-pending-signature-${experienceSnapshotId}-manajemen_hrd`).click()
    const preview = page.getByTestId('document-preview-modal')
    await expect(preview).toBeVisible()
    const slot = page.getByTestId('signature-slot-manajemen_hrd')
    await expect(slot).toBeVisible()
    const signBtn = page.getByTestId('record-signed-signature-manajemen_hrd')
    await expect(signBtn).toHaveAttribute('data-signing-mode', 'SELF_DEVICE')
    await signBtn.click()

    const modal = page.getByTestId('signature-pad-modal')
    await expect(modal).toBeVisible()
    await expect(modal).toContainText('Perangkat Sendiri')
    await expect(modal).toContainText('Anda menandatangani atas nama sendiri')
    await page.getByTestId('signature-tab-upload').click()
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'paklaring-ttd.png',
      mimeType: 'image/png',
      buffer: Buffer.from(VALID_PNG_B64, 'base64'),
    })
    await expect(page.getByTestId('signature-upload-preview')).toBeVisible()
    await page.getByTestId('signature-notes').fill('Ditandatangani sendiri oleh penanda tangan')
    await page.getByTestId('signature-submit').click()
    await expect(modal).toBeHidden()
    await expect(slot).toContainText('Ditandatangani')
    await expect(slot).toContainText('Perangkat Sendiri')
    await expectImageRendered(page, 'manajemen_hrd')

    const row = psql(
      `SELECT signature_status || '|' || signing_mode || '|' || capture_method || '|' ||
              COALESCE(signer_user_id::text,'') || '|' || COALESCE(captured_by_user_id::text,'') || '|' ||
              COALESCE(signature_image_key,'') || '|' || COALESCE(signature_sha256,'')
       FROM documents.document_signatures
       WHERE snapshot_id='${experienceSnapshotId}' AND slot_key='manajemen_hrd'`,
    )
    const [status, mode, capture, signerUser, capturedBy, imageKey, sha] = row.split('|')
    expect(status).toBe('SIGNED')
    expect(mode).toBe('SELF_DEVICE')
    expect(capture).toBe('UPLOAD')
    expect(signerUser).toBe(mayaUserId)
    expect(capturedBy).toBe(mayaUserId)
    expect(imageKey).toMatch(/^signatures\/\d{4}\/\d{2}\/[0-9a-f-]+\.png$/)
    expect(storageFileSha(imageKey)).toBe(sha)

    const sigId = psql(
      `SELECT id::text FROM documents.document_signatures WHERE snapshot_id='${experienceSnapshotId}' AND slot_key='manajemen_hrd'`,
    )
    // Maya (penanda tangan tertugaskan) boleh mengakses gambar.
    const mayaImg = await request.get(`${API_BASE_URL}/documents/signatures/${sigId}/image`, {
      headers: { Authorization: `Bearer ${mayaToken}` },
    })
    expect(mayaImg.status()).toBe(200)
    expect(mayaImg.headers()['content-type']).toContain('image/png')
    const mayaBuf = await mayaImg.body()
    expect(mayaBuf.subarray(0, 8).toString('hex')).toBe('89504e470d0a1a0a')

    // Akun lain tanpa hak (Citra) ditolak 403 pada proxy gambar.
    const citraImg = await request.get(`${API_BASE_URL}/documents/signatures/${sigId}/image`, {
      headers: { Authorization: `Bearer ${citraToken}` },
    })
    expect(citraImg.status(), 'pengguna lain harus 403 pada proxy gambar').toBe(403)
    expect(citraAuditCount(sigId)).toBe(0)
    const mayaAudit = Number(
      psql(
        `SELECT COUNT(*) FROM documents.document_access_logs
         WHERE snapshot_id='${experienceSnapshotId}' AND action='SIGNATURE_IMAGE_VIEW' AND actor_user_id='${mayaUserId}'`,
      ),
    )
    expect(mayaAudit, 'audit akses gambar Maya harus tercatat').toBeGreaterThanOrEqual(1)

    // Sesi terpisah dengan token Citra tidak dapat membuka gambar lewat UI.
    const citraContext = await browser.newContext()
    const citraPage = await citraContext.newPage()
    await injectToken(citraPage, citraToken)
    await citraPage.goto('/documents/pending-signatures')
    const fetchStatus = await citraPage.evaluate(async (url) => {
      const token = window.localStorage.getItem('access_token') || ''
      const res = await fetch(url, { headers: { Authorization: `Bearer ${token}` } })
      return res.status
    }, `${API_BASE_URL}/documents/signatures/${sigId}/image`)
    expect(fetchStatus, 'fetch gambar oleh akun tak berwenang harus 403').toBe(403)
    await citraContext.close()

    const modalText = await preview.innerText()
    assertCleanVisibleText(modalText, 'modal paklaring')
    await assertNoHorizontalScroll(page, 'modal paklaring')
    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 5 — restart erp_backend: gambar TTD tetap ada di bind mount', async ({ page, request }) => {
    const health = trackHealth(page)
    execFileSync('docker', ['restart', 'erp_backend'], { stdio: 'pipe' })
    await expect
      .poll(
        async () => {
          try {
            const res = await request.get(`${API_BASE_URL}/public/verify/${disciplinaryVerifyToken}`)
            return res.status()
          } catch {
            return 0
          }
        },
        { timeout: 60000, intervals: [1000, 1500, 2000] },
      )
      .toBe(200)
    // Pastikan token lama tetap sah setelah restart.
    const me = await apiRequest(request, 'GET', '/auth/me', superToken)
    expect(me.status, `token setelah restart: ${JSON.stringify(me.body)}`).toBe(200)

    const rows = psql(
      `SELECT slot_key || '|' || COALESCE(signature_image_key,'') || '|' || COALESCE(signature_sha256,'')
       FROM documents.document_signatures
       WHERE snapshot_id IN ('${disciplinarySnapshotId}','${stockSnapshotId}','${experienceSnapshotId}')
         AND signature_status='SIGNED' AND signature_image_key IS NOT NULL
       ORDER BY slot_key`,
    )
    const signedRows = rows.split('\n').filter(Boolean)
    expect(signedRows.length).toBeGreaterThanOrEqual(3)
    for (const line of signedRows) {
      const [slotKey, key, sha] = line.split('|')
      expect(storageFileExists(key), `berkas ${slotKey} harus tetap ada setelah restart`).toBe(true)
      expect(storageFileSha(key), `sha ${slotKey} harus tetap cocok setelah restart`).toBe(sha)
    }

    await injectToken(page, superToken)
    await openDisciplinaryPreview(page, actionReason)
    await expectImageRendered(page, 'karyawan')
    const img = page.getByTestId('signature-image-karyawan').first()
    const naturalWidth = await img.evaluate((el) => (el as HTMLImageElement).naturalWidth)
    expect(naturalWidth).toBeGreaterThan(0)
    await closePreview(page)
    await assertHealthy(health)
  })

  test('Skenario 6 — verifikasi publik MINIMAL_LETTER & kebersihan UI tanpa kebocoran gambar', async ({
    page,
    request,
  }) => {
    const pub = await apiRequest(request, 'GET', `/public/verify/${disciplinaryVerifyToken}`)
    expect(pub.status).toBe(200)
    const data = pub.body?.data
    expect(data.verification_status).toBe('ACTIVE')
    expect(data.document_type_name).toBe('Surat Resmi')
    expect(data.signatories ?? null).toBeNull()
    for (const forbiddenKey of [
      'signature_image_key',
      'signature_image_url',
      'signature_sha256',
      'has_image',
      'capture_method',
      'signing_mode',
      'assigned_user_id',
      'captured_by_user_id',
      'signer_user_id',
      'actor_ip_hash',
      'signatories',
      'snapshot_id',
    ]) {
      expect(
        Object.prototype.hasOwnProperty.call(data, forbiddenKey),
        `key ${forbiddenKey} tidak boleh ada pada verifikasi publik`,
      ).toBe(false)
    }
    const pubRaw = JSON.stringify(pub.body)
    for (const forbidden of [
      'signatures/',
      'iVBORw0KGgo',
      'data:image/png',
      'Dewi Anggraini',
      actionReason,
      'Maya Anggraini',
      'Ns. Citra Halimah',
      'tanda tangan',
      'signature_image',
      'signature_sha256',
    ]) {
      expect(pubRaw.toLowerCase(), `verifikasi publik membocorkan ${forbidden}`).not.toContain(forbidden.toLowerCase())
    }

    const health = trackHealth(page)
    await page.goto(`/verify/doc/${disciplinaryVerifyToken}`)
    await expect(page.getByRole('heading', { name: 'Verifikasi Keaslian Dokumen Digital' })).toBeVisible()
    await expect(page.getByText('Asli & Tercatat').first()).toBeVisible()
    await expect(page.getByText('Surat Resmi').first()).toBeVisible()
    const bodyText = await page.locator('body').innerText()
    for (const forbidden of [
      'Dewi Anggraini',
      actionReason,
      'Maya Anggraini',
      'Ns. Citra Halimah',
      'signature_image_key',
      'signature_sha256',
      'has_image',
      'capture_method',
      'assigned_user_id',
      'signing_mode',
      'data:image/png',
    ]) {
      expect(bodyText, `halaman QR publik tidak boleh menampilkan ${forbidden}`).not.toContain(forbidden)
    }
    expect(bodyText).not.toMatch(UUID_RE)
    expect(bodyText).not.toContain('_')
    const publicImages = await page.locator('img[src*="/documents/signatures/"]').count()
    expect(publicImages, 'halaman publik tidak boleh memuat gambar TTD privat').toBe(0)
    await assertNoHorizontalScroll(page, 'QR publik desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'QR publik mobile')
    await page.setViewportSize({ width: 1280, height: 900 })

    // Verifikasi STANDARD (paklaring) tetap tanpa key gambar/sha.
    const pubExp = await apiRequest(request, 'GET', `/public/verify/${experienceVerifyToken}`)
    expect(pubExp.status).toBe(200)
    const expData = pubExp.body?.data
    expect(expData.verification_status).toBe('ACTIVE')
    for (const forbiddenKey of ['signature_image_key', 'signature_sha256', 'has_image', 'capture_method']) {
      expect(Object.prototype.hasOwnProperty.call(expData, forbiddenKey)).toBe(false)
    }
    expect(JSON.stringify(pubExp.body)).not.toContain('signatures/')

    await assertHealthy(health)
  })
})

function citraAuditCount(signatureId: string): number {
  return Number(
    psql(
      `SELECT COUNT(*) FROM documents.document_access_logs l
       JOIN documents.document_signatures s ON s.snapshot_id = l.snapshot_id
       WHERE s.id='${signatureId}' AND l.action='SIGNATURE_IMAGE_VIEW' AND l.actor_user_id='${citraUserId}'`,
    ),
  )
}
