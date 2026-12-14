import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test, type Page } from '@playwright/test'

/**
 * E2E verification for the Attendance improvements:
 *  1. Self clock-in/out uses a live webcam selfie + GPS (no file input) and the
 *     captured photo is actually persisted under storage/uploads/attendance/.
 *  2. Daily summary date range filters are forwarded to the API.
 *  3. Roster date range filters are forwarded to the API.
 *  4. Audit log cards are color-coded, show Sebelum → Sesudah, and never leak
 *     underscores or raw UUIDs.
 *
 * Requires the running stack (docker compose): erp_frontend :5173, erp_backend :8080.
 * Clock-in data created by this spec is removed again in afterAll.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const LOGIN_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const LOGIN_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

const SELF_EMPLOYEE =
  "(SELECT id FROM hr.employees WHERE user_id = (SELECT id FROM iam.users WHERE username = 'superadmin'))"

const uploadedUrls: string[] = []

function runSql(sql: string) {
  try {
    execFileSync(
      'docker',
      ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-c', sql],
      { stdio: 'pipe' },
    )
  } catch (err) {
    console.warn('[attendance-improvements] pembersihan SQL gagal:', (err as Error).message)
  }
}

/** Removes the clock-in/out rows this spec (or a previous failed run) created for today. */
function cleanupTodayAttendance() {
  runSql(`
    DELETE FROM attendance.daily_attendances
     WHERE employee_id = ${SELF_EMPLOYEE} AND work_date = CURRENT_DATE;
    DELETE FROM attendance.attendance_logs
     WHERE employee_id = ${SELF_EMPLOYEE} AND logged_at::date = CURRENT_DATE;
  `)
}

function cleanupUploadedPhotos() {
  for (const url of uploadedUrls.splice(0)) {
    if (!url) continue
    const relative = url.replace(/^\/uploads\//, 'uploads/')
    const file = path.join(REPO_ROOT, 'storage', relative)
    try {
      fs.rmSync(file, { force: true })
    } catch {
      // Files written by the backend container may be owned by root: remove them there.
      try {
        execFileSync('docker', ['exec', 'erp_backend', 'rm', '-f', `/app/${relative}`], { stdio: 'pipe' })
      } catch (err) {
        console.warn('[attendance-improvements] gagal menghapus foto uji:', (err as Error).message)
      }
    }
  }
}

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

test.use({
  permissions: ['camera', 'geolocation'],
  geolocation: { latitude: -6.2, longitude: 106.816666, accuracy: 15 },
  launchOptions: {
    args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream'],
  },
})

test.beforeAll(() => {
  cleanupTodayAttendance()
})

test.afterAll(() => {
  cleanupTodayAttendance()
  cleanupUploadedPhotos()
})

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('Presensi Mandiri: selfie webcam + GPS, clock-in dan clock-out berhasil tanpa file input', async ({ page }) => {
  await page.goto('/attendance/clock')
  await expect(page.getByRole('heading', { name: 'Presensi Mandiri', level: 1 })).toBeVisible()

  // The manual file picker must be gone entirely.
  await expect(page.locator('input[type="file"]')).toHaveCount(0)

  const video = page.getByTestId('attendance-camera-video')
  await expect(video).toBeVisible()
  await expect
    .poll(
      async () =>
        video.evaluate((el) => {
          const element = el as HTMLVideoElement
          return Boolean(element.srcObject) && element.videoWidth > 0
        }),
      { timeout: 20_000, message: 'kamera tidak menghasilkan stream video' },
    )
    .toBe(true)

  // GPS is detected automatically on mount.
  await expect(page.getByTestId('attendance-gps-status')).toContainText('Koordinat:', { timeout: 20_000 })

  const capture = page.getByTestId('attendance-capture-selfie')
  await expect(capture).toBeEnabled()
  await capture.click()
  await expect(page.getByTestId('attendance-selfie-preview')).toBeVisible()

  const uploadPromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/attendance/uploads/photo',
  )
  const clockInPromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/attendance/clock-in',
  )
  await page.getByTestId('attendance-clock-in').click()

  const upload = await uploadPromise
  expect(upload.status()).toBe(200)
  const uploadBody = await upload.json()
  const photoUrl: string = uploadBody?.data?.url
  expect(photoUrl, 'URL foto hasil unggahan tidak ditemukan').toMatch(/^\/uploads\/attendance\/\d{4}-\d{2}\//)
  uploadedUrls.push(photoUrl)

  const clockIn = await clockInPromise
  expect([200, 201]).toContain(clockIn.status())
  await expect(page.getByText('Foto bukti presensi wajib diunggah.')).toHaveCount(0)

  // The JPEG really landed on disk (storage/uploads is mounted into the backend).
  const savedFile = path.join(REPO_ROOT, 'storage', photoUrl.replace(/^\/uploads\//, 'uploads/'))
  await expect.poll(() => fs.existsSync(savedFile), { message: 'foto presensi tidak tersimpan di storage/uploads/attendance/' }).toBe(true)

  // Clock-out: the backend enables the action after clock-in; the button also
  // requires a fresh selfie, so capture one before asserting it is enabled.
  await expect(video).toBeVisible({ timeout: 20_000 })
  await expect
    .poll(async () => video.evaluate((el) => Boolean((el as HTMLVideoElement).srcObject)), { timeout: 20_000 })
    .toBe(true)
  await expect(capture).toBeEnabled()
  await capture.click()
  await expect(page.getByTestId('attendance-selfie-preview')).toBeVisible()
  await expect(page.getByTestId('attendance-clock-out')).toBeEnabled({ timeout: 20_000 })

  const uploadOutPromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/attendance/uploads/photo',
  )
  const clockOutPromise = page.waitForResponse(
    (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/attendance/clock-out',
  )
  await page.getByTestId('attendance-clock-out').click()

  const uploadOut = await uploadOutPromise
  expect(uploadOut.status()).toBe(200)
  const uploadOutBody = await uploadOut.json()
  uploadedUrls.push(uploadOutBody?.data?.url)

  const clockOut = await clockOutPromise
  expect([200, 201]).toContain(clockOut.status())
  await expect(page.getByText('Foto bukti presensi wajib diunggah.')).toHaveCount(0)
  await expect(page.getByText(/Clock-out berhasil dicatat/)).toBeVisible()
})

test('Rekap Harian: Tanggal Mulai & Tanggal Selesai dikirim sebagai date_from dan date_to', async ({ page }) => {
  await page.goto('/attendance/daily')
  await expect(page.getByRole('heading', { name: 'Summary Daily', level: 1 })).toBeVisible()

  const from = page.getByTestId('attendance-daily-date-from')
  const to = page.getByTestId('attendance-daily-date-to')

  // Inverted range is rejected in the UI before any request is sent.
  await from.fill('2026-11-30')
  await to.fill('2026-11-01')
  await page.getByTestId('attendance-apply-filter').click()
  await expect(page.getByText('Tanggal selesai tidak boleh lebih awal dari tanggal mulai.').first()).toBeVisible()

  await from.fill('2026-11-01')
  await to.fill('2026-11-30')
  const requestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return (
      url.pathname === '/api/v1/attendance/daily-summaries' &&
      url.searchParams.get('date_from') === '2026-11-01' &&
      url.searchParams.get('date_to') === '2026-11-30'
    )
  })
  await page.getByTestId('attendance-apply-filter').click()
  const request = await requestPromise
  const response = await request.response()
  expect(response?.status()).toBe(200)
  await expect(page.locator('table tbody tr').first()).toBeVisible()
})

test('Roster & Jadwal Kerja: Tanggal Mulai & Tanggal Selesai dikirim sebagai date_from dan date_to', async ({ page }) => {
  await page.goto('/attendance/schedules')
  await expect(page.getByRole('heading', { name: 'Roster & Jadwal Kerja', level: 1 })).toBeVisible()

  await page.getByTestId('attendance-schedule-date-from').fill('2026-11-01')
  await page.getByTestId('attendance-schedule-date-to').fill('2026-11-30')
  const requestPromise = page.waitForRequest((request) => {
    if (request.method() !== 'GET') return false
    const url = new URL(request.url())
    return (
      url.pathname === '/api/v1/attendance/schedules' &&
      url.searchParams.get('date_from') === '2026-11-01' &&
      url.searchParams.get('date_to') === '2026-11-30'
    )
  })
  await page.getByTestId('attendance-apply-filter').click()
  const request = await requestPromise
  const response = await request.response()
  expect(response?.status()).toBe(200)
  await expect(page.locator('table tbody tr').first()).toBeVisible()
})

test('Audit Log: badge aksi berwarna, komparasi Sebelum → Sesudah, tanpa underscore atau UUID', async ({ page }) => {
  await page.goto('/attendance/audit-logs')
  await expect(page.getByRole('heading', { name: 'Audit Log Attendance', level: 1 })).toBeVisible()

  const cards = page.getByTestId('attendance-audit-card')
  await expect(cards.first()).toBeVisible({ timeout: 20_000 })

  // Full first page must be free of underscores and raw UUIDs.
  const initialText = await page.locator('main').innerText()
  expect(initialText).not.toContain('_')
  expect(initialText).not.toMatch(UUID_PATTERN)

  // Every action category gets its own badge color + left accent.
  const cases = [
    { action: 'CREATED', label: 'Dibuat', accent: /border-l-sky-500/, badge: /text-sky-600/ },
    { action: 'APPROVED', label: 'Disetujui', accent: /border-l-emerald-500/, badge: /text-emerald-600/ },
    { action: 'SHIFT_CHANGED', label: 'Perubahan Shift', accent: /border-l-amber-500/, badge: /text-amber-600/ },
    { action: 'REJECTED', label: 'Ditolak', accent: /border-l-rose-500/, badge: /text-rose-600/ },
    { action: 'LOCKED', label: 'Terkunci', accent: /border-l-violet-500/, badge: /text-violet-600/ },
  ]

  for (const item of cases) {
    await page.getByTestId('attendance-audit-action').selectOption(item.action)
    await page.getByTestId('attendance-apply-filter').click()

    const card = page.locator(`[data-testid="attendance-audit-card"][data-action="${item.action}"]`).first()
    await expect(card, `kartu audit ${item.action} tidak tampil`).toBeVisible({ timeout: 20_000 })
    await expect(card).toHaveClass(item.accent)
    await expect(card.getByText(item.label, { exact: true }).first().locator('..')).toHaveClass(item.badge)

    if (item.action === 'SHIFT_CHANGED') {
      // Contrasting Sebelum → Sesudah panel, highlighted reason, human entity pill.
      await expect(card.getByText('Sebelum:').first()).toBeVisible()
      await expect(card.getByText('Sesudah:').first()).toBeVisible()
      await expect(card.getByText('Alasan / Catatan:').first()).toBeVisible()
      await expect(card.getByText(/Presensi Harian/).first()).toBeVisible()

      const filteredText = await page.locator('main').innerText()
      expect(filteredText).not.toContain('_')
      expect(filteredText).not.toMatch(UUID_PATTERN)
    }
  }
})
