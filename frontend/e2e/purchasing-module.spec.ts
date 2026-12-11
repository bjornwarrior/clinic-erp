import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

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

function today(offsetDays = 0): string {
  const date = new Date()
  date.setDate(date.getDate() + offsetDays)
  return date.toISOString().slice(0, 10)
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
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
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
})
