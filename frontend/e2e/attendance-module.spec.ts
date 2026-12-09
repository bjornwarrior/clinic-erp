import { expect, test, type Page } from '@playwright/test'

/**
 * E2E verification for the Attendance module.
 *
 * Covers:
 *  1. A standalone "Attendance" navigation group with all 9 workspace routes.
 *  2. Every page renders its Bahasa Indonesia heading and its data endpoint
 *     responds 2xx (no silently broken RBAC / route wiring).
 *  3. Server-side debounced search on Summary Daily (single request after 350ms).
 *  4. Master data + audit pages render human-readable names instead of raw IDs
 *     or JSON dumps.
 *  5. Edit Shift is gated: the reason is mandatory before the submit is enabled.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080.
 * The spec is read-only (no attendance mutation), so it needs no teardown.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const LOGIN_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const LOGIN_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'

type ApiError = { path: string; status: number }

/** Signs in through the API and injects the JWT before the SPA boots. */
async function signIn(page: Page) {
  const response = await page.request.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier: LOGIN_IDENTIFIER, password: LOGIN_PASSWORD, force_takeover: true },
  })
  if (!response.ok()) {
    throw new Error(`Login gagal: ${response.status()} ${await response.text()}`)
  }
  const body = await response.json()
  const token: string | undefined = body?.data?.access_token
  expect(token, 'access token tidak ditemukan pada respons login').toBeTruthy()
  await page.addInitScript(
    ([key, value]) => window.localStorage.setItem(key, value),
    [ACCESS_TOKEN_KEY, token as string] as [string, string],
  )
}

/** Records failed attendance API responses so a broken page cannot pass silently. */
function trackApiFailures(page: Page): ApiError[] {
  const failures: ApiError[] = []
  page.on('response', (response) => {
    const url = new URL(response.url())
    if (!url.pathname.startsWith('/api/v1/attendance/')) return
    if (response.status() >= 400) {
      failures.push({ path: url.pathname, status: response.status() })
    }
  })
  return failures
}

const ROUTES: Array<{ path: string; heading: string; navLink: string }> = [
  { path: '/attendance/clock', heading: 'Presensi Mandiri', navLink: 'Presensi Mandiri' },
  { path: '/attendance/daily', heading: 'Summary Daily', navLink: 'Rekap Harian' },
  { path: '/attendance/monthly', heading: 'Monthly Summary', navLink: 'Rekap Bulanan' },
  { path: '/attendance/logs', heading: 'Log Presensi', navLink: 'Log Presensi' },
  { path: '/attendance/schedules', heading: 'Roster & Jadwal Kerja', navLink: 'Roster & Jadwal' },
  { path: '/attendance/leaves', heading: 'Cuti & Izin', navLink: 'Cuti & Izin' },
  { path: '/attendance/corrections', heading: 'Koreksi Absensi', navLink: 'Koreksi Absensi' },
  { path: '/attendance/master', heading: 'Master Data Attendance', navLink: 'Master Attendance' },
  { path: '/attendance/audit-logs', heading: 'Audit Log Attendance', navLink: 'Audit Log' },
]

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('grup navigasi Attendance berdiri sendiri dan seluruh 9 halaman dapat diakses', async ({ page }) => {
  const failures = trackApiFailures(page)
  await page.goto('/attendance/clock')
  await expect(page.getByRole('heading', { name: 'Presensi Mandiri', level: 1 })).toBeVisible()

  // The Attendance group exists and links to every workspace page.
  for (const route of ROUTES) {
    const link = page.locator(`a[href="${route.path}"]`).first()
    await expect(link, `tautan navigasi ${route.path} tidak ditemukan`).toBeVisible()
  }

  for (const route of ROUTES) {
    await page.goto(route.path)
    await expect(page.getByRole('heading', { name: route.heading, level: 1 }), `${route.path} tidak menampilkan judul`).toBeVisible()
  }

  expect(failures, `endpoint attendance gagal: ${JSON.stringify(failures)}`).toEqual([])
})

test('Summary Daily memakai pencarian server-side dengan debounce 350ms', async ({ page }) => {
  const dailyRequests: URL[] = []
  page.on('request', (request) => {
    if (request.method() !== 'GET') return
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/attendance/daily-summaries') dailyRequests.push(url)
  })

  await page.goto('/attendance/daily')
  await expect(page.getByRole('heading', { name: 'Summary Daily', level: 1 })).toBeVisible()

  // Show the previous month where the seeder produced daily attendance rows.
  const periodInput = page.locator('input[type="month"]').first()
  await periodInput.fill('2026-11')
  await page.getByTestId('attendance-apply-filter').click()

  const firstRow = page.locator('table tbody').getByText('Budi Santoso').first()
  await expect(firstRow).toBeVisible()

  const searchInput = page.getByPlaceholder('Nama atau nomor karyawan').first()
  const searchRequestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return url.pathname === '/api/v1/attendance/daily-summaries' && url.searchParams.get('search') === 'Budi'
  })

  await searchInput.pressSequentially('Budi', { delay: 40 })
  const searchRequest = await searchRequestPromise
  expect(searchRequest.url()).toContain('search=Budi')
  const response = await searchRequest.response()
  expect(response?.status()).toBe(200)

  // Debounce: keystrokes must not each fire their own request.
  const searchedTerms = dailyRequests
    .map((url) => url.searchParams.get('search'))
    .filter((term): term is string => Boolean(term))
  expect(searchedTerms).toEqual(['Budi'])
})

test('Edit Shift mewajibkan alasan sebelum dapat disimpan', async ({ page }) => {
  await page.goto('/attendance/daily')
  const periodInput = page.locator('input[type="month"]').first()
  await periodInput.fill('2026-11')
  await page.getByTestId('attendance-apply-filter').click()

  await page.getByRole('button', { name: 'Ubah Shift' }).first().click()
  const modalHeading = page.getByRole('heading', { name: 'Ubah Shift Rekap Harian' })
  await expect(modalHeading).toBeVisible()

  const submit = page.getByRole('button', { name: 'Simpan Perubahan' })
  await expect(submit).toBeDisabled()

  await page.getByTestId('attendance-shift-select').selectOption({ index: 1 })
  await expect(submit).toBeDisabled()

  await page.getByTestId('attendance-shift-reason').fill('Rotasi shift kebutuhan operasional klinik')
  await expect(submit).toBeEnabled()
})

test('Master Attendance menampilkan nama shift, bukan ID mentah', async ({ page }) => {
  await page.goto('/attendance/master')
  await expect(page.getByRole('heading', { name: 'Master Data Attendance', level: 1 })).toBeVisible()

  // Seeded shift master is resolved to its human name (not an integer ID).
  await expect(page.getByText('Shift Reguler (Pagi)').first()).toBeVisible()
  const bodyText = (await page.locator('main').innerText()).toLowerCase()
  expect(bodyText).not.toContain('shift_pattern_id')
})

test('Audit Log menampilkan perbandingan Sebelum -> Sesudah tanpa dump JSON', async ({ page }) => {
  await page.goto('/attendance/audit-logs')
  await expect(page.getByRole('heading', { name: 'Audit Log Attendance', level: 1 })).toBeVisible()

  await expect(page.getByText('Riwayat Perubahan')).toBeVisible()
  const firstCard = page.locator('div.rounded-xl.border').first()
  await expect(firstCard).toBeVisible()

  const bodyText = await page.locator('main').innerText()
  // No raw JSON object dump and no raw entity keys leaked into the UI.
  expect(bodyText).not.toContain('"entity_type"')
  expect(bodyText).not.toContain('{"')
  expect(bodyText).toMatch(/Sebelum|Sesudah|Alasan/i)
})
