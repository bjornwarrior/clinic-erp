import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'

const OUTLET_ID = 15 // Glory Clinic Kemang (OUT-JKT-02)
const COMPANY_ID = 1
const DEPARTMENT_ID = 1
const VENDOR_ID = 1 // PT Medika Distribusi Nusantara
const PRODUCT_ID = 26 // PRD-NIGHT-GLOW
const BOX_UNIT_ID = 43
const TUBE_UNIT_ID = 49
const BOX_TO_TUBE = 12
const BOX_PRICE = 1_200_000
const SHIPPING_COST = 120_000

let token = ''

type IdResponse = { id: string }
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

/**
 * Menyelesaikan modal konfirmasi aksi krusial. Dialog konfirmasi dapat dirender
 * di dalam modal detail, sehingga locator memilih dialog paling dalam (`.last()`).
 */
async function confirmAction(page: Page, confirmLabel: string, reason?: string) {
  const dialog = page
    .getByRole('dialog')
    .filter({ has: page.getByRole('button', { name: confirmLabel, exact: true }) })
    .last()
  await expect(dialog).toBeVisible()
  if (reason) {
    await dialog.getByRole('textbox').fill(reason)
  }
  await dialog.getByRole('button', { name: confirmLabel, exact: true }).click()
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

function today(offsetDays = 0): string {
  const date = new Date()
  date.setDate(date.getDate() + offsetDays)
  return date.toISOString().slice(0, 10)
}

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
}

/**
 * Menghapus seluruh data yang dibuat spec ini — termasuk sisa run yang gagal di
 * tengah jalan — dengan menelusuri batch `E2E-DN-%`, nota permintaan berlabel
 * `Permintaan E2E%`, dan faktur `INV-E2E-%`, lalu seluruh dokumen turunannya.
 */
function purgeE2EData(): void {
  psql(`
    CREATE TEMP TABLE _e2e_batches AS
      SELECT id FROM inventory.item_batches WHERE batch_number LIKE 'E2E-DN-%';
    CREATE TEMP TABLE _e2e_notes AS
      SELECT DISTINCT debit_note_id AS id
        FROM purchasing.debit_note_items
       WHERE batch_id IN (SELECT id FROM _e2e_batches);
    CREATE TEMP TABLE _e2e_grns AS
      SELECT id, purchase_order_id FROM purchasing.goods_receipts
       WHERE id IN (SELECT goods_receipt_id FROM purchasing.debit_notes WHERE id IN (SELECT id FROM _e2e_notes))
          OR id IN (SELECT goods_receipt_id FROM purchasing.goods_receipt_items WHERE batch_id IN (SELECT id FROM _e2e_batches));
    -- Nota debit finansial otomatis dari pemusnahan di tempat tidak memiliki
    -- baris batch, sehingga ditelusuri lewat penerimaan barangnya.
    INSERT INTO _e2e_notes
      SELECT id FROM purchasing.debit_notes WHERE goods_receipt_id IN (SELECT id FROM _e2e_grns);
    CREATE TEMP TABLE _e2e_requests AS
      SELECT id FROM purchasing.purchase_requests
       WHERE notes LIKE 'Permintaan E2E%'
          OR id IN (
            SELECT purchase_request_id FROM purchasing.purchase_orders
             WHERE id IN (SELECT purchase_order_id FROM _e2e_grns)
          );
    CREATE TEMP TABLE _e2e_orders AS
      SELECT id FROM purchasing.purchase_orders
       WHERE notes LIKE 'PO E2E%'
          OR id IN (SELECT purchase_order_id FROM _e2e_grns)
          OR purchase_request_id IN (SELECT id FROM _e2e_requests);
    CREATE TEMP TABLE _e2e_bills AS
      SELECT id FROM purchasing.vendor_bills
       WHERE vendor_invoice_number LIKE 'INV-E2E-%'
          OR purchase_order_id IN (SELECT id FROM _e2e_orders);
    CREATE TEMP TABLE _e2e_documents AS
      SELECT goods_receipt_number AS document_number FROM purchasing.goods_receipts WHERE id IN (SELECT id FROM _e2e_grns)
      UNION
      SELECT debit_note_number FROM purchasing.debit_notes WHERE id IN (SELECT id FROM _e2e_notes);
    CREATE TEMP TABLE _e2e_stock_keys AS
      SELECT DISTINCT b.product_id, b.ingredient_id, bs.outlet_id
        FROM inventory.item_batches b
        JOIN inventory.batch_stocks bs ON bs.batch_id = b.id
       WHERE b.id IN (SELECT id FROM _e2e_batches);
    CREATE TEMP TABLE _e2e_wofs AS
      SELECT id FROM waste.stock_write_offs WHERE source_document_id IN (SELECT id FROM _e2e_grns);
    DELETE FROM waste.waste_manifest_items
     WHERE clinical_waste_log_id IN (
       SELECT id FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM _e2e_wofs)
     );
    DELETE FROM waste.clinical_waste_logs WHERE source_document_id IN (SELECT id FROM _e2e_wofs);
    DELETE FROM waste.waste_audit_logs WHERE entity_id IN (SELECT id::text FROM _e2e_wofs);
    DELETE FROM waste.stock_write_off_items WHERE stock_write_off_id IN (SELECT id FROM _e2e_wofs);
    DELETE FROM waste.stock_write_offs WHERE id IN (SELECT id FROM _e2e_wofs);

    DELETE FROM inventory.stock_movement_details
     WHERE stock_movement_id IN (
       SELECT id FROM inventory.stock_movements
        WHERE source_document_id IN (SELECT id FROM _e2e_grns)
           OR source_document_id IN (SELECT id FROM _e2e_notes)
           OR reference_number IN (SELECT document_number FROM _e2e_documents)
     );
    DELETE FROM inventory.stock_movements
     WHERE source_document_id IN (SELECT id FROM _e2e_grns)
        OR source_document_id IN (SELECT id FROM _e2e_notes)
        OR reference_number IN (SELECT document_number FROM _e2e_documents);
    DELETE FROM inventory.cost_adjustments
     WHERE batch_id IN (SELECT id FROM _e2e_batches)
        OR source_document_id IN (SELECT id FROM _e2e_grns);
    DELETE FROM inventory.stock_transfer_items WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.stock_count_items WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.stock_adjustment_items WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.stock_reservations WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.stock_deltas WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.item_serial_numbers WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM purchasing.debit_note_items
     WHERE debit_note_id IN (SELECT id FROM _e2e_notes)
        OR batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM purchasing.debit_notes WHERE id IN (SELECT id FROM _e2e_notes);
    DELETE FROM purchasing.three_way_matches
     WHERE vendor_bill_id IN (SELECT id FROM _e2e_bills)
        OR goods_receipt_id IN (SELECT id FROM _e2e_grns)
        OR purchase_order_id IN (SELECT id FROM _e2e_orders);
    DELETE FROM purchasing.vendor_bills WHERE id IN (SELECT id FROM _e2e_bills);
    DELETE FROM purchasing.goods_receipt_items WHERE goods_receipt_id IN (SELECT id FROM _e2e_grns);
    DELETE FROM inventory.batch_stocks WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.valuation_layers WHERE batch_id IN (SELECT id FROM _e2e_batches);
    DELETE FROM inventory.item_batches WHERE id IN (SELECT id FROM _e2e_batches);
    DELETE FROM purchasing.goods_receipts WHERE id IN (SELECT id FROM _e2e_grns);
    DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id IN (SELECT id FROM _e2e_orders);
    DELETE FROM purchasing.purchase_orders WHERE id IN (SELECT id FROM _e2e_orders);
    DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id IN (SELECT id FROM _e2e_requests);
    DELETE FROM purchasing.purchase_requests WHERE id IN (SELECT id FROM _e2e_requests);
    UPDATE inventory.product_stocks ps
       SET quantity = COALESCE((
             SELECT SUM(bs.quantity)
               FROM inventory.batch_stocks bs
               JOIN inventory.item_batches b ON b.id = bs.batch_id
              WHERE b.product_id IS NOT DISTINCT FROM ps.product_id
                AND b.ingredient_id IS NOT DISTINCT FROM ps.ingredient_id
                AND bs.outlet_id = ps.outlet_id
           ), 0),
           updated_at = CURRENT_TIMESTAMP
     WHERE EXISTS (
       SELECT 1 FROM _e2e_stock_keys k
        WHERE k.outlet_id = ps.outlet_id
          AND k.product_id IS NOT DISTINCT FROM ps.product_id
          AND k.ingredient_id IS NOT DISTINCT FROM ps.ingredient_id
     );
    DELETE FROM purchasing.purchasing_audit_logs
     WHERE entity_id IN (SELECT id FROM _e2e_requests)
        OR entity_id IN (SELECT id FROM _e2e_orders)
        OR entity_id IN (SELECT id FROM _e2e_grns)
        OR entity_id IN (SELECT id FROM _e2e_notes)
        OR entity_id IN (SELECT id FROM _e2e_bills)
        OR entity_id IN (SELECT id FROM _e2e_batches);
  `)
}

test.describe.serial('Modul Pengadaan MVP-3 — Nota Debit & Jejak Audit', () => {
  const stamp = Date.now().toString().slice(-8)
  const batchNumber = `E2E-DN-${stamp}`
  const vendorInvoiceNumber = `INV-E2E-DN-${stamp}`
  const discrepancyInvoiceNumber = `INV-E2E-DIS-${stamp}`

  let purchaseRequestId = ''
  let purchaseRequestNumber = ''
  let purchaseRequestItemId = ''
  let purchaseOrderId = ''
  let purchaseOrderNumber = ''
  let goodsReceiptId = ''
  let goodsReceiptNumber = ''
  let goodsReceiptItemId = ''
  let batchId = ''
  let billId = ''
  let billNumber = ''
  let discrepancyBillId = ''
  let discrepancyBillNumber = ''
  let debitNoteId = ''
  let debitNoteNumber = ''

  test.beforeAll(async ({ request }) => {
    // Bersihkan sisa run sebelumnya agar jumlah dokumen dan batch deterministik.
    purgeE2EData()

    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
  })

  test.afterAll(() => {
    purgeE2EData()
  })

  test('Skenario 1 — PR melewati L1/L2 lalu berubah menjadi PO yang disetujui', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    const created = await api<IdResponse>(page.request, 'POST', '/purchasing/requests', {
      requesting_department_id: DEPARTMENT_ID,
      destination_outlet_id: OUTLET_ID,
      buyer_company_id: COMPANY_ID,
      purpose: 'STOCK_REPLENISHMENT',
      urgency: 'NORMAL',
      priority: 'MEDIUM',
      notes: 'Permintaan E2E untuk pengujian retur pembelian.',
      items: [
        {
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: BOX_UNIT_ID,
          quantity_requested: 1,
          buyer_company_id: COMPANY_ID,
          notes: null,
        },
      ],
    })
    purchaseRequestId = created.id

    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/submit`)
    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/approve-level-1`)
    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/approve-level-2`)

    const request = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${purchaseRequestId}`)
    expect(request.status).toBe('APPROVED')
    purchaseRequestNumber = request.purchase_request_number
    purchaseRequestItemId = request.items[0].id

    // Modal konversi wajib memuat daftar PR disetujui tanpa error 500.
    await page.goto('/purchasing/orders')
    await expect(page.getByRole('heading', { name: 'Pesanan Pembelian' })).toBeVisible()
    await page.getByRole('button', { name: 'Buat Pesanan' }).first().click()
    const conversionDialog = page.getByRole('dialog').filter({ hasText: 'Buat Pesanan Pembelian' }).last()
    await expect(conversionDialog).toBeVisible()
    await expect(conversionDialog.getByText(purchaseRequestNumber, { exact: true })).toBeVisible({ timeout: 15_000 })
    await expect(conversionDialog.getByText(/Gagal memuat|Internal Server Error/)).toHaveCount(0)
    await conversionDialog.getByRole('button', { name: 'Batal', exact: true }).click()

    const order = await api<IdResponse>(page.request, 'POST', '/purchasing/orders', {
      vendor_id: VENDOR_ID,
      buyer_company_id: COMPANY_ID,
      destination_outlet_id: OUTLET_ID,
      purchase_request_ids: [purchaseRequestId],
      currency_code: 'IDR',
      exchange_rate: 1,
      expected_delivery_date: today(7),
      payment_terms: 'NET 14',
      notes: 'PO E2E pengadaan dan retur.',
      items: [
        {
          purchase_request_item_id: purchaseRequestItemId,
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: BOX_UNIT_ID,
          quantity_ordered: 1,
          unit_price: BOX_PRICE,
          discount_amount: 0,
          tax_rate: 0,
          tax_amount: 0,
          subtotal_amount: BOX_PRICE,
          buyer_company_id: COMPANY_ID,
        },
      ],
    })
    purchaseOrderId = order.id

    await api(page.request, 'POST', `/purchasing/orders/${purchaseOrderId}/submit`)
    await api(page.request, 'POST', `/purchasing/orders/${purchaseOrderId}/approve`)

    const savedOrder = await api<AnyRecord>(page.request, 'GET', `/purchasing/orders/${purchaseOrderId}`)
    expect(savedOrder.status).toBe('APPROVED')
    purchaseOrderNumber = savedOrder.purchase_order_number
    expect(Number(savedOrder.subtotal_amount)).toBe(BOX_PRICE)

    await page.goto('/purchasing/orders')
    await expect(page.getByRole('heading', { name: 'Pesanan Pembelian' })).toBeVisible()
    const row = page.getByRole('row', { name: new RegExp(purchaseOrderNumber) })
    await expect(row).toBeVisible()
    await expect(row.getByText('Disetujui')).toBeVisible()
    await expect(row.getByText(`Dari ${purchaseRequestNumber}`)).toBeVisible()
    await expect(row).toContainText('item')

    // Kolom audit trail wajib terbaca: pembuat, waktu diajukan, dan penyetuju.
    const createdHeader = page.getByRole('columnheader', { name: 'Dibuat' })
    const submittedHeader = page.getByRole('columnheader', { name: 'Diajukan' })
    const approvedHeader = page.getByRole('columnheader', { name: 'Disetujui' })
    await expect(createdHeader).toBeVisible()
    await expect(submittedHeader).toBeVisible()
    await expect(approvedHeader).toBeVisible()
    await expect(row).toContainText('Super Administrator')

    // Sorting kronologi diajukan/disetujui berjalan server-side (ASC -> DESC).
    await submittedHeader.getByRole('button', { name: 'Diajukan', exact: true }).click()
    await expect(submittedHeader).toHaveAttribute('aria-sort', 'ascending')
    await submittedHeader.getByRole('button', { name: 'Diajukan', exact: true }).click()
    await expect(submittedHeader).toHaveAttribute('aria-sort', 'descending')
    await approvedHeader.getByRole('button', { name: 'Disetujui', exact: true }).click()
    await expect(approvedHeader).toHaveAttribute('aria-sort', 'ascending')
    await expect(page.getByRole('row', { name: new RegExp(purchaseOrderNumber) })).toBeVisible()

    // Tidak boleh ada label mentah ber-underscore pada tabel.
    const tableText = await page.locator('table').first().innerText()
    expect(tableText).not.toContain('_')
    expect(errors).toEqual([])
  })

  test('Skenario 2 — GRN dengan batch baru, kedaluwarsa, dan landed cost BY_WEIGHT', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    const order = await api<AnyRecord>(page.request, 'GET', `/purchasing/orders/${purchaseOrderId}`)
    const receipt = await api<IdResponse>(page.request, 'POST', '/purchasing/receipts', {
      purchase_order_id: purchaseOrderId,
      receiver_company_id: COMPANY_ID,
      destination_outlet_id: OUTLET_ID,
      courier_id: null,
      shipping_carrier_name: 'Kurir E2E',
      tracking_number: `RESI-${stamp}`,
      shipping_cost: SHIPPING_COST,
      shipping_cost_paid_by: 'BUYER',
      cost_allocation_method: 'BY_WEIGHT',
      notes: 'Penerimaan E2E dengan pembebanan ongkos kirim berdasarkan berat.',
      items: [
        {
          purchase_order_item_id: order.items[0].id,
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: BOX_UNIT_ID,
          quantity_received: 1,
          quantity_accepted: 1,
          quantity_rejected: 0,
          batch_number: batchNumber,
          expiry_date: today(365),
          rejection_reason: null,
          serial_numbers: [],
        },
      ],
    })
    goodsReceiptId = receipt.id

    await api(page.request, 'POST', `/purchasing/receipts/${goodsReceiptId}/post`)
    const saved = await api<AnyRecord>(page.request, 'GET', `/purchasing/receipts/${goodsReceiptId}`)
    expect(saved.status).toBe('RECEIVED')
    goodsReceiptNumber = saved.goods_receipt_number
    goodsReceiptItemId = saved.items[0].id
    batchId = saved.items[0].batch_id
    expect(batchId).toBeTruthy()
    expect(saved.items[0].batch_number).toBe(batchNumber)

    await page.goto('/inventory/batches')
    await expect(page.getByRole('heading', { name: 'Batch, Kedaluwarsa & Nomor Seri' })).toBeVisible()
    await page.getByLabel('Cari batch').fill(batchNumber)
    const batchRow = page.getByRole('row', { name: new RegExp(batchNumber) })
    await expect(batchRow).toBeVisible()
    await expect(batchRow).toContainText('Eudora Brightening Night Cream 15gr')
    await expect(batchRow.getByTestId('batch-quantity')).toContainText('12')
    await expect(batchRow.getByTestId('batch-quantity')).toContainText('/ 12')

    await page.goto('/inventory/valuation')
    await expect(page.getByRole('heading', { name: 'Valuasi Persediaan' })).toBeVisible()
    await page.getByLabel('Cari valuasi').fill('PRD-NIGHT-GLOW')
    const valuationRow = page
      .getByRole('row', { name: /PRD-NIGHT-GLOW/ })
      .filter({ hasText: 'Glory Clinic Kemang' })
      .first()
    await expect(valuationRow).toBeVisible()
    await valuationRow.getByRole('button', { name: 'Buka rincian lapisan' }).click()
    const layerRow = page
      .getByRole('row', { name: new RegExp(batchNumber) })
      .filter({ hasText: 'Rp 110.000' })
      .first()
    await expect(layerRow).toBeVisible()
    await expect(layerRow).toContainText('12')
    expect(errors).toEqual([])
  })

  test('Skenario 2b — panel distribusi alokasi otomatis tampil pada penerimaan pusat', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/purchasing/receipts')
    await expect(page.getByRole('heading', { name: 'Penerimaan Barang' })).toBeVisible()
    await page.getByLabel('Cari penerimaan barang').fill(goodsReceiptNumber)
    const row = page.getByRole('row', { name: new RegExp(goodsReceiptNumber) })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()

    const detail = page.getByRole('dialog').filter({ hasText: goodsReceiptNumber }).last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText('Distribusi Alokasi Otomatis', { exact: true })).toBeVisible()
    await expect(detail.getByText(/Belum ada draf transfer otomatis/)).toBeVisible()
    expect(errors).toEqual([])
  })

  test('Skenario 3 — faktur sesuai, faktur selisih, dan persetujuan paksa bercatatan', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    const bill = await api<IdResponse>(page.request, 'POST', '/purchasing/bills', {
      vendor_invoice_number: vendorInvoiceNumber,
      purchase_order_id: purchaseOrderId,
      bill_date: today(),
      due_date: today(14),
      subtotal_amount: BOX_PRICE,
      tax_amount: 0,
      shipping_fee_amount: 0,
    })
    billId = bill.id
    const matched = await api<AnyRecord>(page.request, 'GET', `/purchasing/bills/${billId}`)
    expect(matched.match_status).toBe('MATCHED')
    billNumber = matched.vendor_bill_number

    const discrepancy = await api<IdResponse>(page.request, 'POST', '/purchasing/bills', {
      vendor_invoice_number: discrepancyInvoiceNumber,
      purchase_order_id: purchaseOrderId,
      bill_date: today(),
      due_date: today(14),
      subtotal_amount: BOX_PRICE + 250_000,
      tax_amount: 0,
      shipping_fee_amount: 0,
    })
    discrepancyBillId = discrepancy.id
    const mismatch = await api<AnyRecord>(page.request, 'GET', `/purchasing/bills/${discrepancyBillId}`)
    expect(mismatch.match_status).toBe('DISCREPANCY')
    discrepancyBillNumber = mismatch.vendor_bill_number

    await api(page.request, 'POST', `/purchasing/bills/${discrepancyBillId}/force-approve`, {
      discrepancy_notes: 'Selisih harga telah dikonfirmasi manajer keuangan dan disetujui paksa.',
    })
    const forced = await api<AnyRecord>(page.request, 'GET', `/purchasing/bills/${discrepancyBillId}`)
    expect(forced.match_status).toBe('FORCE_APPROVED')

    await page.goto('/purchasing/bills')
    await expect(page.getByRole('heading', { name: 'Faktur Pemasok' })).toBeVisible()
    const search = page.getByLabel('Cari faktur pemasok')
    await search.fill(vendorInvoiceNumber)
    const matchedRow = page.getByRole('row', { name: new RegExp(billNumber) })
    await expect(matchedRow).toBeVisible()
    await expect(matchedRow.getByText('Sesuai (Three-Way Match)')).toBeVisible()

    await search.fill(discrepancyInvoiceNumber)
    const forcedRow = page.getByRole('row', { name: new RegExp(discrepancyBillNumber) })
    await expect(forcedRow).toBeVisible()
    await expect(forcedRow.getByText('Disetujui Paksa')).toBeVisible()
    expect(errors).toEqual([])
  })

  test('Skenario 4 — nota debit memotong batch, menyetujui vendor, dan audit human-readable', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    const created = await api<IdResponse>(page.request, 'POST', '/purchasing/returns', {
      vendor_id: VENDOR_ID,
      buyer_company_id: COMPANY_ID,
      outlet_id: OUTLET_ID,
      goods_receipt_id: goodsReceiptId,
      vendor_bill_id: billId,
      return_reason: 'DAMAGED_GOODS',
      tax_amount: 0,
      notes: 'Dua belas tube rusak ditemukan saat inspeksi dan diretur ke pemasok.',
      items: [
        {
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: TUBE_UNIT_ID,
          batch_id: batchId,
          batch_number: batchNumber,
          quantity_returned: BOX_TO_TUBE,
          unit_price: 50_000,
          notes: 'Kemasan penyok saat diterima.',
        },
      ],
    })
    debitNoteId = created.id

    const draft = await api<AnyRecord>(page.request, 'GET', `/purchasing/returns/${debitNoteId}`)
    expect(draft.status).toBe('DRAFT')
    expect(Number(draft.total_amount)).toBe(600_000)
    debitNoteNumber = draft.debit_note_number

    await page.goto('/purchasing/returns')
    await expect(page.getByRole('heading', { name: 'Nota Debit & Retur Pembelian' })).toBeVisible()
    await page.getByLabel('Cari nota debit').fill(debitNoteNumber)
    const returnRow = page.getByRole('row', { name: new RegExp(debitNoteNumber) })
    await expect(returnRow).toBeVisible()
    await expect(returnRow.getByText('Draf Retur')).toBeVisible()
    await returnRow.getByRole('button', { name: 'Terbitkan ke Vendor' }).click()
    await confirmAction(page, 'Terbitkan Sekarang')
    await expect(page.getByText(new RegExp(`Nota debit ${debitNoteNumber} berhasil diterbitkan`))).toBeVisible()

    const issued = await api<AnyRecord>(page.request, 'GET', `/purchasing/returns/${debitNoteId}`)
    expect(issued.status).toBe('ISSUED_TO_VENDOR')
    const receiptAfterIssue = await api<AnyRecord>(
      page.request,
      'GET',
      `/purchasing/receipts/${goodsReceiptId}`,
    )
    expect(receiptAfterIssue.status).toBe('RETURNED_PARTIAL')

    await page.goto('/inventory/batches')
    await page.getByLabel('Cari batch').fill(batchNumber)
    const batchRow = page.getByRole('row', { name: new RegExp(batchNumber) })
    await expect(batchRow.getByTestId('batch-quantity')).toContainText('0')
    await expect(batchRow.getByTestId('batch-quantity')).toContainText('/ 12')

    await page.goto('/purchasing/returns')
    await page.getByLabel('Cari nota debit').fill(debitNoteNumber)
    const issuedRow = page.getByRole('row', { name: new RegExp(debitNoteNumber) })
    await expect(issuedRow.getByText('Menunggu Konfirmasi Vendor')).toBeVisible()
    await issuedRow.getByRole('button', { name: 'Konfirmasi Persetujuan Vendor' }).click()
    await confirmAction(page, 'Konfirmasi Persetujuan')
    await expect(
      page.getByText(new RegExp(`Persetujuan vendor untuk nota debit ${debitNoteNumber} berhasil dicatat`)),
    ).toBeVisible()

    const accepted = await api<AnyRecord>(page.request, 'GET', `/purchasing/returns/${debitNoteId}`)
    expect(accepted.status).toBe('ACCEPTED_BY_VENDOR')
    const creditedBill = await api<AnyRecord>(page.request, 'GET', `/purchasing/bills/${billId}`)
    expect(Number(creditedBill.credited_amount)).toBe(600_000)

    await page.goto('/purchasing/bills')
    await page.getByLabel('Cari faktur pemasok').fill(vendorInvoiceNumber)
    const billRow = page.getByRole('row', { name: new RegExp(billNumber) })
    await expect(billRow).toBeVisible()
    await expect(billRow.getByText('Dikreditkan Rp 600.000')).toBeVisible()

    await page.goto('/purchasing/audit-logs')
    await expect(page.getByRole('heading', { name: 'Jejak Audit Pengadaan' })).toBeVisible()
    await page.getByLabel('Filter entitas audit pengadaan').selectOption('DEBIT_NOTE')
    await page.getByLabel('Cari audit pengadaan').fill(debitNoteNumber)
    await expect(page.getByText(`Dokumen: ${debitNoteNumber}`).first()).toBeVisible()
    await expect(page.getByText(`Batch: ${batchNumber}`).first()).toBeVisible()

    const auditCard = page
      .locator('div.overflow-hidden.rounded-2xl')
      .filter({ hasText: debitNoteNumber })
      .filter({ hasText: `Batch: ${batchNumber}` })
      .first()
    await expect(auditCard).toBeVisible()
    await page.getByRole('button', { name: 'Buka Semua Detail' }).click()
    await expect(page.getByText('Kuantitas Diretur').first()).toBeVisible()
    await expect(page.getByText('Atribut').first()).toBeVisible()
    await expect(page.getByText('Sebelum').first()).toBeVisible()
    await expect(page.getByText('Sesudah').first()).toBeVisible()

    const auditText = await page.locator('body').innerText()
    expect(auditText).not.toContain('new_values')
    expect(auditText).not.toContain('"document_number"')
    expect(auditText).not.toMatch(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i)
    expect(errors).toEqual([])
  })

  test('Skenario 5 — ubah item PR, larangan tanggal mundur, konfirmasi aksi, dan toast 2,5 detik', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    const lineItem = {
      item_type: 'PRODUCT',
      product_id: PRODUCT_ID,
      ingredient_id: null,
      unit_id: BOX_UNIT_ID,
      quantity_requested: 1,
      buyer_company_id: COMPANY_ID,
      notes: null,
    }

    // Backend wajib menolak tanggal perlu tiba yang sudah lewat dengan pesan Bahasa Indonesia.
    const backdated = await page.request.post(`${API_BASE_URL}/purchasing/requests`, {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        requesting_department_id: DEPARTMENT_ID,
        destination_outlet_id: OUTLET_ID,
        buyer_company_id: COMPANY_ID,
        purpose: 'STOCK_REPLENISHMENT',
        urgency: 'NORMAL',
        priority: 'MEDIUM',
        expected_delivery_date: today(-3),
        notes: 'Permintaan E2E tanggal mundur.',
        items: [lineItem],
      },
    })
    expect(backdated.status()).toBe(400)
    expect(await backdated.text()).toContain('tanggal perlu tiba tidak boleh lebih awal dari hari ini')

    const created = await api<IdResponse>(page.request, 'POST', '/purchasing/requests', {
      requesting_department_id: DEPARTMENT_ID,
      destination_outlet_id: OUTLET_ID,
      buyer_company_id: COMPANY_ID,
      purpose: 'STOCK_REPLENISHMENT',
      urgency: 'NORMAL',
      priority: 'MEDIUM',
      notes: 'Permintaan E2E untuk pengujian ubah item dan konfirmasi aksi.',
      items: [lineItem],
    })
    const detail = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${created.id}`)
    const requestNumber = detail.purchase_request_number

    await page.goto('/purchasing/requests')
    await expect(page.getByRole('heading', { name: 'Permintaan Pembelian' })).toBeVisible()
    await page.getByLabel('Cari permintaan pembelian').fill(requestNumber)
    const row = page.getByRole('row', { name: new RegExp(requestNumber) })
    await expect(row).toBeVisible()

    // Tombol Ubah wajib mengambil detail lengkap sehingga items[] langsung terisi.
    await row.getByRole('button', { name: 'Ubah' }).click()
    const editDialog = page.getByRole('dialog').filter({ hasText: `Ubah ${requestNumber}` }).last()
    await expect(editDialog).toBeVisible()
    await expect(editDialog.getByLabel('Pilih item baris 1')).toHaveValue(/Eudora Brightening Night Cream 15gr/)
    const quantity = editDialog.getByLabel('Kuantitas item 1')
    await expect(quantity).toHaveValue('1')
    await quantity.fill('2')
    await editDialog.getByRole('button', { name: 'Simpan Perubahan' }).click()

    const successToast = page.getByTestId('purchasing-toast').filter({ hasText: 'berhasil diubah' })
    await expect(successToast).toBeVisible()
    // Toast wajib hilang otomatis setelah 2,5 detik tanpa interaksi pengguna.
    await expect(page.getByTestId('purchasing-toast')).toHaveCount(0, { timeout: 4500 })

    const updated = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${created.id}`)
    expect(Number(updated.items[0].quantity_requested)).toBe(2)

    // Tanggal perlu tiba di masa lalu ditolak lebih dulu di sisi klien.
    await row.getByRole('button', { name: 'Ubah' }).click()
    const backdateDialog = page.getByRole('dialog').filter({ hasText: `Ubah ${requestNumber}` }).last()
    await expect(backdateDialog).toBeVisible()
    await backdateDialog.getByLabel('Tanggal perlu tiba').fill(today(-1))
    await backdateDialog.getByRole('button', { name: 'Simpan Perubahan' }).click()
    await expect(
      backdateDialog.getByText('Tanggal perlu tiba tidak boleh lebih awal dari hari ini.'),
    ).toBeVisible()
    await backdateDialog.getByRole('button', { name: 'Batal' }).click()

    // Aksi krusial selalu melewati modal konfirmasi sebelum mutation dijalankan.
    await row.getByRole('button', { name: 'Ajukan' }).click()
    const confirmDialog = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('button', { name: 'Ajukan Sekarang', exact: true }) })
      .last()
    await expect(confirmDialog).toBeVisible()
    await expect(confirmDialog).toContainText('penyetuju tingkat pertama')
    await confirmDialog.getByRole('button', { name: 'Ajukan Sekarang', exact: true }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'diajukan untuk persetujuan' }),
    ).toBeVisible()

    const submitted = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${created.id}`)
    expect(submitted.status).toBe('SUBMITTED')
    expect(errors).toEqual([])
  })
})

/**
 * Sprint 3.3 — Aturan Diskon Vendor.
 *
 * Memastikan keempat kategori diskon tampil dengan label Bahasa Indonesia,
 * aturan baru dapat dibuat lewat UI, notifikasi menutup sendiri setelah 2,5
 * detik, dan penonaktifan aturan melewati modal konfirmasi.
 */
test.describe.serial('Aturan Diskon Vendor Pengadaan — Empat Kategori', () => {
  const discountStamp = Date.now().toString().slice(-8)
  const ruleCode = `E2E-DISC-${discountStamp}`
  const ruleName = `Diskon Uji E2E ${discountStamp}`

  function purgeDiscountRules(): void {
    psql(`
      DELETE FROM purchasing.purchasing_audit_logs
       WHERE entity_type = 'VENDOR_DISCOUNT_RULE'
         AND entity_id IN (SELECT id FROM purchasing.vendor_discount_rules WHERE rule_code LIKE 'E2E-DISC-%');
      DELETE FROM purchasing.vendor_discount_rules WHERE rule_code LIKE 'E2E-DISC-%';
      UPDATE purchasing.purchase_orders SET early_payment_rule_id = NULL
       WHERE early_payment_rule_id NOT IN (SELECT id FROM purchasing.vendor_discount_rules);
    `)
  }

  test.beforeAll(async ({ request }) => {
    purgeDiscountRules()
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
  })

  test.afterAll(() => {
    purgeDiscountRules()
  })

  test('Empat kategori diskon tampil human-readable dan aturan baru dapat dikelola', async ({ page }) => {
    const errors: string[] = []
    page.on('console', (message) => {
      if (message.type() === 'error') errors.push(message.text())
    })

    await signIn(page)
    await page.goto('/purchasing/discounts')

    await expect(page.getByRole('heading', { name: 'Aturan Diskon Vendor' })).toBeVisible()
    for (const label of ['Total Aturan', 'Aturan Aktif', 'Diskon Item', 'Pembayaran Cepat']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }

    const table = page.locator('table').first()
    await expect(table).toContainText('Diskon per Baris Item')
    await expect(table).toContainText('Diskon Bertingkat Kuantitas')
    await expect(table).toContainText('Diskon Nilai Pesanan Minimum')
    await expect(table).toContainText('Diskon Pembayaran Cepat')

    // Kategori juga harus tersedia pada filter dan formulir.
    await expect(page.getByLabel('Filter kategori diskon').locator('option')).toHaveCount(5)

    await page.getByRole('button', { name: 'Tambah Aturan Diskon' }).first().click()
    const dialog = page.getByRole('dialog').filter({ hasText: 'Tambah Aturan Diskon' }).last()
    await expect(dialog).toBeVisible()

    await dialog.getByPlaceholder('Contoh: DISC-VND1-01').fill(ruleCode)
    await dialog.getByPlaceholder('Deskripsi singkat aturan').fill(ruleName)
    await pickMasterOption(page, 'discount-form-vendor')
    await dialog.locator('select').nth(0).selectOption('EARLY_PAYMENT_TERM')
    await expect(dialog.getByText('Ketentuan Termin', { exact: true })).toBeVisible()
    await expect(dialog.getByText(/Termin Normal \(hari\)/).first()).toBeVisible()
    await expect(dialog.getByText(/Termin Diskon \(hari\)/).first()).toBeVisible()
    await dialog.locator('input[type="number"]').first().fill('2')

    await dialog.getByRole('button', { name: 'Simpan Aturan' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Aturan diskon berhasil dibuat.' }),
    ).toBeVisible()
    await expect(page.getByTestId('purchasing-toast')).toHaveCount(0, { timeout: 7_000 })

    const createdRow = page.locator('table tbody tr').filter({ hasText: ruleCode })
    await expect(createdRow).toBeVisible({ timeout: 15_000 })
    await expect(createdRow).toContainText('Diskon Pembayaran Cepat')
    await expect(createdRow).toContainText('30 hari → 10 hari')
    await expect(createdRow).toContainText('Aktif')

    // Detail ringkas tanpa UUID mentah maupun nilai ber-underscore.
    await createdRow.getByRole('button', { name: 'Detail' }).click()
    const detail = page.getByRole('dialog').filter({ hasText: ruleCode }).last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText('Termin Diskon', { exact: true })).toBeVisible()
    await detail.getByRole('button', { name: 'Tutup', exact: true }).click()

    // Penonaktifan wajib melalui konfirmasi.
    await createdRow.locator('button').last().click()
    const confirm = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('button', { name: 'Nonaktifkan', exact: true }) })
      .last()
    await expect(confirm).toBeVisible()
    await expect(confirm).toContainText('tidak akan lagi diterapkan otomatis')
    await confirm.getByRole('button', { name: 'Nonaktifkan', exact: true }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Aturan diskon berhasil dinonaktifkan.' }),
    ).toBeVisible()
    await expect(page.getByTestId('purchasing-toast')).toHaveCount(0, { timeout: 7_000 })
    await expect(page.locator('table tbody tr').filter({ hasText: ruleCode })).toContainText('Nonaktif')

    expect(errors).toEqual([])
  })
})

/**
 * Gelombang Penyempurnaan UX — Combobox Dokumen AJAX & Anti-Dobel Ongkir.
 *
 * Memverifikasi jembatan otomatis dari Pesanan Pembelian → Surat Jalan (POD)
 * → Penerimaan Barang, penguncian ongkos kirim agar HPP tidak terbebani ganda,
 * serta pencarian dokumen satu kolom (DebouncedDocumentSelect) pada form GRN,
 * Faktur Pemasok, dan Nota Debit.
 */
test.describe.serial('Alur Kombinasi Dokumen Pengadaan — Combobox AJAX & Anti-Dobel Ongkir', () => {
  const ajaxStamp = Date.now().toString().slice(-8)
  const prNote = `Permintaan E2E kombinasi dokumen ${ajaxStamp}.`
  const poNote = `PO E2E kombinasi dokumen ${ajaxStamp}.`
  const batchNumber = `E2E-DN-AJAX-${ajaxStamp}`
  const invoiceNumber = `INV-E2E-AJAX-${ajaxStamp}`
  const shipmentNotePrefix = `E2E-AJAX-SHP-${ajaxStamp}`

  let purchaseRequestId = ''
  let purchaseOrderId = ''
  let purchaseOrderNumber = ''
  let shipmentId = ''
  let shipmentNumber = ''
  let goodsReceiptId = ''
  let goodsReceiptNumber = ''

  function purgeAjaxShipments(): void {
    psql(`
      UPDATE purchasing.purchase_orders SET shipment_id = NULL
       WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${shipmentNotePrefix}%');
      DELETE FROM delivery.delivery_audit_logs
       WHERE entity_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${shipmentNotePrefix}%');
      DELETE FROM delivery.shipments WHERE notes LIKE '${shipmentNotePrefix}%';
    `)
  }

  function cleanupAll(): void {
    purgeAjaxShipments()
    purgeE2EData()
    psql(`DELETE FROM inventory.item_batches WHERE batch_number = '${batchNumber}';`)
  }

  test.beforeAll(async ({ request }) => {
    cleanupAll()
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
  })

  test.afterAll(() => {
    cleanupAll()
  })

  test('PO → Surat Jalan POD → Lanjut GRN mengunci ongkir dan memprefill kuantitas POD', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    // 1) Siapkan PR → PO disetujui (5 box) melalui API.
    const createdRequest = await api<IdResponse>(page.request, 'POST', '/purchasing/requests', {
      requesting_department_id: DEPARTMENT_ID,
      destination_outlet_id: OUTLET_ID,
      buyer_company_id: COMPANY_ID,
      purpose: 'STOCK_REPLENISHMENT',
      urgency: 'NORMAL',
      priority: 'MEDIUM',
      notes: prNote,
      items: [
        {
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: BOX_UNIT_ID,
          quantity_requested: 5,
          buyer_company_id: COMPANY_ID,
          notes: null,
        },
      ],
    })
    purchaseRequestId = createdRequest.id
    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/submit`)
    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/approve-level-1`)
    await api(page.request, 'POST', `/purchasing/requests/${purchaseRequestId}/approve-level-2`)
    const requestDetail = await api<AnyRecord>(
      page.request,
      'GET',
      `/purchasing/requests/${purchaseRequestId}`,
    )
    const requestItemId = requestDetail.items[0].id

    const createdOrder = await api<IdResponse>(page.request, 'POST', '/purchasing/orders', {
      vendor_id: VENDOR_ID,
      buyer_company_id: COMPANY_ID,
      destination_outlet_id: OUTLET_ID,
      purchase_request_ids: [purchaseRequestId],
      currency_code: 'IDR',
      exchange_rate: 1,
      expected_delivery_date: today(7),
      payment_terms: 'NET 14',
      notes: poNote,
      items: [
        {
          purchase_request_item_id: requestItemId,
          item_type: 'PRODUCT',
          product_id: PRODUCT_ID,
          ingredient_id: null,
          unit_id: BOX_UNIT_ID,
          quantity_ordered: 5,
          unit_price: BOX_PRICE,
          discount_amount: 0,
          tax_rate: 0,
          tax_amount: 0,
          subtotal_amount: BOX_PRICE * 5,
          buyer_company_id: COMPANY_ID,
        },
      ],
    })
    purchaseOrderId = createdOrder.id
    await api(page.request, 'POST', `/purchasing/orders/${purchaseOrderId}/submit`)
    await api(page.request, 'POST', `/purchasing/orders/${purchaseOrderId}/approve`)
    const orderDetail = await api<AnyRecord>(page.request, 'GET', `/purchasing/orders/${purchaseOrderId}`)
    purchaseOrderNumber = orderDetail.purchase_order_number

    // 2) Buat Surat Jalan EXTERNAL_INBOUND tertaut PO lalu catat POD sebagian
    //    (4 box baik, 1 box rusak) dan ongkos kirim modul pengiriman.
    const deliveryOptions = await api<AnyRecord>(page.request, 'GET', '/delivery/options')
    const internalCourier = (deliveryOptions.couriers ?? []).find(
      (courier: AnyRecord) => courier.courier_type === 'INTERNAL',
    )
    expect(internalCourier, 'butuh minimal satu armada internal').toBeTruthy()
    const referenceDetail = await api<AnyRecord>(
      page.request,
      'GET',
      `/delivery/references/PURCHASE_ORDER/${purchaseOrderId}`,
    )
    expect(referenceDetail.items?.length ?? 0).toBeGreaterThan(0)

    const createdShipment = await api<IdResponse>(page.request, 'POST', '/delivery/shipments', {
      reference_type: 'PURCHASE_ORDER',
      reference_id: purchaseOrderId,
      shipment_scope: 'EXTERNAL_INBOUND',
      courier_id: internalCourier.id,
      company_id: COMPANY_ID,
      source_outlet_id: null,
      target_outlet_id: OUTLET_ID,
      vendor_id: VENDOR_ID,
      origin_address: 'Gudang Pemasok E2E',
      destination_address: 'Glory Clinic Kemang',
      total_packages: 1,
      notes: shipmentNotePrefix,
      items: referenceDetail.items.map((item: AnyRecord) => ({
        item_type: item.item_type,
        product_id: item.product_id,
        ingredient_id: item.ingredient_id,
        unit_id: item.unit_id,
        batch_id: item.batch_id,
        quantity_shipped: Number(item.remaining_quantity || item.quantity_reference),
        unit_value_amount: Number(item.unit_value_amount || 0),
        weight_gram: Number(item.weight_gram || 0),
        volume_cubic_centimeter: Number(item.volume_cubic_centimeter || 0),
      })),
      freight_costs: [
        {
          cost_type: 'BASE_FREIGHT',
          amount: 35_000,
          currency_code: 'IDR',
          exchange_rate: 1,
          payment_bearer: 'BUYER',
          notes: null,
        },
      ],
    })
    shipmentId = createdShipment.id
    await api(page.request, 'POST', `/delivery/shipments/${shipmentId}/manifest`)
    await api(page.request, 'POST', `/delivery/shipments/${shipmentId}/dispatch`)
    const shipmentDetail = await api<AnyRecord>(page.request, 'GET', `/delivery/shipments/${shipmentId}`)
    shipmentNumber = shipmentDetail.shipment_number
    const deliverItems = (shipmentDetail.items ?? []).map((item: AnyRecord, index: number) => ({
      id: item.id,
      quantity_received: index === 0 ? 4 : Number(item.quantity_shipped),
      quantity_damaged: index === 0 ? 1 : 0,
    }))
    await api(page.request, 'POST', `/delivery/shipments/${shipmentId}/deliver`, {
      received_by_name: 'Petugas Gudang E2E',
      damage_evidence_photo_url: 'https://evidence.test/pod-damage-e2e.jpg',
      items: deliverItems,
    })

    const orderWithDelivery = await api<AnyRecord>(
      page.request,
      'GET',
      `/purchasing/orders/${purchaseOrderId}`,
    )
    expect(orderWithDelivery.has_delivery_freight).toBe(true)
    expect(Number(orderWithDelivery.delivery_freight_total)).toBe(35_000)
    expect(orderWithDelivery.linked_shipments?.[0]?.status).toBe('DELIVERED')
    expect(orderWithDelivery.linked_shipments?.[0]?.shipment_number).toBe(shipmentNumber)

    // 3) Dari modal detail PO, klik tautan Lanjut Buat Penerimaan Barang (GRN).
    await page.goto('/purchasing/orders')
    await expect(page.getByRole('heading', { name: 'Pesanan Pembelian' })).toBeVisible()
    const orderRow = page.getByRole('row', { name: new RegExp(purchaseOrderNumber) })
    await expect(orderRow).toBeVisible({ timeout: 15_000 })
    await orderRow.getByRole('button', { name: 'Detail' }).click()
    const orderDialog = page.getByRole('dialog').filter({ hasText: purchaseOrderNumber }).last()
    await expect(orderDialog).toBeVisible()
    await expect(orderDialog.getByText('Surat Jalan Terkait', { exact: true })).toBeVisible()
    await expect(orderDialog.getByText(shipmentNumber, { exact: true }).first()).toBeVisible()
    const grnLink = orderDialog.getByRole('link', { name: /Lanjut Buat Penerimaan Barang \(GRN\)/ })
    await expect(grnLink).toBeVisible()
    await grnLink.click()

    await expect(page).toHaveURL(
      new RegExp(`/purchasing/receipts\\?purchase_order_id=${purchaseOrderId}&shipment_id=${shipmentId}`),
    )
    const receiptDialog = page.getByRole('dialog').filter({ hasText: 'Buat Penerimaan Barang' }).last()
    await expect(receiptDialog).toBeVisible({ timeout: 15_000 })

    // Combobox PO menampilkan dokumen terpilih satu kolom.
    await expect(
      receiptDialog.getByRole('combobox', { name: 'Cari pesanan pembelian' }),
    ).toContainText(purchaseOrderNumber, { timeout: 15_000 })

    // Banner nomor surat jalan + total ongkir modul pengiriman + field terkunci.
    await expect(receiptDialog.getByText(/Ongkos kirim sudah tercatat pada modul pengiriman/)).toBeVisible()
    await expect(
      receiptDialog.getByText(new RegExp(`Surat jalan terkait: ${shipmentNumber}`)),
    ).toBeVisible()
    const lockedShipping = receiptDialog.getByRole('spinbutton', { name: 'Ongkos kirim penerimaan' })
    await expect(lockedShipping).toBeDisabled()
    await expect(lockedShipping).toHaveValue('0')

    // Prefill kuantitas dari POD: diterima 5, baik 4, ditolak 1 dengan alasan.
    const receivedInput = receiptDialog.getByRole('spinbutton', { name: /Kuantitas diterima Eudora/ })
    const acceptedInput = receiptDialog.getByRole('spinbutton', { name: /Kuantitas baik Eudora/ })
    const rejectedInput = receiptDialog.getByRole('spinbutton', { name: /Kuantitas ditolak Eudora/ })
    await expect(receivedInput).toHaveValue('5')
    await expect(acceptedInput).toHaveValue('4')
    await expect(rejectedInput).toHaveValue('1')
    await expect(
      receiptDialog.getByRole('textbox', { name: /Alasan tolak Eudora/ }),
    ).toHaveValue(new RegExp(`Barang rusak tercatat pada bukti terima ${shipmentNumber}`))

    await receiptDialog.getByPlaceholder('Otomatis bila kosong').fill(batchNumber)
    await receiptDialog.locator('input[type="date"]').first().fill(today(365))
    await receiptDialog.getByRole('button', { name: 'Simpan Draf Penerimaan' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Penerimaan barang berhasil disimpan sebagai draf' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(receiptDialog).toHaveCount(0)

    goodsReceiptNumber = psql(
      `SELECT goods_receipt_number FROM purchasing.goods_receipts WHERE purchase_order_id = '${purchaseOrderId}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(goodsReceiptNumber).toBeTruthy()
    const draftReceipt = await api<AnyRecord>(
      page.request,
      'GET',
      `/purchasing/receipts/${psql(`SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = '${goodsReceiptNumber}' LIMIT 1;`)}`,
    )
    expect(Number(draftReceipt.shipping_cost)).toBe(0)
    expect(Number(draftReceipt.total_rejected)).toBe(1)
    goodsReceiptId = psql(
      `SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = '${goodsReceiptNumber}' LIMIT 1;`,
    )
    expect(goodsReceiptId).toBeTruthy()

    // 4) Posting GRN dari daftar agar stok batch dan opsi faktur/retur tersedia.
    await page.getByLabel('Cari penerimaan barang').fill(goodsReceiptNumber)
    const receiptRow = page.getByRole('row', { name: new RegExp(goodsReceiptNumber) })
    await expect(receiptRow).toBeVisible({ timeout: 15_000 })
    await receiptRow.getByRole('button', { name: 'Posting', exact: true }).click()
    await confirmAction(page, 'Posting Penerimaan')
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: `Penerimaan ${goodsReceiptNumber} berhasil diposting` }),
    ).toBeVisible({ timeout: 15_000 })
    expect(errors).toEqual([])
  })

  test('QC menolak barang lalu memusnahkan di tempat dan menerbitkan nota debit otomatis', async ({ page }) => {
    expect(goodsReceiptNumber).toBeTruthy()
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/purchasing/receipts')
    await expect(page.getByRole('heading', { name: 'Penerimaan Barang' })).toBeVisible()
    await page.getByLabel('Cari penerimaan barang').fill(goodsReceiptNumber)
    const row = page.getByRole('row', { name: new RegExp(goodsReceiptNumber) })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail', exact: true }).click()

    const detail = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('heading', { name: goodsReceiptNumber }) })
      .last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText(/masih memiliki 1 unit barang ditolak yang belum diselesaikan/)).toBeVisible()

    await detail.getByRole('button', { name: 'Musnahkan di Tempat' }).click()
    const destroy = page.getByRole('dialog').filter({ hasText: 'Musnahkan di Tempat' }).last()
    await expect(destroy).toBeVisible()
    await expect(destroy.getByText(/tidak pernah masuk stok/)).toBeVisible()

    await destroy.locator('select').first().selectOption('FINANCIAL_CREDIT')
    await destroy
      .getByPlaceholder('Tempel tautan foto barang dimusnahkan')
      .fill('https://evidence.test/destroy-on-site-e2e.jpg')
    await destroy.locator('tbody select').first().selectOption({ index: 1 })
    await destroy.locator('tbody input[type="number"]').nth(1).fill('0.3')
    await destroy.getByPlaceholder('Kondisi barang, saksi, atau nomor berita acara...').fill('Dimusnahkan disaksikan apoteker.')
    await destroy.getByRole('button', { name: 'Buat Pemusnahan' }).click()

    await expect(destroy).toHaveCount(0, { timeout: 15_000 })
    await expect(detail.getByText(/Pemusnahan WOF-.* berhasil dibuat dan menunggu persetujuan/)).toBeVisible()

    const wofId = psql(
      `SELECT id FROM waste.stock_write_offs WHERE source_type = 'GOODS_RECEIPT_REJECTION' AND source_document_id = '${goodsReceiptId}' ORDER BY created_at DESC LIMIT 1;`,
    )
    const wofNumber = psql(`SELECT write_off_number FROM waste.stock_write_offs WHERE id = '${wofId}';`)
    expect(wofNumber).toMatch(/^WOF-/)
    expect(
      psql(`SELECT deducts_inventory || '|' || status || '|' || write_off_reason || '|' || COALESCE(settlement_scheme, '')
              FROM waste.stock_write_offs WHERE id = '${wofId}';`),
    ).toBe('false|SUBMITTED|QC_REJECTED_DESTROY_ON_SITE|FINANCIAL_CREDIT')
    expect(
      psql(`SELECT COALESCE(evidence_photo_url, '') FROM waste.stock_write_offs WHERE id = '${wofId}';`),
    ).toBe('https://evidence.test/destroy-on-site-e2e.jpg')
    expect(
      psql(`SELECT rejected_resolved_quantity::text FROM purchasing.goods_receipt_items
              WHERE goods_receipt_id = '${goodsReceiptId}' AND quantity_rejected > 0;`),
    ).toBe('1.0000')
    // The non-stock line carries no batch because rejected goods never entered stock.
    expect(psql(`SELECT COALESCE(batch_id::text, '') FROM waste.stock_write_off_items WHERE stock_write_off_id = '${wofId}';`)).toBe('')

    // The related write-off surfaces as a badge in the receipt detail.
    const badge = detail.getByRole('link', { name: new RegExp(wofNumber) })
    await expect(badge).toBeVisible()

    // Approving the write-off must issue the financial debit note atomically
    // without reducing any batch balance.
    const stockBefore = psql(
      `SELECT COALESCE(SUM(bs.quantity), 0)::text
         FROM inventory.batch_stocks bs
         JOIN inventory.item_batches b ON b.id = bs.batch_id
        WHERE b.product_id = ${PRODUCT_ID} AND bs.outlet_id = ${OUTLET_ID};`,
    )
    await api(page.request, 'POST', `/waste/write-offs/${wofId}/approve`)
    expect(
      psql(`SELECT status FROM waste.stock_write_offs WHERE id = '${wofId}';`),
    ).toBe('APPROVED')
    expect(
      psql(`SELECT COALESCE(SUM(bs.quantity), 0)::text
              FROM inventory.batch_stocks bs
              JOIN inventory.item_batches b ON b.id = bs.batch_id
             WHERE b.product_id = ${PRODUCT_ID} AND bs.outlet_id = ${OUTLET_ID};`),
    ).toBe(stockBefore)
    expect(
      psql(`SELECT COUNT(*)::text FROM waste.clinical_waste_logs WHERE source_document_id = '${wofId}';`),
    ).not.toBe('0')
    const debitNoteNumber = psql(
      `SELECT debit_note_number FROM purchasing.debit_notes WHERE goods_receipt_id = '${goodsReceiptId}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(debitNoteNumber).toMatch(/^DN-/)
    expect(
      psql(`SELECT status FROM purchasing.debit_notes WHERE debit_note_number = '${debitNoteNumber}';`),
    ).toBe('ISSUED_TO_VENDOR')
    expect(errors).toEqual([])
  })


  test('Combobox AJAX Faktur Pemasok dan Nota Debit mengisi metadata otomatis', async ({ page }) => {
    expect(purchaseOrderNumber).toBeTruthy()
    expect(goodsReceiptNumber).toBeTruthy()
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    // --- Form Catat Faktur Pemasok -----------------------------------------
    await page.goto('/purchasing/bills')
    await expect(page.getByRole('heading', { name: 'Faktur Pemasok' })).toBeVisible()
    await page.getByRole('button', { name: 'Catat Faktur', exact: true }).first().click()
    const billDialog = page.getByRole('dialog').filter({ hasText: 'Catat Faktur Pemasok' }).last()
    await expect(billDialog).toBeVisible()

    const billCombo = billDialog.getByRole('combobox', {
      name: 'Cari pesanan pembelian yang dapat ditagih',
    })
    await billCombo.click()
    await billCombo.fill(purchaseOrderNumber)
    const billOption = page
      .getByRole('option')
      .filter({ hasText: purchaseOrderNumber })
      .first()
    await expect(billOption).toBeVisible({ timeout: 15_000 })
    await billOption.click()

    await expect(
      billDialog.getByRole('combobox', { name: 'Cari pesanan pembelian yang dapat ditagih' }),
    ).toContainText(purchaseOrderNumber)
    await expect(billDialog.getByText('Syarat Pembayaran', { exact: true })).toBeVisible()
    await expect(billDialog.getByText('PT Medika Distribusi Nusantara').first()).toBeVisible()
    await expect(billDialog.getByText('Jumlah Item', { exact: true })).toBeVisible()
    await expect(billDialog.getByText('GRN Terposting', { exact: true })).toBeVisible()
    // Nilai tagihan ditarik dari barang diterima: 4 box × Rp 1.200.000.
    await expect(billDialog.getByLabel('Subtotal faktur')).toHaveValue('4800000')

    await billDialog.getByLabel('Nomor faktur asli pemasok').fill(invoiceNumber)
    await billDialog.getByRole('button', { name: 'Simpan & Jalankan Three-Way Matching' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Faktur pemasok berhasil dicatat' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(billDialog).toHaveCount(0)

    // Endpoint AJAX faktur pemasok: hanya faktur belum lunas penuh dengan
    // sisa nilai kredit, terfilter vendor/GRN, lengkap dengan status 3-Way Match.
    const billCandidates = await api<AnyRecord[]>(
      page.request,
      'GET',
      `/purchasing/bills/search-for-return?q=${encodeURIComponent(invoiceNumber)}&vendor_id=${VENDOR_ID}&goods_receipt_id=${encodeURIComponent(goodsReceiptId)}&limit=15`,
    )
    expect(billCandidates.length).toBe(1)
    const billCandidate = billCandidates[0]
    const billNumber = String(billCandidate.vendor_bill_number)
    expect(billNumber).toMatch(/^BILL-/)
    expect(billCandidate.vendor_invoice_number).toBe(invoiceNumber)
    expect(billCandidate.vendor_name).toBe('PT Medika Distribusi Nusantara')
    expect(billCandidate.purchase_order_number).toBe(purchaseOrderNumber)
    expect(billCandidate.match_status).toBe('DISCREPANCY')
    expect(billCandidate.match_status_label).toBe('Selisih')
    expect(Number(billCandidate.remaining_creditable_amount)).toBeGreaterThan(0)
    expect(billCandidate.goods_receipt_id).toBe(goodsReceiptId)

    const paidSearch = await api<AnyRecord[]>(
      page.request,
      'GET',
      `/purchasing/bills/search-for-return?q=${encodeURIComponent(invoiceNumber)}&goods_receipt_id=${encodeURIComponent(goodsReceiptId)}&limit=15`,
    )
    expect(paidSearch.some((item) => item.bill_id === billCandidate.bill_id)).toBe(true)

    // --- Form Buat Nota Debit & Retur --------------------------------------
    await page.goto('/purchasing/returns')
    await expect(page.getByRole('heading', { name: 'Nota Debit & Retur Pembelian' })).toBeVisible()
    await page.getByRole('button', { name: 'Buat Nota Debit', exact: true }).first().click()
    const noteDialog = page.getByRole('dialog').filter({ hasText: 'Buat Nota Debit / Retur Pembelian' }).last()
    await expect(noteDialog).toBeVisible()

    const receiptCombo = noteDialog.getByRole('combobox', {
      name: 'Cari penerimaan barang yang dapat diretur',
    })
    await receiptCombo.click()
    await receiptCombo.fill(goodsReceiptNumber)
    const receiptOption = page
      .getByRole('option')
      .filter({ hasText: goodsReceiptNumber })
      .first()
    await expect(receiptOption).toBeVisible({ timeout: 15_000 })
    await receiptOption.click()

    await expect(
      noteDialog.getByRole('combobox', { name: 'Cari penerimaan barang yang dapat diretur' }),
    ).toContainText(goodsReceiptNumber)
    await expect(noteDialog.getByText('Status Penerimaan', { exact: true })).toBeVisible()
    await expect(noteDialog.getByText('PT Medika Distribusi Nusantara').first()).toBeVisible()

    // Faktur pemasok otomatis terpilih dari endpoint search-for-return dan
    // menampilkan nomor BILL, invoice vendor, status 3-Way Match, dan sisa kredit.
    const noteBillCombo = noteDialog.getByRole('combobox', {
      name: 'Cari faktur pemasok yang dapat dikreditkan',
    })
    await expect(noteBillCombo).toContainText(billNumber, { timeout: 15_000 })
    await expect(noteBillCombo).toContainText('Selisih')
    await noteBillCombo.click()
    const noteBillOption = page.getByRole('option').filter({ hasText: billNumber }).first()
    await expect(noteBillOption).toBeVisible({ timeout: 15_000 })
    await expect(noteBillOption).toContainText(invoiceNumber)
    await expect(noteBillOption).toContainText('Sisa kredit')
    await expect(noteBillOption).toContainText('Selisih')
    await noteBillOption.click()
    await expect(noteBillCombo).toContainText(billNumber)

    // Baris batch retur tersedia dengan sisa stok 4 box baik.
    const returnQuantity = noteDialog.getByRole('spinbutton', { name: /Kuantitas retur Eudora/ })
    await expect(returnQuantity).toHaveValue('4')
    await noteDialog.getByRole('checkbox', { name: /Pilih item Eudora/ }).check()
    await noteDialog.getByLabel('Catatan retur').fill('Satu box rusak dari POD dikembalikan ke pemasok.')
    await noteDialog.getByRole('button', { name: 'Simpan Draf Nota Debit' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Nota debit berhasil disimpan sebagai draf' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(noteDialog).toHaveCount(0)
    expect(errors).toEqual([])
  })
})

/**
 * DEVICE end-to-end: PR → PO via API, lalu GRN lewat UI dengan nomor seri per
 * unit, garansi, dan ruangan. Setelah posting, unit wajib terdaftar di
 * master.devices dengan kode DEV- dan muncul pada matriks alur dokumen.
 */
test.describe.serial('Pengadaan Perangkat DEVICE End-to-End', () => {
  const stamp = Date.now().toString().slice(-8)
  const deviceName = `E2E Perangkat ${stamp}`
  const serialNumber = `E2E-DEV-SN-${stamp}`
  const prNotes = `Permintaan E2E perangkat ${stamp}`
  const poNotes = `PO E2E perangkat ${stamp}`

  let pcsUnitId = 0
  let prId = ''
  let prItemId = ''
  let poId = ''
  let poNumber = ''
  let grnId = ''
  let grnNumber = ''
  let deviceCode = ''

  const purgeDeviceE2E = () => {
    if (!stamp) return
    psql(`
      CREATE TEMP TABLE _dev AS SELECT id FROM master.devices WHERE serial_number = '${serialNumber}';
      CREATE TEMP TABLE _po AS SELECT id FROM purchasing.purchase_orders WHERE notes = '${poNotes}';
      CREATE TEMP TABLE _grn AS SELECT id FROM purchasing.goods_receipts
        WHERE purchase_order_id IN (SELECT id FROM _po);
      CREATE TEMP TABLE _pr AS SELECT id FROM purchasing.purchase_requests WHERE notes = '${prNotes}';
      DELETE FROM inventory.item_request_purchase_request_links WHERE purchase_request_id IN (SELECT id FROM _pr);
      DELETE FROM purchasing.purchasing_audit_logs WHERE entity_id IN (SELECT id FROM _grn UNION SELECT id FROM _po UNION SELECT id FROM _pr);
      DELETE FROM purchasing.three_way_matches WHERE purchase_order_id IN (SELECT id FROM _po);
      DELETE FROM purchasing.vendor_bills WHERE purchase_order_id IN (SELECT id FROM _po);
      DELETE FROM inventory.stock_movement_details WHERE stock_movement_id IN
        (SELECT id FROM inventory.stock_movements WHERE source_document_id IN (SELECT id FROM _grn));
      DELETE FROM inventory.stock_movements WHERE source_document_id IN (SELECT id FROM _grn);
      DELETE FROM inventory.cost_adjustments WHERE source_document_id IN (SELECT id FROM _grn);
      DELETE FROM purchasing.goods_receipt_items WHERE goods_receipt_id IN (SELECT id FROM _grn);
      DELETE FROM purchasing.goods_receipts WHERE id IN (SELECT id FROM _grn);
      DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id IN (SELECT id FROM _po);
      DELETE FROM purchasing.purchase_orders WHERE id IN (SELECT id FROM _po);
      DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id IN (SELECT id FROM _pr);
      DELETE FROM purchasing.purchase_requests WHERE id IN (SELECT id FROM _pr);
      DELETE FROM master.devices WHERE id IN (SELECT id FROM _dev);
    `)
  }

  test.beforeAll(async ({ request }) => {
    purgeDeviceE2E()
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    token = (await response.json())?.data?.access_token
    expect(token).toBeTruthy()
    pcsUnitId = Number(psql(`SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1;`))
    expect(pcsUnitId).toBeGreaterThan(0)
  })

  test.afterAll(() => {
    purgeDeviceE2E()
  })

  test('GRN perangkat mencatat nomor seri, garansi, ruangan, dan mendaftarkan unit DEV-', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))

    // 1) PR DEVICE melewati L1/L2 lalu dikonversi menjadi PO yang disetujui.
    const created = await api<IdResponse>(page.request, 'POST', '/purchasing/requests', {
      requesting_department_id: DEPARTMENT_ID,
      destination_outlet_id: OUTLET_ID,
      buyer_company_id: COMPANY_ID,
      purpose: 'STOCK_REPLENISHMENT',
      urgency: 'NORMAL',
      priority: 'MEDIUM',
      notes: prNotes,
      items: [
        {
          item_type: 'DEVICE',
          product_id: null,
          ingredient_id: null,
          device_type: 'MEDICAL',
          device_name: deviceName,
          device_brand: 'Philips',
          device_model: 'IntelliVue MX450',
          reference_device_id: null,
          unit_id: pcsUnitId,
          quantity_requested: 1,
          buyer_company_id: COMPANY_ID,
          notes: null,
        },
      ],
    })
    prId = created.id
    await api(page.request, 'POST', `/purchasing/requests/${prId}/submit`)
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-1`)
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-2`)
    const pr = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${prId}`)
    prItemId = pr.items[0].id
    expect(pr.items[0].item_type).toBe('DEVICE')

    const order = await api<IdResponse>(page.request, 'POST', '/purchasing/orders', {
      vendor_id: VENDOR_ID,
      buyer_company_id: COMPANY_ID,
      destination_outlet_id: OUTLET_ID,
      purchase_request_ids: [prId],
      currency_code: 'IDR',
      exchange_rate: 1,
      expected_delivery_date: today(7),
      payment_terms: 'NET 14',
      notes: poNotes,
      items: [
        {
          purchase_request_item_id: prItemId,
          item_type: 'DEVICE',
          product_id: null,
          ingredient_id: null,
          device_type: 'MEDICAL',
          device_name: deviceName,
          device_brand: 'Philips',
          device_model: 'IntelliVue MX450',
          reference_device_id: null,
          unit_id: pcsUnitId,
          quantity_ordered: 1,
          unit_price: 45_000_000,
          discount_amount: 0,
          tax_rate: 0,
          tax_amount: 0,
          subtotal_amount: 45_000_000,
          buyer_company_id: COMPANY_ID,
        },
      ],
    })
    poId = order.id
    await api(page.request, 'POST', `/purchasing/orders/${poId}/submit`)
    await api(page.request, 'POST', `/purchasing/orders/${poId}/approve`)
    poNumber = (await api<AnyRecord>(page.request, 'GET', `/purchasing/orders/${poId}`)).purchase_order_number

    // 2) GRN lewat UI: sub-tabel unit perangkat meminta satu nomor seri per unit.
    await signIn(page)
    await page.goto(`/purchasing/receipts?purchase_order_id=${poId}`)
    const receiptDialog = page.getByRole('dialog').filter({ hasText: 'Buat Penerimaan Barang' }).last()
    await expect(receiptDialog).toBeVisible({ timeout: 15_000 })
    await expect(receiptDialog.getByText(deviceName, { exact: true }).first()).toBeVisible({ timeout: 15_000 })
    await expect(receiptDialog.getByText('Unit Perangkat Baik (1)', { exact: true })).toBeVisible()
    await pickMasterOption(page, 'grn-form-courier', 'Armada', 'Armada Internal', '/master/couriers')

    await receiptDialog.getByLabel(`Nomor seri unit 1 ${deviceName}`).fill(serialNumber)
    await receiptDialog.getByLabel(`Garansi unit 1 ${deviceName}`).fill(today(730))
    const roomSelect = receiptDialog.getByLabel(`Ruangan unit 1 ${deviceName}`)
    const roomCount = await roomSelect.locator('option').count()
    if (roomCount > 1) await roomSelect.selectOption({ index: 1 })

    await receiptDialog.getByRole('button', { name: 'Simpan Draf Penerimaan' }).click()
    await expect(receiptDialog).toHaveCount(0)
    grnNumber = psql(
      `SELECT goods_receipt_number FROM purchasing.goods_receipts WHERE purchase_order_id = '${poId}' ORDER BY created_at DESC LIMIT 1;`,
    )
    grnId = psql(`SELECT id FROM purchasing.goods_receipts WHERE goods_receipt_number = '${grnNumber}';`)
    expect(grnNumber).toMatch(/^GRN-/)

    await page.getByLabel('Cari penerimaan barang').fill(grnNumber)
    const receiptRow = page.getByRole('row', { name: new RegExp(grnNumber) })
    await expect(receiptRow).toBeVisible({ timeout: 15_000 })
    await receiptRow.getByRole('button', { name: 'Posting', exact: true }).click()
    await confirmAction(page, 'Posting Penerimaan')
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: `Penerimaan ${grnNumber} berhasil diposting` }),
    ).toBeVisible({ timeout: 15_000 })

    // 3) Unit terdaftar otomatis dengan kode DEV- dan biaya perolehan.
    const registered = psql(
      `SELECT device_code || '|' || operational_status || '|' || outlet_id FROM master.devices WHERE serial_number = '${serialNumber}';`,
    )
    const [code, status, outlet] = registered.split('|')
    deviceCode = code
    expect(code).toMatch(/^DEV-/)
    expect(status).toBe('AVAILABLE')
    expect(Number(outlet)).toBe(OUTLET_ID)
    // Biaya perolehan tersimpan (harga bersih PO setelah diskon + ongkir GRN).
    expect(
      Number(psql(`SELECT acquisition_cost::text FROM master.devices WHERE serial_number = '${serialNumber}';`)),
    ).toBeGreaterThan(0)

    // 4) Halaman master perangkat menampilkan badge dan metadata unit.
    await page.goto('/master/devices')
    await page.getByLabel('Cari perangkat').fill(serialNumber)
    const deviceRow = page.getByRole('row', { name: new RegExp(serialNumber) })
    await expect(deviceRow).toBeVisible({ timeout: 15_000 })
    await expect(deviceRow).toContainText(deviceCode)
    await expect(deviceRow).toContainText(poNumber)
    await expect(deviceRow).toContainText(grnNumber)

    // 5) Matriks alur dokumen memuat kode perangkat dan nomor serinya.
    await page.goto(`/supply-chain/lineage?type=PURCHASE_ORDER&id=${poId}`)
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    await expect(page.getByText(deviceCode, { exact: true }).first()).toBeVisible({ timeout: 15_000 })
    await expect(page.getByText(new RegExp(`SN: ${serialNumber}`)).first()).toBeVisible()
    expect(errors).toEqual([])
  })
})

/**
 * Form pengadaan perangkat: memastikan tombol "Tambah Perangkat" pada form PR
 * dan Pesanan Pembelian benar-benar mengirim metadata DEVICE, serta konversi
 * PR perangkat ke PO tidak lagi gagal dengan "nama perangkat wajib diisi"
 * ketika pengguna tidak mengetik ulang spesifikasi.
 */
test.describe.serial('Form Pengadaan Perangkat — PR dan PO', () => {
  const stamp = Date.now().toString().slice(-8)
  const prNotes = `Permintaan E2E form perangkat ${stamp}`
  const conversionNotes = `PO E2E form perangkat ${stamp}`
  const directNotes = `PO E2E langsung perangkat ${stamp}`
  const deviceName = `E2E USG Form ${stamp}`
  const directDeviceName = `E2E Kasir Form ${stamp}`

  let pcsUnitId = 0
  let prId = ''
  let prNumber = ''
  let orderId = ''

  const purgeFormDeviceE2E = () => {
    psql(`
      CREATE TEMP TABLE _fpo AS SELECT id FROM purchasing.purchase_orders
        WHERE notes IN ('${conversionNotes}', '${directNotes}');
      CREATE TEMP TABLE _fpr AS SELECT id FROM purchasing.purchase_requests WHERE notes = '${prNotes}';
      DELETE FROM purchasing.purchasing_audit_logs
        WHERE entity_id IN (SELECT id FROM _fpo UNION SELECT id FROM _fpr);
      DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id IN (SELECT id FROM _fpo);
      DELETE FROM purchasing.purchase_orders WHERE id IN (SELECT id FROM _fpo);
      DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id IN (SELECT id FROM _fpr);
      DELETE FROM purchasing.purchase_requests WHERE id IN (SELECT id FROM _fpr);
    `)
  }

  test.beforeAll(async ({ request }) => {
    purgeFormDeviceE2E()
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    token = (await response.json())?.data?.access_token
    expect(token).toBeTruthy()
    pcsUnitId = Number(psql(`SELECT id FROM master.units WHERE code = 'PCS' LIMIT 1;`))
    expect(pcsUnitId).toBeGreaterThan(0)
  })

  test.afterAll(() => {
    purgeFormDeviceE2E()
  })

  test('PR perangkat dari form UI dikonversi menjadi PO dengan spesifikasi tersalin', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/purchasing/requests')
    await expect(page.getByRole('heading', { name: 'Permintaan Pembelian' })).toBeVisible()
    await page.getByRole('button', { name: 'Buat Permintaan' }).first().click()
    const prDialog = page.getByRole('dialog').filter({ hasText: 'Buat Permintaan Pembelian' }).last()
    await expect(prDialog).toBeVisible()

    // Header wajib terisi; departemen & PT pembeli memakai pilihan eksplisit.
    await prDialog.locator('select').nth(0).selectOption(String(DEPARTMENT_ID))
    await prDialog.locator('select').nth(1).selectOption(String(COMPANY_ID))
    await prDialog.getByPlaceholder('Keterangan tambahan (opsional)').fill(prNotes)

    await prDialog.getByRole('button', { name: 'Tambah Perangkat' }).click()
    await expect(prDialog.getByText('Perangkat / Alat Klinik')).toBeVisible()
    // Hapus baris barang kosong agar permintaan hanya berisi unit perangkat.
    await prDialog.getByRole('button', { name: 'Hapus Baris' }).first().click()
    await prDialog.getByLabel(/Jenis perangkat baris \d+/).last().selectOption('MEDICAL')
    await prDialog.getByLabel(/Nama perangkat baris \d+/).last().fill(deviceName)
    await prDialog.getByLabel(/Merek perangkat baris \d+/).last().fill('Mindray')
    await prDialog.getByLabel(/Model perangkat baris \d+/).last().fill('DC-40')
    await prDialog.getByLabel(/Jumlah perangkat baris \d+/).last().fill('1')
    await expect(prDialog.getByText(/Satuan perangkat otomatis/)).toBeVisible()
    await expect(prDialog.getByText(/kuantitas dalam unit utuh/)).toBeVisible()
    await prDialog.getByRole('button', { name: 'Simpan Draf' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Permintaan pembelian berhasil dibuat sebagai draf.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(prDialog).toHaveCount(0)

    prNumber = psql(
      `SELECT purchase_request_number FROM purchasing.purchase_requests WHERE notes = '${prNotes}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(prNumber).toMatch(/^PR-/)
    prId = psql(`SELECT id FROM purchasing.purchase_requests WHERE purchase_request_number = '${prNumber}';`)

    const saved = await api<AnyRecord>(page.request, 'GET', `/purchasing/requests/${prId}`)
    expect(saved.items[0].item_type).toBe('DEVICE')
    expect(saved.items[0].device_name).toBe(deviceName)
    expect(saved.items[0].device_brand).toBe('Mindray')
    expect(saved.items[0].device_model).toBe('DC-40')
    expect(Number(saved.items[0].quantity_requested)).toBe(1)

    // Setujui lewat API agar fokus skenario ada pada konversi UI.
    await api(page.request, 'POST', `/purchasing/requests/${prId}/submit`)
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-1`)
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-2`)

    await page.goto('/purchasing/orders')
    await page.getByRole('button', { name: 'Buat Pesanan' }).first().click()
    const orderDialog = page.getByRole('dialog').filter({ hasText: 'Buat Pesanan Pembelian' }).last()
    await expect(orderDialog).toBeVisible()
    await pickMasterOption(page, 'po-form-vendor', 'Medika', 'PT Medika Distribusi Nusantara', '/master/vendors')

    const prLabel = orderDialog.locator('label').filter({ hasText: prNumber }).first()
    await expect(prLabel).toBeVisible({ timeout: 15_000 })
    await prLabel.getByRole('checkbox').check()

    // Pratinjau menegaskan metadata disalin dari PR, bukan diketik ulang.
    await expect(orderDialog.getByText('Metadata disalin dari permintaan pembelian')).toBeVisible({ timeout: 15_000 })
    await expect(orderDialog.getByText(deviceName, { exact: true }).first()).toBeVisible()
    await expect(orderDialog.getByText('Merek Mindray')).toBeVisible()
    await expect(orderDialog.getByText('Model DC-40')).toBeVisible()
    await orderDialog.getByPlaceholder('Keterangan tambahan (opsional)').fill(conversionNotes)
    await orderDialog.getByLabel('Harga perangkat baris 1').fill('45000000')
    await orderDialog.getByRole('button', { name: 'Simpan Draf Pesanan' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Pesanan pembelian berhasil dibuat sebagai draf.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(orderDialog).toHaveCount(0)

    orderId = psql(
      `SELECT id FROM purchasing.purchase_orders WHERE notes = '${conversionNotes}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(orderId.length).toBeGreaterThan(0)
    expect(
      psql(`SELECT item_type || '|' || COALESCE(device_type, '') || '|' || COALESCE(device_name, '') || '|' ||
                   COALESCE(device_brand, '') || '|' || COALESCE(device_model, '') || '|' || unit_id::text
              FROM purchasing.purchase_order_items WHERE purchase_order_id = '${orderId}' LIMIT 1;`),
    ).toBe(`DEVICE|MEDICAL|${deviceName}|Mindray|DC-40|${pcsUnitId}`)
    expect(errors).toEqual([])
  })

  test('PO langsung dengan perangkat menyimpan spesifikasi dari form', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/purchasing/orders')
    await page.getByRole('button', { name: 'Buat Pesanan' }).first().click()
    const orderDialog = page.getByRole('dialog').filter({ hasText: 'Buat Pesanan Pembelian' }).last()
    await expect(orderDialog).toBeVisible()
    await orderDialog.getByRole('button', { name: 'Pesanan Langsung' }).click()
    await pickMasterOption(page, 'po-form-vendor', 'Medika', 'PT Medika Distribusi Nusantara', '/master/vendors')
    await orderDialog.getByRole('button', { name: 'Tambah Perangkat' }).click()
    await pickMasterOption(page, 'po-device-ref-1', 'POS-BKS01-01', 'POS-BKS01-01', '/master/devices')
    await expect(orderDialog.getByLabel('Nama perangkat baris 1')).toHaveValue('Mesin Kasir Bekasi Summarecon')
    await orderDialog.getByTestId('po-device-ref-1').getByRole('button', { name: 'Hapus pilihan' }).click()

    await orderDialog.getByLabel('Jenis perangkat baris 1').selectOption('POS')
    await orderDialog.getByLabel('Nama perangkat baris 1').fill(directDeviceName)
    await orderDialog.getByLabel('Merek perangkat baris 1').fill('Epson')
    await orderDialog.getByLabel('Model perangkat baris 1').fill('TM-T82')
    await orderDialog.getByLabel('Kuantitas perangkat baris 1').fill('2')
    await orderDialog.getByLabel('Harga perangkat baris 1').fill('4500000')
    await orderDialog.getByPlaceholder('Keterangan tambahan (opsional)').fill(directNotes)
    await orderDialog.getByRole('button', { name: 'Simpan Draf Pesanan' }).click()
    await expect(
      page.getByTestId('purchasing-toast').filter({ hasText: 'Pesanan pembelian berhasil dibuat sebagai draf.' }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(orderDialog).toHaveCount(0)

    orderId = psql(
      `SELECT id FROM purchasing.purchase_orders WHERE notes = '${directNotes}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(
      psql(`SELECT item_type || '|' || COALESCE(device_type, '') || '|' || COALESCE(device_name, '') || '|' ||
                   COALESCE(device_brand, '') || '|' || COALESCE(device_model, '') || '|' || quantity_ordered::text
              FROM purchasing.purchase_order_items WHERE purchase_order_id = '${orderId}' LIMIT 1;`),
    ).toBe(`DEVICE|POS|${directDeviceName}|Epson|TM-T82|2.0000`)
    expect(errors).toEqual([])
  })
})
