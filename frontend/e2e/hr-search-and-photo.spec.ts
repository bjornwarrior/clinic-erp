import { execFileSync } from 'node:child_process'
import { expect, test, type Page } from '@playwright/test'

/**
 * E2E verification for the HR optimization task:
 *  1. `/hr/employees` search is debounced and sent to the server.
 *  2. `/hr/medical-compliance` search + STR/SIP status filter are server-side.
 *  3. Employee photo upload is file-only (no URL text input) and persists on create.
 *  4. Uploading a photo for an EXISTING employee (edit mode) returns 200, not 500,
 *     and the new photo is persisted on the employee record.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const LOGIN_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const LOGIN_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const TEST_EMPLOYEE_PREFIX = 'E2E-TEST-'

// Smallest valid PNG (1x1 RGBA) used for the upload flow.
const PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

const EMPLOYEES_PATH = '/api/v1/hr/employees'
const MEDICAL_PATH = '/api/v1/hr/medical-practitioners'
const PRE_SAVE_UPLOAD_PATH = '/api/v1/hr/uploads/photo'

let authToken = ''
const uploadedPhotoUrls: string[] = []

function pathOf(rawUrl: string): string {
  return new URL(rawUrl).pathname
}

function authHeaders() {
  return { Authorization: `Bearer ${authToken}` }
}


function psql(sql: string) {
  execFileSync(
    'docker',
    ['exec', '-i', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-tAc', sql],
    { stdio: 'ignore' },
  )
}

function removeTestEmployees() {
  try {
    psql(`DELETE FROM hr.employees WHERE employee_number LIKE '${TEST_EMPLOYEE_PREFIX}%'`)
  } catch {
    // Database may not be reachable from the test host; nothing else to do.
  }
}

function removeUploadedPhoto() {
  for (const url of uploadedPhotoUrls) {
    try {
      execFileSync('docker', ['exec', 'erp_backend', 'rm', '-f', `/app${url}`], {
        stdio: 'ignore',
      })
    } catch {
      // Best effort cleanup only.
    }
  }
  uploadedPhotoUrls.length = 0
}

/** Signs in through the API and injects the JWT before the SPA boots. */
async function signIn(page: Page) {
  const response = await page.request.post(`${API_BASE_URL}/auth/login`, {
    data: {
      identifier: LOGIN_IDENTIFIER,
      password: LOGIN_PASSWORD,
      force_takeover: true,
    },
  })
  if (!response.ok()) {
    throw new Error(`Login gagal: ${response.status()} ${await response.text()}`)
  }
  const body = await response.json()
  const token: string | undefined = body?.data?.access_token
  expect(token, 'access token tidak ditemukan pada respons login').toBeTruthy()
  authToken = token as string

  await page.addInitScript(
    ([key, value]) => window.localStorage.setItem(key, value),
    [ACCESS_TOKEN_KEY, token as string] as [string, string],
  )
}

/** Resolves the input/select rendered inside the Field that owns `label`. */
function fieldControl(page: Page, label: string) {
  return page.locator('label').filter({ hasText: label }).first().locator('..').locator('input, select').first()
}

test.beforeAll(() => {
  removeTestEmployees()
})

test.afterAll(() => {
  removeTestEmployees()
  removeUploadedPhoto()
})

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('pencarian karyawan memakai debounce dan query server-side', async ({ page }) => {
  const employeeRequests: URL[] = []
  page.on('request', (request) => {
    if (request.method() !== 'GET') return
    const url = new URL(request.url())
    if (url.pathname === EMPLOYEES_PATH) employeeRequests.push(url)
  })

  await page.goto('/hr/employees')
  const searchInput = page.getByPlaceholder('Cari nama / NIP / email / no. HP...')
  await expect(searchInput).toBeVisible()
  await expect(page.getByRole('button', { name: /dr\. Nadya Larasati/ })).toBeVisible()

  const searchRequestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return url.pathname === EMPLOYEES_PATH && url.searchParams.get('search') === 'Nadya'
  })

  await searchInput.pressSequentially('Nadya', { delay: 30 })
  const searchRequest = await searchRequestPromise
  expect(searchRequest.url()).toContain('search=Nadya')

  const searchResponse = await searchRequest.response()
  expect(searchResponse?.status()).toBe(200)
  const searchBody = await searchResponse!.json()
  expect(searchBody.data).toHaveLength(1)
  expect(searchBody.data[0].full_name).toContain('Nadya')

  // Hasil daftar benar-benar terfilter di UI.
  await expect(page.getByRole('button', { name: /dr\. Nadya Larasati/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /Rina Oktaviani/ })).toHaveCount(0)

  // Debounce: setiap ketikan tidak boleh memicu request sendiri-sendiri.
  const searchedTerms = employeeRequests
    .map((url) => url.searchParams.get('search'))
    .filter((term): term is string => Boolean(term))
  expect(searchedTerms).toEqual(['Nadya'])
})

test('pencarian & filter status STR/SIP di halaman medical compliance', async ({ page }) => {
  const medicalRequests: URL[] = []
  page.on('request', (request) => {
    if (request.method() !== 'GET') return
    const url = new URL(request.url())
    if (url.pathname === MEDICAL_PATH) medicalRequests.push(url)
  })

  await page.goto('/hr/medical-compliance')
  const searchInput = page.getByPlaceholder('Cari nama / NIP / nomor STR / nomor SIP...')
  await expect(searchInput).toBeVisible()
  const statusSelect = page.locator('select').filter({ hasText: 'Semua Status STR / SIP' })
  await expect(statusSelect).toBeVisible()

  const searchRequestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return url.pathname === MEDICAL_PATH && url.searchParams.get('search') === 'STR-322'
  })

  await searchInput.pressSequentially('STR-322', { delay: 30 })
  const searchRequest = await searchRequestPromise
  expect(searchRequest.url()).toContain('search=STR-322')

  const searchResponse = await searchRequest.response()
  expect(searchResponse?.status()).toBe(200)
  const searchBody = await searchResponse!.json()
  expect(searchBody.data).toHaveLength(1)
  expect(searchBody.data[0].employee_name).toContain('Siska')

  await expect(page.locator('button:has-text("SIP:")')).toHaveCount(1)
  await expect(page.getByRole('button', { name: /Siska Maharani/ })).toBeVisible()

  // Debounce pencarian: hanya satu request untuk kata kunci final.
  const searchedTerms = medicalRequests
    .map((url) => url.searchParams.get('search'))
    .filter((term): term is string => Boolean(term))
  expect(searchedTerms).toEqual(['STR-322'])

  // Filter status dikirim ke server (bukan filter di browser).
  const statusRequestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return (
      url.pathname === MEDICAL_PATH &&
      url.searchParams.get('status') === 'EXPIRED' &&
      url.searchParams.get('search') === 'STR-322'
    )
  })
  await statusSelect.selectOption('EXPIRED')
  const statusRequest = await statusRequestPromise
  expect(statusRequest.url()).toContain('status=EXPIRED')

  const statusResponse = await statusRequest.response()
  expect(statusResponse?.status()).toBe(200)
  const statusBody = await statusResponse!.json()
  expect(statusBody.data).toHaveLength(1)
  expect(statusBody.data[0].employee_name).toContain('Siska')
  await expect(page.locator('button:has-text("SIP:")')).toHaveCount(1)

  // Kombinasi pencarian kosong + status MISSING juga difilter di server.
  const missingRequestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return (
      url.pathname === MEDICAL_PATH &&
      url.searchParams.get('status') === 'MISSING' &&
      url.searchParams.get('search') === null
    )
  })
  await searchInput.fill('')
  await statusSelect.selectOption('MISSING')
  const missingRequest = await missingRequestPromise
  expect(missingRequest.url()).toContain('status=MISSING')
  expect(missingRequest.url()).not.toContain('search=')

  const missingResponse = await missingRequest.response()
  expect(missingResponse?.status()).toBe(200)
  const missingBody = await missingResponse!.json()
  expect(missingBody.data.length).toBeGreaterThan(0)
  for (const row of missingBody.data) {
    const missingSTR = !row.str_number || !String(row.str_number).trim()
    const missingSIP = !row.sip_number || !String(row.sip_number).trim()
    const missingSIPExpiry = !row.sip_expiry_date
    expect(
      missingSTR || missingSIP || missingSIPExpiry,
      `baris MISSING justru punya data lengkap: ${JSON.stringify(row)}`,
    ).toBe(true)
  }
  await expect(page.getByRole('button', { name: /Dewi Anggraini/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /dr\. Nadya Larasati/ })).toHaveCount(0)
})

test('form karyawan hanya menerima upload file foto dan menyimpannya saat submit', async ({ page }) => {
  await page.goto('/hr/employees')
  await page.getByRole('button', { name: 'Karyawan Baru' }).click()
  await expect(page.getByText('Tambah Karyawan Baru')).toBeVisible()

  // Tidak boleh ada input teks URL foto sama sekali.
  await expect(page.getByText('Foto Avatar (URL)')).toHaveCount(0)
  await expect(page.getByText('Foto Identitas (URL)')).toHaveCount(0)
  await expect(page.locator('input[placeholder*="/uploads"]')).toHaveCount(0)
  await expect(page.locator('input[placeholder*="https://"]')).toHaveCount(0)

  const fileInputs = page.locator('input[type="file"]')
  await expect(fileInputs).toHaveCount(2)

  // Upload avatar (slot pertama) lewat multipart/form-data.
  const uploadResponsePromise = page.waitForResponse(
    (response) =>
      response.request().method() === 'POST' && pathOf(response.url()) === PRE_SAVE_UPLOAD_PATH,
  )
  await fileInputs.first().setInputFiles({
    name: 'e2e-avatar.png',
    mimeType: 'image/png',
    buffer: Buffer.from(PNG_BASE64, 'base64'),
  })
  const uploadResponse = await uploadResponsePromise
  expect([200, 201]).toContain(uploadResponse.status())
  expect(uploadResponse.request().headers()['content-type']).toContain('multipart/form-data')

  const uploaded = (await uploadResponse.json()).data
  const uploadedPhotoUrl = uploaded.url as string
  uploadedPhotoUrls.push(uploadedPhotoUrl)
  expect(uploaded.url).toMatch(/^\/uploads\/hr\/photos\//)

  // Live preview benar-benar termuat dari backend.
  const preview = page.locator('img[alt="Foto profil"]')
  await expect(preview).toBeVisible()
  await expect
    .poll(async () => preview.evaluate((img) => (img as HTMLImageElement).naturalWidth))
    .toBeGreaterThan(0)
  await expect(preview).toHaveAttribute('src', /\/uploads\/hr\/photos\//)

  // Isi field wajib lalu simpan.
  const employeeNumber = `${TEST_EMPLOYEE_PREFIX}${Date.now()}`
  await fieldControl(page, 'NIK Karyawan').fill(employeeNumber)
  await fieldControl(page, 'Nama Lengkap').fill('E2E Test Foto')
  const companySelect = fieldControl(page, 'Perusahaan')
  await expect(companySelect.locator('option')).not.toHaveCount(1)
  await companySelect.selectOption({ index: 1 })

  const createResponsePromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && pathOf(response.url()) === EMPLOYEES_PATH,
  )
  await page.getByRole('button', { name: 'Simpan Profil' }).click()
  const createResponse = await createResponsePromise
  expect([200, 201]).toContain(createResponse.status())

  const createPayload = createResponse.request().postDataJSON()
  expect(createPayload.photo_url).toBe(uploadedPhotoUrl)
  expect(createPayload.employee_number).toBe(employeeNumber)

  const created = (await createResponse.json()).data
  expect(created.photo_url).toBe(uploadedPhotoUrl)
  expect(created.full_name).toBe('E2E Test Foto')

  // Setelah tersimpan, form berubah ke mode edit dengan preview yang sama.
  await expect(page.getByText('Edit Profil Karyawan')).toBeVisible()
  await expect(page.locator('img[alt="Foto profil"]')).toHaveAttribute(
    'src',
    /\/uploads\/hr\/photos\//,
  )
})

test('upload foto karyawan yang sudah ada (mode edit) berhasil tanpa 500', async ({ page }) => {
  // Siapkan karyawan uji lewat API supaya skenario "karyawan eksisting" nyata.
  const companiesResponse = await page.request.get(`${API_BASE_URL}/master/companies?limit=100`, {
    headers: authHeaders(),
  })
  expect(companiesResponse.ok()).toBeTruthy()
  const companies = (await companiesResponse.json()).data as Array<{ id: number | string }>
  expect(companies.length).toBeGreaterThan(0)

  const employeeNumber = `${TEST_EMPLOYEE_PREFIX}EDIT-${Date.now()}`
  const createResponse = await page.request.post(`${API_BASE_URL}/hr/employees`, {
    headers: authHeaders(),
    data: {
      employee_number: employeeNumber,
      company_id: companies[0].id,
      full_name: 'E2E Test Edit Foto',
      employment_status: 'ACTIVE',
      is_active: true,
    },
  })
  expect(createResponse.status()).toBe(201)
  const employee = (await createResponse.json()).data as { id: string }

  await page.goto('/hr/employees')
  const searchInput = page.getByPlaceholder('Cari nama / NIP / email / no. HP...')
  await searchInput.fill(employeeNumber)
  const employeeButton = page.getByRole('button', { name: new RegExp(employeeNumber) })
  await expect(employeeButton).toBeVisible()
  await employeeButton.click()

  await expect(page.getByText('Edit Profil Karyawan')).toBeVisible()
  // Slot foto tetap file-only, bukan input URL.
  await expect(page.locator('input[placeholder*="/uploads"]')).toHaveCount(0)

  const editUploadPath = `${EMPLOYEES_PATH}/${employee.id}/photo`
  const uploadResponsePromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && pathOf(response.url()) === editUploadPath,
  )
  await page.locator('input[type="file"]').first().setInputFiles({
    name: 'e2e-edit-avatar.png',
    mimeType: 'image/png',
    buffer: Buffer.from(PNG_BASE64, 'base64'),
  })

  const uploadResponse = await uploadResponsePromise
  // Regresi utama: endpoint ini dulu 500 karena audit memakai entity_type tak terdaftar.
  expect(uploadResponse.status()).toBe(200)
  expect(uploadResponse.request().headers()['content-type']).toContain('multipart/form-data')

  const uploaded = (await uploadResponse.json()).data as {
    url: string
    photo_type: string
    employee: { photo_url: string }
  }
  uploadedPhotoUrls.push(uploaded.url)
  expect(uploaded.photo_type).toBe('avatar')
  expect(uploaded.url).toMatch(/^\/uploads\/hr\/photos\//)
  expect(uploaded.employee.photo_url).toBe(uploaded.url)

  // Preview langsung ter-update dan benar-benar termuat dari backend.
  const preview = page.locator('img[alt="Foto profil"]')
  await expect(preview).toBeVisible()
  await expect
    .poll(async () => preview.evaluate((img) => (img as HTMLImageElement).naturalWidth))
    .toBeGreaterThan(0)
  await expect(preview).toHaveAttribute('src', /\/uploads\/hr\/photos\//)

  // Persistensi dicek ulang dari API profil (bukan hanya state React).
  const profileResponse = await page.request.get(`${API_BASE_URL}/hr/employees/${employee.id}`, {
    headers: authHeaders(),
  })
  expect(profileResponse.ok()).toBeTruthy()
  const profile = (await profileResponse.json()).data as { employee: { photo_url: string } }
  expect(profile.employee.photo_url).toBe(uploaded.url)

  // Audit trail tersimpan dengan entity_type yang lolos CHECK constraint.
  const auditCount = Number(
    execFileSync(
      'docker',
      [
        'exec',
        '-i',
        'erp_postgres',
        'psql',
        '-U',
        'erp_user',
        '-d',
        'erp_db',
        '-tAc',
        `SELECT count(*) FROM logs.hr_audit_logs WHERE entity_type = 'EMPLOYEE' AND entity_id = '${employee.id}' AND action = 'UPDATED'`,
      ],
      { encoding: 'utf8' },
    ).trim(),
  )
  expect(auditCount).toBeGreaterThan(0)
})

