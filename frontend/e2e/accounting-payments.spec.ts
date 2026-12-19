import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

/**
 * E2E verification for Sprint 3 accounting write path & vendor bill payments
 * (PRD-018):
 *  1. SUPER_ADMIN records a partial payment and a full payment on
 *     /purchasing/bills, observes "Dibayar Sebagian" -> "Lunas", voids the
 *     payments with a mandatory reason and verifies the Jurnal Akuntansi panel
 *     stays balanced (including REVERSAL entries).
 *  2. INVENTORY_MGR (operational role) never sees the Jurnal Akuntansi panel or
 *     the payment action and receives HTTP 403 from the journal endpoint.
 *
 * All payments, journals, reversals, audit rows and bill balances created by
 * this spec are removed in afterAll (and stale leftovers before the run).
 */

const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'
const BILL_NUMBER = 'BILL-202612-0001'
const OUTLET_ID = 15
const STAMP = Date.now().toString().slice(-8)
const REF_PREFIX = 'E2E-BP-'
const PARTIAL_AMOUNT = 1_000_000
const FULL_AMOUNT = 2_696_000
const PARTIAL_REF = `${REF_PREFIX}PARTIAL-${STAMP}`
const FULL_REF = `${REF_PREFIX}FULL-${STAMP}`
const VOID_FULL_REASON = `E2E pembatalan pembayaran penuh ${STAMP}`
const VOID_PARTIAL_REASON = `E2E pembatalan pembayaran sebagian ${STAMP}`

let superAdminToken = ''
let billId = ''

type JournalLineRecord = {
  id: string
  account_code: string
  account_name: string
  outlet_name: string | null
  debit_amount: string
  credit_amount: string
}

type JournalEntryRecord = {
  id: string
  journal_number: string
  entry_type: string
  status: string
  is_reversed: boolean
  reversal_of_entry_id: string | null
  reversal_reason: string | null
  event_type: string
  source_document_type: string | null
  source_document_id: string | null
  source_document_number: string | null
  total_debit_amount: string
  total_credit_amount: string
  lines: JournalLineRecord[]
}

function psql(sql: string): string {
  return execFileSync(
    'docker',
    ['exec', 'erp_postgres', 'psql', '-U', 'erp_user', '-d', 'erp_db', '-v', 'ON_ERROR_STOP=1', '-Atc', sql],
    { encoding: 'utf8' },
  ).trim()
}

function targetPaymentIds(): string {
  return `SELECT id FROM purchasing.vendor_bill_payments
          WHERE vendor_bill_id = '${billId}' AND reference_number LIKE '${REF_PREFIX}%'`
}

function originalEntryIds(): string {
  return `SELECT id FROM accounting.journal_entries
          WHERE source_document_type = 'VENDOR_BILL_PAYMENT'
            AND source_document_id IN (${targetPaymentIds()})`
}

function allEntryIds(): string {
  const originals = originalEntryIds()
  return `${originals} UNION
          SELECT id FROM accounting.journal_entries
          WHERE reversal_of_entry_id IN (${originals})`
}

function cleanup(): void {
  if (!billId) return
  // Accounting audit rows of the original and reversal journals.
  psql(`DELETE FROM accounting.accounting_audit_logs
        WHERE entity_type = 'JOURNAL_ENTRY'
          AND entity_id IN (SELECT id::text FROM accounting.journal_entries WHERE id IN (${allEntryIds()}));`)
  // Purchasing audit rows of PAYMENT_RECORDED / PAYMENT_VOIDED.
  psql(`DELETE FROM purchasing.purchasing_audit_logs
        WHERE entity_type = 'VENDOR_BILL'
          AND entity_id = '${billId}'
          AND action IN ('PAYMENT_RECORDED', 'PAYMENT_VOIDED')
          AND new_values->>'document_number' IN (
            SELECT payment_number FROM purchasing.vendor_bill_payments
            WHERE vendor_bill_id = '${billId}' AND reference_number LIKE '${REF_PREFIX}%'
          );`)
  // Journal lines then reversal entries before their originals (self FK).
  psql(`DELETE FROM accounting.journal_entry_lines WHERE journal_entry_id IN (${allEntryIds()});`)
  psql(`DELETE FROM accounting.journal_entries WHERE reversal_of_entry_id IN (${originalEntryIds()});`)
  psql(`DELETE FROM accounting.journal_entries WHERE id IN (${originalEntryIds()});`)
  psql(`DELETE FROM purchasing.vendor_bill_payments WHERE id IN (${targetPaymentIds()});`)
  // Restore the bill balance from the remaining POSTED payments.
  psql(`WITH sums AS (
          SELECT vb.id, vb.total_amount, vb.credited_amount, vb.payment_status,
                 COALESCE(SUM(vbp.amount) FILTER (WHERE vbp.status = 'POSTED'), 0) AS active_paid
          FROM purchasing.vendor_bills vb
          LEFT JOIN purchasing.vendor_bill_payments vbp ON vbp.vendor_bill_id = vb.id
          WHERE vb.id = '${billId}'
          GROUP BY vb.id
        )
        UPDATE purchasing.vendor_bills vb
        SET paid_amount = s.active_paid,
            payment_status = CASE
              WHEN s.payment_status = 'CANCELLED' THEN 'CANCELLED'
              WHEN s.active_paid > 0 AND s.active_paid >= GREATEST(s.total_amount - s.credited_amount, 0) THEN 'PAID'
              WHEN s.active_paid > 0 THEN 'PARTIALLY_PAID'
              WHEN GREATEST(s.total_amount - s.credited_amount, 0) <= 0 THEN 'PAID'
              ELSE 'UNPAID'
            END,
            updated_at = NOW()
        FROM sums s
        WHERE vb.id = s.id;`)
}

async function signInViaApi(request: APIRequestContext, identifier: string, password: string): Promise<string> {
  const response = await request.post(`${API_BASE_URL}/auth/login`, {
    data: { identifier, password, force_takeover: true },
  })
  expect(response.ok(), `Login ${identifier} gagal (${response.status()})`).toBeTruthy()
  const body = await response.json()
  const accessToken: string | undefined = body?.data?.access_token
  expect(accessToken, `Token ${identifier} harus tersedia`).toBeTruthy()
  return accessToken as string
}

async function applySession(page: Page, accessToken: string): Promise<void> {
  await page.addInitScript(
    ([accessKey, outletKey, tokenValue, outletValue]) => {
      window.localStorage.setItem(accessKey, tokenValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, accessToken, String(OUTLET_ID)] as [string, string, string, string],
  )
}

async function fetchBillJournals(request: APIRequestContext, token: string): Promise<JournalEntryRecord[]> {
  const response = await request.get(
    `${API_BASE_URL}/accounting/journals/by-source?source_document_type=VENDOR_BILL&source_document_id=${billId}`,
    { headers: { Authorization: `Bearer ${token}` } },
  )
  expect(response.status(), 'Endpoint jurnal by-source harus 200 untuk Super Admin').toBe(200)
  const body = await response.json()
  return (body?.data ?? []) as JournalEntryRecord[]
}

function assertBalancedEntry(entry: JournalEntryRecord): void {
  expect(entry.status).toBe('POSTED')
  const totalDebit = Number(entry.total_debit_amount)
  const totalCredit = Number(entry.total_credit_amount)
  expect(totalDebit).toBeGreaterThan(0)
  expect(totalCredit).toBe(totalDebit)
  const lineDebit = (entry.lines ?? []).reduce((sum, line) => sum + Number(line.debit_amount), 0)
  const lineCredit = (entry.lines ?? []).reduce((sum, line) => sum + Number(line.credit_amount), 0)
  expect(lineDebit).toBeCloseTo(totalDebit, 4)
  expect(lineCredit).toBeCloseTo(totalCredit, 4)
}

function billState(): string {
  return psql(`SELECT paid_amount::text || '|' || payment_status FROM purchasing.vendor_bills WHERE id = '${billId}';`)
}

async function verifyBalancedJournalPanel(panel: Locator, expectedCount: number): Promise<void> {
  const cards = panel.locator('article')
  await expect(cards).toHaveCount(expectedCount)
  for (let index = 0; index < expectedCount; index += 1) {
    const card = cards.nth(index)
    await expect(card.getByText('Tercatat', { exact: true })).toBeVisible()
    const totals = card.locator('tfoot td')
    await expect(totals).toHaveCount(3)
    await expect(totals.nth(0)).toContainText('Total Seimbang')
    const debitText = ((await totals.nth(1).textContent()) ?? '').trim()
    const creditText = ((await totals.nth(2).textContent()) ?? '').trim()
    expect(debitText, 'total debit jurnal harus terisi').not.toBe('')
    expect(creditText, 'total kredit jurnal harus seimbang dengan debit').toBe(debitText)
  }
}

test.beforeAll(async ({ request }) => {
  superAdminToken = await signInViaApi(request, 'superadmin', 'GloryAdmin2026!')
  billId = psql(`SELECT id FROM purchasing.vendor_bills WHERE vendor_bill_number = '${BILL_NUMBER}';`)
  expect(billId).toMatch(/^[0-9a-f-]{36}$/i)
  cleanup()
})

test.afterAll(() => {
  cleanup()
})

test('SUPER_ADMIN mencatat pembayaran sebagian & penuh, membatalkan, dan panel Jurnal Akuntansi tetap seimbang', async ({
  page,
}) => {
  const pageErrors: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))
  await applySession(page, superAdminToken)

  await page.goto('/purchasing/bills')
  await expect(page.getByRole('heading', { name: 'Faktur Pemasok' })).toBeVisible()

  const listRow = page.getByRole('row', { name: new RegExp(BILL_NUMBER) })
  await expect(listRow).toBeVisible()
  await expect(listRow.getByText('Belum Lunas', { exact: true })).toBeVisible()

  // --- 1. Pembayaran parsial ---
  await listRow.getByRole('button', { name: 'Detail' }).click()
  const detail = page.getByRole('dialog', { name: BILL_NUMBER, exact: true })
  await expect(detail).toBeVisible()
  await detail.getByRole('button', { name: 'Catat Pembayaran', exact: true }).click()

  const paymentDialog = page.getByRole('dialog', { name: 'Catat Pembayaran Faktur', exact: true })
  await expect(paymentDialog).toBeVisible()
  await paymentDialog.getByLabel('Nominal pembayaran faktur').fill(String(PARTIAL_AMOUNT))
  await paymentDialog.getByLabel('Metode pembayaran faktur').selectOption({ label: 'Tunai' })
  await paymentDialog.getByLabel('Nomor referensi pembayaran faktur').fill(PARTIAL_REF)
  await paymentDialog.getByLabel('Catatan pembayaran faktur').fill('E2E pembayaran sebagian')
  await paymentDialog.getByRole('button', { name: 'Simpan Pembayaran', exact: true }).click()
  await expect(paymentDialog).toHaveCount(0)

  await expect(detail.getByText('Dibayar Sebagian', { exact: true }).first()).toBeVisible()
  expect(billState()).toBe('1000000.0000|PARTIALLY_PAID')

  const paymentHistory = detail.getByRole('region', { name: 'Riwayat Pembayaran Faktur' })
  const partialRow = paymentHistory.locator('tbody tr').filter({ hasText: PARTIAL_REF })
  await expect(partialRow).toBeVisible()
  await expect(partialRow.getByText('Tercatat', { exact: true })).toBeVisible()

  const journalPanel = detail.getByRole('region', { name: 'Jurnal Akuntansi Dokumen' })
  await expect(journalPanel).toBeVisible()
  await expect(journalPanel.getByRole('heading', { name: 'Jurnal Akuntansi' })).toBeVisible()
  await expect(journalPanel.getByText('Pembayaran Faktur').first()).toBeVisible()
  await verifyBalancedJournalPanel(journalPanel, 1)

  const afterPartial = await fetchBillJournals(page.request, superAdminToken)
  expect(afterPartial).toHaveLength(1)
  expect(afterPartial[0].entry_type).toBe('AUTO')
  expect(afterPartial[0].event_type).toBe('VENDOR_BILL_PAYMENT')
  expect(afterPartial[0].source_document_number ?? '').toMatch(/^BP-/)
  expect(Number(afterPartial[0].total_debit_amount)).toBe(PARTIAL_AMOUNT)
  assertBalancedEntry(afterPartial[0])
  expect(afterPartial[0].lines.some((line) => line.account_code === '2000' && Number(line.debit_amount) === PARTIAL_AMOUNT)).toBe(true)
  expect(afterPartial[0].lines.some((line) => line.account_code === '1000' && Number(line.credit_amount) === PARTIAL_AMOUNT)).toBe(true)

  // Tutup modal untuk memverifikasi status baris daftar faktur.
  await detail.getByRole('button', { name: 'Tutup', exact: true }).click()
  await expect(detail).toHaveCount(0)
  await expect(listRow.getByText('Dibayar Sebagian', { exact: true })).toBeVisible()

  // --- 2. Pelunasan penuh ---
  await listRow.getByRole('button', { name: 'Detail' }).click()
  await expect(detail).toBeVisible()
  await detail.getByRole('button', { name: 'Catat Pembayaran', exact: true }).click()
  await expect(paymentDialog).toBeVisible()
  await paymentDialog.getByLabel('Nominal pembayaran faktur').fill(String(FULL_AMOUNT))
  await paymentDialog.getByLabel('Metode pembayaran faktur').selectOption({ label: 'Transfer Bank' })
  await paymentDialog.getByLabel('Bank pembayaran faktur').selectOption({ label: 'PT Bank Mandiri Tbk' })
  await paymentDialog.getByLabel('Nomor referensi pembayaran faktur').fill(FULL_REF)
  await paymentDialog.getByLabel('Catatan pembayaran faktur').fill('E2E pelunasan penuh')
  await paymentDialog.getByRole('button', { name: 'Simpan Pembayaran', exact: true }).click()
  await expect(paymentDialog).toHaveCount(0)

  await expect(detail.getByText('Lunas', { exact: true }).first()).toBeVisible()
  await expect(detail.getByRole('button', { name: 'Catat Pembayaran', exact: true })).toBeDisabled()
  expect(billState()).toBe('3696000.0000|PAID')

  const paymentHistoryAfterFull = detail.getByRole('region', { name: 'Riwayat Pembayaran Faktur' })
  const fullRow = paymentHistoryAfterFull.locator('tbody tr').filter({ hasText: FULL_REF })
  await expect(fullRow).toBeVisible()
  await expect(fullRow.getByText('Tercatat', { exact: true })).toBeVisible()
  const journalPanelAfterFull = detail.getByRole('region', { name: 'Jurnal Akuntansi Dokumen' })
  await verifyBalancedJournalPanel(journalPanelAfterFull, 2)

  const afterFull = await fetchBillJournals(page.request, superAdminToken)
  expect(afterFull).toHaveLength(2)
  afterFull.forEach(assertBalancedEntry)
  expect(afterFull.map((entry) => Number(entry.total_debit_amount)).sort((a, b) => a - b)).toEqual([
    PARTIAL_AMOUNT,
    FULL_AMOUNT,
  ])

  // Tutup modal untuk memverifikasi status "Lunas" pada daftar faktur.
  await detail.getByRole('button', { name: 'Tutup', exact: true }).click()
  await expect(detail).toHaveCount(0)
  await expect(listRow.getByText('Lunas', { exact: true })).toBeVisible()

  // --- 3. Void pembayaran penuh (alasan wajib) ---
  await listRow.getByRole('button', { name: 'Detail' }).click()
  await expect(detail).toBeVisible()
  const historyForVoid = detail.getByRole('region', { name: 'Riwayat Pembayaran Faktur' })
  const fullRowForVoid = historyForVoid.locator('tbody tr').filter({ hasText: FULL_REF })
  await expect(fullRowForVoid).toBeVisible()
  await fullRowForVoid.getByRole('button', { name: 'Batalkan (Void)', exact: true }).click()

  const fullVoidDialog = page.getByRole('dialog', { name: /^Batalkan pembayaran BP-/ })
  await expect(fullVoidDialog).toBeVisible()
  const fullVoidButton = fullVoidDialog.getByRole('button', { name: 'Batalkan (Void)', exact: true })
  await expect(fullVoidButton).toBeDisabled()
  await fullVoidDialog.getByRole('textbox').fill(VOID_FULL_REASON)
  await expect(fullVoidButton).toBeEnabled()
  await fullVoidButton.click()
  await expect(fullVoidDialog).toHaveCount(0)

  await expect(detail.getByText('Dibayar Sebagian', { exact: true }).first()).toBeVisible()
  expect(billState()).toBe('1000000.0000|PARTIALLY_PAID')
  await expect(fullRowForVoid.getByText('Dibatalkan', { exact: true })).toBeVisible()
  await expect(fullRowForVoid.getByText(VOID_FULL_REASON, { exact: true })).toBeVisible()

  const journalPanelAfterFullVoid = detail.getByRole('region', { name: 'Jurnal Akuntansi Dokumen' })
  await verifyBalancedJournalPanel(journalPanelAfterFullVoid, 3)
  await expect(journalPanelAfterFullVoid.getByText('Pembalik', { exact: true })).toHaveCount(1)
  await expect(journalPanelAfterFullVoid.getByText('Telah Dibalik', { exact: true })).toHaveCount(1)
  await expect(journalPanelAfterFullVoid.getByText(`Alasan pembalikan: ${VOID_FULL_REASON}`)).toBeVisible()

  const afterFullVoid = await fetchBillJournals(page.request, superAdminToken)
  expect(afterFullVoid).toHaveLength(3)
  afterFullVoid.forEach(assertBalancedEntry)
  const fullReversal = afterFullVoid.find((entry) => entry.entry_type === 'REVERSAL')
  expect(fullReversal).toBeTruthy()
  expect(fullReversal?.event_type).toBe('REVERSAL')
  expect(fullReversal?.reversal_reason).toBe(VOID_FULL_REASON)
  expect(Number(fullReversal?.total_debit_amount)).toBe(FULL_AMOUNT)
  const reversedFullOriginal = afterFullVoid.find((entry) => entry.id === fullReversal?.reversal_of_entry_id)
  expect(reversedFullOriginal).toBeTruthy()
  expect(reversedFullOriginal?.entry_type).toBe('AUTO')
  expect(reversedFullOriginal?.is_reversed).toBe(true)
  expect(Number(reversedFullOriginal?.total_debit_amount)).toBe(FULL_AMOUNT)

  // --- 4. Void pembayaran sebagian hingga faktur kembali Belum Lunas ---
  const partialRowForVoid = historyForVoid.locator('tbody tr').filter({ hasText: PARTIAL_REF })
  await expect(partialRowForVoid).toBeVisible()
  await partialRowForVoid.getByRole('button', { name: 'Batalkan (Void)', exact: true }).click()

  const partialVoidDialog = page.getByRole('dialog', { name: /^Batalkan pembayaran BP-/ })
  await expect(partialVoidDialog).toBeVisible()
  const partialVoidButton = partialVoidDialog.getByRole('button', { name: 'Batalkan (Void)', exact: true })
  await expect(partialVoidButton).toBeDisabled()
  await partialVoidDialog.getByRole('textbox').fill(VOID_PARTIAL_REASON)
  await expect(partialVoidButton).toBeEnabled()
  await partialVoidButton.click()
  await expect(partialVoidDialog).toHaveCount(0)

  await expect(detail.getByText('Belum Lunas', { exact: true }).first()).toBeVisible()
  expect(billState()).toBe('0.0000|UNPAID')
  await expect(partialRowForVoid.getByText('Dibatalkan', { exact: true })).toBeVisible()

  const journalPanelAfterAllVoids = detail.getByRole('region', { name: 'Jurnal Akuntansi Dokumen' })
  await verifyBalancedJournalPanel(journalPanelAfterAllVoids, 4)
  await expect(journalPanelAfterAllVoids.getByText('Pembalik', { exact: true })).toHaveCount(2)
  await expect(journalPanelAfterAllVoids.getByText('Telah Dibalik', { exact: true })).toHaveCount(2)
  await expect(journalPanelAfterAllVoids.getByText(`Alasan pembalikan: ${VOID_PARTIAL_REASON}`)).toBeVisible()

  const afterAllVoids = await fetchBillJournals(page.request, superAdminToken)
  expect(afterAllVoids).toHaveLength(4)
  afterAllVoids.forEach(assertBalancedEntry)
  expect(afterAllVoids.filter((entry) => entry.entry_type === 'AUTO' && entry.is_reversed)).toHaveLength(2)
  expect(afterAllVoids.filter((entry) => entry.entry_type === 'REVERSAL')).toHaveLength(2)

  await detail.getByRole('button', { name: 'Tutup', exact: true }).click()
  await expect(detail).toHaveCount(0)
  await expect(listRow.getByText('Belum Lunas', { exact: true })).toBeVisible()
  expect(pageErrors).toEqual([])
})

test('INVENTORY_MGR tidak melihat panel Jurnal Akuntansi dan ditolak 403 pada endpoint jurnal', async ({ page }) => {
  const pageErrors: string[] = []
  const journalRequests: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))
  page.on('request', (request) => {
    if (request.url().includes('/accounting/journals/by-source')) {
      journalRequests.push(request.url())
    }
  })

  const inventoryToken = await signInViaApi(page.request, 'inventory.manager', 'Glory@2026')
  await applySession(page, inventoryToken)

  await page.goto('/purchasing/bills')
  await expect(page.getByRole('heading', { name: 'Faktur Pemasok' })).toBeVisible()
  const listRow = page.getByRole('row', { name: new RegExp(BILL_NUMBER) })
  await expect(listRow).toBeVisible()
  await listRow.getByRole('button', { name: 'Detail' }).click()

  const detail = page.getByRole('dialog', { name: BILL_NUMBER, exact: true })
  await expect(detail).toBeVisible()
  await expect(detail.getByRole('region', { name: 'Riwayat Pembayaran Faktur' })).toBeVisible()
  await expect(detail.getByRole('region', { name: 'Jurnal Akuntansi Dokumen' })).toHaveCount(0)
  await expect(detail.getByRole('heading', { name: 'Jurnal Akuntansi' })).toHaveCount(0)
  await expect(detail.getByRole('button', { name: 'Catat Pembayaran', exact: true })).toHaveCount(0)

  await page.waitForLoadState('networkidle')
  expect(journalRequests, 'Frontend tidak boleh memanggil endpoint jurnal untuk role operasional').toEqual([])

  const forbidden = await page.request.get(
    `${API_BASE_URL}/accounting/journals/by-source?source_document_type=VENDOR_BILL&source_document_id=${billId}`,
    { headers: { Authorization: `Bearer ${inventoryToken}` } },
  )
  expect(forbidden.status()).toBe(403)
  expect(pageErrors).toEqual([])
})
