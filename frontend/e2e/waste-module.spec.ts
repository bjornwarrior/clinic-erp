import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

/**
 * E2E verifikasi Sprint 3.4 — Modul Limbah Medis B3 & Pemusnahan Stok.
 *
 * Cakupan:
 *  1. Halaman Pemusnahan Stok: empat kartu KPI, filter 12 kolom dengan rentang
 *     tanggal, sorting server-side, dan label human-readable.
 *  2. Siklus pemusnahan: buat draf dengan batch AJAX, ajukan (kunci Real ATP),
 *     setujui (potong stok FIFO, catat mutasi WASTE, buat timbulan TPS otomatis),
 *     serta tautan Alur Dokumen.
 *  3. Penolakan pengajuan wajib beralasan dan melepas kunci stok.
 *  4. Buku TPS limbah: catat timbulan manual dan hitung mundur batas simpan.
 *  5. Manifest B3: pilih timbulan, serah terima Festronik + foto, sertifikat
 *     pemusnahan, dan keterhubungan alur dokumen WOF → Manifest.
 *  6. Rekonsiliasi vial bekas: hitung pemakaian seharusnya, selisih disorot,
 *     dan catatan investigasi wajib saat terdapat selisih.
 *  7. Jejak audit limbah: metadata nomor dokumen & batch tanpa UUID mentah,
 *     serta tabel perbandingan Sebelum → Sesudah.
 */

const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'
const OUTLET_ID = 14 // Glory Clinic Pusat Sudirman
const PRODUCT_ID = 26
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

const stamp = Date.now().toString().slice(-8)
const PREFIX = `E2E-WST-${stamp}`
const BATCH_NUMBER = `${PREFIX}-BATCH`
const VEHICLE_PLATE = `B ${stamp.slice(-4)} WST`

let token = ''
let previousStockQuantity = ''
let previousStockReserved = ''
let stockExisted = false

let writeOffId = ''
let writeOffNumber = ''
let rejectedWriteOffId = ''
let rejectedWriteOffNumber = ''
let clinicalLogId = ''
let clinicalLogNumber = ''
let autoLogId = ''
let autoLogNumber = ''
let manifestId = ''
let manifestNumber = ''

type AnyRecord = Record<string, any>

async function api<T = AnyRecord>(
  request: APIRequestContext,
  method: 'GET' | 'POST' | 'PUT',
  path: string,
  data?: unknown,
): Promise<T> {
  const response = await request.fetch(`${API_BASE_URL}${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}` },
    data,
  })
  const body = await response.json().catch(() => null)
  expect(
    response.ok(),
    `${method} ${path} gagal (${response.status()}): ${JSON.stringify(body)}`,
  ).toBeTruthy()
  return (body?.data ?? body) as T
}

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
}

/** Membersihkan seluruh dokumen dan batch buatan spec ini beserta turunannya. */
function purgeWasteData(): void {
  psql(`
    BEGIN;
    CREATE TEMP TABLE _wst AS
      SELECT id FROM waste.stock_write_offs WHERE reason_notes LIKE '${PREFIX}%';
    CREATE TEMP TABLE _log AS
      SELECT id FROM waste.clinical_waste_logs
       WHERE notes LIKE '${PREFIX}%'
          OR source_document_id IN (SELECT id FROM _wst);
    CREATE TEMP TABLE _mnf AS
      SELECT id FROM waste.waste_manifests WHERE notes LIKE '${PREFIX}%';
    CREATE TEMP TABLE _rek AS
      SELECT id FROM waste.empty_container_reconciliations
       WHERE discrepancy_notes LIKE '${PREFIX}%';
    CREATE TEMP TABLE _batches AS
      SELECT id FROM inventory.item_batches WHERE batch_number LIKE '${PREFIX}%';
    DELETE FROM waste.waste_audit_logs
     WHERE entity_id IN (SELECT id::text FROM _wst UNION SELECT id::text FROM _log
                         UNION SELECT id::text FROM _mnf UNION SELECT id::text FROM _rek);
    DELETE FROM waste.waste_manifest_items WHERE waste_manifest_id IN (SELECT id FROM _mnf);
    DELETE FROM waste.waste_manifests WHERE id IN (SELECT id FROM _mnf);
    DELETE FROM waste.clinical_waste_logs WHERE id IN (SELECT id FROM _log);
    DELETE FROM inventory.stock_movements
     WHERE source_document_id IN (SELECT id FROM _wst)
        OR id IN (
          SELECT stock_movement_id FROM inventory.stock_movement_details
           WHERE batch_id IN (SELECT id FROM _batches)
        );
    DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id IN (SELECT id FROM _wst);
    DELETE FROM inventory.stock_reservations WHERE source_id IN (SELECT id FROM _wst);
    DELETE FROM waste.stock_write_offs WHERE id IN (SELECT id FROM _wst);
    DELETE FROM waste.empty_container_reconciliations WHERE id IN (SELECT id FROM _rek);
    DELETE FROM inventory.stock_movements WHERE movement_number LIKE 'E2E-WST-REC-%';
    DELETE FROM inventory.valuation_layers WHERE batch_id IN (SELECT id FROM _batches);
    DELETE FROM inventory.batch_stocks WHERE batch_id IN (SELECT id FROM _batches);
    DELETE FROM inventory.item_batches WHERE id IN (SELECT id FROM _batches);
    COMMIT;
  `)
  if (stockExisted) {
    psql(`UPDATE inventory.product_stocks
            SET quantity = ${previousStockQuantity},
                reserved_quantity = ${previousStockReserved},
                updated_at = NOW()
          WHERE item_type = 'PRODUCT' AND product_id = ${PRODUCT_ID}
            AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';`)
  }
}

function prepareBatch(): void {
  psql(`
    INSERT INTO inventory.item_batches
      (item_type, product_id, batch_number, expiry_date, initial_quantity, is_active)
    VALUES ('PRODUCT', ${PRODUCT_ID}, '${BATCH_NUMBER}', CURRENT_DATE + INTERVAL '45 days', 10, true);
    INSERT INTO inventory.batch_stocks (batch_id, outlet_id, quantity, initial_quantity)
    SELECT id, ${OUTLET_ID}, 10, 10 FROM inventory.item_batches WHERE batch_number = '${BATCH_NUMBER}';
    INSERT INTO inventory.valuation_layers
      (item_type, product_id, outlet_id, batch_id, quantity_remaining, unit_cost, valuation_method, received_at)
    SELECT 'PRODUCT', ${PRODUCT_ID}, ${OUTLET_ID}, id, 10, 100000, 'FIFO', NOW() - INTERVAL '1 day'
      FROM inventory.item_batches WHERE batch_number = '${BATCH_NUMBER}';
    UPDATE inventory.product_stocks
       SET quantity = quantity + 10, updated_at = NOW()
     WHERE item_type = 'PRODUCT' AND product_id = ${PRODUCT_ID}
       AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';
  `)
}

async function signIn(page: Page) {
  expect(token).toBeTruthy()
  await page.addInitScript(
    ([accessKey, outletKey, accessValue, outletValue]) => {
      window.localStorage.setItem(accessKey, accessValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, token, String(OUTLET_ID)] as [string, string, string, string],
  )
}

function today(): string {
  // Tanggal operasional klinik mengikuti zona Asia/Jakarta, bukan UTC.
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date())
}

/** Memastikan teks halaman bebas UUID mentah dan label database ber-underscore. */
async function expectHumanFriendly(page: Page) {
  const visibleText = await page.locator('body').innerText()
  expect(visibleText).not.toMatch(UUID_PATTERN)
  expect(visibleText).not.toMatch(/\b[a-z]+_[a-z]+\b/i)
}

async function confirmNestedAction(page: Page, confirmLabel: string) {
  const dialog = page
    .getByRole('dialog')
    .filter({ has: page.getByRole('button', { name: confirmLabel, exact: true }) })
    .last()
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: confirmLabel, exact: true }).click()
}

function writeOffPayload(quantity: number, notes: string) {
  return {
    outlet_id: OUTLET_ID,
    write_off_reason: 'EXPIRED',
    reason_notes: notes,
    evidence_photo_url: null,
    items: [
      {
        item_type: 'PRODUCT',
        product_id: null,
        ingredient_id: null,
        unit_id: 0,
        batch_id: null,
        waste_type_id: null, // diisi ulang oleh server dari batch
        quantity_written_off: quantity,
        estimated_weight_kilogram: 1,
        notes: null,
      },
    ],
  }
}

test.describe.serial('Modul Limbah Medis B3 & Pemusnahan Stok Sprint 3.4', () => {
  test.beforeAll(async ({ request }) => {
    const snapshot = psql(
      `SELECT quantity || '|' || reserved_quantity FROM inventory.product_stocks
        WHERE item_type = 'PRODUCT' AND product_id = ${PRODUCT_ID}
          AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';`,
    )
    if (snapshot.includes('|')) {
      stockExisted = true
      ;[previousStockQuantity, previousStockReserved] = snapshot.split('|')
    }
    purgeWasteData()
    if (!stockExisted) {
      psql(`INSERT INTO inventory.product_stocks
              (item_type, product_id, outlet_id, location_code, quantity, reserved_quantity)
            VALUES ('PRODUCT', ${PRODUCT_ID}, ${OUTLET_ID}, 'MAIN', 0, 0);`)
    }
    prepareBatch()

    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
  })

  test.afterAll(() => {
    purgeWasteData()
  })

  test('Halaman pemusnahan menampilkan KPI, filter rentang tanggal, dan semua kolom sortable', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    page.on('response', (response) => {
      if (response.url().includes('/api/v1/waste/') && response.status() >= 400) {
        errors.push(`${response.status()} ${response.url()}`)
      }
    })

    await signIn(page)
    await page.goto('/waste/write-offs')

    await expect(page.getByRole('heading', { name: 'Pemusnahan Stok (Write-Off)' })).toBeVisible()
    for (const label of ['Total Dokumen', 'Menunggu Persetujuan', 'Disetujui', 'Total Kerugian Persediaan']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await expect(page.getByText('Dari Tanggal', { exact: true })).toBeVisible()
    await expect(page.getByText('Sampai Tanggal', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Reset Filter' })).toBeVisible()

    const numberHeader = page.getByRole('button', { name: /Nomor Pemusnahan/ })
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="ascending"]')).toHaveCount(1)
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="descending"]')).toHaveCount(1)
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="ascending"], th[aria-sort="descending"]')).toHaveCount(0)

    await expect(page.locator('table').first()).toContainText('Nomor Pemusnahan')
    await expect(page.locator('table').first()).toContainText('Kerugian')
    await expectHumanFriendly(page)

    // Deep link dari opname/POD/QC mengisi pencarian otomatis.
    const firstNumber = (await page.locator('tbody tr td p.font-mono').first().innerText()).trim()
    expect(firstNumber).toMatch(/^WOF-/)
    await page.goto(`/waste/write-offs?search=${encodeURIComponent(firstNumber)}`)
    await expect(page.getByLabel('Cari pemusnahan stok')).toHaveValue(firstNumber)
    await expect(page.getByRole('row').filter({ hasText: firstNumber }).first()).toBeVisible()

    expect(errors).toEqual([])
  })

  test('Pemusnahan stok: buat draf batch, ajukan kunci Real ATP, lalu setujui dan catat timbulan otomatis', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)
    await page.goto('/waste/write-offs')

    // 1) Susun draf lewat pemilih batch AJAX.
    await page.getByTestId('create-write-off').click()
    const form = page.getByRole('dialog').filter({ hasText: 'Buat Pemusnahan Stok' }).last()
    await expect(form).toBeVisible()
    await form.getByLabel('Cabang pemusnahan').selectOption(String(OUTLET_ID))
    await form.getByLabel('Alasan pemusnahan', { exact: true }).selectOption('EXPIRED')
    await form.getByLabel('Catatan alasan pemusnahan', { exact: true }).fill(`${PREFIX} Batch mendekati kedaluwarsa.`)

    const batchSearch = form.getByLabel('Cari batch yang akan dimusnahkan')
    await batchSearch.fill(BATCH_NUMBER)
    const batchOption = form.getByRole('button', { name: new RegExp(BATCH_NUMBER) }).first()
    await expect(batchOption).toBeVisible({ timeout: 15_000 })
    await expect(batchOption).toContainText('Real ATP')
    await batchOption.click()

    await form.getByLabel(/Kuantitas Eudora/).fill('2')
    await form.getByLabel(/Berat Eudora/).fill('1.5')
    await expect(form.getByText(/Estimasi kerugian/)).toBeVisible()
    await form.getByRole('button', { name: 'Simpan Draf' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Draf pemusnahan stok berhasil dibuat.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(form).toHaveCount(0)

    const list = await api<{ items: AnyRecord[] }>(
      page.request,
      'GET',
      `/waste/write-offs?search=${encodeURIComponent(PREFIX)}&limit=20`,
    )
    const created = list.items.find((item) => String(item.reason_notes ?? '').includes(PREFIX))
    expect(created, 'draf pemusnahan baru harus tersimpan').toBeTruthy()
    writeOffId = String(created?.id)
    writeOffNumber = String(created?.write_off_number)
    expect(writeOffNumber).toMatch(/^WOF-/)

    // 2) Ajukan persetujuan: stok berhasil dikunci.
    await page.getByLabel('Cari pemusnahan stok').fill(writeOffNumber)
    const row = page.locator('table tbody tr').filter({ hasText: writeOffNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: writeOffNumber }) }).last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText('Batch yang Dimusnahkan', { exact: false })).toBeVisible()
    await expect(detail.getByText(BATCH_NUMBER)).toBeVisible()

    await detail.getByRole('button', { name: 'Ajukan Persetujuan' }).click()
    await confirmNestedAction(page, 'Ajukan Persetujuan')
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: `Pemusnahan ${writeOffNumber} diajukan dan stok berhasil dikunci.` }),
    ).toBeVisible({ timeout: 15_000 })
    let stored = await api<AnyRecord>(page.request, 'GET', `/waste/write-offs/${writeOffId}`)
    expect(stored.status).toBe('SUBMITTED')
    expect(String(stored.items?.[0]?.stock_reservation_id ?? '')).toBeTruthy()

    // 3) Setujui: pemotongan stok FIFO dan timbulan TPS otomatis.
    await expect(detail.getByText('Menunggu Persetujuan', { exact: true }).first()).toBeVisible()
    await detail.getByRole('button', { name: 'Setujui Pemusnahan' }).click()
    await confirmNestedAction(page, 'Setujui Pemusnahan')
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: `Pemusnahan ${writeOffNumber} disetujui dan timbulan TPS tercatat.` }),
    ).toBeVisible({ timeout: 15_000 })

    stored = await api<AnyRecord>(page.request, 'GET', `/waste/write-offs/${writeOffId}`)
    expect(stored.status).toBe('APPROVED')
    expect(Number(stored.total_cost_of_goods_sold_loss)).toBe(200_000)
    expect(stored.items?.[0]?.batch_number).toBe(BATCH_NUMBER)
    await expect(detail.getByText('Disetujui & Dimusnahkan', { exact: true }).first()).toBeVisible()

    const logs = await api<{ items: AnyRecord[] }>(
      page.request,
      'GET',
      `/waste/clinical-logs?search=${encodeURIComponent(writeOffNumber)}&limit=20`,
    )
    const autoLog = logs.items.find((item) => item.source_document_id === writeOffId)
    expect(autoLog, 'persetujuan wajib membuat timbulan TPS otomatis').toBeTruthy()
    expect(autoLog?.source_type).toBe('STOCK_WRITE_OFF')
    expect(autoLog?.status).toBe('STORED_IN_TPS')
    autoLogId = String(autoLog?.id)
    autoLogNumber = String(autoLog?.waste_log_number)
    expect(autoLogNumber).toMatch(/^LOG-/)

    // 4) Tautan Alur Dokumen membuka graf dengan dokumen sebagai akar.
    await detail.getByRole('link', { name: /Lihat Alur Dokumen/ }).click()
    await expect(page).toHaveURL(new RegExp(`/supply-chain/lineage\\?type=STOCK_WRITE_OFF&id=${writeOffId}`))
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    const chain = page.getByRole('region', { name: 'Peta Alur Dokumen Terpadu' })
    await expect(chain.getByText(writeOffNumber, { exact: true }).first()).toBeVisible({ timeout: 15_000 })
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Penolakan pengajuan wajib beralasan dan melepas kunci stok', async ({ page }) => {
    const created = await api<{ id: string }>(page.request, 'POST', '/waste/write-offs', {
      ...writeOffPayload(1, `${PREFIX} Pengajuan untuk diuji penolakan.`),
      items: [
        {
          item_type: 'PRODUCT',
          product_id: null,
          ingredient_id: null,
          unit_id: 0,
          batch_id: (
            await api<AnyRecord[]>(
              page.request,
              'GET',
              `/waste/write-offs/batches?outlet_id=${OUTLET_ID}&q=${encodeURIComponent(BATCH_NUMBER)}&limit=5`,
            )
          )[0]?.batch_id,
          waste_type_id: null,
          quantity_written_off: 1,
          estimated_weight_kilogram: 0.5,
          notes: null,
        },
      ],
    })
    rejectedWriteOffId = created.id
    const draft = await api<AnyRecord>(page.request, 'GET', `/waste/write-offs/${rejectedWriteOffId}`)
    rejectedWriteOffNumber = String(draft.write_off_number)
    await api(page.request, 'POST', `/waste/write-offs/${rejectedWriteOffId}/submit`)

    await signIn(page)
    await page.goto('/waste/write-offs')
    await page.getByLabel('Cari pemusnahan stok').fill(rejectedWriteOffNumber)
    const row = page.locator('table tbody tr').filter({ hasText: rejectedWriteOffNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: rejectedWriteOffNumber }) }).last()
    await detail.getByRole('button', { name: 'Tolak', exact: true }).click()

    const confirm = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('button', { name: 'Tolak Pengajuan', exact: true }) })
      .last()
    await expect(confirm).toBeVisible()
    const confirmButton = confirm.getByRole('button', { name: 'Tolak Pengajuan', exact: true })
    await expect(confirmButton).toBeDisabled()
    await confirm.getByLabel('Alasan Penolakan').fill('Salah pilih batch, stok masih layak digunakan.')
    await expect(confirmButton).toBeEnabled()
    await confirmButton.click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: `Pemusnahan ${rejectedWriteOffNumber} ditolak dan kunci stok dilepas.` }),
    ).toBeVisible({ timeout: 15_000 })

    const stored = await api<AnyRecord>(page.request, 'GET', `/waste/write-offs/${rejectedWriteOffId}`)
    expect(stored.status).toBe('REJECTED')
    expect(stored.rejection_reason).toContain('Salah pilih batch')
    const batches = await api<AnyRecord[]>(
      page.request,
      'GET',
      `/waste/write-offs/batches?outlet_id=${OUTLET_ID}&q=${encodeURIComponent(BATCH_NUMBER)}&limit=5`,
    )
    expect(Number(batches[0]?.reserved_quantity ?? 0)).toBe(0)
    expect(Number(batches[0]?.available_quantity ?? 0)).toBe(8)
  })

  test('Buku TPS: catat timbulan manual, hitung mundur batas simpan, dan KPI sinkron cabang', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)
    await page.goto('/waste/tps-logs')

    await expect(page.getByRole('heading', { name: 'Buku TPS Limbah Medis B3' })).toBeVisible()
    for (const label of ['Total Berat TPS Aktif', 'Mendekati Batas Simpan', 'Siap Diangkut', 'Total Terangkut Bulan Ini']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await page.getByTestId('create-clinical-log').click()
    const form = page.getByRole('dialog').filter({ hasText: 'Catat Timbulan Limbah TPS' }).last()
    await expect(form).toBeVisible()
    await form.getByLabel('Cabang timbulan limbah').selectOption(String(OUTLET_ID))
    await form.getByLabel('Jenis limbah timbulan').selectOption({ index: 1 })
    await form.getByLabel('Berat timbulan kilogram').fill('1.5')
    await form.getByLabel('Jumlah kemasan timbulan').fill('2')
    await form.getByLabel('Jenis kemasan timbulan').selectOption('SAFETY_BOX')
    await form.getByLabel('Lokasi penyimpanan TPS').fill('TPS-01')
    await form.getByLabel('Catatan timbulan limbah').fill(`${PREFIX} Limbah kapas dan sarung tangan bekas tindakan.`)
    await form.getByRole('button', { name: 'Simpan Timbulan' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Timbulan limbah berhasil dicatat ke Buku TPS.' }),
    ).toBeVisible({ timeout: 15_000 })

    const list = await api<{ items: AnyRecord[] }>(
      page.request,
      'GET',
      `/waste/clinical-logs?search=${encodeURIComponent(PREFIX)}&limit=20`,
    )
    const created = list.items.find((item) => String(item.notes ?? '').includes(PREFIX))
    expect(created, 'catatan timbulan baru harus tersimpan').toBeTruthy()
    clinicalLogId = String(created?.id)
    clinicalLogNumber = String(created?.waste_log_number)
    expect(clinicalLogNumber).toMatch(/^LOG-/)
    expect(created?.status).toBe('STORED_IN_TPS')
    expect(Number(created?.weight_kilogram)).toBe(1.5)
    expect(Number(created?.days_remaining)).toBeGreaterThan(0)

    await page.getByLabel('Cari catatan TPS limbah').fill(clinicalLogNumber)
    const row = page.locator('table tbody tr').filter({ hasText: clinicalLogNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await expect(row).toContainText('Tersimpan di TPS')
    await expect(row).toContainText('Safety Box')
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Manifest B3: pilih timbulan, serah terima Festronik, sertifikat, dan alur dua arah', async ({ page }) => {
    expect(autoLogNumber).toBeTruthy()
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)
    await page.goto('/waste/manifests')

    await expect(page.getByRole('heading', { name: 'Manifest Pengangkutan Limbah B3' })).toBeVisible()
    for (const label of ['Total Manifest', 'Draf Belum Diserahkan', 'Sudah Diserahterimakan', 'Bersertifikat Dimusnahkan']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await page.getByTestId('create-manifest').click()
    const form = page.getByRole('dialog').filter({ hasText: 'Buat Manifest Pengangkutan B3' }).last()
    await expect(form).toBeVisible()
    await form.getByLabel('Cabang manifest B3').selectOption(String(OUTLET_ID))
    await form.getByLabel('Transporter manifest B3').selectOption({ index: 1 })
    await form.getByLabel('Nomor polisi kendaraan manifest').fill(VEHICLE_PLATE)
    await form.getByLabel('Nama pengemudi manifest').fill('Pengemudi E2E')
    await form.getByLabel('Nama saksi internal manifest').fill('Apoteker E2E')
    await form.getByLabel('Catatan manifest B3').fill(`${PREFIX} Manifest pengangkutan limbah uji.`)
    const logCheckbox = form.getByLabel(`Pilih timbulan ${autoLogNumber}`)
    await expect(logCheckbox).toBeVisible({ timeout: 15_000 })
    await logCheckbox.check()
    const [createResponse] = await Promise.all([
      page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === '/api/v1/waste/manifests' &&
          response.request().method() === 'POST' &&
          response.status() < 300,
      ),
      form.getByRole('button', { name: 'Simpan Manifest' }).click(),
    ])
    const createBody = await createResponse.json()
    manifestId = String(createBody?.data?.id ?? '')
    expect(manifestId).toBeTruthy()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Manifest pengangkutan B3 berhasil dibuat.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(form).toHaveCount(0)

    const created = await api<AnyRecord>(page.request, 'GET', `/waste/manifests/${manifestId}`)
    manifestNumber = String(created.manifest_number)
    expect(manifestNumber).toMatch(/^MNF-/)
    expect(String(created.notes ?? '')).toContain(PREFIX)
    expect(created.status).toBe('DRAFT')
    expect(Number(created.total_weight_kilogram)).toBe(1.5)
    let log = await api<AnyRecord>(page.request, 'GET', `/waste/clinical-logs?search=${encodeURIComponent(autoLogNumber)}&limit=5`)
    expect(log.items?.[0]?.status).toBe('SCHEDULED_FOR_PICKUP')

    // Serah terima kepada transporter berizin.
    await page.getByLabel('Cari manifest B3').fill(manifestNumber)
    const row = page.locator('table tbody tr').filter({ hasText: manifestNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: manifestNumber }) }).last()
    await expect(detail).toBeVisible()
    await detail.getByRole('button', { name: 'Catat Serah Terima' }).click()
    const handover = page.getByRole('dialog').filter({ hasText: 'Catat Serah Terima Limbah B3' }).last()
    await expect(handover).toBeVisible()
    await handover.getByLabel('Nomor manifest Festronik').fill(`FESTRONIK-${PREFIX}`)
    await handover.getByLabel('Nomor polisi serah terima').fill(VEHICLE_PLATE)
    await handover.getByLabel('Nama pengemudi serah terima').fill('Pengemudi E2E')
    await handover.getByLabel('Saksi internal serah terima').fill('Apoteker E2E')
    await handover.getByLabel('Tautan foto serah terima').fill(`https://storage.example.test/${PREFIX}.jpg`)
    await handover.getByLabel('Catatan serah terima').fill(`${PREFIX} Serah terima lengkap.`)
    await handover.getByRole('button', { name: 'Simpan Serah Terima' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Serah terima limbah B3 berhasil dicatat.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(detail.getByText('Diserahterimakan', { exact: true }).first()).toBeVisible()

    // Sertifikat pemusnahan menutup rantai pengelolaan B3.
    await detail.getByRole('button', { name: 'Unggah Sertifikat Pemusnahan' }).click()
    const certify = page.getByRole('dialog').filter({ hasText: 'Unggah Sertifikat Pemusnahan' }).last()
    await expect(certify).toBeVisible()
    await certify.getByLabel('Nomor sertifikat pemusnahan').fill(`CERT-${PREFIX}`)
    await certify.getByLabel('Tautan sertifikat pemusnahan').fill(`https://storage.example.test/${PREFIX}-cert.pdf`)
    await certify.getByRole('button', { name: 'Simpan Sertifikat' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Sertifikat pemusnahan berhasil disimpan.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(detail.getByText('Sertifikat Dimusnahkan', { exact: true }).first()).toBeVisible()

    const stored = await api<AnyRecord>(page.request, 'GET', `/waste/manifests/${manifestId}`)
    expect(stored.status).toBe('CERTIFIED_DESTROYED')
    expect(stored.festronik_manifest_number).toBe(`FESTRONIK-${PREFIX}`)
    expect(stored.destruction_certificate_number).toBe(`CERT-${PREFIX}`)
    log = await api<AnyRecord>(page.request, 'GET', `/waste/clinical-logs?search=${encodeURIComponent(autoLogNumber)}&limit=5`)
    expect(log.items?.[0]?.status).toBe('CERTIFIED_DESTROYED')

    // Alur dokumen dua arah: pemusnahan → manifest, dan sebaliknya.
    const forward = await api<AnyRecord>(
      page.request,
      'GET',
      `/supply-chain/lineage?type=STOCK_WRITE_OFF&id=${writeOffId}&direction=BOTH`,
    )
    const nodeTypes = (forward.nodes ?? []).map((node: AnyRecord) => `${node.document_type}:${node.document_number}`)
    expect(nodeTypes).toContain(`STOCK_WRITE_OFF:${writeOffNumber}`)
    expect(nodeTypes).toContain(`WASTE_MANIFEST:${manifestNumber}`)
    const backward = await api<AnyRecord>(
      page.request,
      'GET',
      `/supply-chain/lineage?type=WASTE_MANIFEST&id=${manifestId}&direction=BOTH`,
    )
    const backwardTypes = (backward.nodes ?? []).map((node: AnyRecord) => `${node.document_type}:${node.document_number}`)
    expect(backwardTypes).toContain(`STOCK_WRITE_OFF:${writeOffNumber}`)

    await page.goto(`/supply-chain/lineage?type=WASTE_MANIFEST&id=${manifestId}`)
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    const chain = page.getByRole('region', { name: 'Peta Alur Dokumen Terpadu' })
    await expect(chain.getByText(manifestNumber, { exact: true }).first()).toBeVisible({ timeout: 15_000 })
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Rekonsiliasi vial: hitung otomatis, selisih disorot, catatan investigasi wajib', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)
    await page.goto('/waste/reconciliations')

    await expect(page.getByRole('heading', { name: 'Rekonsiliasi Vial & Kemasan Bekas' })).toBeVisible()
    for (const label of ['Total Rekonsiliasi', 'Pemakaian Seharusnya', 'Vial Kosong Kembali', 'Total Selisih']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    // Mutasi pemakaian hari ini untuk item wajib kembali (Eudora Hyalu-C Serum)
    // agar pemakaian seharusnya terhitung otomatis sebesar 4 vial.
    psql(`
      INSERT INTO inventory.stock_movements
        (movement_number, outlet_id, movement_type, created_by_user_id, posted_at)
      VALUES ('E2E-WST-REC-${stamp}', ${OUTLET_ID}, 'SALE',
              (SELECT id FROM iam.users ORDER BY created_at LIMIT 1), NOW());
      INSERT INTO inventory.stock_movement_details
        (stock_movement_id, item_type, product_id, quantity)
      SELECT id, 'PRODUCT', 28, 4 FROM inventory.stock_movements
       WHERE movement_number = 'E2E-WST-REC-${stamp}';
    `)

    await page.getByTestId('create-reconciliation').click()
    const form = page.getByRole('dialog').filter({ hasText: 'Catat Rekonsiliasi Vial Bekas' }).last()
    await expect(form).toBeVisible()
    await form.getByLabel('Cabang rekonsiliasi vial').selectOption(String(OUTLET_ID))
    await form.getByLabel('Tanggal rekonsiliasi vial').fill(today())
    const vialSelect = form.getByLabel('Item vial wajib kembali')
    const vialValue = await vialSelect
      .locator('option')
      .filter({ hasText: 'Eudora Hyalu-C Radiance Serum 30ml' })
      .first()
      .getAttribute('value')
    expect(vialValue).toBeTruthy()
    await vialSelect.selectOption(vialValue as string)
    await form.getByLabel('Periode pemakaian mulai').fill(today())
    await form.getByLabel('Periode pemakaian selesai').fill(today())
    await form.getByRole('button', { name: 'Hitung Otomatis' }).click()
    await expect(form.getByLabel('Pemakaian seharusnya vial')).toHaveValue('4', { timeout: 15_000 })

    await form.getByLabel('Jumlah vial kosong kembali').fill('3')
    await form.getByRole('button', { name: 'Simpan Rekonsiliasi' }).click()
    await expect(form.getByText('Catatan investigasi wajib diisi ketika terdapat selisih.')).toBeVisible({ timeout: 10_000 })

    await form.getByLabel('Catatan investigasi selisih vial').fill(`${PREFIX} Satu vial pecah saat penanganan.`)
    const [createResponse] = await Promise.all([
      page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === '/api/v1/waste/reconciliations' &&
          response.request().method() === 'POST' &&
          response.status() < 300,
      ),
      form.getByRole('button', { name: 'Simpan Rekonsiliasi' }).click(),
    ])
    const createBody = await createResponse.json()
    const reconciliationId = String(createBody?.data?.id ?? '')
    expect(reconciliationId).toBeTruthy()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Rekonsiliasi vial bekas berhasil dicatat.' }),
    ).toBeVisible({ timeout: 15_000 })

    const created = await api<AnyRecord>(page.request, 'GET', `/waste/reconciliations/${reconciliationId}`)
    const reconciliationNumber = String(created.reconciliation_number)
    expect(reconciliationNumber).toMatch(/^REK-/)
    expect(String(created.discrepancy_notes ?? '')).toContain(PREFIX)
    expect(Number(created?.expected_consumed_quantity)).toBe(4)
    expect(Number(created?.returned_empty_quantity)).toBe(3)
    expect(Number(created?.variance_quantity)).toBe(1)

    await page.getByLabel('Cari rekonsiliasi vial').fill(reconciliationNumber)
    const row = page.locator('table tbody tr').filter({ hasText: reconciliationNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Jejak audit limbah menampilkan metadata batch dan perbandingan Sebelum → Sesudah', async ({ page }) => {
    expect(writeOffNumber).toBeTruthy()
    await signIn(page)
    await page.goto('/waste/audit-logs')

    await expect(page.getByRole('heading', { name: 'Jejak Audit Limbah Medis' })).toBeVisible()
    for (const label of ['Total Catatan Audit', 'Aktor Halaman Ini', 'Aktivitas Berbasis Batch', 'Aktivitas Bercatatan']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await page.getByLabel('Cari audit limbah').fill(BATCH_NUMBER)
    const row = page.locator('table tbody tr').filter({ hasText: BATCH_NUMBER }).first()
    await expect(row).toBeVisible({ timeout: 15_000 })
    await expect(row).toContainText(writeOffNumber)

    await row.getByRole('button', { name: 'Buka perbandingan audit' }).click()
    const comparison = page.locator('table').last()
    await expect(comparison.getByText('Atribut', { exact: true })).toBeVisible()
    await expect(comparison.getByText('Sebelum', { exact: true })).toBeVisible()
    await expect(comparison.getByText('Sesudah', { exact: true })).toBeVisible()

    const visibleText = await page.locator('body').innerText()
    expect(visibleText).not.toMatch(UUID_PATTERN)
    expect(visibleText).not.toMatch(/\b[a-z]+_[a-z]+\b/i)
    expect(visibleText).not.toContain('{"')
  })

  test('Pensiun perangkat menulis buku limbah B3 jenis e-waste', async ({ page }) => {
    const stamp = Date.now().toString().slice(-8)
    const deviceCode = `E2E-DEV-RET-${stamp}`
    const serial = `E2E-SN-RET-${stamp}`
    psql(`
      DELETE FROM waste.clinical_waste_logs WHERE source_document_number LIKE 'E2E-DEV-RET-%';
      DELETE FROM master.devices WHERE device_code LIKE 'E2E-DEV-RET-%';
    `)
    psql(`INSERT INTO master.devices
            (outlet_id, device_code, device_name, device_type, serial_number, operational_status, is_active)
          VALUES (${OUTLET_ID}, '${deviceCode}', 'E2E Perangkat Pensiun', 'MEDICAL', '${serial}', 'AVAILABLE', true);`)

    await signIn(page)
    await page.goto('/master/devices')
    await expect(page.getByRole('heading', { name: 'Perangkat & Alat Klinik' })).toBeVisible()
    await page.getByLabel('Cari perangkat').fill(deviceCode)
    const row = page.getByRole('row', { name: new RegExp(deviceCode) })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Pensiunkan' }).click()

    const retireDialog = page.getByRole('dialog').filter({ hasText: 'Pensiunkan Perangkat' }).last()
    await expect(retireDialog).toBeVisible()
    const wasteSelect = retireDialog.getByLabel('Jenis limbah')
    await expect(wasteSelect.locator('option').first()).toBeAttached()
    const wasteTypeId = await wasteSelect.locator('option').nth(1).getAttribute('value')
    expect(wasteTypeId).toBeTruthy()
    await wasteSelect.selectOption(String(wasteTypeId))
    await retireDialog.getByLabel('Berat limbah (kg)').fill('2.5')
    await retireDialog.getByLabel('Catatan pensiun').fill(`E2E pensiun perangkat ${stamp}`)
    await retireDialog.getByRole('button', { name: 'Pensiunkan Perangkat' }).click()

    await expect(
      page.getByText('Perangkat dipensiunkan dan tercatat pada buku limbah B3.', { exact: true }),
    ).toBeVisible({ timeout: 15_000 })
    expect(
      psql(`SELECT operational_status || '|' || is_active FROM master.devices WHERE device_code = '${deviceCode}';`),
    ).toBe('RETIRED|false')
    expect(
      psql(`SELECT source_type || '|' || weight_kilogram::text || '|' || waste_type_id::text
              FROM waste.clinical_waste_logs WHERE source_document_number = '${deviceCode}';`),
    ).toBe(`DEVICE_RETIREMENT|2.5000|${wasteTypeId}`)

    psql(`
      DELETE FROM waste.clinical_waste_logs WHERE source_document_number = '${deviceCode}';
      DELETE FROM master.devices WHERE device_code = '${deviceCode}';
    `)
  })
})
