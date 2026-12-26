import { execFileSync } from 'node:child_process'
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

let superToken = ''
let superUserId = ''
let internalUserId = ''
let externalUserId = ''
let externalUsername = ''

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAqc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function cleanupAll() {
  try {
    psql(
      `BEGIN;
       DELETE FROM hr.employee_terminations
         WHERE employee_id IN (SELECT id FROM hr.employees WHERE employee_number LIKE '${empNumberPrefix}%');
       DELETE FROM iam.user_sessions
         WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE '${prefix}%');
       DELETE FROM iam.user_roles
         WHERE user_id IN (SELECT id FROM iam.users WHERE username LIKE '${prefix}%');
       UPDATE hr.employees SET user_id = NULL WHERE employee_number LIKE '${empNumberPrefix}%';
       DELETE FROM hr.employees WHERE employee_number LIKE '${empNumberPrefix}%';
       DELETE FROM iam.users WHERE username LIKE '${prefix}%';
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
  expect(text, `${label}: mengandung underscore`).not.toContain('_')
  expect(text, `${label}: mengandung UUID mentah`).not.toMatch(UUID_RE)
  expect(text, `${label}: mengandung dump objek JSON`).not.toContain('{"')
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
  const searchResponse = page.waitForResponse((res) => {
    if (res.status() !== 200) return false
    const url = new URL(res.url())
    return url.pathname.endsWith('/iam/employees/search') && url.searchParams.get('q') === employee.employeeNumber
  })
  await combobox.fill(employee.employeeNumber)
  await searchResponse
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
    expect(emp1.id).toMatch(UUID_RE)
    expect(emp2.id).toMatch(UUID_RE)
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
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Data pengguna dan penugasan peran berhasil diperbarui.')).toBeVisible()

    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp1.id}'::uuid`)).toBe('')
    expect(psql(`SELECT COALESCE(user_id::text, '') FROM hr.employees WHERE id='${emp2.id}'::uuid`)).toBe(internalUserId)
    await expect(page.locator('tbody tr', { hasText: fullName })).toContainText(emp2.fullName)

    await page.locator('tbody tr', { hasText: fullName }).getByRole('button', { name: 'Sunting' }).click()
    await expect(page.getByRole('heading', { name: 'Sunting Pengguna & Penugasan Cabang' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Lepas tautan karyawan' })).toBeVisible()
    await page.getByRole('button', { name: 'Lepas tautan karyawan' }).click()
    await page.getByRole('button', { name: 'Simpan Pengguna' }).click()
    await expect(page.getByText('Data pengguna dan penugasan peran berhasil diperbarui.')).toBeVisible()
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
    await expect(page.getByText('Akun Eksternal tidak boleh diberi role internal')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Tambah Baris' })).toBeDisabled()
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
})
