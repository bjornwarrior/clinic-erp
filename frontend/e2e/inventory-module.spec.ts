import { expect, request as apiRequest, test, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

/**
 * E2E verification for Sprint 3.1 + Sprint 3.1.1 Inventory.
 *
 * Sprint 3.1 covers:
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
 * Sprint 3.1.1 adds:
 *  8. Stock lot expansion (2 Batch Aktif), dual status, base-unit abbreviations,
 *     inline reorder point edit, and the "Semua Cabang" consolidated view.
 *  9. Unit conversion tab (1 Box = 10 Vial), AJAX item picker in the opening
 *     balance dialog, and a verified +10 Vial stock increment.
 * 10. Uniform 12-column filter grids on all four inventory pages, without
 *     console errors, raw UUIDs, or underscore labels.
 *
 * A dedicated RECIPE product with two batches is created in beforeAll and all
 * mutated rows are removed again in afterAll.
 *
 * Sprint 3.2 adds:
 * 13. Real ATP: locked units reduce availability, the lock indicator opens the
 *     reservation detail modal, and "Lepas Kunci" restores availability.
 * 14. Inter-branch transfer: request → approve (reservation) → ship with courier
 *     (FEFO deduction) → receive with damaged goods recorded as WASTE.
 * 15. Stock opname: physical variance → submit (DIFFERENCE_FOUND) → post the
 *     adjustment so batch stock and the stock card are updated.
 * 16. Valuation: expand FIFO layers and book a landed cost that raises the
 *     inventory asset value per unit.
 * 17. Serial numbers: register a new device serial and move it to SOLD.
 *
 * Inventory Sprint 3.2 refinement adds:
 * 18. Transfer shipping cost captured in the ship dialog is distributed as an
 *     automatic landed cost on receipt (source document "Transfer Antar-Cabang").
 * 19. Batch-specific landed cost only uplifts the chosen batch's valuation
 *     layer, leaving the other batches untouched.
 * 20. Transfer, opname and valuation filter grids use the 12-column layout with
 *     date ranges and server-side sortable headers.
 * 21. The batch page opens scoped to the active outlet (first request already
 *     sends outlet_id) and shows the per-outlet "Sisa / Awal" quantity.
 * 22. Audit Inventory cards show document and batch badges up front, and the
 *     search box filters by either number without raw JSON/UUID/underscore.
 */

const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'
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
const UOM_BATCH = `E2E-UOM-${STAMP}`
const TRANSFER_NOTE = `E2E-TRF-${STAMP}`
const TRANSFER_RECEIPT = `E2E-RESI-${STAMP}`
const OPNAME_NOTE = `E2E-OPN-${STAMP}`
const LANDED_COST_NOTE = `E2E-LC-${STAMP}`
const LANDED_BATCH_NOTE = `E2E-LCB-${STAMP}`
const TRANSFER_SHIPPING_COST = 25000
const BATCH_LANDED_COST = 2000
const NEW_SERIAL = `E2E-SER-${STAMP}`
const TARGET_OUTLET_ID = 15
const TARGET_OUTLET_NAME = 'Glory Clinic Kemang'
const LED_PRODUCT_SKU = 'PRD-LED-MASK'

const numberFormat = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 4 })
const displayNumber = (value: number | string) => numberFormat.format(Number(value))

const FILLER_INGREDIENT_ID = 29
const FILLER_ITEM_CODE = 'ING-FILLER-HA'
const FILLER_SEED_BATCH = 'SEED-ING-FILLER'

let token = ''
let testProductId = 0
let treatmentId = 0
let unitId = 0
let recipeUnitId = 0
let boxUnitId = 0
let ingredientId = 0
let ingredientName = ''
let fillerBaselineQuantity = 0
let fillerOriginalReorderPoint = 0
let fillerOriginalExpiry = ''
let fillerOriginalConversion = { factor: 10, purchase: true, sales: false }

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
}


async function pickMasterOption(
  page: Page,
  testId: string,
  searchText?: string,
  optionText?: string,
  expectedRequestUrlPart?: string,
): Promise<void> {
  const combo = page.getByTestId(testId).getByRole('combobox').first()
  await combo.click()
  if (searchText) {
    const input = page.getByTestId(testId).locator('input[role="combobox"]')
    const searchRequest = expectedRequestUrlPart
      ? page.waitForRequest((req) => {
          if (!req.url().includes(expectedRequestUrlPart)) return false
          try {
            return new URL(req.url()).searchParams.get('search') === searchText
          } catch {
            return false
          }
        })
      : null
    await input.fill(searchText)
    if (searchRequest) await searchRequest
  }
  const option = optionText
    ? page.getByTestId(testId).getByRole('option').filter({ hasText: optionText }).first()
    : page.getByTestId(testId).getByRole('option').first()
  await expect(option).toBeVisible({ timeout: 15_000 })
  await option.click()
}

async function pickOutletById(page: Page, testId: string, outletId: number): Promise<void> {
  const name = psql(`SELECT name FROM master.outlets WHERE id = ${outletId};`)
  await pickMasterOption(page, testId, name, name, '/master/outlets')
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
     )
        OR COALESCE(new_values->>'batch_number', old_values->>'batch_number') IN (
          SELECT batch_number FROM inventory.item_batches WHERE product_id = ${testProductId}
        );
    DELETE FROM inventory.stock_movements
     WHERE reference_number = '${MOVEMENT_REF}' OR notes LIKE 'E2E %' OR reference_number LIKE 'E2E-%';
    DELETE FROM inventory.stock_movement_details
     WHERE product_id = ${testProductId}
        OR batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.stock_transfer_items
     WHERE product_id = ${testProductId}
        OR batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.stock_count_items
     WHERE product_id = ${testProductId}
        OR batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.stock_adjustment_items
     WHERE product_id = ${testProductId}
        OR batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    CREATE TEMP TABLE e2e_product_wofs AS
      SELECT DISTINCT swo.id
        FROM waste.stock_write_offs swo
        JOIN waste.stock_write_off_items swoi ON swoi.stock_write_off_id = swo.id
       WHERE swoi.product_id = ${testProductId}
          OR swoi.batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM waste.waste_manifest_items
     WHERE clinical_waste_log_id IN (
       SELECT id FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM e2e_product_wofs)
     );
    DELETE FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM e2e_product_wofs);
    DELETE FROM waste.waste_audit_logs WHERE entity_id IN (SELECT id::text FROM e2e_product_wofs);
    DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id IN (SELECT id FROM e2e_product_wofs);
    DELETE FROM waste.stock_write_offs WHERE id IN (SELECT id FROM e2e_product_wofs);
    DELETE FROM inventory.stock_reservations
     WHERE product_id = ${testProductId}
        OR batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.item_serial_numbers WHERE product_id = ${testProductId};
    DELETE FROM inventory.cost_adjustments WHERE product_id = ${testProductId};
    DELETE FROM inventory.valuation_layers WHERE product_id = ${testProductId};
    DELETE FROM inventory.stock_deltas WHERE product_id = ${testProductId};
    DELETE FROM inventory.batch_stocks
     WHERE batch_id IN (SELECT id FROM inventory.item_batches WHERE product_id = ${testProductId});
    DELETE FROM inventory.item_batches WHERE product_id = ${testProductId};
    DELETE FROM inventory.product_stocks WHERE product_id = ${testProductId};
    DELETE FROM logs.product_recipe_histories WHERE product_id = ${testProductId};
    DELETE FROM master.product_recipe_items WHERE product_id = ${testProductId};
    DELETE FROM master.products WHERE id = ${testProductId};
  `)
  testProductId = 0
}

/** Removes every Sprint 3.2 fixture created by the E2E scenarios. */
function cleanupSprint32Data() {
  psql(`
    DELETE FROM inventory.stock_movement_details
     WHERE stock_movement_id IN (
       SELECT id FROM inventory.stock_movements
        WHERE reference_number IN (SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}')
     );
    DELETE FROM inventory.stock_deltas
     WHERE source_id IN (
       SELECT id FROM inventory.stock_movements
        WHERE reference_number IN (SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}')
     );
    DELETE FROM inventory.stock_movements
     WHERE reference_number IN (SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}');
    DELETE FROM inventory.inventory_audit_logs
     WHERE entity_id::text IN (
       SELECT id::text FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}'
       UNION SELECT id::text FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}'
       UNION SELECT id::text FROM inventory.stock_adjustments
              WHERE stock_count_id IN (SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}')
     );
    DELETE FROM inventory.stock_reservations
     WHERE source_id IN (SELECT id FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}');
    CREATE TEMP TABLE e2e_transfer_shipments AS
      SELECT shipment_id AS id FROM inventory.stock_transfers
       WHERE notes = '${TRANSFER_NOTE}' AND shipment_id IS NOT NULL;
    CREATE TEMP TABLE e2e_transfer_wofs AS
      SELECT DISTINCT swo.id
        FROM waste.stock_write_offs swo
       WHERE swo.source_document_id IN (SELECT id FROM e2e_transfer_shipments)
          OR swo.source_document_id IN (SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}')
          OR swo.id IN (
            SELECT swoi.stock_write_off_id
              FROM waste.stock_write_off_items swoi
             WHERE swoi.stock_reservation_id IN (
               SELECT id FROM inventory.stock_reservations
                WHERE source_id IN (SELECT id FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}')
             )
          );
    DELETE FROM waste.waste_manifest_items
     WHERE clinical_waste_log_id IN (
       SELECT id FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM e2e_transfer_wofs)
     );
    DELETE FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM e2e_transfer_wofs);
    DELETE FROM waste.waste_audit_logs WHERE entity_id IN (SELECT id::text FROM e2e_transfer_wofs);
    DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id IN (SELECT id FROM e2e_transfer_wofs);
    DELETE FROM waste.stock_write_offs WHERE id IN (SELECT id FROM e2e_transfer_wofs);
    UPDATE inventory.stock_transfers SET shipment_id = NULL WHERE notes = '${TRANSFER_NOTE}';
    DELETE FROM delivery.cost_allocations WHERE shipment_id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM delivery.proof_of_deliveries WHERE shipment_id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM delivery.freight_costs WHERE shipment_id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM delivery.shipment_items WHERE shipment_id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM delivery.delivery_audit_logs WHERE entity_id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM delivery.shipments WHERE id IN (SELECT id FROM e2e_transfer_shipments);
    DELETE FROM inventory.stock_transfer_items
     WHERE stock_transfer_id IN (SELECT id FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}');
    DELETE FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}';
    DELETE FROM inventory.stock_adjustment_items
     WHERE stock_adjustment_id IN (
       SELECT id FROM inventory.stock_adjustments
        WHERE stock_count_id IN (SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}')
     );
    DELETE FROM inventory.stock_adjustments
     WHERE stock_count_id IN (SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}');
    DELETE FROM inventory.stock_count_items
     WHERE stock_count_id IN (SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}');
    DELETE FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}';
    DELETE FROM inventory.cost_adjustments WHERE notes = '${LANDED_COST_NOTE}';
    DELETE FROM inventory.item_serial_numbers WHERE serial_number = '${NEW_SERIAL}';
  `)
}

/** Releases leftover transfer locks on the filler ingredient from prior runs. */
function releaseStaleFillerReservations() {
  psql(`
    UPDATE inventory.stock_reservations
       SET status = 'RELEASED', updated_at = CURRENT_TIMESTAMP
     WHERE status = 'ACTIVE'
       AND item_type = 'INGREDIENT'
       AND ingredient_id = ${FILLER_INGREDIENT_ID}
       AND outlet_id = ${OUTLET_ID}
       AND reference_number <> 'HOLD-KASIR-S32-001';
    UPDATE inventory.product_stocks ps
       SET reserved_quantity = COALESCE((
             SELECT SUM(r.quantity) FROM inventory.stock_reservations r
              WHERE r.status = 'ACTIVE' AND r.ingredient_id = ps.ingredient_id AND r.outlet_id = ps.outlet_id
           ), 0),
           updated_at = CURRENT_TIMESTAMP
     WHERE ps.ingredient_id = ${FILLER_INGREDIENT_ID}
       AND ps.outlet_id = ${OUTLET_ID}
       AND ps.location_code = 'MAIN';
  `)
}

/** Restores the seeded HOLD reservation that the Real ATP scenario releases. */
function restoreFillerReservation() {
  psql(`
    UPDATE inventory.stock_reservations
       SET status = 'ACTIVE', expires_at = NOW() + INTERVAL '2 hours', quantity = 2
     WHERE reference_number = 'HOLD-KASIR-S32-001' AND status <> 'ACTIVE';

    INSERT INTO inventory.stock_reservations
      (item_type, ingredient_id, outlet_id, batch_id, quantity, reservation_type, source_type,
       reference_number, expires_at, status, notes, created_by_user_id)
    SELECT 'INGREDIENT', i.id, ${OUTLET_ID}, b.id, 2, 'HOLD', 'MANUAL',
           'HOLD-KASIR-S32-001', NOW() + INTERVAL '2 hours', 'ACTIVE',
           'Kunci kasir demo Sprint 3.2',
           (SELECT id FROM iam.users WHERE username = '${LOGIN_IDENTIFIER}' LIMIT 1)
      FROM master.ingredients i
      JOIN LATERAL (
        SELECT id FROM inventory.item_batches
         WHERE ingredient_id = i.id
         ORDER BY expiry_date ASC NULLS LAST
         LIMIT 1
      ) b ON true
     WHERE i.code = 'ING-FILLER-HA'
       AND NOT EXISTS (SELECT 1 FROM inventory.stock_reservations WHERE reference_number = 'HOLD-KASIR-S32-001');

    UPDATE inventory.product_stocks ps
       SET reserved_quantity = COALESCE((
             SELECT SUM(r.quantity) FROM inventory.stock_reservations r
              WHERE r.status = 'ACTIVE' AND r.ingredient_id = ps.ingredient_id AND r.outlet_id = ps.outlet_id
           ), 0),
           updated_at = CURRENT_TIMESTAMP
     WHERE ps.ingredient_id = ${FILLER_INGREDIENT_ID}
       AND ps.outlet_id = ${OUTLET_ID}
       AND ps.location_code = 'MAIN';
  `)
}

/** Removes the Sprint 3.1.1 opening-balance fixture and restores seed data. */
function restoreFillerSeedData() {
  if (!fillerOriginalExpiry) return
  psql(`
    DELETE FROM inventory.stock_movement_details
     WHERE stock_movement_id IN (
       SELECT id FROM inventory.stock_movements WHERE notes LIKE 'E2E konversi%'
     )
     OR batch_id IN (
       SELECT id FROM inventory.item_batches
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}'
     );
    DELETE FROM inventory.stock_deltas
     WHERE batch_id IN (
       SELECT id FROM inventory.item_batches
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}'
     );
    DELETE FROM inventory.inventory_audit_logs
     WHERE entity_id::text IN (
       SELECT id::text FROM inventory.item_batches
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}'
     );
    DELETE FROM inventory.stock_movements WHERE notes LIKE 'E2E konversi%';
    DELETE FROM inventory.valuation_layers
     WHERE batch_id IN (
       SELECT id FROM inventory.item_batches
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}'
     );
    DELETE FROM inventory.batch_stocks
     WHERE batch_id IN (
       SELECT id FROM inventory.item_batches
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}'
     );
    DELETE FROM inventory.item_batches
     WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${UOM_BATCH}';

    UPDATE inventory.product_stocks
       SET quantity = ${fillerBaselineQuantity},
           reorder_point = ${fillerOriginalReorderPoint},
           updated_at = CURRENT_TIMESTAMP
     WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID};

    UPDATE inventory.item_batches
       SET expiry_date = '${fillerOriginalExpiry}'
     WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${FILLER_SEED_BATCH}';
  `)

  psql(`
    INSERT INTO master.item_unit_conversions
      (item_type, ingredient_id, from_unit_id, to_unit_id, conversion_factor,
       is_default_purchase, is_default_sales, is_active)
    SELECT 'INGREDIENT', ${FILLER_INGREDIENT_ID}, ${boxUnitId}, unit_id,
           ${fillerOriginalConversion.factor}, ${fillerOriginalConversion.purchase},
           ${fillerOriginalConversion.sales}, true
      FROM master.ingredients WHERE id = ${FILLER_INGREDIENT_ID}
    ON CONFLICT (ingredient_id, from_unit_id)
      WHERE ingredient_id IS NOT NULL AND is_active = true
    DO UPDATE SET conversion_factor = EXCLUDED.conversion_factor,
                  is_default_purchase = EXCLUDED.is_default_purchase,
                  is_default_sales = EXCLUDED.is_default_sales,
                  is_active = true,
                  updated_at = CURRENT_TIMESTAMP;
  `)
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
    ([accessKey, outletKey, accessValue, outletValue]) => {
      window.localStorage.setItem(accessKey, accessValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, token, String(OUTLET_ID)] as [string, string, string, string],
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
  cleanupSprint32Data()
  cleanupTestData()
  releaseStaleFillerReservations()

  const context = await apiRequest.newContext()
  const login = await context.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier: LOGIN_IDENTIFIER, password: LOGIN_PASSWORD, force_takeover: true },
  })
  const loginBody = await login.json()
  token = loginBody?.data?.access_token
  expect(token, 'Inventory Manager harus dapat login').toBeTruthy()

  unitId = Number(psql(`SELECT id FROM master.units ORDER BY id LIMIT 1;`))
  boxUnitId = Number(psql(`SELECT id FROM master.units WHERE code = 'BOX' LIMIT 1;`))
  const ingredient = psql(`SELECT id || '|' || name || '|' || unit_id FROM master.ingredients WHERE code = 'ING-SYRINGE-1CC' LIMIT 1;`)
  const [rawIngredientId, name, rawRecipeUnitId] = ingredient.split('|')
  ingredientId = Number(rawIngredientId)
  ingredientName = name ?? ''
  recipeUnitId = Number(rawRecipeUnitId)
  treatmentId = Number(psql(`SELECT id FROM master.treatments WHERE code = 'TRT-HYDRA-FACIAL' LIMIT 1;`))
  expect(unitId).toBeGreaterThan(0)
  expect(recipeUnitId).toBeGreaterThan(0)
  expect(boxUnitId).toBeGreaterThan(0)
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
          unit_id: recipeUnitId,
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

  // Snapshot and prepare seed data for the Sprint 3.1.1 checks. One FILLER
  // batch is moved into the critical window (<30 days) so the dual status badge
  // can be verified deterministically; everything is restored in afterAll.
  fillerBaselineQuantity = Number(
    psql(`SELECT quantity::text FROM inventory.product_stocks
          WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID};`),
  )
  fillerOriginalReorderPoint = Number(
    psql(`SELECT reorder_point::text FROM inventory.product_stocks
          WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID};`),
  )
  fillerOriginalExpiry = psql(
    `SELECT to_char(expiry_date, 'YYYY-MM-DD') FROM inventory.item_batches
      WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${FILLER_SEED_BATCH}';`,
  )
  const conversionRow = psql(
    `SELECT conversion_factor::text || '|' || is_default_purchase || '|' || is_default_sales
       FROM master.item_unit_conversions
      WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND from_unit_id = ${boxUnitId} AND is_active = true;`,
  )
  if (conversionRow) {
    const [factor, purchase, sales] = conversionRow.split('|')
    fillerOriginalConversion = { factor: Number(factor), purchase: purchase === 't', sales: sales === 't' }
  }

  psql(`UPDATE inventory.item_batches SET expiry_date = '${isoDate(15)}'
        WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND batch_number = '${FILLER_SEED_BATCH}';`)
})

test.afterAll(() => {
  cleanupSprint32Data()
  cleanupTestData()
  restoreFillerSeedData()
  restoreFillerReservation()
})

test.beforeEach(async ({ page }) => {
  await signIn(page)
})

test('Inventory Manager sees the inventory navigation group and every workspace page', async ({ page }) => {
  const failures = trackInventoryFailures(page)
  const routes: Array<{ path: string; heading: string; navLink: string }> = [
    { path: '/inventory/stocks', heading: 'Saldo Stok', navLink: 'Saldo Stok' },
    { path: '/inventory/batches', heading: 'Batch, Kedaluwarsa & Nomor Seri', navLink: 'Batch & Kedaluwarsa' },
    { path: '/inventory/movements', heading: 'Kartu Stok & Mutasi', navLink: 'Kartu Stok & Mutasi' },
    { path: '/inventory/transfers', heading: 'Transfer Antar-Cabang', navLink: 'Transfer Antar-Cabang' },
    { path: '/inventory/opname', heading: 'Stock Opname & Penyesuaian', navLink: 'Stock Opname' },
    { path: '/inventory/valuation', heading: 'Valuasi Persediaan', navLink: 'Valuasi & HPP' },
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

test('stock page expands active lots, shows a single status badge, and edits the reorder point', async ({ page }) => {
  await page.goto('/inventory/stocks')
  await page.getByLabel('Cari stok').fill(FILLER_ITEM_CODE)
  await page.waitForLoadState('networkidle')

  const row = page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(row).toBeVisible()
  await expect(row).toContainText('2 Batch Aktif')
  await expect(row).toContainText('18 VIAL')
  // The most urgent status is rendered as exactly one badge.
  await expect(row.getByTestId('stock-status-badge')).toHaveCount(1)
  await expect(row.getByTestId('stock-status-badge')).toHaveText('Batch Kritis ED')

  await row.getByRole('button', { name: 'Buka rincian lot' }).click()
  await expect(page.getByText('BTH-30910', { exact: true })).toBeVisible()
  await expect(page.getByText(FILLER_SEED_BATCH, { exact: true })).toBeVisible()
  await expect(page.getByText('#1', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('#2', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('Kritis (< 30 hari)', { exact: true }).first()).toBeVisible()

  await row.getByRole('button', { name: /Edit batas minimum/i }).click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Edit Batas Minimum' })
  await expect(dialog).toBeVisible()
  await dialog.locator('input[type="number"]').first().fill('9')
  await dialog.locator('textarea').fill('E2E batas minimum')
  await dialog.getByRole('button', { name: 'Simpan Batas Minimum' }).click()
  await expect(dialog).toHaveCount(0)

  const reorderPoint = psql(
    `SELECT reorder_point::text FROM inventory.product_stocks
      WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID};`,
  )
  expect(Number(reorderPoint)).toBe(9)

  // Switching the outlet filter to "Semua Cabang" must render a consolidated
  // row with an expandable per-outlet breakdown.
  await page.getByLabel('Filter cabang').selectOption('')
  await page.waitForLoadState('networkidle')
  const consolidatedRow = page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(consolidatedRow).toContainText('Semua Cabang')
  await consolidatedRow.getByRole('button', { name: /Cabang$/ }).click()
  await expect(page.getByRole('cell', { name: OUTLET_NAME, exact: true }).first()).toBeVisible()
})

test('stock status badge is single, expiry urgency filters rows, and headers sort asc/desc', async ({ page }) => {
  const failures = trackInventoryFailures(page)
  await page.goto('/inventory/stocks')
  await page.getByLabel('Cari stok').fill(FILLER_ITEM_CODE)
  await page.waitForLoadState('networkidle')

  const row = page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(row).toBeVisible()
  await expect(row.getByTestId('stock-status-badge')).toHaveCount(1)

  // No rendered stock row may show more than one status badge.
  const badgeCounts = await page
    .locator('tbody tr')
    .evaluateAll((rows) => rows.map((tr) => tr.querySelectorAll('[data-testid="stock-status-badge"]').length))
  expect(Math.max(0, ...badgeCounts)).toBeLessThanOrEqual(1)

  // Expiry urgency dropdown filters by the batch window.
  const urgency = page.getByLabel('Filter urgensi kedaluwarsa')
  await urgency.selectOption('EXPIRED')
  await page.waitForLoadState('networkidle')
  await expect(page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE })).toHaveCount(0)

  await urgency.selectOption('CRITICAL_30')
  await page.waitForLoadState('networkidle')
  await expect(page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE }).first()).toBeVisible()

  await urgency.selectOption('SAFE_OR_NONE')
  await page.waitForLoadState('networkidle')
  await expect(page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE })).toHaveCount(0)

  // Reset Filter clears the urgency dropdown, the search box, and any sort.
  await page.getByRole('button', { name: 'Reset Filter' }).click()
  await page.waitForLoadState('networkidle')
  await expect(urgency).toHaveValue('')
  await expect(page.getByLabel('Cari stok')).toHaveValue('')

  interface StockSortPayload {
    data: Array<{ quantity: number; nearest_expiry: string | null; status_priority: number }>
  }
  const waitForSortRequest = (query: string) =>
    page.waitForResponse(
      (response) =>
        response.url().includes('/api/v1/inventory/stocks') &&
        response.url().includes('limit=20') &&
        response.url().includes(query),
    )
  const payloadOf = async (response: Awaited<ReturnType<typeof waitForSortRequest>>) =>
    ((await response.json()) as StockSortPayload).data
  const header = (label: string) => page.locator('th').filter({ hasText: label }).first()

  // Saldo: first click ASC, second DESC, third back to the default order.
  let pending = waitForSortRequest('sort_by=quantity&sort_dir=asc')
  await page.getByRole('button', { name: 'Saldo', exact: true }).click()
  let response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Saldo')).toHaveAttribute('aria-sort', 'ascending')
  let quantities = (await payloadOf(response)).map((r) => r.quantity)
  expect(quantities.length).toBeGreaterThan(1)
  expect(quantities).toEqual([...quantities].sort((a, b) => a - b))

  pending = waitForSortRequest('sort_by=quantity&sort_dir=desc')
  await page.getByRole('button', { name: 'Saldo', exact: true }).click()
  response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Saldo')).toHaveAttribute('aria-sort', 'descending')
  quantities = (await payloadOf(response)).map((r) => r.quantity)
  expect(quantities).toEqual([...quantities].sort((a, b) => b - a))

  pending = page.waitForResponse(
    (res) => res.url().includes('/api/v1/inventory/stocks?') && res.url().includes('limit=20') && !res.url().includes('sort_by='),
  )
  await page.getByRole('button', { name: 'Saldo', exact: true }).click()
  await pending
  await page.waitForLoadState('networkidle')
  await expect(header('Saldo')).toHaveAttribute('aria-sort', 'none')

  // Kedaluwarsa Terdekat: ASC/DESC must always push items without an expiry to the bottom.
  pending = waitForSortRequest('sort_by=nearest_expiry_date&sort_dir=asc')
  await page.getByRole('button', { name: 'Kedaluwarsa Terdekat', exact: true }).click()
  response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Kedaluwarsa Terdekat')).toHaveAttribute('aria-sort', 'ascending')
  let expiries = (await payloadOf(response)).map((r) => r.nearest_expiry)
  const presentAsc = expiries.filter((value): value is string => value !== null)
  expect(presentAsc).toEqual([...presentAsc].sort())
  const firstNullAsc = expiries.findIndex((value) => value === null)
  if (firstNullAsc >= 0) expect(expiries.slice(firstNullAsc).every((value) => value === null)).toBeTruthy()

  pending = waitForSortRequest('sort_by=nearest_expiry_date&sort_dir=desc')
  await page.getByRole('button', { name: 'Kedaluwarsa Terdekat', exact: true }).click()
  response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Kedaluwarsa Terdekat')).toHaveAttribute('aria-sort', 'descending')
  expiries = (await payloadOf(response)).map((r) => r.nearest_expiry)
  const presentDesc = expiries.filter((value): value is string => value !== null)
  expect(presentDesc).toEqual([...presentDesc].sort().reverse())
  const firstNullDesc = expiries.findIndex((value) => value === null)
  if (firstNullDesc >= 0) expect(expiries.slice(firstNullDesc).every((value) => value === null)).toBeTruthy()

  // Status: sorted by urgency priority (1 = most urgent).
  pending = waitForSortRequest('sort_by=status_priority&sort_dir=asc')
  await page.getByRole('button', { name: 'Status', exact: true }).click()
  response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Status')).toHaveAttribute('aria-sort', 'ascending')
  const prioritiesAsc = (await payloadOf(response)).map((r) => r.status_priority)
  expect(prioritiesAsc).toEqual([...prioritiesAsc].sort((a, b) => a - b))

  pending = waitForSortRequest('sort_by=status_priority&sort_dir=desc')
  await page.getByRole('button', { name: 'Status', exact: true }).click()
  response = await pending
  expect(response.status()).toBeLessThan(400)
  await page.waitForLoadState('networkidle')
  await expect(header('Status')).toHaveAttribute('aria-sort', 'descending')
  const prioritiesDesc = (await payloadOf(response)).map((r) => r.status_priority)
  expect(prioritiesDesc).toEqual([...prioritiesDesc].sort((a, b) => b - a))

  expect(failures, 'tidak boleh ada respons inventory yang gagal saat sorting/filter').toEqual([])
})

test('unit conversion tab and opening balance picker convert 1 Box into 10 Vial', async ({ page }) => {
  await page.goto(`/master/ingredients/${FILLER_INGREDIENT_ID}`)
  await page.getByRole('button', { name: 'Konversi Satuan' }).click()

  const conversionRow = page.getByRole('row').filter({ hasText: 'BOX' }).filter({ hasText: 'VIAL' }).first()
  await expect(conversionRow).toBeVisible()
  await conversionRow.getByRole('button', { name: 'Nonaktifkan' }).click()

  const deleteDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Nonaktifkan Konversi Satuan' })
  await expect(deleteDialog).toBeVisible()
  await deleteDialog.locator('textarea').fill('E2E reset konversi satuan')
  await deleteDialog.getByRole('button', { name: 'Nonaktifkan Konversi' }).click()
  await expect(deleteDialog).toHaveCount(0)

  const addSection = page
    .locator('section')
    .filter({ has: page.getByRole('heading', { name: 'Tambah Konversi Satuan', exact: true }) })
  await expect(addSection).toBeVisible()
  await addSection.locator('select').first().selectOption(String(boxUnitId))
  await addSection.locator('input[type="number"]').first().fill('10')
  await addSection.getByRole('switch', { name: 'Default Pembelian' }).click()
  await addSection.locator('textarea').fill('E2E 1 Box = 10 Vial')
  await addSection.getByRole('button', { name: 'Tambah Konversi' }).click()

  const recreatedRow = page.getByRole('row').filter({ hasText: 'BOX' }).filter({ hasText: '10' }).first()
  await expect(recreatedRow).toBeVisible()
  const factor = psql(
    `SELECT conversion_factor::text FROM master.item_unit_conversions
      WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND from_unit_id = ${boxUnitId} AND is_active = true;`,
  )
  expect(Number(factor)).toBe(10)

  await page.goto('/inventory/stocks')
  await page.getByRole('button', { name: 'Catat Saldo Awal' }).first().click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Saldo Awal' })
  await expect(dialog).toBeVisible()
  await dialog.locator('select').nth(0).selectOption(String(OUTLET_ID))
  await dialog.locator('select').nth(1).selectOption('INGREDIENT')

  await dialog.getByLabel('Cari item saldo awal').fill(FILLER_ITEM_CODE)
  const option = page.getByRole('option').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(option).toBeVisible()
  await option.click()

  await dialog.locator('input[type="number"]').first().fill('1')
  await dialog.locator('select').nth(2).selectOption(String(boxUnitId))
  await expect(dialog.getByText('10 VIAL', { exact: true })).toBeVisible()
  await dialog.getByPlaceholder('Contoh: BTH-2026-001').fill(UOM_BATCH)
  await dialog.locator('textarea').fill('E2E konversi Box ke satuan dasar')
  await dialog.getByRole('button', { name: 'Simpan Saldo Awal' }).click()
  await expect(dialog).toHaveCount(0)

  const batchQuantity = psql(
    `SELECT bs.quantity::text FROM inventory.batch_stocks bs
       JOIN inventory.item_batches b ON b.id = bs.batch_id
      WHERE b.ingredient_id = ${FILLER_INGREDIENT_ID} AND b.batch_number = '${UOM_BATCH}'
        AND bs.outlet_id = ${OUTLET_ID};`,
  )
  expect(Number(batchQuantity)).toBe(10)

  await page.getByLabel('Cari stok').fill(FILLER_ITEM_CODE)
  await page.waitForLoadState('networkidle')
  const row = page.getByRole('row').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(row).toContainText('28 VIAL')
})

test('inventory filter grids are uniform and free of raw identifiers', async ({ page }) => {
  const consoleErrors: string[] = []
  page.on('console', (message) => {
    if (message.type() === 'error') consoleErrors.push(message.text())
  })

  const pages: Array<{ path: string; labels: string[] }> = [
    { path: '/inventory/stocks', labels: ['Cabang', 'Jenis Item', 'Cari Item', 'Status'] },
    { path: '/inventory/batches', labels: ['Cabang', 'Jenis Item', 'Item Tertentu', 'Status Kedaluwarsa', 'Cari', 'Batch Nonaktif'] },
    { path: '/inventory/movements', labels: ['Cabang', 'Jenis Mutasi', 'Dari Tanggal', 'Sampai Tanggal', 'Cari'] },
    { path: '/inventory/audit-logs', labels: ['Cabang', 'Entitas', 'Aksi', 'Cari', 'Dari Tanggal', 'Sampai Tanggal'] },
    { path: '/inventory/transfers', labels: ['Cabang Asal', 'Cabang Tujuan', 'Status', 'Dari Tanggal', 'Sampai Tanggal', 'Cari'] },
    { path: '/inventory/opname', labels: ['Cabang', 'Tipe Opname', 'Status', 'Dari Tanggal', 'Sampai Tanggal', 'Cari'] },
    { path: '/inventory/valuation', labels: ['Cabang', 'Jenis Item', 'Metode', 'Cari'] },
  ]

  for (const entry of pages) {
    await page.goto(entry.path)
    await page.waitForLoadState('networkidle')
    await expect(page.locator('div.grid.lg\\:grid-cols-12').first()).toBeVisible()

    for (const label of entry.labels) {
      await expect(page.locator('label').filter({ hasText: label }).first()).toBeVisible()
    }

    const labelTexts = await page.locator('label').allInnerTexts()
    for (const text of labelTexts) {
      expect(text, `label tidak boleh mengandung underscore: ${text}`).not.toContain('_')
      expect(text, `label tidak boleh mengandung UUID: ${text}`).not.toMatch(UUID_PATTERN)
    }

    const bodyText = await page.locator('body').innerText()
    expect(bodyText, `halaman ${entry.path} tidak boleh menampilkan UUID mentah`).not.toMatch(UUID_PATTERN)
  }

  expect(consoleErrors, 'tidak boleh ada error konsol pada halaman inventory').toEqual([])
})

test('FEFO preview and outbound movement consume the nearest-expiry batch', async ({ page }) => {
  await page.goto('/inventory/movements')

  const fefo = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Simulasi Alokasi FEFO', exact: true }) })
  await pickOutletById(page, 'fefo-outlet-select', OUTLET_ID)
  await fefo.locator('select').nth(0).selectOption('PRODUCT')
  await fefo.getByLabel('Cari item simulasi FEFO').fill(TEST_SKU)
  const fefoOption = page.getByRole('option').filter({ hasText: TEST_SKU }).first()
  await expect(fefoOption).toBeVisible()
  await fefoOption.click()
  await fefo.locator('input[type="number"]').first().fill('6')
  await fefo.getByRole('button', { name: 'Hitung' }).click()

  await expect(fefo.getByText('Stok cukup', { exact: true })).toBeVisible()
  const firstAllocation = fefo.locator('tbody tr').first()
  await expect(firstAllocation).toContainText(BATCH_NEAR)
  await expect(firstAllocation.locator('td').nth(2)).toHaveText('5 PCS')

  await page.getByRole('button', { name: 'Catat Mutasi' }).click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Mutasi Stok' })
  await expect(dialog).toBeVisible()
  // Pilihan cabang di modal memakai data hasil pencarian yang sama (masih segar dalam staleTime).
  await pickMasterOption(page, 'movement-form-outlet', OUTLET_NAME, OUTLET_NAME)
  await dialog.locator('select').nth(0).selectOption('SALE')
  await dialog.getByPlaceholder('Contoh: PO-2026-001').fill(MOVEMENT_REF)
  await dialog.getByLabel('Cari item baris 1').fill(TEST_SKU)
  const movementOption = page.getByRole('option').filter({ hasText: TEST_SKU }).first()
  await expect(movementOption).toBeVisible()
  await movementOption.click()
  await dialog.locator('input[type="number"]').first().fill('6')
  const textareas = dialog.locator('textarea')
  await textareas.nth(0).fill('E2E FEFO movement')
  await textareas.nth(1).fill('E2E FEFO verification')
  await dialog.getByRole('button', { name: 'Simpan Mutasi' }).click()
  await expect(dialog).toHaveCount(0)

  await page.getByLabel('Cari mutasi').fill(MOVEMENT_REF)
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

test('unit conversion audit renders readable unit names', async ({ page }) => {
  await page.goto('/inventory/audit-logs')
  await page.getByLabel('Filter entitas').selectOption('ITEM_UOM')
  await page.getByLabel('Cari audit').fill('E2E')
  await page.waitForLoadState('networkidle')

  const card = page.locator('div.space-y-3 > div.rounded-2xl').first()
  await expect(card).toBeVisible()
  await card.getByRole('button').first().click()

  await expect(card.getByText('Satuan Kemasan', { exact: true }).first()).toBeVisible()
  await expect(card.getByText('Rasio Konversi', { exact: true }).first()).toBeVisible()
  const text = (await card.innerText()).replace(/\s+/g, ' ')
  expect(text).not.toMatch(UUID_PATTERN)
  expect(text).not.toContain('from_unit_id')
  expect(text).not.toContain('to_unit_id')
})

/* -------------------------------------------------------------------------- */
/* Sprint 3.2 — Real ATP, transfers, opname, valuation & serial numbers        */
/* -------------------------------------------------------------------------- */

test('real ATP hides locked stock and releasing the lock restores availability', async ({ page }) => {
  restoreFillerReservation()
  const stockBefore = Number(
    psql(`SELECT quantity::text FROM inventory.product_stocks
           WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';`),
  )
  const lockedBefore = Number(
    psql(`SELECT reserved_quantity::text FROM inventory.product_stocks
           WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';`),
  )
  expect(lockedBefore).toBeGreaterThan(0)

  await page.goto('/inventory/stocks')
  await page.getByLabel('Cari stok').fill(FILLER_ITEM_CODE)

  const row = page.locator('tbody tr').filter({ hasText: FILLER_ITEM_CODE }).first()
  await expect(row).toBeVisible()

  const effective = row.getByTestId('stock-effective-available')
  await expect(effective).toHaveText(`${displayNumber(stockBefore - lockedBefore)} VIAL`)

  const lockIndicator = row.getByTestId('stock-locked-indicator')
  await expect(lockIndicator).toBeVisible()
  await expect(lockIndicator).toContainText(`${displayNumber(lockedBefore)} VIAL Terkunci`)
  await lockIndicator.click()

  const modal = page.locator('div.fixed.inset-0').filter({ hasText: 'Kunci Stok Aktif' })
  await expect(modal).toBeVisible()

  const holdRow = modal.getByRole('row').filter({ hasText: 'HOLD-KASIR-S32-001' })
  await expect(holdRow).toBeVisible()
  await holdRow.getByRole('button', { name: 'Lepas Kunci' }).click()
  await expect(modal.getByText('Tidak ada kunci stok aktif')).toBeVisible()

  await modal.getByRole('button', { name: 'Tutup', exact: true }).click()
  await expect(modal).toHaveCount(0)
  await expect(effective).toHaveText(`${displayNumber(stockBefore)} VIAL`)
  await expect(row.getByTestId('stock-locked-indicator')).toHaveCount(0)

  expect(
    Number(
      psql(`SELECT reserved_quantity::text FROM inventory.product_stocks
             WHERE ingredient_id = ${FILLER_INGREDIENT_ID} AND outlet_id = ${OUTLET_ID} AND location_code = 'MAIN';`),
    ),
  ).toBe(0)

  restoreFillerReservation()
})

test('inter-branch transfer is created, approved, shipped and received with damaged goods', async ({ page }) => {
  const sourceBefore = Number(
    psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
            FROM inventory.batch_stocks bs
            JOIN inventory.item_batches b ON b.id = bs.batch_id
           WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${OUTLET_ID};`),
  )
  expect(sourceBefore).toBeGreaterThanOrEqual(2)

  await page.goto('/inventory/transfers')
  await page.getByRole('button', { name: 'Buat Pengajuan Transfer' }).first().click()

  const createDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Buat Pengajuan Transfer' })
  await expect(createDialog).toBeVisible()
  await pickOutletById(page, 'transfer-form-target-outlet', TARGET_OUTLET_ID)
  await createDialog.getByPlaceholder('Contoh: kebutuhan stok mingguan').fill(TRANSFER_NOTE)
  await createDialog.getByLabel('Cari item transfer baris 1').fill(TEST_SKU)
  const itemOption = page.getByRole('option').filter({ hasText: TEST_SKU }).first()
  await expect(itemOption).toBeVisible()
  await itemOption.click()
  await createDialog.locator('input[type="number"]').first().fill('2')
  await createDialog.getByRole('button', { name: 'Simpan Pengajuan' }).click()
  await expect(createDialog).toHaveCount(0)

  const transferNumber = psql(`SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}' LIMIT 1;`)
  const transferId = psql(`SELECT id FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}' LIMIT 1;`)
  expect(transferNumber.length).toBeGreaterThan(0)
  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = '${transferId}';`)).toBe('REQUESTED')

  await page.getByLabel('Cari transfer').fill(transferNumber)
  const listRow = page.getByRole('row').filter({ hasText: transferNumber }).first()
  await expect(listRow).toBeVisible()
  await listRow.getByRole('button', { name: 'Detail' }).click()

  const detail = page.locator('div.fixed.inset-0').filter({ hasText: transferNumber })
  await expect(detail).toBeVisible()

  await detail.getByRole('button', { name: 'Setujui Transfer' }).click()
  await expect(detail.getByText('Disetujui', { exact: true })).toBeVisible()
  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = '${transferId}';`)).toBe('APPROVED')
  expect(
    Number(
      psql(`SELECT COUNT(*)::text FROM inventory.stock_reservations
             WHERE source_id = '${transferId}' AND status = 'ACTIVE';`),
    ),
  ).toBeGreaterThan(0)

  await detail.getByRole('button', { name: 'Proses Pengiriman (Surat Jalan)' }).click()
  const shipDialog = page
    .getByRole('dialog')
    .filter({ has: page.getByRole('heading', { name: 'Proses Pengiriman (Surat Jalan)' }) })
    .last()
  await expect(shipDialog).toBeVisible()
  // Rincian barang terisi otomatis dari dokumen transfer.
  await expect(shipDialog.locator('table tbody tr').first()).toBeVisible({ timeout: 15_000 })
  await shipDialog.getByText('Rincian Barang', { exact: true }).waitFor()

  // Status awal langsung berangkat agar transfer, stok, dan ongkir tersinkron.
  await shipDialog.locator('select').nth(0).selectOption('IN_TRANSIT')
  await pickMasterOption(page, 'transfer-shipment-courier-select', 'Armada', 'Armada Internal', '/master/couriers')
  await expect(shipDialog.getByPlaceholder('Terisi dari armada internal')).toHaveValue(/.+/)
  await shipDialog.locator('input[type="number"]').nth(1).fill(String(TRANSFER_SHIPPING_COST))
  await shipDialog.getByRole('button', { name: 'Simpan & Berangkatkan' }).click()

  const shipSuccess = page.getByRole('dialog').filter({ hasText: 'Surat Jalan Berhasil Dibuat' }).last()
  await expect(shipSuccess).toBeVisible({ timeout: 15_000 })
  await expect(shipSuccess.getByRole('link', { name: 'Lihat Surat Jalan' })).toBeVisible()
  await expect(shipSuccess.getByRole('link', { name: 'Lihat Alur Dokumen' })).toBeVisible()
  await shipSuccess.getByRole('button', { name: 'Tutup', exact: true }).click()
  await expect(detail.getByText('Dalam Pengiriman', { exact: true })).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = '${transferId}';`)).toBe('IN_TRANSIT')
  expect(
    Number(
      psql(`SELECT COALESCE(SUM(fc.amount * fc.exchange_rate), 0)::text
             FROM delivery.freight_costs fc
             JOIN delivery.shipments s ON s.id = fc.shipment_id
            WHERE s.reference_type = 'STOCK_TRANSFER' AND s.reference_id = '${transferId}';`),
    ),
  ).toBe(TRANSFER_SHIPPING_COST)
  expect(
    Number(
      psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
              FROM inventory.batch_stocks bs
              JOIN inventory.item_batches b ON b.id = bs.batch_id
             WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${OUTLET_ID};`),
    ),
  ).toBe(sourceBefore - 2)

  const targetAssetBefore = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${TARGET_OUTLET_ID};`),
  )

  await detail.getByRole('button', { name: 'Verifikasi Penerimaan' }).click()
  const receiveInputs = detail.locator('input[type="number"]')
  await receiveInputs.nth(0).fill('1')
  await receiveInputs.nth(1).fill('1')
  await detail.getByRole('button', { name: 'Simpan Penerimaan' }).click()
  await expect(detail.getByText('Selesai', { exact: true })).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = '${transferId}';`)).toBe('COMPLETED')
  expect(
    psql(`SELECT quantity_sent::text || '|' || quantity_received::text || '|' || quantity_damaged::text
            FROM inventory.stock_transfer_items WHERE stock_transfer_id = '${transferId}' LIMIT 1;`),
  ).toBe('2.0000|1.0000|1.0000')
  // Both units physically arrive at the target: 1 good unit plus 1 damaged
  // unit that is quarantined and reserved for destruction.
  expect(
    Number(
      psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
              FROM inventory.batch_stocks bs
              JOIN inventory.item_batches b ON b.id = bs.batch_id
             WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${TARGET_OUTLET_ID};`),
    ),
  ).toBe(2)
  // The damaged unit is locked by the auto write-off, so Real ATP only shows
  // the good unit.
  expect(
    psql(`SELECT COALESCE(SUM(r.quantity), 0)::text
            FROM inventory.stock_reservations r
            JOIN inventory.item_batches b ON b.id = r.batch_id
           WHERE b.product_id = ${testProductId} AND r.outlet_id = ${TARGET_OUTLET_ID}
             AND r.status = 'ACTIVE';`),
  ).toBe('1.0000')
  expect(
    psql(`SELECT COUNT(*)::text FROM waste.stock_write_offs
            WHERE source_type = 'DELIVERY_POD' AND source_document_number = '${transferNumber}';`),
  ).toBe('1')
  expect(
    psql(`SELECT COUNT(*)::text || '|' || COALESCE(SUM(amount), 0)::text
            FROM inventory.cost_adjustments
           WHERE source_document_type = 'STOCK_TRANSFER' AND source_document_id = '${transferId}';`),
  ).toBe(`1|${TRANSFER_SHIPPING_COST}.0000`)
  const targetAssetAfter = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${TARGET_OUTLET_ID};`),
  )
  expect(targetAssetAfter - targetAssetBefore).toBeGreaterThan(TRANSFER_SHIPPING_COST)
  expect(
    Number(
      psql(`SELECT COALESCE(SUM(d.quantity), 0)::text
              FROM inventory.stock_movement_details d
              JOIN inventory.stock_movements m ON m.id = d.stock_movement_id
             WHERE m.movement_type = 'WASTE' AND m.reference_number = '${transferNumber}';`),
    ),
  ).toBe(1)

  await detail.getByRole('button', { name: 'Tutup', exact: true }).click()

  // The freight booked on receipt must surface in the landed-cost history with
  // a human-readable source document label.
  await page.goto('/inventory/valuation')
  await page.getByLabel('Filter cabang riwayat landed cost').selectOption(String(TARGET_OUTLET_ID))
  await page.getByLabel('Cari riwayat landed cost').fill(`Ongkos kirim transfer ${transferNumber}`)
  const freightRow = page.getByRole('row').filter({ hasText: 'Transfer Antar-Cabang' }).first()
  await expect(freightRow).toBeVisible()
  await expect(freightRow.getByText(/Rp\s*25\.000/).first()).toBeVisible()
})

test('batch page opens scoped to the active outlet and shows remaining vs initial per outlet', async ({ page }) => {
  // The header outlet is the transfer target branch, which just received both
  // shipped units: 1 good unit plus 1 damaged unit that is quarantined and
  // reserved for destruction (FEFO picks the nearest-expiry batch that still
  // has stock, so the received batch is resolved from the database).
  const received = psql(
    `SELECT b.batch_number || '|' || bs.quantity::text || '|' || bs.initial_quantity::text || '|' || b.initial_quantity::text
       FROM inventory.batch_stocks bs
       JOIN inventory.item_batches b ON b.id = bs.batch_id
      WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${TARGET_OUTLET_ID}
      LIMIT 1;`,
  )
  const [receivedBatch, receivedQuantity, receivedInitial, globalInitial] = received.split('|')
  expect(receivedBatch).toBeTruthy()
  expect(Number(receivedQuantity)).toBe(2)
  expect(Number(receivedInitial)).toBe(2)
  expect(Number(globalInitial)).toBe(5)

  // The damaged unit is still physically present but locked so Real ATP only
  // counts the good unit.
  const quarantined = psql(
    `SELECT COALESCE(SUM(r.quantity), 0)::text
       FROM inventory.stock_reservations r
       JOIN inventory.item_batches b ON b.id = r.batch_id
      WHERE b.product_id = ${testProductId} AND r.outlet_id = ${TARGET_OUTLET_ID}
        AND r.status = 'ACTIVE';`,
  )
  expect(Number(quarantined)).toBe(1)

  await page.addInitScript(
    ([accessKey, outletKey, accessValue, outletValue]) => {
      window.localStorage.setItem(accessKey, accessValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, token, String(TARGET_OUTLET_ID)] as [string, string, string, string],
  )

  const batchQueries: string[] = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname !== '/api/v1/inventory/batches') return
    batchQueries.push(url.search)
  })

  await page.goto('/inventory/batches')
  await page.waitForLoadState('networkidle')

  // The very first fetch is already scoped to the active branch instead of
  // loading every outlet and filtering client-side.
  expect(batchQueries.length, 'halaman batch harus memuat data').toBeGreaterThan(0)
  expect(new URLSearchParams(batchQueries[0]).get('outlet_id')).toBe(String(TARGET_OUTLET_ID))
  expect(
    batchQueries.every((query) => new URLSearchParams(query).get('outlet_id') === String(TARGET_OUTLET_ID)),
    'setiap fetch batch harus membawa cabang aktif',
  ).toBe(true)

  // No row from another branch may leak into the first render.
  await expect(page.getByRole('cell', { name: OUTLET_NAME, exact: true })).toHaveCount(0)

  await page.getByLabel('Cari batch').fill(receivedBatch)
  await page.waitForLoadState('networkidle')

  const row = page.getByRole('row').filter({ hasText: receivedBatch }).first()
  await expect(row).toBeVisible()
  await expect(row).toContainText(TARGET_OUTLET_NAME)
  // Per-outlet remaining / initial: 2 received of 2 inbound at this branch
  // (1 good + 1 damaged quarantined), not the global lot size of 5.
  await expect(row.getByTestId('batch-quantity')).toHaveText(/^2\s*\/\s*2$/)
  await expect(row.locator('[title^="Total lot global"]')).toHaveAttribute('title', /Total lot global: 5/)

  await page.getByRole('button', { name: 'Reset Filter Batch' }).click()
  await expect(page.getByLabel('Cari batch')).toHaveValue('')
  await expect(page.getByLabel('Filter cabang')).toHaveValue(String(TARGET_OUTLET_ID))
})

test('stock opname records the physical variance and posts the adjustment', async ({ page }) => {
  await page.goto('/inventory/opname')
  await page.waitForLoadState('networkidle')

  for (const label of ['Total Sesi Opname', 'Sedang Dihitung', 'Ditemukan Selisih', 'Total Selisih Nilai']) {
    await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
  }
  await expect(page.getByRole('columnheader', { name: 'Selisih Satuan' }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Reset Filter' }).first()).toBeVisible()

  await page.getByRole('button', { name: 'Mulai Sesi' }).first().click()

  const createDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Mulai Sesi Stock Opname' })
  await expect(createDialog).toBeVisible()
  await createDialog.getByPlaceholder('Contoh: opname spot rak A').fill(OPNAME_NOTE)
  await createDialog.getByRole('button', { name: 'Mulai Sesi' }).click()
  await expect(createDialog).toHaveCount(0)

  const countNumber = psql(`SELECT count_number FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}' LIMIT 1;`)
  const countId = psql(`SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}' LIMIT 1;`)
  expect(countNumber.length).toBeGreaterThan(0)
  expect(psql(`SELECT status FROM inventory.stock_counts WHERE id = '${countId}';`)).toBe('IN_PROGRESS')

  expect(
    Number(
      psql(`SELECT COUNT(*)::text
              FROM inventory.stock_count_items sci
              JOIN inventory.item_batches b ON b.id = sci.batch_id
             WHERE sci.stock_count_id = '${countId}' AND b.product_id = ${testProductId};`),
    ),
  ).toBeGreaterThan(0)

  await page.getByLabel('Cari sesi opname').fill(countNumber)
  const listRow = page.getByRole('row').filter({ hasText: countNumber }).first()
  await expect(listRow).toBeVisible()

  await page.getByRole('columnheader', { name: 'Nomor Opname' }).click()
  await expect(page.getByRole('columnheader', { name: 'Nomor Opname' })).toHaveAttribute('aria-sort', 'ascending')

  await listRow.getByRole('button', { name: 'Kertas Kerja' }).click()

  const worksheet = page.locator('div.fixed.inset-0').filter({ hasText: countNumber })
  await expect(worksheet).toBeVisible()
  const lineRow = worksheet.locator('tbody tr').filter({ hasText: TEST_NAME }).first()
  await expect(lineRow).toBeVisible()
  const physicalInput = lineRow.locator('input[type="number"]').first()
  const systemQty = Number(await physicalInput.inputValue())
  expect(systemQty).toBeGreaterThan(0)
  await physicalInput.fill(String(systemQty - 1))
  await worksheet.getByRole('button', { name: 'Setujui & Finalisasi Opname' }).click()
  await expect(worksheet.getByText(/Berita acara penyesuaian telah dibuat/)).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_counts WHERE id = '${countId}';`)).toBe('DIFFERENCE_FOUND')
  const adjustmentNumber = psql(
    `SELECT adjustment_number FROM inventory.stock_adjustments WHERE stock_count_id = '${countId}' LIMIT 1;`,
  )
  expect(adjustmentNumber.length).toBeGreaterThan(0)
  expect(psql(`SELECT status FROM inventory.stock_adjustments WHERE stock_count_id = '${countId}';`)).toBe('DRAFT')

  await worksheet.getByRole('button', { name: 'Tutup', exact: true }).first().click()

  await page.getByRole('button', { name: /Berita Acara Penyesuaian/ }).click()
  await page.getByLabel('Cari penyesuaian').fill(adjustmentNumber)
  const adjustmentRow = page.getByRole('row').filter({ hasText: adjustmentNumber }).first()
  await expect(adjustmentRow).toBeVisible()
  await expect(adjustmentRow.getByText(/^-1\s+[A-Z]/)).toBeVisible()
  await adjustmentRow.getByRole('button', { name: 'Detail' }).click()

  const adjustmentDialog = page.locator('div.fixed.inset-0').filter({ hasText: adjustmentNumber })
  await expect(adjustmentDialog).toBeVisible()

  const stockBefore = Number(
    psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
            FROM inventory.batch_stocks bs
            JOIN inventory.item_batches b ON b.id = bs.batch_id
           WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${OUTLET_ID};`),
  )
  await adjustmentDialog.getByRole('button', { name: 'Setujui & Posting Penyesuaian' }).click()
  await expect(adjustmentDialog.getByText(/Penyesuaian berhasil diposting/)).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_adjustments WHERE stock_count_id = '${countId}';`)).toBe('POSTED')
  const stockAfter = Number(
    psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
            FROM inventory.batch_stocks bs
            JOIN inventory.item_batches b ON b.id = bs.batch_id
           WHERE b.product_id = ${testProductId} AND bs.outlet_id = ${OUTLET_ID};`),
  )
  expect(stockAfter).toBe(stockBefore - 1)

  await adjustmentDialog.getByRole('button', { name: 'Tutup', exact: true }).first().click()
})

test('valuation expands FIFO layers and a landed cost raises inventory value', async ({ page }) => {
  const assetBefore = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID};`),
  )
  expect(assetBefore).toBeGreaterThan(0)

  await page.goto('/inventory/valuation')
  await page.getByLabel('Cari valuasi').fill(TEST_SKU)

  const row = page.locator('tbody tr').filter({ hasText: TEST_SKU }).first()
  await expect(row).toBeVisible()
  await expect(row.getByText(/Lapisan/)).toBeVisible()

  await row.getByRole('button', { name: 'Buka rincian lapisan' }).click()
  await expect(page.getByText('Sisa Kuantitas', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('HPP per Satuan', { exact: true }).first()).toBeVisible()

  await page.getByRole('button', { name: 'Catat Landed Cost' }).click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Landed Cost' })
  await expect(dialog).toBeVisible()

  await dialog.getByLabel('Cari item landed cost').fill(TEST_SKU)
  const itemOption = page.getByRole('option').filter({ hasText: TEST_SKU }).first()
  await expect(itemOption).toBeVisible()
  await itemOption.click()
  await dialog.locator('select').nth(3).selectOption('FREIGHT')
  await dialog.locator('input[type="number"]').fill('5000')
  await dialog.getByPlaceholder('Contoh: ongkos kirim pembelian serum batch Desember').fill(LANDED_COST_NOTE)
  await dialog.getByRole('button', { name: 'Simpan Landed Cost' }).click()
  await expect(dialog).toHaveCount(0)

  await expect(page.getByText(/Rp\s*5\.000/).first()).toBeVisible()

  expect(
    Number(
      psql(`SELECT COUNT(*)::text FROM inventory.cost_adjustments WHERE notes = '${LANDED_COST_NOTE}';`),
    ),
  ).toBe(1)

  const assetAfter = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID};`),
  )
  expect(assetAfter).toBeGreaterThan(assetBefore)
  expect(assetAfter - assetBefore).toBeCloseTo(5000, 0)

  // Batch-specific landed cost must only uplift the selected batch layer.
  await expect(page.getByText('Riwayat Landed Cost', { exact: true })).toBeVisible()
  await expect(page.getByRole('columnheader', { name: 'Nominal' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Reset Filter' }).last()).toBeVisible()

  const batchReference = psql(
    `SELECT vl.batch_id::text || '|' || b.batch_number
       FROM inventory.valuation_layers vl
       JOIN inventory.item_batches b ON b.id = vl.batch_id
       JOIN inventory.batch_stocks bs ON bs.batch_id = vl.batch_id AND bs.outlet_id = ${OUTLET_ID}
      WHERE vl.product_id = ${testProductId} AND vl.outlet_id = ${OUTLET_ID}
        AND vl.quantity_remaining > 0 AND b.is_active = true
      ORDER BY b.batch_number
      LIMIT 1;`,
  )
  const [batchId, batchNumber] = batchReference.split('|')
  expect(batchId?.length ?? 0).toBeGreaterThan(0)

  const batchAssetBefore = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID} AND batch_id = '${batchId}';`),
  )
  const otherAssetBefore = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID}
             AND (batch_id IS NULL OR batch_id <> '${batchId}');`),
  )

  await page.getByRole('button', { name: 'Catat Landed Cost' }).click()
  const batchDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Landed Cost' })
  await expect(batchDialog).toBeVisible()
  await batchDialog.getByLabel('Cari item landed cost').fill(TEST_SKU)
  const batchItemOption = page.getByRole('option').filter({ hasText: TEST_SKU }).first()
  await expect(batchItemOption).toBeVisible()
  await batchItemOption.click()

  const batchSelect = batchDialog.getByLabel('Pilih batch landed cost')
  await expect(batchSelect.locator(`option[value="${batchId}"]`)).toHaveCount(1)
  await batchSelect.selectOption(batchId as string)
  expect(await batchSelect.locator('option:checked').innerText()).toContain(batchNumber as string)

  await batchDialog.locator('select').nth(3).selectOption('HANDLING')
  await batchDialog.locator('input[type="number"]').fill(String(BATCH_LANDED_COST))
  await batchDialog.getByPlaceholder('Contoh: ongkos kirim pembelian serum batch Desember').fill(LANDED_BATCH_NOTE)
  await batchDialog.getByRole('button', { name: 'Simpan Landed Cost' }).click()
  await expect(batchDialog).toHaveCount(0)

  expect(
    psql(`SELECT batch_id::text || '|' || amount::text FROM inventory.cost_adjustments
           WHERE notes = '${LANDED_BATCH_NOTE}';`),
  ).toBe(`${batchId}|${BATCH_LANDED_COST}.0000`)

  const batchAssetAfter = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID} AND batch_id = '${batchId}';`),
  )
  const otherAssetAfter = Number(
    psql(`SELECT COALESCE(SUM(quantity_remaining * unit_cost), 0)::text
            FROM inventory.valuation_layers
           WHERE product_id = ${testProductId} AND outlet_id = ${OUTLET_ID}
             AND (batch_id IS NULL OR batch_id <> '${batchId}');`),
  )
  expect(batchAssetAfter - batchAssetBefore).toBeCloseTo(BATCH_LANDED_COST, 0)
  expect(otherAssetAfter).toBeCloseTo(otherAssetBefore, 0)

  await page.getByLabel('Cari riwayat landed cost').fill(batchNumber as string)
  const historySection = page
    .locator('section')
    .filter({ has: page.getByRole('heading', { name: /Riwayat Landed Cost/i }) })
  const landedHistoryRow = historySection.getByRole('row').filter({ hasText: batchNumber as string }).first()
  await expect(landedHistoryRow).toBeVisible()
  await expect(landedHistoryRow).not.toContainText('Transfer Antar-Cabang')
  await expect(landedHistoryRow).toContainText(batchNumber as string)
  await expect(landedHistoryRow).toContainText(/Rp\s*2\.000/)
})

test('serial numbers can be registered and moved to sold', async ({ page }) => {
  await page.goto('/inventory/batches')
  await page.getByRole('button', { name: 'Nomor Seri & Garansi' }).click()
  await page.getByRole('button', { name: 'Registrasi', exact: true }).click()

  const createDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Registrasi Nomor Seri' })
  await expect(createDialog).toBeVisible()
  await createDialog.getByLabel('Cari produk nomor seri').fill(LED_PRODUCT_SKU)
  const productOption = page.getByRole('option').filter({ hasText: LED_PRODUCT_SKU }).first()
  await expect(productOption).toBeVisible()
  await productOption.click()
  await createDialog.getByPlaceholder('Contoh: LED-GLOW-0004').fill(NEW_SERIAL)
  await createDialog.getByRole('button', { name: 'Registrasi Nomor Seri' }).click()
  await expect(createDialog).toHaveCount(0)

  expect(
    psql(`SELECT status FROM inventory.item_serial_numbers WHERE serial_number = '${NEW_SERIAL}';`),
  ).toBe('IN_STOCK')

  await page.getByLabel('Cari nomor seri').fill(NEW_SERIAL)
  const row = page.getByRole('row').filter({ hasText: NEW_SERIAL }).first()
  await expect(row).toBeVisible()
  await expect(row.getByText('Tersedia', { exact: true })).toBeVisible()
  await row.getByRole('button', { name: 'Ubah Status' }).click()

  const editDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Ubah Nomor Seri' })
  await expect(editDialog).toBeVisible()
  await editDialog.locator('select').first().selectOption('SOLD')
  await editDialog.getByRole('button', { name: 'Simpan Perubahan' }).click()
  await expect(editDialog).toHaveCount(0)

  await expect(row.getByText('Terjual', { exact: true })).toBeVisible()
  expect(
    psql(`SELECT status FROM inventory.item_serial_numbers WHERE serial_number = '${NEW_SERIAL}';`),
  ).toBe('SOLD')
})

test('audit cards surface document and batch numbers and search filters by them', async ({ page }) => {
  const transferNumber = psql(
    `SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${TRANSFER_NOTE}' ORDER BY created_at DESC LIMIT 1;`,
  )
  expect(transferNumber).toMatch(/^TRF-/)

  // Newest audit entry of the active outlet that carries a batch number.
  const auditBatch = psql(
    `SELECT entity_type || '|' || COALESCE(new_values->>'batch_number', old_values->>'batch_number')
       FROM inventory.inventory_audit_logs
      WHERE outlet_id = ${OUTLET_ID}
        AND COALESCE(new_values->>'batch_number', old_values->>'batch_number') <> ''
      ORDER BY created_at DESC LIMIT 1;`,
  )
  const [batchEntity, batchNumber] = auditBatch.split('|')
  expect(batchNumber).toBeTruthy()

  await page.goto('/inventory/audit-logs')

  // Searching by the document number must keep only that document's cards and
  // the number must be visible in the identity row without opening details.
  await page.getByLabel('Cari audit').fill(transferNumber)
  const documentBadge = page.getByTestId('audit-document-number').first()
  await expect(documentBadge).toBeVisible()
  await expect(documentBadge).toContainText(transferNumber)

  // Searching by a batch number must narrow the audit trail to entries that
  // reference that batch, again with the badge rendered up front.
  await page.getByLabel('Filter entitas').selectOption(batchEntity)
  await page.getByLabel('Cari audit').fill(batchNumber)
  const batchBadge = page.getByTestId('audit-batch-number').first()
  await expect(batchBadge).toBeVisible()
  await expect(batchBadge).toContainText(batchNumber)

  const firstCard = page.locator('div.space-y-3 > div.rounded-2xl').first()
  const cardText = (await firstCard.innerText()).replace(/\s+/g, ' ')
  expect(cardText).not.toContain('_')
  expect(cardText).not.toMatch(UUID_PATTERN)
  expect(cardText).not.toContain('{"')
})

test('stock opname splits damaged units into a submitted write-off without an adjustment', async ({ page }) => {
  await page.goto('/inventory/opname')
  await page.waitForLoadState('networkidle')

  await page.getByRole('button', { name: 'Mulai Sesi' }).first().click()
  const createDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Mulai Sesi Stock Opname' })
  await expect(createDialog).toBeVisible()
  await createDialog.getByPlaceholder('Contoh: opname spot rak A').fill(OPNAME_NOTE)
  await createDialog.getByRole('button', { name: 'Mulai Sesi' }).click()
  await expect(createDialog).toHaveCount(0)

  const countNumber = psql(
    `SELECT count_number FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}' ORDER BY created_at DESC LIMIT 1;`,
  )
  const countId = psql(
    `SELECT id FROM inventory.stock_counts WHERE notes = '${OPNAME_NOTE}' ORDER BY created_at DESC LIMIT 1;`,
  )
  expect(countNumber.length).toBeGreaterThan(0)

  await page.getByLabel('Cari sesi opname').fill(countNumber)
  const listRow = page.getByRole('row').filter({ hasText: countNumber }).first()
  await expect(listRow).toBeVisible()
  await listRow.getByRole('button', { name: 'Kertas Kerja' }).click()

  const worksheet = page.locator('div.fixed.inset-0').filter({ hasText: countNumber })
  await expect(worksheet).toBeVisible()
  await expect(worksheet.getByRole('columnheader', { name: 'Fisik Baik' })).toBeVisible()
  await expect(worksheet.getByRole('columnheader', { name: 'Rusak' })).toBeVisible()
  await expect(worksheet.getByRole('columnheader', { name: 'Kedaluwarsa' })).toBeVisible()

  const lineRow = worksheet.locator('tbody tr').filter({ hasText: TEST_NAME }).first()
  await expect(lineRow).toBeVisible()
  const goodInput = lineRow.getByLabel(`Fisik baik ${TEST_NAME}`)
  const systemQty = Number(await goodInput.inputValue())
  expect(systemQty).toBeGreaterThan(0)
  // The split keeps the physical total equal to the system quantity, so no
  // adjustment is generated while one damaged unit is quarantined.
  await goodInput.fill(String(systemQty - 1))
  await lineRow.getByLabel(`Barang rusak ${TEST_NAME}`).fill('1')

  await worksheet.getByRole('button', { name: 'Setujui & Finalisasi Opname' }).click()
  await expect(worksheet.getByText(/Opname selesai tanpa selisih/)).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_counts WHERE id = '${countId}';`)).toBe('RECONCILED')
  expect(
    psql(`SELECT COUNT(*)::text FROM inventory.stock_adjustments WHERE stock_count_id = '${countId}';`),
  ).toBe('0')

  const wofId = psql(
    `SELECT id FROM waste.stock_write_offs WHERE source_type = 'STOCK_OPNAME' AND source_document_id = '${countId}' LIMIT 1;`,
  )
  const wofNumber = psql(
    `SELECT write_off_number FROM waste.stock_write_offs WHERE source_type = 'STOCK_OPNAME' AND source_document_id = '${countId}' LIMIT 1;`,
  )
  expect(wofId.length).toBeGreaterThan(0)
  expect(wofNumber).toMatch(/^WOF-/)
  expect(
    psql(`SELECT status || '|' || deducts_inventory || '|' || write_off_reason
            FROM waste.stock_write_offs WHERE id = '${wofId}';`),
  ).toBe('SUBMITTED|true|DAMAGED_IN_STORAGE')

  // The write-off link and the quarantine banner surface in the posted sheet.
  const link = worksheet.getByRole('link', { name: wofNumber })
  await expect(link).toBeVisible()
  await expect(worksheet.getByText(/telah dikarantina melalui pemusnahan stok/)).toBeVisible()

  await link.click()
  await expect(page).toHaveURL(new RegExp(`/waste/write-offs\\?search=${wofNumber}`))
})

test('device item request copies an existing specification and saves a DEVICE line', async ({ page }) => {
  const deviceName = `E2E Perangkat ${STAMP}`
  const failures = trackInventoryFailures(page)
  await page.goto('/inventory/item-requests')
  await expect(page.getByRole('heading', { name: 'Permintaan Barang Cabang' })).toBeVisible()
  await page.getByRole('button', { name: 'Buat Permintaan' }).first().click()

  const dialog = page.getByRole('dialog').filter({ hasText: 'Buat Permintaan Barang' }).last()
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Tambah Perangkat' }).click()
  await expect(dialog.getByText('Perangkat / Alat Klinik')).toBeVisible()

  // Salin spesifikasi perangkat eksisting: nama, merek dan model terisi otomatis.
  await pickMasterOption(page, 'item-request-device-ref-2')
  const nameInput = dialog.getByLabel(/Nama perangkat baris \d+/).last()
  await expect(nameInput).not.toHaveValue('')
  await nameInput.fill(deviceName)
  await dialog.getByLabel(/Jumlah perangkat baris \d+/).last().fill('2')
  await dialog.getByRole('button', { name: 'Simpan Draf' }).click()

  await expect(
    page.getByTestId('purchasing-toast').filter({ hasText: 'Permintaan barang berhasil dibuat sebagai draf' }),
  ).toBeVisible({ timeout: 15_000 })
  await expect(dialog).toHaveCount(0)

  const irNumber = psql(
    `SELECT ir.item_request_number FROM inventory.item_requests ir
       JOIN inventory.item_request_items i ON i.item_request_id = ir.id
      WHERE i.device_name = '${deviceName}' ORDER BY ir.created_at DESC LIMIT 1;`,
  )
  expect(irNumber).toMatch(/^IR-/)

  await page.getByPlaceholder('Nomor permintaan / item...').fill(irNumber)
  const row = page.locator('table tbody tr').filter({ hasText: irNumber })
  await expect(row).toBeVisible({ timeout: 15_000 })
  await row.getByRole('button', { name: 'Detail' }).click()
  const detail = page.getByRole('dialog').filter({ hasText: irNumber }).last()
  await expect(detail).toBeVisible()
  await expect(detail.getByText(deviceName, { exact: true })).toBeVisible()
  await expect(detail.getByText('DEV', { exact: true })).toBeVisible()
  await expect(detail.getByText('2', { exact: true }).first()).toBeVisible()
  const detailText = await detail.innerText()
  expect(detailText).not.toMatch(UUID_PATTERN)
  expect(failures).toEqual([])

  const irId = psql(`SELECT id FROM inventory.item_requests WHERE item_request_number = '${irNumber}';`)
  psql(`
    DELETE FROM inventory.inventory_audit_logs WHERE entity_id = '${irId}'::uuid;
    DELETE FROM inventory.item_request_items WHERE item_request_id = '${irId}'::uuid;
    DELETE FROM inventory.item_requests WHERE id = '${irId}'::uuid;
  `)
})

/**
 * Gelombang 2 lanjutan — perangkat pada transfer manual dan buku mutasi.
 * Device dibuat langsung di cabang aktif (bukan batch), sehingga transfer dan
 * mutasi manual wajib menautkan unit fisik, bukan saldo produk.
 */
const DEVICE_TRANSFER_NOTE = `E2E-DEV-TRF-${STAMP}`
const DEVICE_TRANSFER_CODE = `E2E-DEV-Code-${STAMP}`
const DEVICE_TRANSFER_SERIAL = `E2E-DEV-SN-TRF-${STAMP}`
const DEVICE_MOVEMENT_REF = `E2E-DEV-MV-${STAMP}`
const DEVICE_MOVEMENT_CODE = `E2E-DEV-Mv-${STAMP}`
const DEVICE_MOVEMENT_SERIAL = `E2E-DEV-SN-MV-${STAMP}`
const DEVICE_ROOM_CODE = `E2E-RM-${STAMP}`
const DEVICE_ROOM_NAME = `Ruang E2E Perangkat ${STAMP}`

function cleanupDeviceTransferE2E() {
  psql(`
    CREATE TEMP TABLE _dtrf AS SELECT id, transfer_number, shipment_id FROM inventory.stock_transfers
      WHERE notes = '${DEVICE_TRANSFER_NOTE}';
    UPDATE inventory.stock_transfers SET shipment_id = NULL WHERE id IN (SELECT id FROM _dtrf);
    CREATE TEMP TABLE _dship AS SELECT shipment_id AS id FROM _dtrf WHERE shipment_id IS NOT NULL;
    DELETE FROM delivery.cost_allocations WHERE shipment_id IN (SELECT id FROM _dship);
    DELETE FROM delivery.proof_of_deliveries WHERE shipment_id IN (SELECT id FROM _dship);
    DELETE FROM delivery.freight_costs WHERE shipment_id IN (SELECT id FROM _dship);
    DELETE FROM delivery.shipment_items WHERE shipment_id IN (SELECT id FROM _dship);
    DELETE FROM delivery.delivery_audit_logs WHERE entity_id IN (SELECT id FROM _dship);
    DELETE FROM delivery.shipments WHERE id IN (SELECT id FROM _dship);
    DELETE FROM inventory.stock_movement_details WHERE stock_movement_id IN
      (SELECT id FROM inventory.stock_movements WHERE reference_number IN (SELECT transfer_number FROM _dtrf));
    DELETE FROM inventory.stock_movements WHERE reference_number IN (SELECT transfer_number FROM _dtrf);
    DELETE FROM inventory.inventory_audit_logs WHERE entity_id IN (SELECT id FROM _dtrf);
    DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id IN (SELECT id FROM _dtrf);
    DELETE FROM inventory.stock_transfers WHERE id IN (SELECT id FROM _dtrf);
    DELETE FROM master.devices WHERE device_code = '${DEVICE_TRANSFER_CODE}';
  `)
}

function cleanupDeviceMovementE2E() {
  psql(`
    CREATE TEMP TABLE _dmv AS SELECT id FROM inventory.stock_movements
      WHERE reference_number = '${DEVICE_MOVEMENT_REF}';
    DELETE FROM inventory.inventory_audit_logs WHERE entity_id IN (SELECT id FROM _dmv);
    DELETE FROM inventory.stock_movements WHERE id IN (SELECT id FROM _dmv);
    UPDATE master.devices SET room_id = NULL WHERE device_code = '${DEVICE_MOVEMENT_CODE}';
    DELETE FROM master.devices WHERE device_code = '${DEVICE_MOVEMENT_CODE}';
    DELETE FROM master.rooms WHERE code = '${DEVICE_ROOM_CODE}';
  `)
}

test('manual DEVICE transfer locks the unit, ships, and receives it as available', async ({ page }) => {
  cleanupDeviceTransferE2E()
  const deviceId = Number.parseInt(
    psql(`INSERT INTO master.devices
      (outlet_id, device_code, device_name, device_type, serial_number, operational_status, is_active, acquisition_cost)
      VALUES (${OUTLET_ID}, '${DEVICE_TRANSFER_CODE}', 'Perangkat E2E Transfer ${STAMP}', 'MEDICAL',
              '${DEVICE_TRANSFER_SERIAL}', 'AVAILABLE', true, 8500000)
      RETURNING id;`),
    10,
  )
  const transferId = `(SELECT id FROM inventory.stock_transfers WHERE notes = '${DEVICE_TRANSFER_NOTE}')`

  await page.goto('/inventory/transfers')
  await page.getByRole('button', { name: 'Buat Pengajuan Transfer' }).first().click()
  const createDialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Buat Pengajuan Transfer' })
  await expect(createDialog).toBeVisible()
  await pickOutletById(page, 'transfer-form-target-outlet', TARGET_OUTLET_ID)
  await createDialog.getByPlaceholder('Contoh: kebutuhan stok mingguan').fill(DEVICE_TRANSFER_NOTE)

  await createDialog.getByRole('button', { name: 'Tambah Perangkat' }).click()
  // Hapus baris produk kosong agar hanya unit perangkat yang dikirim.
  await createDialog.getByRole('button', { name: 'Hapus baris' }).first().click()
  await pickMasterOption(page, 'transfer-device-select-1', DEVICE_TRANSFER_CODE, DEVICE_TRANSFER_CODE, '/master/devices')
  const deviceSummary = createDialog.getByTestId('transfer-device-select-1')
  await expect(deviceSummary).toContainText(DEVICE_TRANSFER_CODE)
  await expect(deviceSummary).toContainText(`SN: ${DEVICE_TRANSFER_SERIAL}`)
  await createDialog.getByRole('button', { name: 'Simpan Pengajuan' }).click()
  await expect(createDialog).toHaveCount(0)

  const transferNumber = psql(
    `SELECT transfer_number FROM inventory.stock_transfers WHERE notes = '${DEVICE_TRANSFER_NOTE}' LIMIT 1;`,
  )
  expect(transferNumber.length).toBeGreaterThan(0)
  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = ${transferId};`)).toBe('REQUESTED')
  expect(
    psql(`SELECT device_id::text || '|' || quantity_requested::text FROM inventory.stock_transfer_items
           WHERE stock_transfer_id = ${transferId} LIMIT 1;`),
  ).toBe(`${deviceId}|1.0000`)
  expect(psql(`SELECT operational_status FROM master.devices WHERE id = ${deviceId};`)).toBe('IN_TRANSIT')

  await page.getByLabel('Cari transfer').fill(transferNumber)
  const listRow = page.getByRole('row').filter({ hasText: transferNumber }).first()
  await expect(listRow).toBeVisible()
  await listRow.getByRole('button', { name: 'Detail' }).click()
  const detail = page.locator('div.fixed.inset-0').filter({ hasText: transferNumber })
  await expect(detail).toBeVisible()

  await detail.getByRole('button', { name: 'Setujui Transfer' }).click()
  await expect(detail.getByText('Disetujui', { exact: true })).toBeVisible()

  await detail.getByRole('button', { name: 'Proses Pengiriman (Surat Jalan)' }).click()
  const shipDialog = page
    .getByRole('dialog')
    .filter({ has: page.getByRole('heading', { name: 'Proses Pengiriman (Surat Jalan)' }) })
    .last()
  await expect(shipDialog).toBeVisible()
  const deviceShipRow = shipDialog.locator('table tbody tr').filter({ hasText: DEVICE_TRANSFER_SERIAL }).first()
  await expect(deviceShipRow).toBeVisible({ timeout: 15_000 })
  await expect(deviceShipRow.getByText('Perangkat', { exact: true })).toBeVisible()
  await shipDialog.locator('select').nth(0).selectOption('IN_TRANSIT')
  await pickMasterOption(page, 'transfer-shipment-courier-select', 'Armada', 'Armada Internal', '/master/couriers')
  await shipDialog.getByRole('button', { name: 'Simpan & Berangkatkan' }).click()
  const shipSuccess = page.getByRole('dialog').filter({ hasText: 'Surat Jalan Berhasil Dibuat' }).last()
  await expect(shipSuccess).toBeVisible({ timeout: 15_000 })
  await shipSuccess.getByRole('button', { name: 'Tutup', exact: true }).click()

  expect(
    psql(`SELECT COUNT(*)::text FROM inventory.stock_movements m
            JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
           WHERE m.reference_number = '${transferNumber}' AND m.movement_type = 'TRANSFER_OUT'
             AND d.item_type = 'DEVICE' AND d.device_id = ${deviceId};`),
  ).toBe('1')

  await detail.getByRole('button', { name: 'Verifikasi Penerimaan' }).click()
  const condition = detail.getByLabel(`Kondisi perangkat Perangkat E2E Transfer ${STAMP}`)
  await expect(condition.locator('option')).toHaveCount(2)
  await expect(condition.locator('option').nth(1)).toHaveText(/Rusak/)
  await condition.selectOption('GOOD')
  await detail.getByRole('button', { name: 'Simpan Penerimaan' }).click()
  await expect(detail.getByText('Selesai', { exact: true })).toBeVisible()

  expect(psql(`SELECT status FROM inventory.stock_transfers WHERE id = ${transferId};`)).toBe('COMPLETED')
  expect(
    psql(`SELECT outlet_id::text || '|' || operational_status FROM master.devices WHERE id = ${deviceId};`),
  ).toBe(`${TARGET_OUTLET_ID}|AVAILABLE`)
  expect(
    psql(`SELECT COUNT(*)::text FROM inventory.stock_movements m
            JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
           WHERE m.reference_number = '${transferNumber}' AND m.movement_type = 'TRANSFER_IN'
             AND d.item_type = 'DEVICE' AND d.device_id = ${deviceId};`),
  ).toBe('1')

  await detail.getByRole('button', { name: 'Tutup', exact: true }).click()
  cleanupDeviceTransferE2E()
})

test('manual DEVICE movement records a room relocation and is filterable by item type', async ({ page }) => {
  cleanupDeviceMovementE2E()
  const roomId = Number.parseInt(
    psql(`INSERT INTO master.rooms (outlet_id, code, name, room_type)
      VALUES (${OUTLET_ID}, '${DEVICE_ROOM_CODE}', '${DEVICE_ROOM_NAME}', 'TREATMENT') RETURNING id;`),
    10,
  )
  const deviceId = Number.parseInt(
    psql(`INSERT INTO master.devices
      (outlet_id, device_code, device_name, device_type, serial_number, operational_status, is_active, acquisition_cost)
      VALUES (${OUTLET_ID}, '${DEVICE_MOVEMENT_CODE}', 'Perangkat E2E Mutasi ${STAMP}', 'MEDICAL',
              '${DEVICE_MOVEMENT_SERIAL}', 'AVAILABLE', true, 6200000)
      RETURNING id;`),
  )

  await page.goto('/inventory/movements')
  await page.getByRole('button', { name: 'Catat Mutasi' }).click()
  const dialog = page.locator('div.fixed.inset-0').filter({ hasText: 'Catat Mutasi Stok' })
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', { name: 'Tambah Perangkat' }).click()
  await dialog.getByRole('button', { name: 'Hapus baris' }).first().click()

  await pickMasterOption(page, 'movement-device-select-1', DEVICE_MOVEMENT_CODE, DEVICE_MOVEMENT_CODE, '/master/devices')
  const roomSelect = dialog.getByLabel('Ruangan tujuan baris 1')
  await expect(roomSelect.locator('option').nth(1)).toBeAttached({ timeout: 15_000 })
  await roomSelect.selectOption(String(roomId))
  await dialog.getByPlaceholder('Contoh: PO-2026-001').fill(DEVICE_MOVEMENT_REF)
  await dialog.locator('textarea').nth(0).fill(`Catatan ${DEVICE_MOVEMENT_REF}`)
  await dialog.locator('textarea').nth(1).fill('Pemindahan ruangan perangkat untuk pengujian.')
  await expect(dialog.getByText(/Kuantitas tetap 1 unit/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Simpan Mutasi' }).click()
  await expect(dialog).toHaveCount(0)

  expect(
    psql(`SELECT room_id::text FROM master.devices WHERE device_code = '${DEVICE_MOVEMENT_CODE}';`),
  ).toBe(String(roomId))
  expect(
    psql(`SELECT m.movement_type || '|' || d.item_type || '|' || d.device_id::text
            FROM inventory.stock_movements m
            JOIN inventory.stock_movement_details d ON d.stock_movement_id = m.id
           WHERE m.reference_number = '${DEVICE_MOVEMENT_REF}' LIMIT 1;`),
  ).toBe(`ROOM_RELOCATION|DEVICE|${deviceId}`)

  // Filter jenis item DEVICE + pencarian kode perangkat menampilkan mutasi.
  await page.getByLabel('Filter jenis item').selectOption('DEVICE')
  await page.getByLabel('Cari mutasi').fill(DEVICE_MOVEMENT_CODE)
  const movementRow = page.locator('table tbody tr').filter({ hasText: DEVICE_MOVEMENT_REF }).first()
  await expect(movementRow).toBeVisible({ timeout: 15_000 })
  await expect(movementRow).toContainText('Pindah Ruangan')
  await movementRow.getByRole('button', { name: 'Buka rincian mutasi' }).click()
  await expect(page.getByText(DEVICE_MOVEMENT_CODE, { exact: true }).first()).toBeVisible()
  await expect(page.getByText('Alat Medis', { exact: true }).first()).toBeVisible()
  await expect(page.getByText(`S/N ${DEVICE_MOVEMENT_SERIAL}`, { exact: true }).first()).toBeVisible()
  await expect(page.getByText(`Ruang ${DEVICE_ROOM_NAME}`, { exact: true }).first()).toBeVisible()

  cleanupDeviceMovementE2E()
})

/**
 * Triage DEVICE — Real ATP ketat berbasis spesifikasi dan pemilih unit fisik.
 *
 * Gudang pusat (outlet 14) diberi lima unit: dua sesuai spesifikasi dan siap
 * pakai, satu berbeda merek, satu sudah terpasang di ruangan, dan satu sedang
 * digunakan. Real ATP wajib menampilkan 2, lalu pemilih unit fisik hanya
 * menawarkan dua unit yang benar-benar sesuai.
 */
const TRIAGE_DEVICE_NAME = `E2E Triage Perangkat ${STAMP}`
const TRIAGE_MATCH_A = `E2E-TRG-A-${STAMP}`
const TRIAGE_MATCH_B = `E2E-TRG-B-${STAMP}`
const TRIAGE_WRONG_BRAND = `E2E-TRG-C-${STAMP}`
const TRIAGE_IN_ROOM = `E2E-TRG-D-${STAMP}`
const TRIAGE_IN_USE = `E2E-TRG-E-${STAMP}`
const TRIAGE_ROOM_CODE = `E2E-TRG-RM-${STAMP}`

function cleanupTriageDeviceE2E() {
  psql(`
    CREATE TEMP TABLE _trg_dev AS SELECT id FROM master.devices
     WHERE device_code IN ('${TRIAGE_MATCH_A}', '${TRIAGE_MATCH_B}', '${TRIAGE_WRONG_BRAND}',
                           '${TRIAGE_IN_ROOM}', '${TRIAGE_IN_USE}');
    CREATE TEMP TABLE _trg_trf AS SELECT DISTINCT stock_transfer_id AS id
      FROM inventory.stock_transfer_items WHERE device_id IN (SELECT id FROM _trg_dev);
    DELETE FROM inventory.inventory_audit_logs WHERE entity_id IN (SELECT id FROM _trg_trf);
    DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id IN (SELECT id FROM _trg_trf);
    DELETE FROM inventory.stock_transfers WHERE id IN (SELECT id FROM _trg_trf);
    DELETE FROM inventory.item_request_fulfillments
     WHERE item_request_item_id IN (
       SELECT id FROM inventory.item_request_items WHERE device_name = '${TRIAGE_DEVICE_NAME}');
    DELETE FROM inventory.item_request_purchase_request_links
     WHERE item_request_id IN (SELECT id FROM inventory.item_requests WHERE notes LIKE '%${TRIAGE_DEVICE_NAME}%');
    DELETE FROM inventory.inventory_audit_logs
     WHERE entity_id IN (SELECT id FROM inventory.item_requests WHERE notes LIKE '%${TRIAGE_DEVICE_NAME}%');
    DELETE FROM inventory.item_request_items WHERE device_name = '${TRIAGE_DEVICE_NAME}';
    DELETE FROM inventory.item_requests WHERE notes LIKE '%${TRIAGE_DEVICE_NAME}%';
    DELETE FROM master.devices WHERE device_code IN ('${TRIAGE_MATCH_A}', '${TRIAGE_MATCH_B}', '${TRIAGE_WRONG_BRAND}',
                                                     '${TRIAGE_IN_ROOM}', '${TRIAGE_IN_USE}');
    DELETE FROM master.rooms WHERE code = '${TRIAGE_ROOM_CODE}';
  `)
}

test('triage DEVICE counts strict Real ATP and offers only matching physical units', async ({ page }) => {
  cleanupTriageDeviceE2E()
  const failures = trackInventoryFailures(page)
  const roomId = Number.parseInt(
    psql(`INSERT INTO master.rooms (outlet_id, code, name, room_type)
      VALUES (${OUTLET_ID}, '${TRIAGE_ROOM_CODE}', 'Ruang E2E Triage ${STAMP}', 'TREATMENT') RETURNING id;`),
    10,
  )

  // Dua unit sesuai spesifikasi; tiga unit lain sengaja tidak memenuhi kriteria.
  psql(`
    INSERT INTO master.devices
      (outlet_id, device_code, device_name, device_type, serial_number, brand, model_name,
       room_id, operational_status, is_active, acquisition_cost)
    VALUES
      (${OUTLET_ID}, '${TRIAGE_MATCH_A}', '${TRIAGE_DEVICE_NAME}', 'MEDICAL', 'E2E-SN-TRG-A-${STAMP}',
       'Philips', 'IntelliVue MX450', NULL, 'AVAILABLE', true, 45000000),
      (${OUTLET_ID}, '${TRIAGE_MATCH_B}', '${TRIAGE_DEVICE_NAME}', 'MEDICAL', 'E2E-SN-TRG-B-${STAMP}',
       'Philips', 'IntelliVue MX450', NULL, 'AVAILABLE', true, 45000000),
      (${OUTLET_ID}, '${TRIAGE_WRONG_BRAND}', '${TRIAGE_DEVICE_NAME}', 'MEDICAL', 'E2E-SN-TRG-C-${STAMP}',
       'Ge Healthcare', 'IntelliVue MX450', NULL, 'AVAILABLE', true, 45000000),
      (${OUTLET_ID}, '${TRIAGE_IN_ROOM}', '${TRIAGE_DEVICE_NAME}', 'MEDICAL', 'E2E-SN-TRG-D-${STAMP}',
       'Philips', 'IntelliVue MX450', ${roomId}, 'AVAILABLE', true, 45000000),
      (${OUTLET_ID}, '${TRIAGE_IN_USE}', '${TRIAGE_DEVICE_NAME}', 'MEDICAL', 'E2E-SN-TRG-E-${STAMP}',
       'Philips', 'IntelliVue MX450', NULL, 'IN_USE', true, 45000000);
  `)

  // Permintaan barang DEVICE dua unit dari cabang Kemang, langsung disetujui.
  const adminLogin = await page.request.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
  })
  expect(adminLogin.ok()).toBeTruthy()
  const adminToken = (await adminLogin.json())?.data?.access_token
  expect(adminToken).toBeTruthy()
  const authHeaders = { Authorization: `Bearer ${adminToken}` }

  const createResponse = await page.request.post(`${API_BASE_URL}/inventory/item-requests`, {
    headers: authHeaders,
    data: {
      requesting_outlet_id: TARGET_OUTLET_ID,
      requesting_department_id: 6,
      purpose: 'OUTLET_REPLENISHMENT',
      urgency: 'NORMAL',
      needed_by_date: isoDate(7),
      notes: `Permintaan E2E triage perangkat ${STAMP}`,
      items: [
        {
          item_type: 'DEVICE',
          product_id: null,
          ingredient_id: null,
          device_type: 'MEDICAL',
          device_name: TRIAGE_DEVICE_NAME,
          device_brand: 'Philips',
          device_model: 'IntelliVue MX450',
          reference_device_id: null,
          unit_id: Number(psql(`SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1;`)),
          quantity_requested: 2,
          notes: null,
        },
      ],
    },
  })
  expect(createResponse.ok(), await createResponse.text()).toBeTruthy()
  const irId = String((await createResponse.json())?.data?.id ?? '')
  expect(irId).toBeTruthy()
  for (const action of ['submit', 'approve']) {
    const actionResponse = await page.request.post(`${API_BASE_URL}/inventory/item-requests/${irId}/${action}`, {
      headers: authHeaders,
    })
    expect(actionResponse.ok(), `${action}: ${await actionResponse.text()}`).toBeTruthy()
  }

  await signIn(page)
  await page.goto('/inventory/item-requests/triage')
  await expect(page.getByRole('heading', { name: 'Triage Permintaan Barang' })).toBeVisible()
  await pickOutletById(page, 'triage-filter-outlet', TARGET_OUTLET_ID)
  await page.getByPlaceholder('Nomor permintaan / item...').fill(TRIAGE_DEVICE_NAME)

  const row = page.locator('table tbody tr').filter({ hasText: TRIAGE_DEVICE_NAME }).first()
  await expect(row).toBeVisible({ timeout: 15_000 })
  // Kolom Real ATP Pusat (kolom ke-8 setelah checkbox).
  await expect(row.locator('td').nth(7)).toHaveText('2')
  await expect(row).not.toContainText('Kurang')

  await row.getByRole('button', { name: 'Proses' }).click()
  const modal = page.getByRole('dialog').filter({ hasText: 'Proses Pemenuhan' }).last()
  await expect(modal).toBeVisible()
  await expect(modal.getByText('Real ATP Pusat', { exact: true })).toBeVisible()
  await expect(modal.getByText('Pilih Unit Perangkat Fisik', { exact: true })).toBeVisible()
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_A}`)).toBeVisible({ timeout: 15_000 })
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_B}`)).toBeVisible()
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_WRONG_BRAND}`)).toHaveCount(0)
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_IN_ROOM}`)).toHaveCount(0)
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_IN_USE}`)).toHaveCount(0)
  await expect(modal.getByText(/0 dari 2 unit dipilih/)).toBeVisible()

  // Pencarian unit perangkat memakai AJAX 300 ms ke endpoint device-units.
  const deviceSearch = modal.getByLabel(`Cari unit perangkat ${TRIAGE_DEVICE_NAME}`)
  const searchRequest = page.waitForRequest(
    (req) => req.url().includes('/inventory/item-requests/triage/device-units') && req.url().includes(`search=${TRIAGE_MATCH_A}`),
  )
  await deviceSearch.fill(TRIAGE_MATCH_A)
  await searchRequest
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_A}`)).toBeVisible({ timeout: 15_000 })
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_B}`)).toHaveCount(0)
  await deviceSearch.fill('')
  await expect(modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_B}`)).toBeVisible({ timeout: 15_000 })

  await modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_A}`).check()
  await modal.getByLabel(`Pilih unit ${TRIAGE_MATCH_B}`).check()
  await expect(modal.getByText(/2 dari 2 unit dipilih/)).toBeVisible()
  await modal.getByRole('button', { name: 'Proses Pemenuhan' }).click()
  await expect(
    page.getByTestId('purchasing-toast').filter({ hasText: 'Alokasi pemenuhan berhasil diproses' }),
  ).toBeVisible({ timeout: 15_000 })

  // Satu baris transfer per unit dan kedua unit berpindah ke status Dalam Perjalanan.
  expect(
    psql(`SELECT count(*) FROM inventory.stock_transfer_items sti
           JOIN master.devices d ON d.id = sti.device_id
          WHERE d.device_code IN ('${TRIAGE_MATCH_A}', '${TRIAGE_MATCH_B}') AND sti.item_type = 'DEVICE';`),
  ).toBe('2')
  expect(
    psql(`SELECT count(*) FROM master.devices
          WHERE device_code IN ('${TRIAGE_MATCH_A}', '${TRIAGE_MATCH_B}') AND operational_status = 'IN_TRANSIT';`),
  ).toBe('2')
  expect(
    psql(`SELECT count(*) FROM master.devices
          WHERE device_code IN ('${TRIAGE_WRONG_BRAND}', '${TRIAGE_IN_ROOM}', '${TRIAGE_IN_USE}')
            AND operational_status <> 'AVAILABLE';`),
  ).toBe('1')

  const visibleText = await page.locator('body').innerText()
  expect(visibleText).not.toMatch(UUID_PATTERN)
  expect(visibleText).not.toContain('_')
  expect(failures).toEqual([])
  cleanupTriageDeviceE2E()
})