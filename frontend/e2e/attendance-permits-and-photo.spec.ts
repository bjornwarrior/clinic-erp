import { execFileSync } from 'node:child_process'
import { expect, test, type Page } from '@playwright/test'

/**
 * E2E verification for PRD 008:
 *  1. Attendance logs photo viewer resolves `/uploads/...` and renders a real image.
 *  2. Late-arrival / early-leave permits can be submitted & approved, and the
 *     approval write-through recalculates the daily summary, the monthly
 *     aggregation, and the audit trail.
 *
 * A dedicated daily fixture is created in beforeAll and every mutated row
 * (daily fixture, permits, audit rows, monthly summaries, photo log) is
 * restored/removed again in afterAll.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const LOGIN_IDENTIFIER = process.env.E2E_LOGIN_IDENTIFIER || 'superadmin'
const LOGIN_PASSWORD = process.env.E2E_LOGIN_PASSWORD || 'GloryAdmin2026!'
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

const TEST_DATE = '2026-12-20'
const PERIOD = '2026-12'
const PHOTO_URL = '/uploads/attendance/2026-12/e2e-photo.png'
// 1x1 transparent PNG - enough to prove the browser resolved and decoded the file.
const PHOTO_BASE64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9Z5WQAAAAASUVORK5CYII='

const SELF_EMPLOYEE =
  "(SELECT id FROM hr.employees WHERE user_id = (SELECT id FROM iam.users WHERE username = 'superadmin'))"

let auditMaxId = 0

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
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

test.beforeAll(() => {
  psql(`
    DELETE FROM attendance.daily_attendances
     WHERE employee_id = ${SELF_EMPLOYEE} AND work_date = DATE '${TEST_DATE}';
    DELETE FROM attendance.attendance_audit_logs
     WHERE (entity_type = 'ATTENDANCE_PERMIT'
            AND entity_id IN (SELECT id FROM attendance.attendance_permits
                               WHERE employee_id = ${SELF_EMPLOYEE} AND reason LIKE 'E2E %'))
        OR (entity_type = 'DAILY_ATTENDANCE' AND new_values->>'work_date' = '${TEST_DATE}');
    DELETE FROM attendance.attendance_permits
     WHERE employee_id = ${SELF_EMPLOYEE} AND reason LIKE 'E2E %';
    DELETE FROM attendance.attendance_logs WHERE photo_url = '${PHOTO_URL}';

    DROP TABLE IF EXISTS e2e_monthly_backup;
    CREATE TABLE e2e_monthly_backup AS
      SELECT * FROM attendance.monthly_attendance_summaries WHERE period = '${PERIOD}';

    INSERT INTO attendance.daily_attendances
      (employee_id, work_date, shift_id, outlet_id, clock_in_at, clock_out_at, work_location_id,
       total_work_minutes, late_minutes, early_leave_minutes, status, is_verified)
    SELECT e.id, DATE '${TEST_DATE}',
           (SELECT id FROM attendance.shifts WHERE code = 'SORE' LIMIT 1),
           e.home_outlet_id,
           TIMESTAMPTZ '${TEST_DATE} 17:30:00+07',
           TIMESTAMPTZ '${TEST_DATE} 17:58:00+07',
           (SELECT id FROM attendance.work_locations WHERE outlet_id = e.home_outlet_id ORDER BY id LIMIT 1),
           28, 200, 242, 'LATE', false
    FROM hr.employees e WHERE e.id = ${SELF_EMPLOYEE}
    ON CONFLICT (employee_id, work_date) DO UPDATE SET
      shift_id = EXCLUDED.shift_id,
      outlet_id = EXCLUDED.outlet_id,
      clock_in_at = EXCLUDED.clock_in_at,
      clock_out_at = EXCLUDED.clock_out_at,
      work_location_id = EXCLUDED.work_location_id,
      total_work_minutes = EXCLUDED.total_work_minutes,
      late_minutes = EXCLUDED.late_minutes,
      early_leave_minutes = EXCLUDED.early_leave_minutes,
      excused_late_minutes = 0,
      excused_early_leave_minutes = 0,
      late_permit_id = NULL,
      early_leave_permit_id = NULL,
      status = EXCLUDED.status;

    INSERT INTO attendance.attendance_logs
      (employee_id, outlet_id, log_type, logged_at, photo_url, is_within_geofence)
    SELECT e.id, e.home_outlet_id, 'CLOCK_IN', clock_timestamp(), '${PHOTO_URL}', true
    FROM hr.employees e WHERE e.id = ${SELF_EMPLOYEE};
  `)

  // The photo file must exist inside the backend upload volume.
  execFileSync('docker', [
    'exec',
    'erp_backend',
    'sh',
    '-c',
    `mkdir -p /app/uploads/attendance/2026-12 && printf '%s' '${PHOTO_BASE64}' | base64 -d > /app${PHOTO_URL}`,
  ])

  auditMaxId = Number(psql('SELECT COALESCE(MAX(id), 0) FROM attendance.attendance_audit_logs'))
})

test.afterAll(() => {
  const auditCleanup = auditMaxId > 0 ? `DELETE FROM attendance.attendance_audit_logs WHERE id > ${auditMaxId};` : ''
  try {
    psql(`
      DELETE FROM attendance.daily_attendances
       WHERE employee_id = ${SELF_EMPLOYEE} AND work_date = DATE '${TEST_DATE}';
      ${auditCleanup}
      DELETE FROM attendance.attendance_permits
       WHERE employee_id = ${SELF_EMPLOYEE} AND reason LIKE 'E2E %';
      DELETE FROM attendance.attendance_logs WHERE photo_url = '${PHOTO_URL}';
      DELETE FROM attendance.monthly_attendance_summaries WHERE period = '${PERIOD}';
      INSERT INTO attendance.monthly_attendance_summaries SELECT * FROM e2e_monthly_backup;
      DROP TABLE e2e_monthly_backup;
    `)
  } catch (err) {
    console.warn('[attendance-permits] pembersihan database gagal:', (err as Error).message)
  }
  try {
    execFileSync('docker', ['exec', 'erp_backend', 'rm', '-f', `/app${PHOTO_URL}`])
  } catch {
    // best effort: the file lives in the mounted storage volume
  }
})

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('Log Presensi: modal Lihat Bukti Foto menampilkan gambar yang valid', async ({ page }) => {
  await page.goto('/attendance/logs')
  await expect(page.getByRole('heading', { name: 'Log Presensi', level: 1 })).toBeVisible()

  // Rentang tanggal mengikuti hari operasional Asia/Jakarta tempat fixture dibuat.
  const logDate = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date())
  const dateInputs = page.locator('input[type="date"]')
  await dateInputs.first().fill(logDate)
  await dateInputs.nth(1).fill(logDate)
  await page.getByTestId('attendance-apply-filter').click()

  const photoButton = page.locator('table').getByRole('button', { name: /Lihat Foto/ }).first()
  await expect(photoButton).toBeVisible()
  await photoButton.click()

  const modal = page.getByTestId('attendance-photo-modal')
  await expect(modal).toBeVisible()
  const image = modal.locator('img')
  await expect(image).toBeVisible()
  await expect
    .poll(async () => image.evaluate((el) => (el as HTMLImageElement).naturalWidth), {
      timeout: 20_000,
      message: 'gambar bukti foto tidak berhasil dimuat (naturalWidth = 0)',
    })
    .toBeGreaterThan(0)
  await expect(page.getByTestId('attendance-photo-fallback')).toHaveCount(0)
})

test('Izin terlambat & pulang cepat: pengajuan, approval, dampak harian/bulanan, audit', async ({ page }) => {
  await page.goto('/attendance/permits')
  await expect(page.getByRole('heading', { name: 'Izin Terlambat & Pulang Cepat', level: 1 })).toBeVisible()

  const createPermit = async (type: 'LATE_ARRIVAL' | 'EARLY_LEAVE', time: string, reason: string) => {
    await page.getByTestId('attendance-permit-create').click()
    await page.getByTestId('attendance-permit-work-date').fill(TEST_DATE)
    await page.getByTestId('attendance-permit-type').selectOption(type)
    await page.getByTestId('attendance-permit-time').fill(time)
    await page.getByTestId('attendance-permit-reason').fill(reason)

    const responsePromise = page.waitForResponse(
      (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/attendance/permits',
    )
    await page.getByTestId('attendance-permit-submit').click()
    const response = await responsePromise
    expect(response.status()).toBe(201)
  }

  await createPermit('LATE_ARRIVAL', '18:00', 'E2E izin datang terlambat')
  await createPermit('EARLY_LEAVE', '17:30', 'E2E izin pulang cepat')

  const approvePermit = async (reason: string) => {
    const row = page.getByTestId('attendance-permit-row').filter({ hasText: reason }).first()
    await expect(row).toBeVisible()
    await row.getByTestId('attendance-permit-approve').click()
    await page.getByTestId('attendance-permit-decision-note').fill('Disetujui oleh E2E')
    const responsePromise = page.waitForResponse(
      (response) =>
        response.request().method() === 'POST' &&
        /\/api\/v1\/attendance\/permits\/[^/]+\/decision$/.test(new URL(response.url()).pathname),
    )
    await page.getByTestId('attendance-permit-decision-submit').click()
    const response = await responsePromise
    expect(response.status()).toBe(200)
  }

  await approvePermit('E2E izin datang terlambat')
  await approvePermit('E2E izin pulang cepat')

  // ---------------------------------------------------------- daily summary
  await page.goto('/attendance/daily')
  await page.getByTestId('attendance-daily-date-from').fill(TEST_DATE)
  await page.getByTestId('attendance-daily-date-to').fill(TEST_DATE)
  await page.getByTestId('attendance-apply-filter').click()

  const dailyRow = page.locator('table tbody tr').filter({ hasText: 'dr. Nadya' }).first()
  await expect(dailyRow).toContainText('Izin Datang Terlambat')
  await expect(dailyRow).toContainText('Izin Pulang Cepat')
  await expect(dailyRow).toContainText('Terizin 3 jam 30 menit')
  await expect(dailyRow).toContainText('Terizin 4 jam 2 menit')
  await expect(dailyRow).toContainText('Hadir')

  // -------------------------------------------------------- monthly summary
  await page.goto('/attendance/monthly')
  const generatePromise = page.waitForResponse(
    (response) =>
      response.request().method() === 'POST' &&
      new URL(response.url()).pathname === '/api/v1/attendance/monthly-summaries/generate',
  )
  await page.getByTestId('attendance-monthly-generate').click()
  const generateResponse = await generatePromise
  expect(generateResponse.status()).toBe(200)

  await page.getByPlaceholder('Nama atau nomor karyawan').fill('Nadya')
  await page.getByTestId('attendance-apply-filter').click()
  const monthlyRow = page.locator('table tbody tr').filter({ hasText: 'dr. Nadya' }).first()
  await expect(monthlyRow.getByTestId('monthly-excused-late')).toHaveText('210 menit')
  await expect(monthlyRow.getByTestId('monthly-excused-early')).toHaveText('242 menit')
  await expect(monthlyRow.getByTestId('monthly-permit-count')).toHaveText('1')

  // ------------------------------------------------------------------ audit
  await page.goto('/attendance/audit-logs')
  await page.getByTestId('attendance-audit-entity').selectOption('ATTENDANCE_PERMIT')
  await page.getByTestId('attendance-audit-action').selectOption('APPROVED')
  await page.getByTestId('attendance-apply-filter').click()

  const auditCard = page.getByTestId('attendance-audit-card').first()
  await expect(auditCard).toBeVisible()
  await expect(auditCard).toContainText('Izin Terlambat / Pulang Cepat')
  await expect(auditCard).toContainText('Disetujui')
  await expect(auditCard).toContainText('Sebelum:')
  await expect(auditCard).toContainText('Sesudah:')

  const bodyText = await page.locator('main').innerText()
  expect(bodyText).not.toContain('_')
  expect(bodyText).not.toMatch(UUID_PATTERN)
})
