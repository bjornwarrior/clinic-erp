import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync, unlinkSync } from 'node:fs'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

/**
 * E2E verification for PRD-019 Fase 2C (Gotenberg PDF export).
 *
 * Skenario:
 *  1. PURCHASE_ORDER: menu & modal Unduh PDF, header keamanan, filename aman,
 *     tabel HTML dan Rupiah benar di PDF A4 dengan font tertanam.
 *  2. DISCIPLINARY_LETTER: narasi + tanda tangan bergambar + QR verifikasi,
 *     diunduh dari modal setelah kanvas/upload 2A/2B; gambar TTD dan QR
 *     tertanam di PDF.
 *  3. CATALOG_SKU_SHEET LIVE: Cost Guard Finance vs non-Finance pada modal
 *     dan PDF (HPP/margin hanya untuk Finance, harga jual tetap ada).
 *  4. SALINAN + REVOKED: unduhan ulang otomatis SALINAN; pembatalan PO
 *     (RevokeSnapshot) menghasilkan DIBATALKAN pada PDF ?copy=false dan
 *     status publik REVOKED tanpa kebocoran internal.
 *  5. RBAC 403 + Gotenberg mati: pesan 503 ramah di UI, lalu pulih setelah
 *     container dinyalakan kembali.
 *  6. Regresi 2A/2B: tombol Cetak/Salin/Unduh PDF utuh, halaman verifikasi
 *     publik tanpa tombol PDF, nol pageerror/console error/HTTP 5xx,
 *     underscore/UUID/raw JSON/scroll horizontal.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080,
 * erp_gotenberg healthy, erp_postgres :5432.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'

const SUPER_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const SUPER_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const MAYA_IDENTIFIER = 'maya.anggraini'
const MAYA_PASSWORD = 'Glory@2026'

const EMP_DEWI = '22222222-0001-4000-8000-000000000006'
const EMP_MAYA = '11111111-2026-4000-8000-000000000100'
const PO_ID = '08ed3f7c-aa53-493e-b2fd-c00ed915f053'
const PO_NUMBER = 'PO-E2E-1798275143908604928'
const SKU_PRODUCT_ID = 26
const SKU_PATH = `/master/products/${SKU_PRODUCT_ID}`

const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

// PNG 320x120 transparan dengan goresan tinta gelap (lolos sanitizer 2B).
const VALID_PNG_B64 =
  'iVBORw0KGgoAAAANSUhEUgAAAUAAAAB4CAYAAACDziveAAABuUlEQVR42u3dQY7CMBBFwayz5ga5/xnDCZASsEm3f5XEFtqPliUYidk2AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA4G/213Fefailr77ELY5F0ldf4hfHEumrL/HLY5H01Zf45bFE+upL68UZ9Vz66qsvbZan4vPqq6++TF2e6supr776Unp5nnotffXVl3JvaNIS6asvjZZn5cXVV199eXx5Ks6hr776uvzMo6++LkGXn7nW7mt/9f10Dpef+fRt0FbfObO7/Mypr7lj+7r8zGte88bO6/Izt77m1NflZ/6E73z01dfl5xz6+quqvi4/59FXX33Fdi599dXXdw6WSF999f3pxS1P37Pqq6++AwawPP3OrK+++g4cwvL0OLtfWNZX36Kf/f0899wO+uqrb8GDWpx7TfTVV98iff2fUn311Te6r+XRV199o/tanh59ldRX36IHtSb66qvvEn0tjr76oi8AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAF94A1USU2oaaDiaAAAAAElFTkSuQmCC'

interface HealthTracker {
  pageErrors: string[]
  consoleErrors: string[]
  serverErrors: Array<{ path: string; status: number }>
}

type ApiResult = { status: number; body: any }

let superToken = ''
let mayaToken = ''
let baselineLogId = 0
let baselinePrintCounts: Array<{ id: string; printCount: number; lastPrintedAt: string }> = []

let discActionId = ''
let discReason = ''
let discSnapshotId = ''
let discVerifyToken = ''
let discImageKey = ''

let revokedPoId = ''
let revokedPoNumber = ''
let revokedPoSnapshotId = ''
let revokedPoVerifyToken = ''

const tempFiles = new Set<string>()

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function loginApi(request: APIRequestContext, identifier: string, password: string): Promise<string> {
  return request
    .post(`${API_BASE_URL}/auth/login`, {
      data: { identifier, password, force_takeover: true },
    })
    .then(async (res) => {
      if (!res.ok()) {
        throw new Error(`Login API ${identifier} gagal: ${res.status()} ${await res.text()}`)
      }
      const body = await res.json()
      const token: string | undefined = body?.data?.access_token
      expect(token, `access token ${identifier} tidak ditemukan`).toBeTruthy()
      return token as string
    })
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
  const normalized = text
    .replace(/(?:https?:\/\/\S+?)?\/verify\/doc\/[A-Za-z0-9_-]{43}/g, '<tautan-verifikasi>')
    .replace(/https?:\/\/\S+\/verify\/doc\/[A-Za-z0-9_-]{43}/g, '<tautan-verifikasi>')
  expect(normalized, `${label}: mengandung underscore`).not.toContain('_')
  expect(normalized, `${label}: mengandung UUID mentah`).not.toMatch(UUID_RE)
  expect(normalized, `${label}: mengandung key JSON mentah`).not.toMatch(
    /"(snapshot_id|slot_key|assigned_user_id|captured_by_user_id|signer_user_id|signer_name|rendered_data|content_sha256|signature_image_key|signature_sha256)"\s*:/,
  )
  expect(normalized, `${label}: mengandung dump objek JSON`).not.toContain('{"')
  expect(normalized, `${label}: mengandung placeholder mentah`).not.toMatch(/\{\{[^}]+\}\}/)
}

function pdfText(file: string): string {
  return execFileSync('pdftotext', ['-raw', file, '-'], { encoding: 'utf8' })
}

function pdfInfo(file: string): string {
  return execFileSync('pdfinfo', [file], { encoding: 'utf8' })
}

function pdfFonts(file: string): string {
  return execFileSync('pdffonts', [file], { encoding: 'utf8' })
}

function pdfImages(file: string): string {
  return execFileSync('pdfimages', ['-list', file], { encoding: 'utf8' })
}

function assertPdfBasics(file: string, label: string) {
  const bytes = readFileSync(file)
  expect(bytes.subarray(0, 5).toString('latin1'), `${label}: magic bytes bukan PDF`).toBe('%PDF-')
  const info = pdfInfo(file)
  expect(info, `${label}: harus berukuran A4`).toMatch(/Page size:\s+595\.\d+\s+x\s+841\.\d+\s+pts\s+\(A4\)/)
  expect(info, `${label}: halaman minimal 1`).toMatch(/Pages:\s+[1-9]\d*/)

  const fontLines = pdfFonts(file)
    .split('\n')
    .filter((line) => line.trim() !== '')
    .slice(2)
  expect(fontLines.length, `${label}: harus memiliki font tertanam`).toBeGreaterThan(0)
  for (const line of fontLines) {
    expect(line, `${label}: font harus embedded+subset+unicode (${line})`).toMatch(/\syes\s+yes\s+yes\s+\d+\s+\d+$/)
  }
  expect(fontLines.join('\n'), `${label}: font Liberation Sans harus dipakai`).toContain('LiberationSans')
}

function assertPdfTextClean(text: string, label: string) {
  assertCleanVisibleText(text, label)
  expect(text, `${label}: mengandung tag script`).not.toContain('<script')
  expect(text, `${label}: mengandung event handler inline`).not.toMatch(/\son[a-z]+\s*=/i)
}

async function downloadFromButton(page: Page, testId: string, targetPath: string) {
  tempFiles.add(targetPath)
  const [download] = await Promise.all([
    page.waitForEvent('download', { timeout: 30000 }),
    page.getByTestId(testId).click(),
  ])
  const filename = download.suggestedFilename()
  expect(filename, `nama berkas ${testId} tidak aman`).toMatch(/^[A-Za-z0-9_-]+\.pdf$/)
  expect(filename, `nama berkas ${testId} tidak aman`).not.toMatch(/[\\/\r\n"]/)
  await download.saveAs(targetPath)
  return filename
}

async function openCatalogPreview(page: Page, token: string) {
  await injectToken(page, token)
  await page.goto(SKU_PATH)
  await expect(page.getByText('Eudora Brightening Night Cream 15gr').first()).toBeVisible({ timeout: 20000 })
  await page.getByTestId('document-action-menu-trigger').click()
  await expect(page.getByTestId('document-action-menu')).toBeVisible()
  await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
  const preview = page.getByTestId('document-preview-modal')
  await expect(preview).toBeVisible()
  await expect(preview).toContainText('Eudora Brightening Night Cream 15gr', { timeout: 20000 })
  return preview
}

function cleanupDisciplinary() {
  if (!discActionId) return
  try {
    const keys = psql(
      `SELECT DISTINCT signature_image_key
         FROM documents.document_signatures
        WHERE signature_image_key IS NOT NULL AND BTRIM(signature_image_key) <> ''
          AND snapshot_id IN (
            SELECT id FROM documents.document_snapshots
             WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${discActionId}'
          )`,
    )
    if (!discImageKey) {
      const firstKey = keys.split('\n').map((v) => v.trim()).find(Boolean)
      if (firstKey) discImageKey = firstKey
    }
    const allKeys = Array.from(
      new Set([discImageKey, ...keys.split('\n').map((v) => v.trim())].filter(Boolean)),
    )
    for (const key of allKeys) {
      try {
        execFileSync('docker', ['exec', 'erp_backend', 'rm', '-f', `/var/lib/erp/storage/${key}`], {
          stdio: 'pipe',
        })
      } catch {
        // ignore missing file
      }
    }
    psql(
      `BEGIN;
       DELETE FROM documents.document_signatures
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots
            WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${discActionId}'
         );
       DELETE FROM documents.document_access_logs
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots
            WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${discActionId}'
         )
         OR (document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${discActionId}');
       DELETE FROM documents.document_snapshots
         WHERE document_type_code='DISCIPLINARY_LETTER' AND source_document_ref='${discActionId}';
       DELETE FROM hr.disciplinary_actions WHERE id='${discActionId}';
       DELETE FROM logs.hr_audit_logs
         WHERE entity_type='DISCIPLINARY_ACTION' AND entity_id='${discActionId}';
       COMMIT;`,
    )
  } catch {
    // Database may not be reachable from the test host.
  }
}

function cleanupRevokedPo() {
  if (!revokedPoId) return
  try {
    psql(
      `BEGIN;
       DELETE FROM documents.document_signatures
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots WHERE source_document_ref='${revokedPoId}'
         );
       DELETE FROM documents.document_access_logs
         WHERE snapshot_id IN (
           SELECT id FROM documents.document_snapshots WHERE source_document_ref='${revokedPoId}'
         )
         OR source_document_ref='${revokedPoId}';
       DELETE FROM documents.document_snapshots WHERE source_document_ref='${revokedPoId}';
       DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id='${revokedPoId}';
       DELETE FROM purchasing.purchase_orders WHERE id='${revokedPoId}';
       DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id='${revokedPoId}';
       COMMIT;`,
    )
  } catch {
    // Database may not be reachable from the test host.
  }
}

function cleanupAccessLogsAndPrintCounts() {
  try {
    psql(`DELETE FROM documents.document_access_logs WHERE id > ${baselineLogId}`)
    for (const snapshot of baselinePrintCounts) {
      const exists = psql(
        `SELECT count(*) FROM documents.document_snapshots WHERE id='${snapshot.id}'`,
      )
      if (exists !== '0') {
        psql(
          `UPDATE documents.document_snapshots
              SET print_count=${snapshot.printCount},
                  last_printed_at=${snapshot.lastPrintedAt ? `'${snapshot.lastPrintedAt}'` : 'NULL'}
            WHERE id='${snapshot.id}'`,
        )
      }
    }
  } catch {
    // Best-effort cleanup when DB is unavailable.
  }
}

function ensureGotenbergHealthy() {
  try {
    execFileSync('docker', ['start', 'erp_gotenberg'], { stdio: 'pipe' })
  } catch {
    // Container may already be running.
  }
  execFileSync(
    'bash',
    [
      '-lc',
      'for i in $(seq 1 60); do [ "$(docker inspect -f "{{.State.Health.Status}}" erp_gotenberg 2>/dev/null)" = "healthy" ] && exit 0; sleep 1; done; exit 1',
    ],
    { stdio: 'pipe', timeout: 70000 },
  )
}

test.describe.serial('PRD-019 Fase 2C — ekspor PDF Gotenberg', () => {
  test.beforeAll(async ({ request }) => {
    superToken = await loginApi(request, SUPER_IDENTIFIER, SUPER_PASSWORD)
    mayaToken = await loginApi(request, MAYA_IDENTIFIER, MAYA_PASSWORD)
    baselineLogId = Number(psql('SELECT COALESCE(MAX(id), 0) FROM documents.document_access_logs'))
    const rows = psql(
      `SELECT id::text || '|' || print_count || '|' || COALESCE(last_printed_at::text, '')
         FROM documents.document_snapshots`,
    )
    baselinePrintCounts = rows
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean)
      .map((line) => {
        const [id, count, last] = line.split('|')
        return { id, printCount: Number(count), lastPrintedAt: last || '' }
      })
  })

  test.afterAll(() => {
    for (const file of tempFiles) {
      try {
        if (existsSync(file)) unlinkSync(file)
      } catch {
        // ignore temp cleanup errors
      }
    }
    cleanupDisciplinary()
    cleanupRevokedPo()
    cleanupAccessLogsAndPrintCounts()
    ensureGotenbergHealthy()
  })

  test('Skenario 1 — PO tabel: Unduh PDF dari menu & header aman, tabel dan Rupiah benar', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    const outPath = `/tmp/opencode/e2e-2c-po-${Date.now()}.pdf`
    tempFiles.add(outPath)
    await injectToken(page, superToken)
    await page.goto('/purchasing/orders')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    const searchInput = page.getByPlaceholder('Nomor PO / pemasok / nomor PR...')
    await expect(searchInput).toBeVisible()
    await searchInput.fill(PO_NUMBER)
    const row = page.locator('table tbody tr', { hasText: PO_NUMBER }).first()
    await expect(row).toBeVisible({ timeout: 20000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    await expect(page.getByRole('heading', { name: PO_NUMBER }).first()).toBeVisible()
    await expect(page.getByTestId('document-action-menu-trigger').last()).toBeVisible()

    // Menu aksi: Unduh PDF dengan tooltip aturan watermark.
    await page.getByTestId('document-action-menu-trigger').last().click()
    const menu = page.getByTestId('document-action-menu')
    await expect(menu).toBeVisible()
    const pdfItem = page.getByTestId('document-download-pdf-menu-item')
    await expect(pdfItem).toBeVisible()
    await expect(pdfItem).toHaveAttribute('title', /SALINAN/)
    await expect(pdfItem).toHaveAttribute('title', /DIBATALKAN/)
    await expect(pdfItem).toHaveAttribute('title', /DIGANTIKAN/)
    const filename = await downloadFromButton(page, 'document-download-pdf-menu-item', outPath)
    expect(filename).toMatch(/^PURCHASE_ORDER-PO-E2E-[A-Za-z0-9_-]+\.pdf$/)

    assertPdfBasics(outPath, 'PDF PO menu')
    const text = pdfText(outPath)
    assertPdfTextClean(text, 'PDF PO')
    expect(text).toContain('PESANAN PEMBELIAN (PO)')
    expect(text).toContain(PO_NUMBER)
    expect(text).toContain('Kode')
    expect(text).toContain('Nama Barang')
    expect(text).toContain('Harga Satuan')
    expect(text).toMatch(/Rp\s+\d{1,3}(\.\d{3})+/)
    expect(text).not.toContain('SALINAN')
    expect(text).not.toContain('DIBATALKAN')

    // Kontrak HTTP endpoint PDF: header keamanan + magic bytes.
    const apiPdf = await request.get(`${API_BASE_URL}/documents/PURCHASE_ORDER/${PO_ID}/pdf`, {
      headers: { Authorization: `Bearer ${superToken}` },
      failOnStatusCode: false,
    })
    expect(apiPdf.status()).toBe(200)
    expect(apiPdf.headers()['content-type']).toContain('application/pdf')
    expect(apiPdf.headers()['content-disposition']).toMatch(
      /^attachment; filename="[A-Za-z0-9_-]+\.pdf"$/,
    )
    expect(apiPdf.headers()['x-content-type-options']).toBe('nosniff')
    expect(apiPdf.headers()['cache-control']).toBe('private, no-store')
    expect(apiPdf.headers()['referrer-policy']).toBe('no-referrer')
    const apiBytes = await apiPdf.body()
    expect(apiBytes.subarray(0, 5).toString('latin1')).toBe('%PDF-')
    expect(Number(apiPdf.headers()['content-length'])).toBe(apiBytes.length)

    // Pratinjau tetap mempertahankan Cetak / Simpan PDF & Salin Teks.
    await page.getByTestId('document-action-menu-trigger').last().click()
    await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
    const preview = page.getByTestId('document-preview-modal')
    await expect(preview).toBeVisible()
    await expect(preview).toContainText(PO_NUMBER, { timeout: 20000 })
    await expect(preview.getByRole('button', { name: 'Salin Teks' })).toBeVisible()
    await expect(preview.getByRole('button', { name: 'Cetak / Simpan PDF' })).toBeVisible()
    await expect(preview.getByTestId('document-download-pdf-button')).toBeVisible()
    assertCleanVisibleText(await preview.innerText(), 'modal pratinjau PO')
    await assertNoHorizontalScroll(page, 'modal pratinjau PO')
    await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
    await expect(preview).toBeHidden()
    await assertHealthy(health)
  })

  test('Skenario 2 — DISCIPLINARY_LETTER: narasi + TTD bergambar + QR verifikasi di PDF', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    const outPath = `/tmp/opencode/e2e-2c-disc-${Date.now()}.pdf`
    tempFiles.add(outPath)
    discReason = `E2E-2C-${Date.now().toString(36)}`
    const created = await apiRequest(
      request,
      'POST',
      `/hr/employees/${EMP_DEWI}/disciplinary-actions`,
      superToken,
      { action_type: 'SP1', reason: discReason, action_date: '2026-12-26' },
    )
    expect(created.status, `buat tindakan disipliner: ${JSON.stringify(created.body)}`).toBe(201)
    discActionId = created.body?.data?.id
    expect(discActionId).toBeTruthy()

    const snapshot = await apiRequest(
      request,
      'POST',
      `/documents/DISCIPLINARY_LETTER/${discActionId}/snapshot`,
      superToken,
    )
    expect(snapshot.status, `snapshot disipliner: ${JSON.stringify(snapshot.body)}`).toBe(200)
    discSnapshotId = snapshot.body?.data?.snapshot_meta?.id
    discVerifyToken = tokenFromVerificationUrl(
      snapshot.body?.data?.snapshot_meta?.verification_url || snapshot.body?.data?.verification_url,
    )
    expect(discSnapshotId && discVerifyToken).toBeTruthy()

    const assigned = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${discSnapshotId}/signatories/hrd`,
      superToken,
      {
        employee_id: EMP_MAYA,
        signer_name: 'Maya Anggraini',
        signer_role: 'HR & People Operations Manager',
      },
    )
    expect(assigned.status, `tugaskan HRD: ${JSON.stringify(assigned.body)}`).toBe(200)

    // Maya menandatangani via inbox "Tanda Tangan Saya" (SELF_DEVICE, upload PNG).
    await injectToken(page, mayaToken)
    await page.goto('/documents/pending-signatures')
    await expect(page.getByRole('heading', { name: 'Tanda Tangan Saya', level: 1 })).toBeVisible()
    await expect(page.getByTestId(`pending-signature-row-${discSnapshotId}-hrd`)).toBeVisible({
      timeout: 20000,
    })
    await page.getByTestId(`pending-signature-row-${discSnapshotId}-hrd`).scrollIntoViewIfNeeded()
    await page.getByTestId(`open-pending-signature-${discSnapshotId}-hrd`).click()
    const preview = page.getByTestId('document-preview-modal')
    await expect(preview).toBeVisible()
    await expect(preview).toContainText('Rincian Surat Peringatan', { timeout: 20000 })
    await expect(preview).toContainText(discReason)

    const slot = page.getByTestId('signature-slot-hrd')
    await expect(slot).toBeVisible()
    await page.getByTestId('record-signed-signature-hrd').click()
    const modal = page.getByTestId('signature-pad-modal')
    await expect(modal).toBeVisible()
    await expect(modal).toContainText('Perangkat Sendiri')
    await page.getByTestId('signature-tab-upload').click()
    await page.getByTestId('signature-upload-input').setInputFiles({
      name: 'ttd-2c.png',
      mimeType: 'image/png',
      buffer: Buffer.from(VALID_PNG_B64, 'base64'),
    })
    await expect(page.getByTestId('signature-upload-preview')).toBeVisible()
    const consent = page.getByTestId('signature-consent')
    if (await consent.isVisible().catch(() => false)) {
      await consent.check()
    }
    await page.getByTestId('signature-notes').fill('Ditandatangani untuk verifikasi PDF 2C')
    await page.getByTestId('signature-submit').click()
    await expect(modal).toBeHidden()
    await expect(slot).toContainText('Ditandatangani')
    const sigImage = page.getByTestId('signature-image-hrd').first()
    await expect(sigImage).toBeVisible()
    await expect
      .poll(async () =>
        sigImage.evaluate((el) => {
          const img = el as HTMLImageElement
          return img.complete && img.naturalWidth > 0
        }),
      )
      .toBe(true)

    const sigRow = psql(
      `SELECT signature_status || '|' || COALESCE(capture_method,'') || '|' ||
              COALESCE(signature_image_key,'') || '|' || COALESCE(signing_mode,'')
         FROM documents.document_signatures
        WHERE snapshot_id='${discSnapshotId}' AND slot_key='hrd'`,
    )
    const [sigStatus, capture, imageKey, signingMode] = sigRow.split('|')
    expect(sigStatus).toBe('SIGNED')
    expect(capture).toBe('UPLOAD')
    expect(imageKey).toMatch(/^signatures\/\d{4}\/\d{2}\/[0-9a-f-]+\.png$/)
    expect(signingMode).toBe('SELF_DEVICE')
    discImageKey = imageKey

    // Unduh PDF langsung dari footer modal pratinjau.
    const filename = await downloadFromButton(page, 'document-download-pdf-button', outPath)
    expect(filename).toMatch(/^DISCIPLINARY_LETTER-SP-[A-Za-z0-9_-]+\.pdf$/)
    assertPdfBasics(outPath, 'PDF surat disipliner')
    const text = pdfText(outPath)
    assertPdfTextClean(text, 'PDF surat disipliner')
    expect(text).toContain(discReason)
    expect(text).toContain('Rincian Surat Peringatan'.toUpperCase())
    expect(text).toContain('Menunggu Tanda Tangan')
    expect(text).toContain('Pindai untuk verifikasi')
    expect(text).toContain('keaslian dokumen')
    expect(text).toContain('Sidik jari dokumen:')
    expect(text).not.toContain('SALINAN')
    expect(text).not.toContain('DIBATALKAN')

    // Gambar tanda tangan (320x120) dan QR verifikasi harus tertanam di PDF.
    const imageLines = pdfImages(outPath)
      .split('\n')
      .slice(2)
      .map((line) => line.trim())
      .filter(Boolean)
    expect(imageLines.length, 'PDF harus memuat gambar TTD dan QR').toBeGreaterThanOrEqual(2)
    const hasSignatureBitmap = imageLines.some((line) => /^1\s+\d+\s+image\s+320\s+120\s/.test(line))
    expect(hasSignatureBitmap, `bitmap TTD 320x120 tidak ditemukan: ${imageLines.join(' ; ')}`).toBe(true)
    const hasQrBitmap = imageLines.some((line) => /^1\s+\d+\s+image\s+(256|257)\s+(256|257)\s/.test(line))
    expect(hasQrBitmap, `bitmap QR verifikasi tidak ditemukan: ${imageLines.join(' ; ')}`).toBe(true)

    const auditRow = psql(
      `SELECT count(*) || '|' || COALESCE(bool_or(is_copy)::text, '')
         FROM documents.document_access_logs
        WHERE action='DOWNLOAD_PDF' AND snapshot_id='${discSnapshotId}'`,
    )
    expect(auditRow.startsWith('1|')).toBe(true)
    expect(auditRow).toContain('false')

    await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
    await expect(preview).toBeHidden()
    assertCleanVisibleText(await page.locator('main').innerText(), 'inbox tanda tangan')
    await assertNoHorizontalScroll(page, 'inbox tanda tangan')
    await assertHealthy(health)
  })

  test('Skenario 3 — CATALOG_SKU_SHEET LIVE: Cost Guard Finance vs non-Finance pada modal & PDF', async ({
    page,
    browser,
  }) => {
    test.setTimeout(120_000)
    const healthFinance = trackHealth(page)
    const financePath = `/tmp/opencode/e2e-2c-sku-finance-${Date.now()}.pdf`
    const branchPath = `/tmp/opencode/e2e-2c-sku-branch-${Date.now()}.pdf`
    tempFiles.add(financePath)
    tempFiles.add(branchPath)

    // Finance / Super Admin: HPP, margin, dan komponen biaya tampil.
    const previewFinance = await openCatalogPreview(page, superToken)
    const financeModalText = await previewFinance.innerText()
    expect(financeModalText).toContain('Harga Pokok (HPP)')
    expect(financeModalText).toContain('Margin')
    await downloadFromButton(page, 'document-download-pdf-button', financePath)
    assertPdfBasics(financePath, 'PDF SKU Finance')
    const financeText = pdfText(financePath)
    assertPdfTextClean(financeText, 'PDF SKU Finance')
    expect(financeText).toContain('Eudora Brightening Night Cream 15gr')
    expect(financeText).toContain('Harga Pokok (HPP)')
    expect(financeText).toContain('Margin')
    expect(financeText).toContain('Biaya Satuan')
    expect(financeText).toMatch(/Rp\s+\d{1,3}(\.\d{3})+/)
    await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
    await assertHealthy(healthFinance)

    // Non-Finance (Maya, HR_MGR): harga jual tetap ada, HPP/margin nol bocor.
    const branchContext = await browser.newContext()
    const branchPage = await branchContext.newPage()
    const healthBranch = trackHealth(branchPage)
    try {
      const previewBranch = await openCatalogPreview(branchPage, mayaToken)
      const branchModalText = await previewBranch.innerText()
      expect(branchModalText).toContain('Eudora Brightening Night Cream 15gr')
      for (const forbidden of ['Harga Pokok', 'HPP', 'Margin', 'Biaya Satuan', 'Total Biaya']) {
        expect(branchModalText, `modal non-Finance membocorkan ${forbidden}`).not.toContain(forbidden)
      }
      await downloadFromButton(branchPage, 'document-download-pdf-button', branchPath)
      assertPdfBasics(branchPath, 'PDF SKU non-Finance')
      const branchText = pdfText(branchPath)
      assertPdfTextClean(branchText, 'PDF SKU non-Finance')
      expect(branchText).toContain('Eudora Brightening Night Cream 15gr')
      expect(branchText).toMatch(/Rp\s+\d{1,3}(\.\d{3})+/)
      for (const forbidden of [
        'Harga Pokok',
        'HPP',
        'Margin',
        'Biaya Satuan',
        'Total Biaya',
        'cost_amount',
        'margin_amount',
        'margin_percent',
        'bom_unit_cost',
      ]) {
        expect(branchText.toLowerCase(), `PDF non-Finance membocorkan ${forbidden}`).not.toContain(
          forbidden.toLowerCase(),
        )
      }
      await branchPage.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
      await assertHealthy(healthBranch)
    } finally {
      await branchContext.close()
    }
  })

  test('Skenario 4 — SALINAN ulang, REVOKED DIBATALKAN, dan verifikasi publik tanpa bocor', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    const firstPath = `/tmp/opencode/e2e-2c-revoked-1-${Date.now()}.pdf`
    const secondPath = `/tmp/opencode/e2e-2c-revoked-2-${Date.now()}.pdf`
    tempFiles.add(firstPath)
    tempFiles.add(secondPath)
    const notes = `E2E-2C-REV-${Date.now().toString(36)}`

    const created = await apiRequest(request, 'POST', '/purchasing/orders', superToken, {
      vendor_id: 1,
      buyer_company_id: 1,
      destination_outlet_id: 14,
      currency_code: 'IDR',
      exchange_rate: 1,
      notes,
      items: [
        {
          item_type: 'PRODUCT',
          product_id: SKU_PRODUCT_ID,
          unit_id: 49,
          quantity_ordered: 1,
          unit_price: 1000,
          discount_amount: 0,
          tax_rate: 0,
        },
      ],
    })
    expect(created.status, `buat PO uji: ${JSON.stringify(created.body)}`).toBe(201)
    revokedPoId = created.body?.data?.id
    expect(revokedPoId).toBeTruthy()

    const snapshot = await apiRequest(
      request,
      'POST',
      `/documents/PURCHASE_ORDER/${revokedPoId}/snapshot`,
      superToken,
    )
    expect(snapshot.status, `snapshot PO: ${JSON.stringify(snapshot.body)}`).toBe(200)
    revokedPoSnapshotId = snapshot.body?.data?.snapshot_meta?.id
    revokedPoNumber = snapshot.body?.data?.data?.document_number
    revokedPoVerifyToken = tokenFromVerificationUrl(
      snapshot.body?.data?.snapshot_meta?.verification_url || snapshot.body?.data?.verification_url,
    )
    expect(revokedPoSnapshotId && revokedPoNumber && revokedPoVerifyToken).toBeTruthy()

    // Unduhan pertama: ACTIVE, belum ada watermark SALINAN/DIBATALKAN.
    const first = await request.get(
      `${API_BASE_URL}/documents/PURCHASE_ORDER/${revokedPoId}/pdf`,
      { headers: { Authorization: `Bearer ${superToken}` }, failOnStatusCode: false },
    )
    expect(first.status()).toBe(200)
    expect(first.headers()['content-type']).toContain('application/pdf')
    expect(first.headers()['content-disposition']).toMatch(
      new RegExp(`^attachment; filename="PURCHASE_ORDER-${revokedPoNumber}\\.pdf"$`),
    )
    const firstBytes = await first.body()
    expect(firstBytes.subarray(0, 5).toString('latin1')).toBe('%PDF-')
    const { writeFileSync } = await import('node:fs')
    writeFileSync(firstPath, firstBytes)
    assertPdfBasics(firstPath, 'PDF PO unduhan pertama')
    const firstText = pdfText(firstPath)
    assertPdfTextClean(firstText, 'PDF PO unduhan pertama')
    expect(firstText).toContain(notes)
    expect(firstText).toContain(revokedPoNumber)
    expect(firstText).not.toContain('SALINAN')
    expect(firstText).not.toContain('DIBATALKAN')

    // Batalkan PO lewat API transaksional -> RevokeSnapshot dalam tx yang sama.
    const cancelled = await apiRequest(
      request,
      'POST',
      `/purchasing/orders/${revokedPoId}/cancel`,
      superToken,
      { reason: 'Pembatalan uji PDF 2C' },
    )
    expect(cancelled.status, `batalkan PO: ${JSON.stringify(cancelled.body)}`).toBe(200)
    expect(
      psql(
        `SELECT verification_status FROM documents.document_snapshots WHERE id='${revokedPoSnapshotId}'`,
      ),
    ).toBe('REVOKED')

    // Unduhan ulang ?copy=false: SALINAN otomatis + DIBATALKAN wajib, tanpa DIGANTIKAN.
    const second = await request.get(
      `${API_BASE_URL}/documents/PURCHASE_ORDER/${revokedPoId}/pdf?copy=false`,
      { headers: { Authorization: `Bearer ${superToken}` }, failOnStatusCode: false },
    )
    expect(second.status()).toBe(200)
    const secondBytes = await second.body()
    writeFileSync(secondPath, secondBytes)
    assertPdfBasics(secondPath, 'PDF PO dibatalkan')
    const secondText = pdfText(secondPath)
    assertPdfTextClean(secondText, 'PDF PO dibatalkan')
    expect(secondText).toContain('DIBATALKAN')
    expect(secondText).toContain('SALINAN')
    expect(secondText).not.toContain('DIGANTIKAN')
    expect(secondText).toContain('Telah Dibatalkan')

    const audit = psql(
      `SELECT count(*) || '|' || string_agg(is_copy::text, ',' ORDER BY id)
         FROM documents.document_access_logs
        WHERE action='DOWNLOAD_PDF' AND snapshot_id='${revokedPoSnapshotId}'`,
    )
    expect(audit).toBe('2|false,true')

    // Verifikasi publik API: REVOKED, tanpa UUID/secret internal.
    const pub = await apiRequest(request, 'GET', `/public/verify/${revokedPoVerifyToken}`)
    expect(pub.status).toBe(200)
    expect(pub.body?.data?.verification_status).toBe('REVOKED')
    expect(pub.body?.data?.status_label).toBe('Telah Dibatalkan')
    expect(pub.body?.data?.document_number).toBe(revokedPoNumber)
    const pubRaw = JSON.stringify(pub.body?.data)
    for (const forbidden of [
      revokedPoId,
      revokedPoSnapshotId,
      'snapshot_id',
      'signature_image_key',
      'signature_sha256',
      'assigned_user_id',
      'captured_by_user_id',
      'signing_mode',
      'capture_method',
      'signatures/',
      'data:image',
      'base64',
      '<script',
    ]) {
      expect(pubRaw, `verifikasi publik membocorkan ${forbidden}`).not.toContain(forbidden)
    }
    expect(pubRaw).not.toMatch(UUID_RE)

    // Halaman publik: DIBATALKAN tampil ramah, bersih, tanpa tombol PDF.
    await page.goto(`/verify/doc/${revokedPoVerifyToken}`)
    await expect(
      page.getByRole('heading', { name: 'Verifikasi Keaslian Dokumen Digital' }),
    ).toBeVisible()
    await expect(page.getByText('Telah Dibatalkan').first()).toBeVisible()
    await expect(page.getByText(revokedPoNumber).first()).toBeVisible()
    await expect(page.getByTestId('document-download-pdf-button')).toHaveCount(0)
    await expect(page.getByRole('link', { name: /Unduh PDF/i })).toHaveCount(0)
    const pageText = await page.locator('body').innerText()
    assertCleanVisibleText(pageText, 'halaman verifikasi REVOKED')
    expect(pageText).not.toMatch(UUID_RE)
    expect(pageText).not.toContain('signature_image_key')
    expect(pageText).not.toContain('data:image')
    await assertNoHorizontalScroll(page, 'verifikasi REVOKED desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'verifikasi REVOKED mobile')
    await page.setViewportSize({ width: 1280, height: 900 })
    await assertHealthy(health)
  })

  test('Skenario 5 — RBAC 403 + Gotenberg mati 503 ramah lalu pulih sehat', async ({
    page,
    request,
  }) => {
    test.setTimeout(180_000)
    const health = trackHealth(page)

    // 401 tanpa token & 403 akun non-Finance/non-purchasing.
    const unauth = await apiRequest(request, 'GET', `/documents/PURCHASE_ORDER/${PO_ID}/pdf`)
    expect(unauth.status).toBe(401)
    const forbidden = await apiRequest(
      request,
      'GET',
      `/documents/PURCHASE_ORDER/${PO_ID}/pdf`,
      mayaToken,
    )
    expect(forbidden.status, `Maya harus 403 pada PDF PO: ${JSON.stringify(forbidden.body)}`).toBe(403)
    expect(JSON.stringify(forbidden.body)).not.toMatch(UUID_RE)
    expect(String(forbidden.body?.message || forbidden.body)).toContain('tidak memiliki akses')

    // Matikan Gotenberg, lalu unduh dari menu sebagai Super Admin.
    execFileSync('docker', ['stop', 'erp_gotenberg'], { stdio: 'pipe' })
    try {
      const apiDown = await request.get(
        `${API_BASE_URL}/documents/CATALOG_SKU_SHEET/PRODUCT:${SKU_PRODUCT_ID}/pdf`,
        { headers: { Authorization: `Bearer ${superToken}` }, failOnStatusCode: false },
      )
      expect(apiDown.status()).toBe(503)
      const downText = await apiDown.text()
      expect(downText).toContain('Layanan pembuat PDF sedang tidak tersedia')
      expect(downText).not.toContain('gotenberg')
      expect(downText).not.toContain('chromium')

      await injectToken(page, superToken)
      await page.goto(SKU_PATH)
      await expect(page.getByText('Eudora Brightening Night Cream 15gr').first()).toBeVisible({
        timeout: 20000,
      })
      await page.getByTestId('document-action-menu-trigger').click()
      await expect(page.getByTestId('document-download-pdf-menu-item')).toBeVisible()
      await page.getByTestId('document-download-pdf-menu-item').click()
      await expect(
        page.getByText('Layanan pembuat PDF sedang tidak tersedia. Silakan coba lagi beberapa saat.').first(),
      ).toBeVisible({ timeout: 15000 })
      // Halaman tidak crash dan menu tetap dapat dicoba lagi.
      await expect(page.getByTestId('document-download-pdf-menu-item')).toBeEnabled({ timeout: 15000 })
      expect(health.pageErrors, `pageerror saat Gotenberg mati: ${JSON.stringify(health.pageErrors)}`).toEqual([])
    } finally {
      ensureGotenbergHealthy()
    }

    // Setelah sehat kembali, unduhan dari menu yang sama berhasil.
    try {
      const menu = page.getByTestId('document-action-menu')
      if (!(await menu.isVisible().catch(() => false))) {
        await page.getByTestId('document-action-menu-trigger').click()
      }
      const recoveredPath = `/tmp/opencode/e2e-2c-recovered-${Date.now()}.pdf`
      tempFiles.add(recoveredPath)
      const filename = await downloadFromButton(page, 'document-download-pdf-menu-item', recoveredPath)
      expect(filename).toMatch(/^CATALOG_SKU_SHEET-KATALOG-[A-Za-z0-9_-]+\.pdf$/)
      assertPdfBasics(recoveredPath, 'PDF pulih setelah Gotenberg restart')
      const text = pdfText(recoveredPath)
      expect(text).toContain('Eudora Brightening Night Cream 15gr')
      await assertHealthy(
        {
          pageErrors: health.pageErrors,
          // Satu-satunya console error yang wajar adalah HTTP 503 saat Gotenberg dimatikan.
          consoleErrors: health.consoleErrors.filter(
            (msg) =>
              !/status of 503|net::ERR_FAILED|Failed to load resource/i.test(msg),
          ),
          serverErrors: [],
        },
      )
    } finally {
      ensureGotenbergHealthy()
    }
  })

  test('Skenario 6 — regresi 2A/2B: tombol PDF/Cetak/Salin utuh, halaman publik bersih', async ({
    page,
  }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await page.goto(SKU_PATH)
    await expect(page.getByText('Eudora Brightening Night Cream 15gr').first()).toBeVisible({
      timeout: 20000,
    })
    await page.getByTestId('document-action-menu-trigger').click()
    await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
    const preview = page.getByTestId('document-preview-modal')
    await expect(preview).toBeVisible()
    await expect(preview).toContainText('Eudora Brightening Night Cream 15gr', { timeout: 20000 })
    await expect(preview.getByRole('button', { name: 'Salin Teks' })).toBeVisible()
    await expect(preview.getByRole('button', { name: 'Cetak / Simpan PDF' })).toBeVisible()
    const pdfButton = preview.getByTestId('document-download-pdf-button')
    await expect(pdfButton).toBeVisible()
    await expect(pdfButton).toHaveAttribute('title', /SALINAN.*DIBATALKAN.*DIGANTIKAN/)
    assertCleanVisibleText(await preview.innerText(), 'modal pratinjau dokumen')
    await assertNoHorizontalScroll(page, 'modal pratinjau desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'modal pratinjau mobile')
    await page.setViewportSize({ width: 1280, height: 900 })
    await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
    await expect(preview).toBeHidden()

    // Halaman verifikasi publik tanpa tombol PDF, bersih dari data mentah.
    await page.goto(`/verify/doc/${revokedPoVerifyToken}`)
    await expect(
      page.getByRole('heading', { name: 'Verifikasi Keaslian Dokumen Digital' }),
    ).toBeVisible()
    await expect(page.getByText('Telah Dibatalkan').first()).toBeVisible()
    await expect(page.getByTestId('document-download-pdf-button')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Unduh PDF|Cetak|Salin Teks/i })).toHaveCount(0)
    const pubText = await page.locator('body').innerText()
    assertCleanVisibleText(pubText, 'halaman verifikasi publik')
    expect(pubText).not.toMatch(UUID_RE)
    await assertNoHorizontalScroll(page, 'verifikasi publik desktop')
    await page.setViewportSize({ width: 390, height: 844 })
    await assertNoHorizontalScroll(page, 'verifikasi publik mobile')
    await page.setViewportSize({ width: 1280, height: 900 })

    // Kembalikan halaman produk saat modal dibuka tidak menyisakan error.
    await assertHealthy(health)
  })
})
