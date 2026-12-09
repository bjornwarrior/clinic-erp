import { expect, request as apiRequest, test, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

/**
 * E2E verification for Sprint 3.1 Inventory + Master Catalog BOM.
 *
 * Covers:
 *  1. Inventory navigation group and four workspace pages for the Inventory
 *     Manager account, with no failing /api/v1/inventory/* responses.
 *  2. Product list filters (RECIPE pill, "Tidak Dijual") and formula version badge.
 *  3. Product recipe tab: saves a new formula version with a mandatory reason
 *     and records it in the version history.
 *  4. Treatment BOM dual item type (INGREDIENT + PRODUCT) rendered human-readable.
 *  5. FEFO: nearest-expiry batch is previewed first and actually consumed by a
 *     manual OUT movement (persisted through the real API + DB).
 *  6. Batch quarantine and reactivation.
 *  7. Inventory audit log renders "Sebelum -> Sesudah" without raw JSON/UUIDs.
 *
 * A dedicated RECIPE product with two batches is created in beforeAll and all
 * mutated rows are removed again in afterAll.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const LOGIN_IDENTIFIER = process.env.E2E_INVENTORY_IDENTIFIER || 'inventory.manager'
const LOGIN_PASSWORD = process.env.E2E_INVENTORY_PASSWORD || 'Glory@2026'
const OUTLET_ID = Number(process.env.E2E_INVENTORY_OUTLET_ID || 14)
const OUTLET_NAME = 'Glory Clinic Pusat Sudirman'
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

const STAMP = Date.now().toString().slice(-8)
const TEST_SKU = `E2E-RCP-${STAMP}`
const TEST_NAME = `E2E Racikan FEFO ${STAMP}`
const BATCH_NEAR = `E2E-BATCH-A-${STAMP}`
const BATCH_FAR = `E2E-BATCH-B-${STAMP}`
const MOVEMENT_REF = `E2E-FEFO-${STAMP}`

let token = ''
let testProductId = 0
let treatmentId = 0
let unitId = 0
let ingredientId = 0
let ingredientName = ''

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function isoDate(offsetDays: number): string {
  const date = new Date()
  date.setDate(date.getDate() + offsetDays)
  return date.toISOString().slice(0, 10)
}

function cleanupTestData() {
  if (!testProductId) return
  psql(`
    DELETE FROM inventory.stock_movement_details
     WHERE stock_movement_id IN (
       SELECT id FROM inventory.stock_movements
        WHERE reference_number = '${MOVEMENT_REF}' OR notes LIKE 'E2E %' OR reference_number LIKE 'E2E-%'
     );
    DELETE FROM inventory.inventory_audit_logs
     WHERE entity_id::text IN (
       SELECT id::text FROM inventory.stock_movements
        WHERE reference_number = '${MOVEMENT_REF}' OR notes LIKE 'E2E %' OR reference_number LIKE 'E2E-%'
       UNION
       SELECT id::text FROM inventory.item_batches WHERE product_id = ${testProductId}
     );
    DELETE FROM inventory.stock_movements
     WHERE reference_number = '${MOVEMENT_REF}' OR notes LIKE 'E2E %' OR reference_number LIKE 'E2E-%';
    DELETE FROM inventory.batch_stocks
     WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.stock_deltas WHERE product_id = ${testProductId};
    DELETE FROM inventory.item_batches WHERE product_id = ${testProductId};
    DELETE FROM inventory.product_stocks WHERE product_id = ${testProductId};
    DELETE FROM logs.product_recipe_histories WHERE product_id = ${testProductId};
    DELETE FROM master.product_recipe_items WHERE product_id = ${testProductId};
    DELETE FROM master.products WHERE id = ${testProductId};
  `)
  testProductId = 0
}

async function signIn(page: Page) {
  if (!token) {
    const response = await page.request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: LOGIN_IDENTIFIER, password: LOGIN_PASSWORD, force_takeover: true },
    })
    if (!response.ok()) {
      throw new Error(`Login gagal: ${response.status()} ${await response.text()}`)
    }
    const body = await response.json()
    const accessToken: string | undefined = body?.data?.access_token
    expect(accessToken, 'access token tidak ditemukan pada respons login').toBeTruthy()
    token = accessToken as string
  }
  await page.addInitScript(
    ([key, value]) => window.localStorage.setItem(key, value),
    [ACCESS_TOKEN_KEY, token] as [string, string],
  )
}

function trackInventoryFailures(page: Page): Array<{ path: string; status: number }> {
  const failures: Array<{ path: string; status: number }> = []
  page.on('response', (response) => {
    const url = new URL(response.url())
    if (!url.pathname.startsWith('/api/v1/inventory/')) return
    if (response.status() >= 400) failures.push({ path: url.pathname, status: response.status() })
  })
  return failures
}

test.beforeAll(async () => {
  cleanupTestData()

  const context = await apiRequest.newContext()
  const login = await context.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier: LOGIN_IDENTIFIER, password: LOGIN_PASSWORD, force_takeover: true },
  })
  const loginBody = await login.json()
  token = loginBody?.data?.access_token
  expect(token, 'Inventory Manager harus dapat login').toBeTruthy()

  unitId = Number(psql(`SELECT id FROM master.units ORDER BY id LIMIT 1;`))
  const ingredient = psql(`SELECT id || '|' || name FROM master.ingredients WHERE code = 'ING-SYRINGE-1CC' LIMIT 1;`)
  const [rawIngredientId, name] = ingredient.split('|')
  ingredientId = Number(rawIngredientId)
  ingredientName = name ?? ''
  treatmentId = Number(psql(`SELECT id FROM master.treatments WHERE code = 'TRT-HYDRA-FACIAL' LIMIT 1;`))
  expect(unitId).toBeGreaterThan(0)
  expect(ingredientId).toBeGreaterThan(0)
  expect(treatmentId).toBeGreaterThan(0)

  const headers = {
    Authorization: `Bearer ${token}`,
    'X-Outlet-ID': String(OUTLET_ID),
  }

  const created = await context.post(`${API_BASE_URL}/master/products`, {
    headers: { ...headers, 'X-Idempotency-Key': `e2e-product-${STAMP}` },
    data: {
      sku: TEST_SKU,
      barcode: null,
      name: TEST_NAME,
      description: 'Fixture E2E Sprint 3.1',
      product_type: 'RECIPE',
      category_id: null,
      brand_id: null,
      unit_id: unitId,
      is_tracked_serial: false,
      is_tracked_batch: true,
      is_recipe: true,
      is_sellable: false,
      requires_prescription: false,
      is_preorder: false,
      preorder_lead_time_days: null,
      min_stock_alert: 2,
      is_active: true,
    },
  })
  expect(created.ok(), `gagal membuat produk uji: ${created.status()} ${await created.text()}`).toBeTruthy()
  const createdBody = await created.json()
  testProductId = Number(createdBody?.data?.id ?? createdBody?.data?.ID ?? 0)
  expect(testProductId).toBeGreaterThan(0)

  const recipe = await context.put(`${API_BASE_URL}/master/products/${testProductId}/recipe`, {
    headers: { ...headers, 'X-Idempotency-Key': `e2e-recipe-${STAMP}` },
    data: {
      reason: 'Formula awal fixture E2E',
      items: [
        {
          ingredient_id: ingredientId,
          quantity: 1,
          unit_id: unitId,
          wastage_percent: 0,
          is_mandatory: true,
          notes: 'Fixture E2E',
          line_number: 1,
        },
      ],
    },
  })
  expect(recipe.ok(), `gagal menyimpan formula uji: ${recipe.status()} ${await recipe.text()}`).toBeTruthy()

  for (const [batchNumber, offsetDays] of [
    [BATCH_NEAR, 20],
    [BATCH_FAR, 200],
  ] as Array<[string, number]>) {
    const opening = await context.post(`${API_BASE_URL}/inventory/stocks/opening-balance`, {
      headers: { ...headers, 'X-Idempotency-Key': `e2e-open-${batchNumber}` },
      data: {
        outlet_id: OUTLET_ID,
        item_type: 'PRODUCT',
        product_id: testProductId,
        quantity: 5,
        unit_cost: 10000,
        batch_number: batchNumber,
        manufactured_date: isoDate(-30),
        expiry_date: isoDate(offsetDays),
        location_code: 'MAIN',
        reorder_point: 2,
        reason: 'E2E opening balance',
      },
    })
    expect(opening.ok(), `gagal membuat batch ${batchNumber}: ${opening.status()} ${await opening.text()}`).toBeTruthy()
  }

  await context.dispose()
})

test.afterAll(() => {
  cleanupTestData()
})

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('Inventory Manager sees the inventory navigation group and every workspace page', async ({ page }) => {
  const failures = trackInventoryFailures(page)
  const routes: Array<{ path: string; heading: string; navLink: string }> = [
    { path: '/inventory/stocks', heading: 'Saldo Stok', navLink: 'Saldo Stok' },
    { path: '/inventory/batches', heading: 'Batch & Kedaluwarsa', navLink: 'Batch & Kedaluwarsa' },
    { path: '/inventory/movements', heading: 'Kartu Stok & Mutasi', navLink: 'Kartu Stok & Mutasi' },
    { path: '/inventory/audit-logs', heading: 'Audit Inventory', navLink: 'Audit Inventory' },
  ]

  for (const route of routes) {
    await page.goto(route.path)
    await expect(page.getByRole('heading', { name: route.heading, exact: true })).toBeVisible()
    await expect(page.getByRole('link', { name: route.navLink, exact: true }).first()).toBeVisible()
    await page.waitForLoadState('networkidle')
  }

  expect(failures, 'tidak boleh ada respons inventory yang gagal').toEqual([])
})

test('product list filters expose RECIPE formula version and non-sellable state', async ({ page }) => {
  await page.goto('/master/products')
  await page.getByRole('button', { name: /Produk Racikan \(RECIPE\)/ }).click()

  await expect(page.getByText('RC-SERUM-VITA', { exact: true })).toBeVisible()
  await expect(page.getByText('Racikan · Formula v2').first()).toBeVisible()

  await page.getByRole('button', { name: /Tidak Dijual/ }).click()
  await expect(page.getByText(TEST_SKU, { exact: true })).toBeVisible()
  await expect(page.getByText(TEST_NAME, { exact: true })).toBeVisible()
  await expect(page.getByText('RC-SERUM-VITA', { exact: true })).toHaveCount(0)
})

test('recipe tab saves a new formula version and appends history', async ({ page }) => {
  await page.goto(`/master/products/${testProductId}`)
  await page.getByRole('button', { name: /Prescription \/ Recipes \(BOM\)/ }).click()

  const currentVersion = Number(psql(`SELECT recipe_version FROM master.products WHERE id = ${testProductId};`))
  const nextVersion = currentVersion + 1
  const formula = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Formula Racikan', exact: true }) })
  await expect(formula).toBeVisible()
  await expect(page.getByText(`v${currentVersion}`, { exact: true })).toBeVisible()
  await expect(formula.locator('select').nth(0)).toHaveValue(String(ingredientId))
  expect(ingredientName.length).toBeGreaterThan(0)

  await formula.locator('input[type="number"]').first().fill('2')
  await page.getByPlaceholder('Contoh: penyesuaian takaran bahan aktif').fill('E2E penyesuaian takaran')
  await page.getByRole('button', { name: `Simpan Formula v${nextVersion}` }).click()

  await expect(page.getByText(`Formula racikan tersimpan sebagai versi ${nextVersion}.`)).toBeVisible()
  await expect(page.getByText(`Versi ${nextVersion}`, { exact: true }).first()).toBeVisible()
  await expect(page.getByText(`v${nextVersion}`, { exact: true })).toBeVisible()

  const version = psql(`SELECT recipe_version FROM master.products WHERE id = ${testProductId};`)
  expect(version).toBe(String(nextVersion))
})

test('treatment BOM renders mixed ingredient and product rows', async ({ page }) => {
  await page.goto(`/master/treatments/${treatmentId}`)
  await page.getByRole('button', { name: /Formularium \(BOM\)/ }).click()

  await expect(page.getByText('Item Produk', { exact: true })).toBeVisible()
  await expect(
    page.locator('span').filter({ hasText: /^Racikan Sunscreen Peptide SPF 50$/ }).first(),
  ).toBeVisible()
  await expect(page.locator('span').filter({ hasText: /^Produk$/ }).first()).toBeVisible()
  await expect(page.locator('span').filter({ hasText: /^Bahan Baku$/ }).first()).toBeVisible()
})

test('FEFO preview and outbound movement consume the nearest-expiry batch', async ({ page }) => {
  await page.goto('/inventory/movements')

  const fefo = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Simulasi Alokasi FEFO', exact: true }) })
  await fefo.locator('select').nth(0).selectOption(String(OUTLET_ID))
  await fefo.locator('select').nth(1).selectOption('PRODUCT')
  await fefo.locator('select').nth(2).selectOption(String(testProductId))
  await fefo.locator('input[type="number"]').first().fill('6')
  await fefo.getByRole('button', { name: 'Hitung' }).click()

  await expect(fefo.getByText('Stok cukup', { exact: true })).toBeVisible()
  const firstAllocation = fefo.locator('tbody tr').first()
  await expect(firstAllocation).toContainText(BATCH_NEAR)
  await expect(firstAllocation.locator('td').nth(2)).toHaveText('5')

  await page.getByRole('button', { name: 'Catat Mutasi' }).click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Mutasi Stok' })
  await expect(dialog).toBeVisible()
  await dialog.locator('select').nth(0).selectOption(String(OUTLET_ID))
  await dialog.locator('select').nth(1).selectOption('SALE')
  await dialog.getByPlaceholder('Contoh: PO-2026-001').fill(MOVEMENT_REF)
  await dialog.locator('select').nth(4).selectOption(String(testProductId))
  await dialog.locator('input[type="number"]').first().fill('6')
  const textareas = dialog.locator('textarea')
  await textareas.nth(0).fill('E2E FEFO movement')
  await textareas.nth(1).fill('E2E FEFO verification')
  await dialog.getByRole('button', { name: 'Simpan Mutasi' }).click()
  await expect(dialog).toHaveCount(0)

  await page.getByPlaceholder('Cari nomor mutasi atau referensi...').fill(MOVEMENT_REF)
  await expect(page.getByText(MOVEMENT_REF, { exact: true }).first()).toBeVisible()

  await page.goto('/inventory/batches')
  await page.getByLabel('Cari batch').fill(`E2E-BATCH`)
  await expect(page.getByText(BATCH_NEAR, { exact: true })).toBeVisible()
  await expect(page.getByText(BATCH_FAR, { exact: true })).toBeVisible()

  const quantities = psql(`
    SELECT string_agg(b.batch_number || ':' || bs.quantity::text, ',' ORDER BY b.batch_number)
      FROM inventory.item_batches b
      JOIN inventory.batch_stocks bs ON bs.batch_id = b.id
     WHERE b.product_id = ${testProductId};
  `)
  expect(quantities).toBe(`${BATCH_NEAR}:0.0000,${BATCH_FAR}:4.0000`)
})

test('batch quarantine and reactivation are persisted', async ({ page }) => {
  await page.goto('/inventory/batches')
  await page.getByRole('button', { name: 'Tampilkan Nonaktif' }).click()
  await page.getByLabel('Cari batch').fill(`E2E-BATCH-B`)

  const row = page.locator('tbody tr').filter({ hasText: BATCH_FAR }).first()
  await expect(row).toBeVisible()
  await row.getByRole('button', { name: 'Karantina' }).click()

  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Karantina Batch' })
  await dialog.locator('textarea').fill('E2E karantina batch')
  await dialog.getByRole('button', { name: 'Karantina Batch' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(row.getByText('Karantina', { exact: true })).toBeVisible()

  await row.getByRole('button', { name: 'Aktifkan' }).click()
  const reactivate = page.locator('div.fixed.inset-0').filter({ hasText: 'Aktifkan Kembali Batch' })
  await reactivate.getByRole('button', { name: 'Aktifkan Batch' }).click()
  await expect(reactivate).toHaveCount(0)
  await expect(row.getByText('Aktif', { exact: true })).toBeVisible()
})

test('inventory audit log shows a human-readable comparison without raw JSON', async ({ page }) => {
  await page.goto('/inventory/audit-logs')
  await page.getByLabel('Filter entitas').selectOption('STOCK_MOVEMENT')
  await page.getByLabel('Cari audit').fill('E2E')
  await page.waitForLoadState('networkidle')

  const card = page.locator('div.space-y-3 > div.rounded-2xl').first()
  await expect(card).toBeVisible()
  await card.getByRole('button').first().click()

  await expect(card.getByText('Sebelum', { exact: true })).toBeVisible()
  await expect(card.getByText('Sesudah', { exact: true })).toBeVisible()
  await expect(card.getByText('Jenis Mutasi', { exact: true })).toBeVisible()

  const text = (await card.innerText()).replace(/\s+/g, ' ')
  expect(text).not.toMatch(UUID_PATTERN)
  expect(text).not.toContain('{"')
})
