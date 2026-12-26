import { execFileSync } from 'node:child_process'
import { readFileSync, unlinkSync } from 'node:fs'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

/**
 * E2E verification Track IAM — tipe akun INTERNAL/EXTERNAL & relasi 1:1
 * hr.employees.user_id.
 *
 * Skenario:
 *  1. Tambah pengguna Internal + AJAX Searchable Select karyawan (debounce,
 *     keyboard, opsi dua baris + badge) dan tautan 1:1 tersimpan atomik.
 *  2. Filter Tipe Akun/Status Tautan, pindah tautan antar karyawan, dan
 *     lepas tautan (Lepas tautan karyawan) menghasilkan Belum tertaut.
 *  3. Karyawan yang sudah tertaut ke akun lain ditandai Sudah punya akun,
 *     dinonaktifkan di pemilih, dan ditolak 409 oleh API.
 *  4. Buat akun Eksternal: pemilih karyawan tersembunyi, jenis pihak eksternal
 *     tampil, role internal difilter + pesan Indonesia, role internal ditolak 400.
 *  5. INTERNAL tertaut → EXTERNAL ditolak 409, data tetap utuh; pencarian
 *     penanda tangan dokumen mengabaikan akun eksternal; endpoint karyawan IAM
 *     terlindungi autentikasi dan hanya mengembalikan payload ringkas.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const FRONTEND_BASE_URL = process.env.E2E_BASE_URL || 'http://localhost:5173'
const EMP_DEWI = '22222222-0001-4000-8000-000000000006'
const EMP_MAYA = '11111111-2026-4000-8000-000000000100'

// PNG transparan 320x120 dengan goresan tinta gelap (lolos sanitizer 2B).
const VALID_PNG_B64 =
  'iVBORw0KGgoAAAANSUhEUgAAAUAAAAB4CAYAAACDziveAAABuUlEQVR42u3dQY7CMBBFwayz5ga5/xnDCZASsEm3f5XEFtqPliUYidk2AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA4G/213Fefailr77ELY5F0ldf4hfHEumrL/HLY5H01Zf45bFE+upL68UZ9Vz66qsvbZan4vPqq6++TF2e6supr776Unp5nnotffXVl3JvaNIS6asvjZZn5cXVV199eXx5Ks6hr776uvzMo6++LkGXn7nW7mt/9f10Dpef+fRt0FbfObO7/Mypr7lj+7r8zGte88bO6/Izt77m1NflZ/6E73z01dfl5xz6+quqvi4/59FXX33Fdi599dXXdw6WSF999f3pxS1P37Pqq6++AwawPP3OrK+++g4cwvL0OLtfWNZX36Kf/f0899wO+uqrb8GDWpx7TfTVV98iff2fUn311Te6r+XRV199o/tanh59ldRX36IHtSb66qvvEn0tjr76oi8AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAF94A1USU2oaaDiaAAAAAElFTkSuQmCC'

const tempFiles = new Set<string>()
const SUPER_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const SUPER_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

interface HealthTracker {
  pageErrors: string[]
  consoleErrors: string[]
  serverErrors: Array<{ path: string; status: number }>
}

type ApiResult = { status: number; body: any }

interface TempEmployee {
  id: string
  fullName: string
  employeeNumber: string
}

const ts = Date.now()
const prefix = `iam.e2e.${ts}`
const empNumberPrefix = `IAM-E2E-${ts}`
const emp1: TempEmployee = {
  id: '',
  fullName: `Karyawan Uji IAM ${ts} Satu`,
  employeeNumber: `${empNumberPrefix}-1`,
}
const emp2: TempEmployee = {
  id: '',
  fullName: `Karyawan Uji IAM ${ts} Dua`,
  employeeNumber: `${empNumberPrefix}-2`,
}
const emp3: TempEmployee = {
  id: '',
  fullName: `Karyawan Autofill IAM ${ts}`,
  employeeNumber: `${empNumberPrefix}-3`,
}
const emp3Email = `${prefix}.autofill@uji.local`

let superToken = ''
let superUserId = ''
let internalUserId = ''
let externalUserId = ''
let externalUsername = ''
let tempRoleId = 0
let expiryUserId = ''
let expiryUsername = ''
let expiryToken = ''
let extAuditorUsername = ''
let extOtherUsername = ''
let extActionId = ''
let extActionReason = ''
let extSnapshotId = ''
let extVerifyToken = ''
let extSignedSigId = ''

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAqc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function cleanupAll() {
  try {
    if (extActionId) {
      const keyRows = psql(
        `SELECT DISTINCT signature_image_key
           FROM documents.document_signatures
          WHERE signature_image_key IS NOT NULL AND BTRIM(signature_image_key) <> ''
            AND snapshot_id IN (
              SELECT id FROM documents.document_snapshots WHERE source_document_ref = '${extActionId}'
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
            // Abaikan kegagalan hapus berkas privat.
          }
        })
    }
    const docCleanup = extActionId
      ? `DELETE FROM documents.document_signatures
           WHERE snapshot_id IN (SELECT id FROM documents.document_snapshots WHERE source_document_ref = '${extActionId}');
         DELETE FROM documents.document_access_logs
           WHERE snapshot_id IN (SELECT id FROM documents.document_snapshots WHERE source_document_ref = '${extActionId}')
              OR (document_type_code = 'DISCIPLINARY_LETTER' AND source_document_ref = '${extActionId}');
         DELETE FROM documents.document_snapshots WHERE source_document_ref = '${extActionId}';
         DELETE FROM hr.disciplinary_actions WHERE id = '${extActionId}';
         DELETE FROM logs.hr_audit_logs WHERE entity_type = 'DISCIPLINARY_ACTION' AND entity_id = '${extActionId}';`
      : ''
    psql(
      `BEGIN;
       ${docCleanup}
       DELETE FROM hr.employee_terminations
         WHERE employee_id IN (SELECT id FROM hr.employees WHERE employee_number LIKE '${empNumberPrefix}%');
       DELETE FROM iam.user_sessions
         WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE '${prefix}%');
       DELETE FROM iam.user_roles
         WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE '${prefix}%');
       DELETE FROM iam.user_roles
         WHERE role_id IN (SELECT id FROM iam.roles WHERE code LIKE 'IAM_E2E_%');
       UPDATE hr.employees SET user_id = NULL WHERE employee_number LIKE '${empNumberPrefix}%';
       DELETE FROM hr.employees WHERE employee_number LIKE '${empNumberPrefix}%';
       DELETE FROM iam.users WHERE username LIKE '${prefix}%';
       DELETE FROM iam.roles WHERE code LIKE 'IAM_E2E_%' AND is_system = FALSE;
       COMMIT;`,
    )
  } catch {
    // Database may not be reachable from the test host.
  }
  tempFiles.forEach((file) => {
    try {
      unlinkSync(file)
    } catch {
      // Berkas sementara mungkin sudah dihapus.
    }
  })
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
      health.serverErrors.push({ path: new URL(response.url()).pathname, status: response.status })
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
  expect(normalized, `${label}: mengandung dump objek JSON`).not.toContain('{"')
}

function tokenFromVerificationUrl(url: string | undefined): string {
  if (!url) return ''
  return url.split('/').filter(Boolean).pop() || ''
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

async function closeDisciplinaryPreview(page: Page) {
  await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
  await expect(page.getByTestId('document-preview-modal')).toBeHidden()
}

async function expectImageRendered(page: Page, slotKey: string) {
  const img = page.getByTestId(`signature-image-${slotKey}`).first()
  await expect(img).toBeVisible()
  await expect
    .poll(
      async () => img.evaluate((el) => (el as HTMLImageElement).complete && (el as HTMLImageElement).naturalWidth > 0),
      { timeout: 10_000 },
    )
    .toBe(true)
}

async function openUsersPage(page: Page) {
  await page.goto('/iam/users')
  await expect(page.getByRole('heading', { name: 'Manajemen Pengguna' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Tambah Pengguna' })).toBeVisible()
}

async function openCreateModal(page: Page) {
  await page.getByRole('button', { name: 'Tambah Pengguna' }).click()
  await expect(page.getByRole('heading', { name: 'Tambah Pengguna Baru' })).toBeVisible()
}

async function fillUserIdentity(
  page: Page,
  data: { fullName: string; username: string; email: string; password?: string },
) {
  await page.locator('#user-full-name').fill(data.fullName)
  const usernameInput = page.locator('#user-username')
  if (await usernameInput.isEnabled()) {
    await usernameInput.fill(data.username)
  }
  await page.locator('#user-email').fill(data.email)
  if (data.password) {
    await page.locator('#user-password').fill(data.password)
  }
}

async function searchAndSelectEmployee(page: Page, employee: TempEmployee, viaKeyboard = false) {
  const combobox = page.getByRole('combobox', { name: 'Tautkan Karyawan' })
  await combobox.click()
  await combobox.fill(employee.employeeNumber)
  const option = page.getByRole('option', { name: new RegExp(employee.fullName) })
  await expect(option).toBeVisible({ timeout: 15_000 })
  await expect(option).toContainText(employee.employeeNumber)
  if (viaKeyboard) {
    await combobox.press('ArrowDown')
    await combobox.press('Enter')
  } else {
    await option.click()
  }
  await expect(page.getByTestId('clear-employee-link')).toBeVisible()
}

test.describe.serial('Track IAM — Tipe Akun & Tautan Karyawan', () => {
  test.beforeAll(async ({ request }) => {
    superToken = await loginApi(request, SUPER_IDENTIFIER, SUPER_PASSWORD)
    superUserId = psql(`SELECT id FROM iam.users WHERE LOWER(username)=LOWER('${SUPER_IDENTIFIER}') LIMIT 1`)
    expect(superUserId).toMatch(UUID_RE)

    emp1.id = psql(
      `INSERT INTO hr.employees (employee_number, company_id, home_outlet_id, full_name, is_active, employment_status)
       SELECT '${emp1.employeeNumber}', o.company_id, o.id, '${emp1.fullName}', TRUE, 'ACTIVE'
       FROM master.outlets o ORDER BY o.id LIMIT 1 RETURNING id`,
    )
    emp2.id = psql(
      `INSERT INTO hr.employees (employee_number, company_id, home_outlet_id, full_name, is_active, employment_status)
       SELECT '${emp2.employeeNumber}', o.company_id, o.id, '${emp2.fullName}', TRUE, 'ACTIVE'
       FROM master.outlets o ORDER BY o.id LIMIT 1 RETURNING id`,
    )
    emp3.id = psql(
      `INSERT INTO hr.employees (employee_number, company_id, home_outlet_id, full_name, email, is_active, employment_status)
       SELECT '${emp3.employeeNumber}', o.company_id, o.id, '${emp3.fullName}', '${emp3Email}', TRUE, 'ACTIVE'
       FROM master.outlets o ORDER BY o.id LIMIT 1 RETURNING id`,
    )
    expect(emp1.id).toMatch(UUID_RE)
    expect(emp2.id).toMatch(UUID_RE)
    expect(emp3.id).toMatch(UUID_RE)
  })

  test.afterAll(() => {
    cleanupAll()
  })

  test('Skenario 1 — Internal + pemilih karyawan AJAX + tautan 1:1 atomik', async ({ page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await assertNoHorizontalScroll(page, 'Daftar Pengguna')
    await openCreateModal(page)

    await expect(page.locator('#user-type-field')).toHaveValue('INTERNAL')
    await expect(page.getByRole('combobox', { name: 'Tautkan Karyawan' })).toBeVisible()

    // Buka pencarian: daftar awal dibatasi 15 opsi dan opsi dua baris + badge.
    const combobox = page.getByRole('combobox', { name: 'Tautkan Karyawan' })
    const searchResponse = page.waitForResponse(
      (res) => res.url().includes('/api/v1/iam/employees/search') && res.status() === 200,
    )
    await combobox.click()
    await searchResponse
    const optionCount = await page.getByRole('listbox', { name: 'Tautkan Karyawan' }).getByRole('option').count()
    expect(optionCount).toBeGreaterThan(0)
    expect(optionCount).toBeLessThanOrEqual(15)

    await searchAndSelectEmployee(page, emp1, true)
    await expect(combobox).toContainText(emp1.fullName)

    const fullName = `Pengguna Internal ${ts}`
    const username = `${prefix}.internal`
    await fillUserIdentity(page, {
      fullName,
      username,
      email: `${username}@uji.local`,
      password: 'Glory@2026',
    })
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Akun pengguna baru berhasil dibuat.')).toBeVisible()

    const row = page.locator('tbody tr', { hasText: fullName })
    await expect(row).toContainText('Internal')
    await expect(row).toContainText(emp1.fullName)
    await expect(row).toContainText(emp1.employeeNumber)
    await expect(row).not.toContainText('Belum tertaut')

    internalUserId = psql(`SELECT id FROM iam.users WHERE username='${username}'`)
    const linkedUserId = psql(`SELECT user_id FROM hr.employees WHERE id='${emp1.id}'::uuid`)
    const legacyEmployeeId = psql(`SELECT COALESCE(employee_id::text, '') FROM iam.users WHERE id='${internalUserId}'::uuid`)
    expect(linkedUserId).toBe(internalUserId)
    expect(legacyEmployeeId).toBe('')
    expect(psql(`SELECT user_type FROM iam.users WHERE id='${internalUserId}'::uuid`)).toBe('INTERNAL')

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 1')
    await assertNoHorizontalScroll(page, 'Skenario 1')
    await assertHealthy(health)
  })

  test('Skenario 2 — Filter tipe/tautan, pindah tautan, dan lepas tautan', async ({ page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    const fullName = `Pengguna Internal ${ts}`

    await page.locator('#user-search').fill(emp1.employeeNumber)
    await expect(page.locator('tbody tr', { hasText: fullName })).toBeVisible()
    await page.locator('#user-type-filter').selectOption('INTERNAL')
    await page.locator('#user-link-filter').selectOption('LINKED')
    await expect(page.locator('tbody tr', { hasText: fullName })).toBeVisible()

    await page.locator('#user-type-filter').selectOption('EXTERNAL')
    await expect(page.locator('tbody')).not.toContainText(fullName)
    await page.locator('#user-type-filter').selectOption('INTERNAL')
    await page.locator('#user-link-filter').selectOption('UNLINKED')
    await expect(page.locator('tbody')).not.toContainText(fullName)
    await page.getByRole('button', { name: 'Atur Ulang' }).click()

    await page.locator('#user-search').fill(fullName)
    const row = page.locator('tbody tr', { hasText: fullName })
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: 'Sunting' }).click()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeVisible()
    await searchAndSelectEmployee(page, emp2)
    const [firstSave] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes(`/api/v1/iam/users/${internalUserId}`) && res.request().method() === 'PUT',
      ),
      page.getByRole('button', { name: 'Simpan Pengguna' }).click(),
    ])
    expect(firstSave.status()).toBe(200)
    await expect(page.getByText('Data pengguna dan penugasan peran berhasil diperbarui.')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeHidden()

    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp1.id}'::uuid`)).toBe('')
    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp2.id}'::uuid`)).toBe(internalUserId)
    await expect(page.locator('tbody tr', { hasText: fullName })).toContainText(emp2.fullName)

    await page.locator('tbody tr', { hasText: fullName }).getByRole('button', { name: 'Sunting' }).click()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Lepas tautan karyawan' })).toBeVisible()
    await page.getByRole('button', { name: 'Lepas tautan karyawan' }).click()
    const [secondSave] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes(`/api/v1/iam/users/${internalUserId}`) && res.request().method() === 'PUT',
      ),
      page.getByRole('button', { name: 'Simpan Pengguna' }).click(),
    ])
    expect(secondSave.status()).toBe(200)
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeHidden()
    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp2.id}'::uuid`)).toBe('')
    await expect(page.locator('tbody tr', { hasText: fullName })).toContainText('Belum tertaut')

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 2')
    await assertNoHorizontalScroll(page, 'Skenario 2')
    await assertHealthy(health)
  })

  test('Skenario 3 — Karyawan sudah tertaut ke akun lain dinonaktifkan & ditolak 409', async ({ request, page }) => {
    const ownerName = `Pemilik Karyawan ${ts}`
    const ownerUsername = `${prefix}.owner`
    const created = await apiRequest(request, 'POST', '/iam/users', superToken, {
      employee_id: emp2.id,
      user_type: 'INTERNAL',
      username: ownerUsername,
      email: `${ownerUsername}@uji.local`,
      password: 'Glory@2026',
      full_name: ownerName,
      is_active: true,
      must_change_password: false,
      roles: [],
    })
    expect(created.status).toBe(201)
    expect(created.body?.data?.linked_employee?.id).toBe(emp2.id)

    const duplicate = await apiRequest(request, 'POST', '/iam/users', superToken, {
      employee_id: emp2.id,
      user_type: 'INTERNAL',
      username: `${prefix}.duplicate`,
      email: `${prefix}.duplicate@uji.local`,
      password: 'Glory@2026',
      full_name: `Duplikat Tautan ${ts}`,
      is_active: true,
      roles: [],
    })
    expect(duplicate.status).toBe(409)
    expect(String(duplicate.body?.message || '')).toContain('sudah tertaut')

    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await openCreateModal(page)
    const combobox = page.getByRole('combobox', { name: 'Tautkan Karyawan' })
    await combobox.click()
    const searchResponse = page.waitForResponse((res) => {
      if (res.status() !== 200) return false
      const url = new URL(res.url())
      return url.pathname.endsWith('/iam/employees/search') && url.searchParams.get('q') === emp2.fullName
    })
    await combobox.fill(emp2.fullName)
    await searchResponse
    const option = page.getByRole('option', { name: new RegExp(emp2.fullName) })
    await expect(option).toBeVisible({ timeout: 15_000 })
    await expect(option).toContainText('Sudah punya akun')
    await expect(option).toBeDisabled()
    await expect(option).toHaveAttribute('aria-disabled', 'true')
    await page.getByRole('button', { name: 'Batal' }).click()

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 3')
    await assertNoHorizontalScroll(page, 'Skenario 3')
    await assertHealthy(health)
  })

  test('Skenario 4 — Akun Eksternal menyembunyikan karyawan & memfilter role internal', async ({ request, page }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await openCreateModal(page)

    await page.locator('#user-type-field').selectOption('EXTERNAL')
    await expect(page.getByRole('combobox', { name: 'Tautkan Karyawan' })).toHaveCount(0)
    await expect(page.locator('#external-party-type')).toBeVisible()
    await expect(page.locator('#external-party-ref')).toBeVisible()
    await expect(page.locator('#external-party-type option')).toHaveText([
      'Tidak ditentukan',
      'Vendor',
      'Kurir',
      'Auditor',
      'Pasien',
      'Lainnya',
    ])
    await expect(
      page.getByText('Akun Eksternal tidak dapat ditautkan ke karyawan dan tidak boleh diberi role internal'),
    ).toBeVisible()
    const addRoleBtn = page.getByRole('button', { name: 'Tambah Baris' })
    await expect(addRoleBtn).toBeEnabled()
    await expect(page.getByLabel(/Peran baris/)).toHaveCount(0)
    await addRoleBtn.click()
    const externalRoleSelect = page.getByLabel('Peran baris 1', { exact: true })
    await expect(externalRoleSelect.locator('option')).toHaveText(['Auditor Eksternal'])
    await page.getByRole('button', { name: 'Hapus baris peran 1' }).click()
    await expect(page.getByLabel(/Peran baris/)).toHaveCount(0)

    await page.locator('#external-party-type').selectOption('VENDOR')
    await page.locator('#external-party-ref').fill(`VND-E2E-${ts}`)
    const fullName = `Mitra Eksternal ${ts}`
    externalUsername = `${prefix}.external`
    await fillUserIdentity(page, {
      fullName,
      username: externalUsername,
      email: `${externalUsername}@uji.local`,
      password: 'Glory@2026',
    })
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Akun pengguna baru berhasil dibuat.')).toBeVisible()

    const row = page.locator('tbody tr', { hasText: fullName })
    await expect(row).toContainText('Eksternal')
    await expect(row).toContainText('Vendor')
    await expect(row).toContainText(`VND-E2E-${ts}`)

    externalUserId = psql(`SELECT id FROM iam.users WHERE username='${externalUsername}'`)
    expect(psql(`SELECT user_type FROM iam.users WHERE id='${externalUserId}'::uuid`)).toBe('EXTERNAL')
    expect(psql(`SELECT external_party_type FROM iam.users WHERE id='${externalUserId}'::uuid`)).toBe('VENDOR')
    expect(psql(`SELECT COUNT(*) FROM iam.user_roles WHERE user_id='${externalUserId}'::uuid`)).toBe('0')

    const hrRoleId = Number(psql(`SELECT id FROM iam.roles WHERE code='HR_MGR' LIMIT 1`))
    const forbidden = await apiRequest(request, 'POST', '/iam/users', superToken, {
      user_type: 'EXTERNAL',
      external_party_type: 'AUDITOR',
      username: `${prefix}.extrole`,
      email: `${prefix}.extrole@uji.local`,
      password: 'Glory@2026',
      full_name: `Eksternal Role Internal ${ts}`,
      is_active: true,
      roles: [{ role_id: hrRoleId, outlet_id: null }],
    })
    expect(forbidden.status).toBe(400)
    expect(String(forbidden.body?.message || '')).toContain('role internal')

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 4')
    await assertNoHorizontalScroll(page, 'Skenario 4')
    await assertHealthy(health)
  })

  test('Skenario 5 — INTERNAL tertaut → EXTERNAL ditolak 409 & isolasi dokumen menyeluruh', async ({ request, page }) => {
    const linkedName = `Internal Tertaut ${ts}`
    const linkedUsername = `${prefix}.linked`
    const created = await apiRequest(request, 'POST', '/iam/users', superToken, {
      employee_id: emp1.id,
      user_type: 'INTERNAL',
      username: linkedUsername,
      email: `${linkedUsername}@uji.local`,
      password: 'Glory@2026',
      full_name: linkedName,
      is_active: true,
      must_change_password: false,
      roles: [],
    })
    expect(created.status).toBe(201)
    const linkedUserId: string = created.body?.data?.profile?.id
    expect(linkedUserId).toMatch(UUID_RE)

    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await page.locator('#user-search').fill(linkedName)
    const row = page.locator('tbody tr', { hasText: linkedName })
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: 'Sunting' }).click()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeVisible()
    await page.locator('#user-type-field').selectOption('EXTERNAL')
    await expect(page.getByText(/Lepas tautan karyawan terlebih dahulu sebelum mengubah tipe akun menjadi Eksternal/)).toBeVisible()

    const [rejectResponse] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes(`/api/v1/iam/users/${linkedUserId}`) && res.request().method() === 'PUT',
      ),
      page.getByRole('button', { name: 'Simpan Pengguna' }).click(),
    ])
    expect(rejectResponse.status()).toBe(409)
    await expect(page.getByText(/Akun masih tertaut ke karyawan/)).toBeVisible()
    expect(psql(`SELECT user_type FROM iam.users WHERE id='${linkedUserId}'::uuid`)).toBe('INTERNAL')
    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp1.id}'::uuid`)).toBe(linkedUserId)
    // 409 yang diuji sengaja memicu pesan resource error bawaan browser.
    health.consoleErrors = health.consoleErrors.filter((msg) => !msg.includes('409'))
    await page.getByRole('button', { name: 'Batal' }).click()

    // Endpoint pencarian karyawan IAM wajib terautentikasi dan berpayload ringkas.
    const unauthEmployee = await apiRequest(
      request,
      'GET',
      `/iam/employees/search?q=${encodeURIComponent(emp1.employeeNumber)}&limit=15`,
    )
    expect(unauthEmployee.status).toBe(401)
    const authEmployee = await apiRequest(
      request,
      'GET',
      `/iam/employees/search?q=${encodeURIComponent(emp1.employeeNumber)}&unlinked_only=false&include_user_id=${superUserId}&limit=15`,
      superToken,
    )
    expect(authEmployee.status).toBe(200)
    const candidate = (authEmployee.body?.data || []).find((item: any) => item.employee_id === emp1.id)
    expect(candidate).toBeTruthy()
    expect(candidate.linked_user_id).toBe(linkedUserId)
    expect(candidate).not.toHaveProperty('nik')
    expect(candidate).not.toHaveProperty('npwp')
    expect(candidate).not.toHaveProperty('phone_number')

    // Pencarian penanda tangan dokumen tidak boleh memuat akun eksternal.
    const externalName = `Mitra Eksternal ${ts}`
    for (const query of [externalUsername, `${externalUsername}@uji.local`, externalName]) {
      const signerRes = await apiRequest(
        request,
        'GET',
        `/documents/signers/search?q=${encodeURIComponent(query)}&limit=20`,
        superToken,
      )
      expect(signerRes.status).toBe(200)
      const rows = signerRes.body?.data || []
      expect(rows.some((item: any) => item.user_id === externalUserId)).toBe(false)
    }

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 5')
    await assertNoHorizontalScroll(page, 'Skenario 5')
    await assertHealthy(health)
  })
  test('Skenario 6 — Auto-fill karyawan, dirty tracking, dan username terkunci saat sunting', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await openCreateModal(page)

    await searchAndSelectEmployee(page, emp3)
    const expectedUsername = `${prefix}.autofill`
    await expect(page.locator('#user-full-name')).toHaveValue(emp3.fullName)
    await expect(page.locator('#user-email')).toHaveValue(emp3Email)
    await expect(page.locator('#user-username')).toHaveValue(expectedUsername)

    // Dirty tracking: nama yang diubah manual tidak ditimpa saat memilih ulang karyawan.
    await page.locator('#user-full-name').fill('Nama Manual Dirty')
    await page.getByTestId('clear-employee-link').click()
    await searchAndSelectEmployee(page, emp3)
    await expect(page.locator('#user-full-name')).toHaveValue('Nama Manual Dirty')
    await expect(page.locator('#user-email')).toHaveValue(emp3Email)

    await page.locator('#user-full-name').fill(emp3.fullName)
    await page.locator('#user-password').fill('Glory@2026')
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Akun pengguna baru berhasil dibuat.')).toBeVisible()

    const linkUserId = psql(`SELECT id FROM iam.users WHERE username='${expectedUsername}'`)
    expect(linkUserId).toMatch(UUID_RE)
    expect(psql(`SELECT COALESCE(user_id::text,'') FROM hr.employees WHERE id='${emp3.id}'::uuid`)).toBe(linkUserId)
    expect(psql(`SELECT email FROM iam.users WHERE id='${linkUserId}'::uuid`)).toBe(emp3Email)

    // Mode sunting: username terkunci dan tombol salin mengembalikan nama/email karyawan.
    await page.locator('#user-search').fill(emp3.employeeNumber)
    const row = page.locator('tbody tr', { hasText: emp3.fullName })
    await expect(row).toBeVisible()
    await row.getByRole('button', { name: 'Sunting' }).click()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeVisible()
    await expect(page.locator('#user-username')).toBeDisabled()
    await expect(page.locator('#user-username')).toHaveValue(expectedUsername)
    const copyButton = page.getByTestId('copy-employee-to-form')
    await expect(copyButton).toBeVisible()
    await page.locator('#user-full-name').fill('Sementara Diubah')
    await page.locator('#user-email').fill('sementara@uji.local')
    await copyButton.click()
    await expect(page.locator('#user-full-name')).toHaveValue(emp3.fullName)
    await expect(page.locator('#user-email')).toHaveValue(emp3Email)
    await page.getByRole('button', { name: 'Batal' }).click()

    // API PUT tidak mengubah username meskipun payload menyertakan username baru.
    const put = await apiRequest(request, 'PUT', `/iam/users/${linkUserId}`, superToken, {
      username: `${prefix}.changed`,
      email: emp3Email,
      full_name: emp3.fullName,
      user_type: 'INTERNAL',
      employee_id: emp3.id,
      is_active: true,
      must_change_password: false,
      roles: [],
    })
    expect(put.status, `PUT pengguna: ${JSON.stringify(put.body)}`).toBe(200)
    expect(psql(`SELECT username FROM iam.users WHERE id='${linkUserId}'::uuid`)).toBe(expectedUsername)
    expect(psql(`SELECT COALESCE(user_id::text,'') FROM hr.employees WHERE id='${emp3.id}'::uuid`)).toBe(linkUserId)

    assertCleanVisibleText(await page.locator('body').innerText(), 'Skenario 6')
    await assertNoHorizontalScroll(page, 'Skenario 6')
    await assertHealthy(health)
  })

  test('Skenario 7 — Roles UI: badge scope, filter, lock SUPER_ADMIN, banner read-only, konflik 409', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await page.goto('/iam/roles')
    await expect(page.getByRole('heading', { name: /Roles & Permission Matrix/ })).toBeVisible()

    const externalRow = page.locator('tbody tr', { hasText: 'Auditor Eksternal' })
    await expect(externalRow).toBeVisible()
    await expect(externalRow.getByText('Eksternal').first()).toBeVisible()
    await expect(externalRow).toContainText('EXTERNAL_AUDITOR')
    await assertNoHorizontalScroll(page, 'Daftar role')

    await page.locator('#role-scope-filter').selectOption('EXTERNAL')
    await expect(page.locator('tbody tr', { hasText: 'Auditor Eksternal' })).toBeVisible()
    await expect(page.locator('tbody')).not.toContainText('HR Manager')
    await page.locator('#role-scope-filter').selectOption('INTERNAL')
    await expect(page.locator('tbody tr', { hasText: 'Super Administrator' })).toBeVisible()
    await expect(page.locator('tbody tr', { hasText: 'Auditor Eksternal' })).toHaveCount(0)
    await page.locator('#role-scope-filter').selectOption('')

    const superAdminRoleId = Number(psql(`SELECT id FROM iam.roles WHERE code='SUPER_ADMIN' LIMIT 1`))
    await page.goto(`/iam/roles/${superAdminRoleId}/edit`)
    await expect(page.getByRole('heading', { name: 'Edit Role: Super Administrator' })).toBeVisible()
    await expect(page.getByTestId('role-scope-INTERNAL')).toBeDisabled()
    await expect(page.getByTestId('role-scope-EXTERNAL')).toBeDisabled()
    await expect(
      page.getByText('Cakupan role bawaan sistem internal dan SUPER_ADMIN dikunci', { exact: false }),
    ).toBeVisible()
    await expect(page.getByTestId('external-readonly-banner')).toHaveCount(0)

    const externalRoleId = Number(psql(`SELECT id FROM iam.roles WHERE code='EXTERNAL_AUDITOR' LIMIT 1`))
    await page.goto(`/iam/roles/${externalRoleId}/edit`)
    await expect(page.getByTestId('external-readonly-banner')).toBeVisible()
    await expect(page.getByTestId('role-scope-EXTERNAL')).toBeEnabled()
    await expect(page.getByText('Mode hanya-baca: hanya izin read yang ditampilkan', { exact: false })).toBeVisible()
    await expect(page.getByText('Lihat Daftar Pengguna').first()).toBeVisible()
    const externalRoleText = await page.locator('body').innerText()
    expect(externalRoleText).not.toContain('Buat Akun Pengguna')
    expect(externalRoleText).not.toContain('iam:user:create')
    expect(externalRoleText).not.toMatch(UUID_RE)
    await assertNoHorizontalScroll(page, 'Form role eksternal')

    // Role internal kustom dengan assignee internal: ubah scope ke EXTERNAL ditolak 409.
    const readPermId = Number(psql(`SELECT id FROM iam.permissions WHERE code='iam:user:read' LIMIT 1`))
    const tempRoleCode = `IAM_E2E_${ts}_INT`
    const createdRole = await apiRequest(request, 'POST', '/iam/roles', superToken, {
      code: tempRoleCode,
      name: `Role Konflik ${ts}`,
      data_scope: 'OUTLET',
      role_scope: 'INTERNAL',
      max_active_sessions: null,
      description: 'Role uji konflik perubahan scope',
      is_active: true,
      permission_ids: [readPermId],
    })
    expect([200, 201], `buat role sementara: ${JSON.stringify(createdRole.body)}`).toContain(createdRole.status)
    tempRoleId = Number(createdRole.body?.data?.id)
    expect(tempRoleId).toBeGreaterThan(0)

    const conflictUsername = `${prefix}.roleconflict`
    const createdUser = await apiRequest(request, 'POST', '/iam/users', superToken, {
      user_type: 'INTERNAL',
      username: conflictUsername,
      email: `${conflictUsername}@uji.local`,
      password: 'Glory@2026',
      full_name: `Pengguna Konflik Role ${ts}`,
      is_active: true,
      must_change_password: false,
      roles: [{ role_id: tempRoleId, outlet_id: null }],
    })
    expect(createdUser.status, `buat user konflik: ${JSON.stringify(createdUser.body)}`).toBe(201)

    await page.goto(`/iam/roles/${tempRoleId}/edit`)
    await expect(page.getByTestId('role-scope-EXTERNAL')).toBeEnabled()
    await page.getByTestId('role-scope-EXTERNAL').click()
    await expect(page.getByTestId('external-readonly-banner')).toBeVisible()
    const [conflictResponse] = await Promise.all([
      page.waitForResponse(
        (res) => res.url().includes(`/api/v1/iam/roles/${tempRoleId}`) && res.request().method() === 'PUT',
      ),
      page.getByRole('button', { name: 'Simpan Role & Permissions' }).click(),
    ])
    expect(conflictResponse.status()).toBe(409)
    await expect(
      page.getByText(/Cakupan role tidak dapat diubah karena masih ditugaskan kepada pengguna yang tipe akunnya tidak sesuai/),
    ).toBeVisible()
    health.consoleErrors = health.consoleErrors.filter((msg) => !msg.includes('409'))
    await assertNoHorizontalScroll(page, 'Konflik scope role')
    await assertHealthy(health)
  })

  test('Skenario 8 — Tugaskan role eksternal, badge masa berlaku, dan redirect ACCOUNT_EXPIRED', async ({
    page,
    request,
    browser,
  }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    await openCreateModal(page)

    await page.locator('#user-type-field').selectOption('EXTERNAL')
    await page.locator('#external-party-type').selectOption('VENDOR')
    await page.locator('#external-party-ref').fill(`VND-EXP-${ts}`)
    const fullName = `Eksternal Expiry ${ts}`
    expiryUsername = `${prefix}.expiry`
    await fillUserIdentity(page, {
      fullName,
      username: expiryUsername,
      email: `${expiryUsername}@uji.local`,
      password: 'Glory@2026',
    })
    await page.locator('#user-access-expires-at').fill('2030-01-01T10:00')
    await page.getByRole('button', { name: 'Tambah Baris' }).click()
    const externalRoleId = Number(psql(`SELECT id FROM iam.roles WHERE code='EXTERNAL_AUDITOR' LIMIT 1`))
    await page.getByLabel('Peran baris 1', { exact: true }).selectOption(String(externalRoleId))
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Akun pengguna baru berhasil dibuat.')).toBeVisible()

    expiryUserId = psql(`SELECT id FROM iam.users WHERE username='${expiryUsername}'`)
    expect(expiryUserId).toMatch(UUID_RE)
    expect(
      psql(
        `SELECT r.role_scope FROM iam.roles r JOIN iam.user_roles ur ON ur.role_id=r.id WHERE ur.user_id='${expiryUserId}'::uuid`,
      ),
    ).toBe('EXTERNAL')
    const row = page.locator('tbody tr', { hasText: fullName })
    await expect(row).toContainText('Auditor Eksternal')
    const expiryBadge = page.getByTestId(`user-expiry-badge-${expiryUserId}`)
    await expect(expiryBadge).toContainText('Berlaku s/d')

    expiryToken = await loginApi(request, expiryUsername, 'Glory@2026')
    const updated = await apiRequest(request, 'PUT', `/iam/users/${expiryUserId}`, superToken, {
      user_type: 'EXTERNAL',
      external_party_type: 'VENDOR',
      external_party_ref: `VND-EXP-${ts}`,
      email: `${expiryUsername}@uji.local`,
      full_name: fullName,
      is_active: true,
      must_change_password: false,
      access_expires_at: '2020-01-01T00:00:00Z',
      roles: [{ role_id: externalRoleId, outlet_id: null }],
      employee_id: null,
    })
    expect(updated.status, `ubah masa berlaku ke lampau: ${JSON.stringify(updated.body)}`).toBe(200)
    expect(
      Number(
        psql(
          `SELECT COUNT(*) FROM iam.user_sessions WHERE user_id='${expiryUserId}'::uuid AND revoked_at IS NULL`,
        ),
      ),
    ).toBe(0)

    await page.goto('/iam/users')
    await page.locator('#user-search').fill(expiryUsername)
    await expect(page.getByTestId(`user-expiry-badge-${expiryUserId}`)).toContainText('Kedaluwarsa')

    const loginRes = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: expiryUsername, password: 'Glory@2026', force_takeover: true },
    })
    expect(loginRes.status()).toBe(401)
    const loginBody = await loginRes.json()
    expect(loginBody?.data?.error_code).toBe('ACCOUNT_EXPIRED')
    expect(String(loginBody?.message || '')).toContain(
      'Masa berlaku akun ini telah berakhir. Silakan hubungi administrator.',
    )

    const expiredContext = await browser.newContext({
      baseURL: FRONTEND_BASE_URL,
      viewport: { width: 1280, height: 900 },
    })
    const expiredPage = await expiredContext.newPage()
    const expiredHealth = trackHealth(expiredPage)
    try {
      await expiredPage.goto('/login')
      await expiredPage.evaluate(
        ([key, value]) => window.localStorage.setItem(key, value),
        [ACCESS_TOKEN_KEY, expiryToken] as [string, string],
      )
      await expiredPage.goto('/documents/pending-signatures')
      await expect(expiredPage).toHaveURL(/\/login\?reason=account_expired/)
      const banner = expiredPage.getByTestId('account-expired-banner')
      await expect(banner).toBeVisible()
      await expect(banner).toContainText(
        'Masa berlaku akun ini telah berakhir. Silakan hubungi administrator.',
      )
      assertCleanVisibleText(await expiredPage.locator('body').innerText(), 'Login kedaluwarsa')
      await assertNoHorizontalScroll(expiredPage, 'Login kedaluwarsa')
      expiredHealth.consoleErrors = expiredHealth.consoleErrors.filter((msg) => !msg.includes('401'))
      await assertHealthy(expiredHealth)
    } finally {
      await expiredContext.close()
    }
    await assertHealthy(health)
  })

  test('Skenario 9 — Referensi eksternal 0 role: inbox, login landing/sidebar, TTD DRAW & PDF', async ({
    page,
    request,
    browser,
  }) => {
    const health = trackHealth(page)
    extActionReason = `E2E-IAM-EXT-${Date.now().toString(36)}`
    const createdAction = await apiRequest(
      request,
      'POST',
      `/hr/employees/${EMP_DEWI}/disciplinary-actions`,
      superToken,
      { action_type: 'SP1', reason: extActionReason, action_date: '2026-12-26' },
    )
    expect(createdAction.status, `buat tindakan disipliner: ${JSON.stringify(createdAction.body)}`).toBe(201)
    extActionId = createdAction.body?.data?.id
    expect(extActionId).toBeTruthy()

    const snapshotRes = await apiRequest(
      request,
      'POST',
      `/documents/DISCIPLINARY_LETTER/${extActionId}/snapshot`,
      superToken,
    )
    expect(snapshotRes.status, `snapshot disipliner: ${JSON.stringify(snapshotRes.body)}`).toBe(200)
    extSnapshotId = snapshotRes.body?.data?.snapshot_meta?.id
    extVerifyToken = tokenFromVerificationUrl(
      snapshotRes.body?.data?.snapshot_meta?.verification_url || snapshotRes.body?.data?.verification_url,
    )
    expect(extSnapshotId).toBeTruthy()
    expect(extVerifyToken).toBeTruthy()

    // Operator menetapkan akun eksternal 0 role lewat picker eksternal WITNESS.
    await injectToken(page, superToken)
    await openDisciplinaryPreview(page, extActionReason)
    await page.getByTestId('assign-signatory-saksi').click()
    await expect(page.getByTestId('assign-panel-saksi')).toBeVisible()
    const signerInput = page.getByTestId('signer-select-saksi').getByRole('combobox')
    await signerInput.click()
    const searchResponse = page.waitForResponse((res) => {
      if (res.status() !== 200) return false
      const url = new URL(res.url())
      return (
        url.pathname.endsWith('/documents/signers/search') &&
        (url.searchParams.get('q') || '') === externalUsername
      )
    })
    await signerInput.fill(externalUsername)
    await searchResponse
    const externalOption = page.getByRole('option', { name: new RegExp(`Mitra Eksternal ${ts}`) })
    await expect(externalOption).toBeVisible()
    await expect(externalOption).toContainText('Eksternal · Vendor')
    await externalOption.click()
    const [assignResponse] = await Promise.all([
      page.waitForResponse(
        (res) =>
          res.url().includes(`/snapshots/${extSnapshotId}/signatories/saksi`) &&
          res.request().method() === 'PUT',
      ),
      page.getByTestId('save-assign-signatory-saksi').click(),
    ])
    expect(assignResponse.status()).toBe(200)
    expect(
      psql(
        `SELECT COALESCE(assigned_user_id::text,'') FROM documents.document_signatures WHERE snapshot_id='${extSnapshotId}' AND slot_key='saksi'`,
      ),
    ).toBe(externalUserId)
    await closeDisciplinaryPreview(page)

    const externalContext = await browser.newContext({
      baseURL: FRONTEND_BASE_URL,
      viewport: { width: 1280, height: 900 },
    })
    const externalPage = await externalContext.newPage()
    const externalHealth = trackHealth(externalPage)
    try {
      await externalPage.goto('/login')
      await externalPage.locator('#identifier').fill(externalUsername)
      await externalPage.locator('#password').fill('Glory@2026')
      await externalPage.getByRole('button', { name: 'Masuk ke Sistem' }).click()
      await expect(externalPage).toHaveURL(/\/documents\/pending-signatures/)
      await expect(externalPage.getByRole('heading', { name: 'Tanda Tangan Saya', level: 1 })).toBeVisible()
      await expect(externalPage.locator('a[href="/documents/pending-signatures"]').first()).toBeVisible()
      await expect(externalPage.locator('a[href="/iam/users"]')).toHaveCount(0)
      await expect(externalPage.locator('a[href="/iam/roles"]')).toHaveCount(0)
      await expect(externalPage.locator('a[href="/hr/employees"]')).toHaveCount(0)

      const inboxRow = externalPage.getByTestId(`pending-signature-row-${extSnapshotId}-saksi`)
      await expect(inboxRow).toBeVisible()
      await expect(inboxRow).toContainText('Surat Disipliner / Peringatan')
      await expect(inboxRow).toContainText(`Mitra Eksternal ${ts}`)
      assertCleanVisibleText(await externalPage.locator('main').innerText(), 'Inbox eksternal')
      await assertNoHorizontalScroll(externalPage, 'Inbox eksternal')

      await externalPage.getByTestId(`open-pending-signature-${extSnapshotId}-saksi`).click()
      const preview = externalPage.getByTestId('document-preview-modal')
      await expect(preview).toBeVisible()
      const slot = externalPage.getByTestId('signature-slot-saksi')
      await expect(slot).toBeVisible()
      await expect(externalPage.getByTestId('assign-signatory-saksi')).toHaveCount(0)
      const signButton = externalPage.getByTestId('record-signed-signature-saksi')
      await expect(signButton).toHaveAttribute('data-signing-mode', 'SELF_DEVICE')
      await signButton.click()
      const padModal = externalPage.getByTestId('signature-pad-modal')
      await expect(padModal).toBeVisible()
      await expect(padModal).toContainText('Perangkat Sendiri')
      await drawSignatureOnCanvas(externalPage)
      await externalPage.getByTestId('signature-notes').fill('Ditandatangani eksternal melalui inbox')
      await externalPage.getByTestId('signature-submit').click()
      await expect(padModal).toBeHidden()
      await expect(slot).toContainText('Ditandatangani')
      await expect(slot).toContainText('Perangkat Sendiri')
      await expectImageRendered(externalPage, 'saksi')

      const pdfPath = `/tmp/opencode/e2e-iam-ext-${Date.now()}.pdf`
      tempFiles.add(pdfPath)
      const [download] = await Promise.all([
        externalPage.waitForEvent('download', { timeout: 30_000 }),
        externalPage.getByTestId('document-download-pdf-button').click(),
      ])
      expect(download.suggestedFilename()).toMatch(/^[A-Za-z0-9_.-]+\.pdf$/)
      await download.saveAs(pdfPath)
      const pdfBytes = readFileSync(pdfPath)
      expect(pdfBytes.subarray(0, 5).toString('latin1')).toBe('%PDF-')
      expect(pdfBytes.length).toBeGreaterThan(1000)

      extSignedSigId = psql(
        `SELECT id::text FROM documents.document_signatures WHERE snapshot_id='${extSnapshotId}' AND slot_key='saksi'`,
      )
      const sigRow = psql(
        `SELECT signature_status || '|' || signing_mode || '|' || capture_method || '|' ||
                COALESCE(signature_sha256,'') || '|' || COALESCE(captured_by_user_id::text,'') || '|' ||
                COALESCE(signer_user_id::text,'')
         FROM documents.document_signatures WHERE id='${extSignedSigId}'::uuid`,
      )
      const [status, mode, capture, sha, capturedBy, signerUser] = sigRow.split('|')
      expect(status).toBe('SIGNED')
      expect(mode).toBe('SELF_DEVICE')
      expect(capture).toBe('DRAW')
      expect(sha).toMatch(/^[a-f0-9]{64}$/)
      expect(capturedBy).toBe(externalUserId)
      expect(signerUser).toBe(externalUserId)

      await externalHealth.consoleErrors.splice(0)
      assertCleanVisibleText(await preview.innerText(), 'Pratinjau eksternal')
      await assertNoHorizontalScroll(externalPage, 'Pratinjau eksternal')
      await assertHealthy(externalHealth)
    } finally {
      await externalContext.close()
    }
    await assertHealthy(health)
  })

  test('Skenario 10 — Isolasi 403 eksternal: dokumen lain, mutasi dokumen & ERP/keuangan', async ({
    request,
  }) => {
    const externalZeroToken = await loginApi(request, externalUsername, 'Glory@2026')
    const externalRoleId = Number(psql(`SELECT id FROM iam.roles WHERE code='EXTERNAL_AUDITOR' LIMIT 1`))

    extAuditorUsername = `${prefix}.auditor`
    const auditorCreated = await apiRequest(request, 'POST', '/iam/users', superToken, {
      user_type: 'EXTERNAL',
      external_party_type: 'AUDITOR',
      external_party_ref: `AUD-${ts}`,
      username: extAuditorUsername,
      email: `${extAuditorUsername}@uji.local`,
      password: 'Glory@2026',
      full_name: `Auditor Eksternal ${ts}`,
      is_active: true,
      must_change_password: false,
      access_expires_at: null,
      roles: [{ role_id: externalRoleId, outlet_id: null }],
    })
    expect([200, 201], `buat auditor eksternal: ${JSON.stringify(auditorCreated.body)}`).toContain(auditorCreated.status)
    const auditorToken = await loginApi(request, extAuditorUsername, 'Glory@2026')

    extOtherUsername = `${prefix}.other`
    const otherCreated = await apiRequest(request, 'POST', '/iam/users', superToken, {
      user_type: 'EXTERNAL',
      external_party_type: 'COURIER',
      external_party_ref: `OTH-${ts}`,
      username: extOtherUsername,
      email: `${extOtherUsername}@uji.local`,
      password: 'Glory@2026',
      full_name: `Eksternal Lain ${ts}`,
      is_active: true,
      must_change_password: false,
      roles: [],
    })
    expect(otherCreated.status, `buat eksternal lain: ${JSON.stringify(otherCreated.body)}`).toBe(201)
    const otherToken = await loginApi(request, extOtherUsername, 'Glory@2026')

    // Dokumen milik orang lain / belum ditugaskan.
    const otherRender = await apiRequest(
      request,
      'GET',
      '/documents/EMPLOYEE_PROFILE/22222222-0001-4000-8000-000000000009/render',
      externalZeroToken,
    )
    expect(otherRender.status).toBe(403)
    const otherExtRender = await apiRequest(
      request,
      'GET',
      `/documents/DISCIPLINARY_LETTER/${extActionId}/render`,
      otherToken,
    )
    expect(otherExtRender.status).toBe(403)
    const otherExtPdf = await apiRequest(
      request,
      'GET',
      `/documents/DISCIPLINARY_LETTER/${extActionId}/pdf`,
      otherToken,
    )
    expect(otherExtPdf.status).toBe(403)
    const otherImage = await apiRequest(
      request,
      'GET',
      `/documents/signatures/${extSignedSigId}/image`,
      otherToken,
    )
    expect(otherImage.status).toBe(403)

    // Mutasi dokumen & aksi internal.
    const createSnapshot = await apiRequest(
      request,
      'POST',
      `/documents/DISCIPLINARY_LETTER/${extActionId}/snapshot`,
      externalZeroToken,
    )
    expect(createSnapshot.status).toBe(403)
    const assignSigner = await apiRequest(
      request,
      'PUT',
      `/documents/snapshots/${extSnapshotId}/signatories/hrd`,
      externalZeroToken,
      { assigned_user_id: externalUserId, signer_name: 'Upaya Eksternal' },
    )
    expect(assignSigner.status).toBe(403)
    const searchSigners = await apiRequest(
      request,
      'GET',
      '/documents/signers/search?signer_source=WITNESS',
      externalZeroToken,
    )
    expect(searchSigners.status).toBe(403)
    const sharedDevice = await request.post(
      `${API_BASE_URL}/documents/snapshots/${extSnapshotId}/signatures`,
      {
        headers: { Authorization: `Bearer ${externalZeroToken}` },
        multipart: {
          slot_key: 'hrd',
          signature_status: 'SIGNED',
          signing_mode: 'SHARED_DEVICE',
          capture_method: 'DRAW',
          consent_accepted: 'true',
          file: {
            name: 'shared.png',
            mimeType: 'image/png',
            buffer: Buffer.from(VALID_PNG_B64, 'base64'),
          },
        },
      },
    )
    expect(sharedDevice.status()).toBe(403)

    // IAM/ERP/keuangan: akun eksternal 0 role ditolak; role baca-only tetap ditolak mutasi.
    const zeroIam = await apiRequest(request, 'GET', '/iam/users', externalZeroToken)
    expect(zeroIam.status).toBe(403)
    const auditorCreateProduct = await apiRequest(request, 'POST', '/master/products', auditorToken, {})
    expect(auditorCreateProduct.status).toBe(403)
    const auditorCreateEmployee = await apiRequest(request, 'POST', '/hr/employees', auditorToken, {})
    expect(auditorCreateEmployee.status).toBe(403)
    const auditorCreateRole = await apiRequest(request, 'POST', '/iam/roles', auditorToken, {})
    expect(auditorCreateRole.status).toBe(403)
  })

  test('Skenario 11 — Regresi IAM & dokumen 2A/2B/2C bersih tanpa error/UUID/JSON/scroll', async ({
    page,
    request,
  }) => {
    const health = trackHealth(page)
    await injectToken(page, superToken)
    await openUsersPage(page)
    assertCleanVisibleText(await page.locator('body').innerText(), 'Regresi daftar pengguna')
    await assertNoHorizontalScroll(page, 'Regresi daftar pengguna')

    await page.goto('/iam/roles')
    await expect(page.getByRole('heading', { name: /Roles & Permission Matrix/ })).toBeVisible()
    await expect(page.locator('tbody tr', { hasText: 'Auditor Eksternal' })).toBeVisible()
    const rolesText = await page.locator('body').innerText()
    expect(rolesText).not.toMatch(UUID_RE)
    expect(rolesText).not.toContain('{"')
    await assertNoHorizontalScroll(page, 'Regresi daftar role')

    await page.goto('/documents/pending-signatures')
    await expect(page.getByRole('heading', { name: 'Tanda Tangan Saya' })).toBeVisible()
    assertCleanVisibleText(await page.locator('main').innerText(), 'Regresi inbox')
    await assertNoHorizontalScroll(page, 'Regresi inbox')

    // 2A/2B: pratinjau surat disipliner dengan slot eksternal bertanda tangan + gambar.
    await openDisciplinaryPreview(page, extActionReason)
    const preview = page.getByTestId('document-preview-modal')
    await expect(preview).toBeVisible()
    await expect(page.getByTestId('signature-slot-saksi')).toContainText('Ditandatangani')
    await expectImageRendered(page, 'saksi')
    await expect(preview.getByTestId('document-download-pdf-button')).toBeVisible()
    await expect(preview.getByRole('button', { name: 'Salin Teks' })).toBeVisible()
    await expect(preview.getByRole('button', { name: 'Cetak / Simpan PDF' })).toBeVisible()
    assertCleanVisibleText(await preview.innerText(), 'Regresi pratinjau disipliner')
    await assertNoHorizontalScroll(page, 'Regresi pratinjau disipliner')
    await closeDisciplinaryPreview(page)

    // 2C: SKU sheet finance tetap menampilkan HPP/margin dan tombol PDF.
    await page.goto('/master/products/26')
    await expect(page.getByText('Eudora Brightening Night Cream 15gr').first()).toBeVisible({ timeout: 20_000 })
    await page.getByTestId('document-action-menu-trigger').click()
    await page.getByTestId('document-action-menu').getByRole('menuitem', { name: 'Pratinjau Dokumen' }).click()
    const skuPreview = page.getByTestId('document-preview-modal')
    await expect(skuPreview).toBeVisible()
    await expect(skuPreview).toContainText('Eudora Brightening Night Cream 15gr', { timeout: 20_000 })
    await expect(skuPreview).toContainText('Harga Pokok (HPP)')
    await expect(skuPreview).toContainText('Margin')
    await expect(skuPreview.getByTestId('document-download-pdf-button')).toBeVisible()
    assertCleanVisibleText(await skuPreview.innerText(), 'Regresi pratinjau SKU')
    await assertNoHorizontalScroll(page, 'Regresi pratinjau SKU')
    await page.getByRole('button', { name: 'Tutup pratinjau dokumen' }).click()
    await expect(skuPreview).toBeHidden()

    // 2A: halaman verifikasi publik tetap allowlist ketat tanpa tombol PDF.
    const pub = await apiRequest(request, 'GET', `/public/verify/${extVerifyToken}`)
    expect(pub.status).toBe(200)
    const pubData = pub.body?.data
    expect(pubData).toBeTruthy()
    for (const forbiddenKey of [
      'assigned_user_id',
      'captured_by_user_id',
      'signer_user_id',
      'signature_sha256',
      'snapshot_id',
      'rendered_data',
      'content_sha256',
    ]) {
      expect(Object.prototype.hasOwnProperty.call(pubData, forbiddenKey), `kunci ${forbiddenKey} tidak boleh ada`).toBe(false)
    }
    await page.goto(`/verify/doc/${extVerifyToken}`)
    await expect(page.getByRole('heading', { name: 'Verifikasi Keaslian Dokumen Digital' })).toBeVisible()
    await expect(page.getByTestId('document-download-pdf-button')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /Unduh PDF|Cetak|Salin Teks/i })).toHaveCount(0)
    assertCleanVisibleText(await page.locator('body').innerText(), 'Regresi verifikasi publik')
    await assertNoHorizontalScroll(page, 'Regresi verifikasi publik')
    await assertHealthy(health)
  })
})
