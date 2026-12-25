import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

/**
 * E2E verifikasi Sprint 3.3 — Modul Pengiriman (Delivery) dan Alur Dokumen.
 *
 * Cakupan:
 *  1. Halaman Pengiriman: empat kartu KPI, grid filter 12 kolom dengan rentang
 *     tanggal, header tabel sortable, dan tanpa label ber-underscore, UUID
 *     mentah, maupun dump JSON.
 *  2. Pembuatan surat jalan dari dokumen referensi lewat UI, dengan rincian
 *     barang terisi otomatis dan notifikasi yang menutup sendiri setelah
 *     2,5 detik.
 *  3. Detail pengiriman ringkas: tambah biaya, pratinjau alokasi ongkos kirim,
 *     manifest, keberangkatan, dan bukti terima.
 *  4. "Lihat Alur Dokumen" membuka graf dua arah dari surat jalan.
 *  5. Permintaan barang cabang: filter, detail ringkas, dan modal konfirmasi
 *     penolakan yang mewajibkan alasan.
 *  6. Triage permintaan barang: modal pemenuhan dengan saluran transfer stok
 *     dan permintaan pembelian.
 *  7. Halaman Alur Dokumen Terpadu tanpa parameter menampilkan panduan awal.
 */

const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'
const CENTRAL_OUTLET_ID = 14
const UUID_PATTERN = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

const stamp = Date.now().toString().slice(-8)
const NOTE_PREFIX = `E2E-DLV-${stamp}`

let token = ''
let referenceKey = ''
let referenceNumber = ''
let referenceId = ''

type AnyRecord = Record<string, any>
type IdResponse = { id: string }

async function api<T = AnyRecord>(
  request: APIRequestContext,
  method: 'GET' | 'POST',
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

/** Membersihkan surat jalan E2E beserta seluruh dokumen turunannya. */
function purgeDeliveryData(): void {
  psql(`
    WITH target AS (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%')
    UPDATE purchasing.purchase_orders SET shipment_id = NULL
     WHERE shipment_id IN (SELECT id FROM target);
    UPDATE inventory.stock_transfers SET shipment_id = NULL
     WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.cost_allocations WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.proof_of_deliveries WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.freight_costs WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.shipment_items WHERE shipment_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.delivery_audit_logs WHERE entity_id IN (SELECT id FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%');
    DELETE FROM delivery.shipments WHERE notes LIKE '${NOTE_PREFIX}%';
  `)
}

async function signIn(page: Page) {
  expect(token).toBeTruthy()
  await page.addInitScript(
    ([accessKey, outletKey, accessValue, outletValue]) => {
      window.localStorage.setItem(accessKey, accessValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, token, String(CENTRAL_OUTLET_ID)] as [string, string, string, string],
  )
}

/** Memastikan teks yang terlihat bebas label ber-underscore dan UUID mentah. */
async function expectHumanFriendly(page: Page) {
  const visibleText = await page.locator('body').innerText()
  expect(visibleText).not.toMatch(UUID_PATTERN)
  expect(visibleText).not.toContain('_')
}

test.describe.serial('Modul Pengiriman & Alur Dokumen Sprint 3.3', () => {
  let shipmentNumber = ''
  let shipmentId = ''

  test.beforeAll(async ({ request }) => {
    purgeDeliveryData()
    const response = await request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    expect(response.ok()).toBeTruthy()
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()

    // Pilih dokumen referensi yang deterministik: pesanan pembelian yang masih
    // memiliki sisa. Transfer lama berstatus IN_TRANSIT bisa berasal dari data
    // uji sebelumnya dan tidak lagi dapat diterima ulang.
    const optionsResponse = await request.get(`${API_BASE_URL}/delivery/options`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    expect(optionsResponse.ok()).toBeTruthy()
    const optionsBody = await optionsResponse.json()
    const reference = (optionsBody?.data?.references ?? []).find(
      (item: AnyRecord) => item.reference_type === 'PURCHASE_ORDER',
    )
    expect(reference, 'butuh minimal satu pesanan pembelian terbuka').toBeTruthy()
    referenceKey = `${reference.reference_type}:${reference.id}`
    referenceId = String(reference.id)
    referenceNumber = String(reference.document_number ?? reference.number ?? '')
    expect(referenceNumber).toBeTruthy()
  })

  test.afterAll(() => {
    purgeDeliveryData()
  })

  test('Halaman pengiriman menampilkan KPI, filter rentang tanggal, dan tabel tanpa nilai mentah', async ({ page }) => {
    const errors: string[] = []
    page.on('response', (response) => {
      if (response.url().includes('/api/v1/delivery/') && response.status() >= 400) {
        errors.push(`${response.status()} ${response.url()}`)
      }
    })
    page.on('console', (message) => {
      if (message.type() === 'error') errors.push(message.text())
    })

    await signIn(page)
    await page.goto('/delivery/shipments')

    await expect(page.getByRole('heading', { name: 'Pengiriman & Surat Jalan' })).toBeVisible()
    for (const label of ['Siap Dikirim', 'Dalam Perjalanan', 'Terkirim Bulan Ini', 'Total Ongkos Kirim']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await expect(page.getByText('Dari Tanggal', { exact: true })).toBeVisible()
    await expect(page.getByText('Sampai Tanggal', { exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Reset Filter' })).toBeVisible()

    // Header tabel wajib bisa diurutkan (siklus ASC -> DESC -> default).
    const numberHeader = page.getByRole('button', { name: /Nomor Surat Jalan/ })
    await expect(numberHeader).toBeVisible()
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="ascending"]')).toHaveCount(1)
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="descending"]')).toHaveCount(1)
    await numberHeader.click()
    await expect(page.locator('th[aria-sort="ascending"], th[aria-sort="descending"]')).toHaveCount(0)

    const table = page.locator('table').first()
    await expect(table).toContainText('Nomor Surat Jalan')
    await expect(table).toContainText('Ongkos Kirim')
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Membuat surat jalan dari dokumen referensi dan notifikasi menutup sendiri', async ({ page }) => {
    await signIn(page)
    await page.goto('/logistics/shipments')
    await expect(page.getByRole('heading', { name: 'Pengiriman & Surat Jalan' })).toBeVisible()

    await page.getByRole('button', { name: 'Buat Surat Jalan' }).first().click()
    const dialog = page.getByRole('dialog').filter({ hasText: 'Buat Surat Jalan' }).last()
    await expect(dialog).toBeVisible()

    // Pilih dokumen PO lewat combobox AJAX satu kolom; cakupan pengiriman
    // otomatis mengikuti tipe dokumen referensi (masuk dari vendor).
    const referenceCombo = dialog.getByRole('combobox', { name: 'Cari dokumen referensi pengiriman' })
    await referenceCombo.click()
    await expect(
      page.getByRole('option').filter({ hasText: 'Tanpa Dokumen Referensi (Input Manual)' }),
    ).toBeVisible()
    await referenceCombo.fill(referenceNumber)
    const referenceOption = page.getByRole('option').filter({ hasText: referenceNumber }).first()
    await expect(referenceOption).toBeVisible({ timeout: 15_000 })
    await expect(referenceOption).toContainText('Pesanan Pembelian')
    await referenceOption.click()
    expect(referenceKey).toContain(':')
    await expect(dialog.getByRole('combobox', { name: 'Cari dokumen referensi pengiriman' })).toContainText(referenceNumber)
    await expect(dialog.locator('select').nth(0)).toHaveValue('EXTERNAL_INBOUND')
    await expect(dialog.locator('select').nth(0)).toBeDisabled()

    await expect(dialog.getByText('Rincian Barang', { exact: true })).toBeVisible()
    await expect(dialog.getByText(/^(Produk|Bahan Baku)$/).first()).toBeVisible({ timeout: 15_000 })
    await dialog.locator('table tbody tr').first().waitFor()

    // Kurir internal mengisi pengemudi dan nomor polisi otomatis melalui AJAX select.
    await pickMasterOption(page, 'shipment-courier-select', 'Armada', 'Armada Internal', '/master/couriers')
    await expect(dialog.getByPlaceholder('Terisi dari armada internal')).toHaveValue(/.+/)

    await dialog.getByPlaceholder('Opsional').first().fill(NOTE_PREFIX)

    const startedAt = Date.now()
    await dialog.getByRole('button', { name: 'Simpan Draf' }).click()

    const successToast = page.getByTestId('purchasing-toast').filter({ hasText: 'Surat jalan berhasil dibuat.' })
    await expect(successToast).toBeVisible()
    await expect(page.getByTestId('purchasing-toast')).toHaveCount(0, { timeout: 7_000 })
    const elapsed = Date.now() - startedAt
    expect(elapsed, 'toast harus menutup sendiri sekitar 2,5 detik').toBeGreaterThanOrEqual(2_300)
    expect(elapsed).toBeLessThanOrEqual(7_000)

    const list = await api<{ items: AnyRecord[] }>(
      page.request,
      'GET',
      '/delivery/shipments?limit=20&sort_by=created_at&sort_dir=desc',
    )
    const created = list.items.find((item) => String(item.notes ?? '').includes(NOTE_PREFIX))
    expect(created, 'surat jalan baru harus tersimpan').toBeTruthy()
    shipmentId = String(created?.id)
    shipmentNumber = String(created?.shipment_number)
    expect(shipmentNumber).toMatch(/^SHP-/)
  })

  test('Detail pengiriman: biaya, pratinjau alokasi, manifest, keberangkatan, dan bukti terima', async ({ page }) => {
    expect(shipmentNumber).toBeTruthy()
    await signIn(page)
    await page.goto('/logistics/shipments')

    await page.getByLabel('Cari pengiriman').fill(shipmentNumber)
    const row = page.locator('table tbody tr').filter({ hasText: shipmentNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()

    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: shipmentNumber }) }).last()
    await expect(detail).toBeVisible()
    // Modal detail wajib ringkas (max-w-5xl), bukan layar penuh.
    const box = await detail.boundingBox()
    expect(box?.width ?? 0).toBeLessThanOrEqual(1_100)
    await expect(detail.getByText('Referensi', { exact: true })).toBeVisible()
    await expect(detail.getByText('Rincian Barang', { exact: true })).toBeVisible()
    await expect(detail.getByText('Biaya Pengiriman', { exact: true })).toBeVisible()
    await expect(detail.getByRole('link', { name: /Lihat Alur Dokumen/ })).toBeVisible()

    // Tambah komponen biaya pengiriman.
    await detail.getByRole('button', { name: 'Tambah Biaya' }).click()
    const freight = page.getByRole('dialog').filter({ hasText: 'Tambah Biaya Pengiriman' }).last()
    await expect(freight).toBeVisible()
    await freight.locator('input[type="number"]').first().fill('75000')
    await freight.getByRole('button', { name: 'Simpan Biaya' }).click()
    await expect(page.getByTestId('purchasing-toast').filter({ hasText: 'Biaya pengiriman berhasil ditambahkan.' })).toBeVisible()
    await expect(detail.getByText('Total Biaya', { exact: true })).toBeVisible()

    // Pratinjau alokasi landed cost memakai metode berbasis berat.
    await detail.getByRole('button', { name: 'Alokasi Ongkir' }).click()
    const allocation = page.getByRole('dialog').filter({ hasText: 'Alokasi Ongkos Kirim' }).last()
    await expect(allocation).toBeVisible()
    await allocation.locator('select').first().selectOption('BY_WEIGHT')
    await allocation.getByRole('button', { name: 'Hitung Pratinjau' }).click()
    await expect(allocation.getByText('Kenaikan HPP / Satuan')).toBeVisible()
    await expect(allocation.getByText('Total', { exact: true })).toBeVisible()
    await allocation.getByRole('button', { name: 'Tutup', exact: true }).click()

    // Manifest lalu keberangkatan.
    await detail.getByRole('button', { name: 'Tandai Siap Kirim' }).click()
    await expect(page.getByTestId('purchasing-toast').filter({ hasText: 'Pengiriman ditandai siap kirim.' })).toBeVisible()
    await expect(detail.getByText('Siap Kirim', { exact: true }).first()).toBeVisible()
    await detail.getByRole('button', { name: 'Berangkatkan' }).click()
    await expect(page.getByTestId('purchasing-toast').filter({ hasText: 'Pengiriman berhasil diberangkatkan.' })).toBeVisible()
    await expect(detail.getByText('Dalam Perjalanan', { exact: true }).first()).toBeVisible()

    // Bukti terima menutup siklus pengiriman.
    await detail.getByRole('button', { name: 'Catat Bukti Terima' }).click()
    const deliver = page.getByRole('dialog').filter({ hasText: 'Catat Bukti Terima' }).last()
    await expect(deliver).toBeVisible()
    await deliver.getByPlaceholder('Nama lengkap penerima').fill('Apoteker E2E')
    await deliver.getByRole('button', { name: 'Simpan Bukti Terima' }).click()
    await expect(page.getByTestId('purchasing-toast').filter({ hasText: 'Bukti terima berhasil disimpan.' })).toBeVisible()
    await expect(detail.getByText('Terkirim', { exact: true }).first()).toBeVisible()

    const stored = await api<AnyRecord>(page.request, 'GET', `/delivery/shipments/${shipmentId}`)
    expect(stored.status).toBe('DELIVERED')
    expect(stored.proof_of_delivery?.received_by_name).toBe('Apoteker E2E')
    expectHumanFriendly(page)
  })

  test('Tautan Lanjut Buat Penerimaan Barang (GRN) membawa surat jalan dan mengunci ongkos kirim', async ({ page }) => {
    expect(shipmentNumber).toBeTruthy()
    expect(referenceId).toBeTruthy()
    await signIn(page)
    await page.goto('/delivery/shipments')

    await page.getByLabel('Cari pengiriman').fill(shipmentNumber)
    const row = page.locator('table tbody tr').filter({ hasText: shipmentNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    const detail = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('heading', { name: shipmentNumber }) })
      .last()
    await expect(detail).toBeVisible()

    const grnLink = detail.getByRole('link', { name: /Lanjut Buat Penerimaan Barang \(GRN\)/ })
    await expect(grnLink).toBeVisible()
    await grnLink.click()

    await expect(page).toHaveURL(
      new RegExp(`/purchasing/receipts\\?purchase_order_id=${referenceId}&shipment_id=${shipmentId}`),
    )
    const receiptDialog = page.getByRole('dialog').filter({ hasText: 'Buat Penerimaan Barang' }).last()
    await expect(receiptDialog).toBeVisible({ timeout: 15_000 })

    const poCombo = receiptDialog.getByRole('combobox', { name: 'Cari pesanan pembelian' })
    await expect(poCombo).toContainText(referenceNumber, { timeout: 15_000 })
    await expect(receiptDialog.getByText(/Ongkos kirim sudah tercatat pada modul pengiriman/)).toBeVisible()
    await expect(
      receiptDialog.getByText(new RegExp(`Surat jalan terkait: ${shipmentNumber}`)),
    ).toBeVisible()

    // Ongkos kirim terkunci ke Rp 0 agar HPP tidak terbebani ganda.
    const shippingInput = receiptDialog.getByRole('spinbutton', { name: 'Ongkos kirim penerimaan' })
    await expect(shippingInput).toBeDisabled()
    await expect(shippingInput).toHaveValue('0')
    await expect(receiptDialog.getByText('Item Diterima', { exact: true })).toBeVisible()
    await expectHumanFriendly(page)

    await receiptDialog.getByRole('button', { name: 'Batal', exact: true }).click()
    await expect(receiptDialog).toHaveCount(0)
  })

  test('Alur dokumen dua arah dibuka dari detail surat jalan', async ({ page }) => {
    expect(shipmentId).toBeTruthy()
    await signIn(page)
    await page.goto('/logistics/shipments')
    await page.getByLabel('Cari pengiriman').fill(shipmentNumber)
    const row = page.locator('table tbody tr').filter({ hasText: shipmentNumber })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()
    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: shipmentNumber }) }).last()
    await detail.getByRole('link', { name: /Lihat Alur Dokumen/ }).click()

    await expect(page).toHaveURL(new RegExp(`/supply-chain/lineage\\?type=SHIPMENT&id=${shipmentId}`))
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    await expect(page.getByLabel('Cari nomor dokumen alur')).toHaveValue(shipmentNumber)
    await expect(page.getByText('Dokumen Terhubung', { exact: true })).toBeVisible()
    await expect(page.getByText('Status Three-Way Matching', { exact: true })).toBeVisible()
    await expect(page.getByTestId('lineage-canvas')).toBeVisible()
    await expect(page.getByTestId('lineage-lane')).toHaveCount(8)
    await expect(page.getByText('Dokumen sumber', { exact: true }).first()).toBeVisible()
    await expectHumanFriendly(page)
  })

  test('Permintaan barang: filter, detail ringkas, dan penolakan wajib alasan', async ({ page }) => {
    await signIn(page)
    await page.goto('/inventory/item-requests')
    await expect(page.getByRole('heading', { name: 'Permintaan Barang Cabang' })).toBeVisible()
    for (const label of ['Menunggu Validasi', 'Siap Diproses', 'Dipenuhi Sebagian', 'Selesai Bulan Ini']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }
    await expect(page.getByText('Dari Tanggal', { exact: true })).toBeVisible()
    await expect(page.getByText('Sampai', { exact: true }).first()).toBeVisible()

    await pickOutletById(page, 'item-request-filter-outlet', 16)
    await page.getByPlaceholder('Nomor permintaan / item...').fill('IR-202612-0001')
    const row = page.locator('table tbody tr').filter({ hasText: 'IR-202612-0001' })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()

    const detail = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'IR-202612-0001' }) }).last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText('Rincian Item', { exact: true })).toBeVisible()
    await expect(detail.getByText('Real ATP Pusat', { exact: true })).toBeVisible()

    await detail.getByRole('button', { name: 'Tolak', exact: true }).click()
    const confirm = page
      .getByRole('dialog')
      .filter({ has: page.getByRole('button', { name: 'Tolak Permintaan', exact: true }) })
      .last()
    await expect(confirm).toBeVisible()
    await expect(confirm).toContainText('tidak dapat diproses kembali')
    const confirmButton = confirm.getByRole('button', { name: 'Tolak Permintaan', exact: true })
    await expect(confirmButton).toBeDisabled()
    await confirm.getByRole('textbox').fill('Stok masih mencukupi untuk bulan ini.')
    await expect(confirmButton).toBeEnabled()
    await confirm.getByRole('button', { name: 'Batal', exact: true }).click()
    await expect(confirm).toHaveCount(0)
    await expectHumanFriendly(page)
  })

  test('Triage permintaan barang menampilkan saluran pemenuhan dan item pengganti', async ({ page }) => {
    await signIn(page)
    await page.goto('/inventory/item-requests/triage')
    await expect(page.getByRole('heading', { name: 'Triage Permintaan Barang' })).toBeVisible()
    for (const label of ['Baris Menunggu', 'Total Diminta', 'Tersedia di Pusat', 'Kekurangan']) {
      await expect(page.getByText(label, { exact: true }).first()).toBeVisible()
    }

    await pickOutletById(page, 'triage-filter-outlet', 15)
    const row = page.locator('table tbody tr').filter({ hasText: 'IR-202612-0002' })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Proses' }).click()

    const modal = page.getByRole('dialog').filter({ hasText: 'Proses Pemenuhan' }).last()
    await expect(modal).toBeVisible()
    await expect(modal.getByText(/Saluran Pemenuhan/).first()).toBeVisible()
    await expect(modal.getByText(/Item Pengganti/).first()).toBeVisible()
    await expect(modal.getByText('Real ATP Pusat', { exact: true })).toBeVisible()
    const channel = modal.locator('select').first()
    await expect(channel.locator('option')).toHaveCount(2)
    await expect(channel).toContainText('Transfer Stok Antar-Cabang')
    await expect(channel).toContainText('Permintaan Pembelian')
    await modal.getByRole('button', { name: 'Batal' }).click()
    await expectHumanFriendly(page)
  })

  test('Halaman alur dokumen tanpa parameter menampilkan panduan pemilihan', async ({ page }) => {
    await signIn(page)
    await page.goto('/supply-chain/lineage')
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    await expect(page.getByText('Pilih dokumen untuk menelusuri alur', { exact: true })).toBeVisible()
    await expect(page.getByLabel('Cari nomor dokumen alur')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Reset Filter' })).toBeVisible()
    await expect(page.getByTestId('lineage-canvas')).toHaveCount(0)
    await expectHumanFriendly(page)
  })

  test('Perspektif pesanan pembelian menampilkan delapan tahap, kontrol kanvas, dan matriks', async ({ page }) => {
    await signIn(page)
    await page.goto('/supply-chain/lineage')
    await page.getByLabel('Cari nomor dokumen alur').fill('PO-202612-0006')
    const option = page.getByRole('option').filter({ hasText: 'PO-202612-0006' }).first()
    await expect(option).toBeVisible({ timeout: 15_000 })
    await option.click()
    await expect(page).toHaveURL(/type=PURCHASE_ORDER&id=/)

    // Empat kartu KPI dinamis.
    for (const label of [
      'Dokumen Terhubung',
      'Status Three-Way Matching',
      'Total Nilai Pengadaan',
      'Distribusi & Penyesuaian',
    ]) {
      await expect(page.getByText(label, { exact: true })).toBeVisible()
    }

    // Delapan tahap dan banner Three-Way Matching Triangle.
    await expect(page.getByTestId('lineage-lane')).toHaveCount(8)
    const banner = page.getByTestId('three-way-banner')
    await expect(banner).toBeVisible()
    await expect(banner).toContainText('Three-Way Matching Triangle')

    // Kontrol zoom 40%–200% dan indikator persentase.
    const indicator = page.getByTestId('zoom-indicator')
    await expect(indicator).toHaveText('100%')
    await page.getByRole('button', { name: 'Perbesar tampilan' }).click()
    await expect(indicator).toHaveText('115%')
    await page.getByRole('button', { name: 'Perkecil tampilan' }).click()
    await expect(indicator).toHaveText('100%')
    await page.getByRole('button', { name: 'Sesuaikan Layar' }).click()
    await expect(indicator).not.toHaveText('100%')
    await page.getByRole('button', { name: 'Atur Ulang Posisi' }).click()
    await expect(indicator).toHaveText('100%')

    // Unduh PNG lalu JPEG memakai nama berkas dinamis.
    for (const format of ['PNG', 'JPEG'] as const) {
      await page.getByRole('button', { name: /Unduh Gambar/ }).click()
      const downloadPromise = page.waitForEvent('download')
      await page.getByRole('menuitem', { name: `Unduh sebagai ${format}` }).click()
      const download = await downloadPromise
      const extension = format === 'PNG' ? 'png' : 'jpg'
      expect(download.suggestedFilename()).toMatch(new RegExp(`^alur-dokumen-PO-202612-0006\\.${extension}$`))
      await expect(page.getByText('Gambar visualisasi berhasil diunduh', { exact: true }).first()).toBeVisible()
      await page.waitForTimeout(2600)
    }

    // Sorot jalur, fokus ke dokumen lain, lalu buka halaman dokumen.
    const focalCard = page.locator('[data-dag-card="true"]').filter({ hasText: 'PO-202612-0006' }).first()
    await focalCard.click()
    await expect(page.getByRole('button', { name: 'Fokus ke Dokumen Ini' })).toBeVisible()
    await expect(page.getByRole('link', { name: 'Buka Halaman Dokumen' })).toBeVisible()

    const purchaseRequestCard = page
      .locator('[data-dag-card="true"]')
      .filter({ hasText: /PR-202612-/ })
      .first()
    if ((await purchaseRequestCard.count()) > 0) {
      await purchaseRequestCard.click()
      await page.getByRole('button', { name: 'Fokus ke Dokumen Ini' }).click()
      await expect(page).toHaveURL(/type=PURCHASE_REQUEST&id=/)
      await expect(page.getByTestId('lineage-canvas')).toBeVisible()
    }

    // Tiga tab matriks di bagian bawah.
    const tablist = page.getByRole('tablist', { name: 'Tampilan Matriks' })
    await expect(tablist).toBeVisible()
    await tablist.getByRole('tab', { name: /Matriks Item Three-Way Matching/ }).click()
    await expect(page.locator('table').first()).toBeVisible()
    await expect(page.getByText(/baris data/).first()).toBeVisible()
    await tablist.getByRole('tab', { name: /Rincian Pemenuhan Cabang/ }).click()
    await expect(page.getByText('Diminta', { exact: true }).first()).toBeVisible()
    await tablist.getByRole('tab', { name: /Jejak Audit Dokumen/ }).click()
    await expect(page.getByText(/peristiwa/).first()).toBeVisible()
    await expect(page.getByText(/Dicocokkan Ulang|Terkirim|Diterima|Dibuat/).first()).toBeVisible()

    await expectHumanFriendly(page)
  })
})

/**
 * Gelombang perbaikan alur DEVICE — rantai ujung ke ujung:
 * IR (DEVICE) → triage ke PR → PO (tautan otomatis purchase_request_item_id) →
 * GRN bernomor seri → Faktur Pemasok, lalu graf alur dokumen dan distribusi
 * pasca-GRN menuju Item Transit.
 */
test.describe.serial('Alur Perangkat Ujung ke Ujung — Permintaan Barang hingga Faktur', () => {
  const stamp = Date.now().toString().slice(-8)
  const deviceName = `E2E USG Lineage ${stamp}`
  const serialOne = `E2E-SN-LIN-1-${stamp}`
  const serialTwo = `E2E-SN-LIN-2-${stamp}`
  const irNotes = `Permintaan E2E lineage perangkat ${stamp}`
  const prNotes = `PR E2E lineage perangkat ${stamp}`
  const poNotes = `PO E2E lineage perangkat ${stamp}`
  const grnNotes = `GRN E2E lineage perangkat ${stamp}`
  const invoiceNumber = `INV-E2E-LIN-${stamp}`

  const CENTRAL_ID = 14
  const BRANCH_ID = 15
  const COMPANY_ID = 1
  const DEPARTMENT_ID = 6
  const UNIT_PRICE = 45_000_000

  let pcsUnitId = 0
  let irId = ''
  let irNumber = ''
  let irLineId = ''
  let prId = ''
  let prNumber = ''
  let poId = ''
  let poNumber = ''
  let poItemId = ''
  let grnId = ''
  let grnNumber = ''
  let billNumber = ''
  const deviceCodes: string[] = []

  const today = (offsetDays = 0): string => {
    const date = new Date()
    date.setDate(date.getDate() + offsetDays)
    return date.toISOString().slice(0, 10)
  }

  const purgeDeviceChain = () => {
    psql(`
      CREATE TEMP TABLE _dl_ir AS SELECT id FROM inventory.item_requests WHERE notes = '${irNotes}';
      CREATE TEMP TABLE _dl_pr AS SELECT id FROM purchasing.purchase_requests WHERE notes = '${prNotes}';
      CREATE TEMP TABLE _dl_po AS SELECT id FROM purchasing.purchase_orders WHERE notes = '${poNotes}';
      CREATE TEMP TABLE _dl_grn AS SELECT id FROM purchasing.goods_receipts
 WHERE purchase_order_id IN (SELECT id FROM _dl_po) OR notes = '${grnNotes}';
      CREATE TEMP TABLE _dl_bill AS SELECT id FROM purchasing.vendor_bills
 WHERE purchase_order_id IN (SELECT id FROM _dl_po) OR vendor_invoice_number = '${invoiceNumber}';
      CREATE TEMP TABLE _dl_dev AS SELECT id FROM master.devices
 WHERE goods_receipt_id IN (SELECT id FROM _dl_grn)
        OR serial_number IN ('${serialOne}', '${serialTwo}');
      CREATE TEMP TABLE _dl_trf AS SELECT DISTINCT st.id FROM inventory.stock_transfers st
 WHERE st.goods_receipt_id IN (SELECT id FROM _dl_grn)
        OR st.item_request_id IN (SELECT id FROM _dl_ir)
        OR EXISTS (SELECT 1 FROM inventory.stock_transfer_items sti
                   WHERE sti.stock_transfer_id = st.id AND sti.device_id IN (SELECT id FROM _dl_dev));
      DELETE FROM purchasing.three_way_matches
 WHERE vendor_bill_id IN (SELECT id FROM _dl_bill)
        OR purchase_order_id IN (SELECT id FROM _dl_po)
        OR goods_receipt_id IN (SELECT id FROM _dl_grn);
      DELETE FROM purchasing.purchasing_audit_logs
 WHERE entity_id IN (SELECT id FROM _dl_bill UNION SELECT id FROM _dl_grn
                     UNION SELECT id FROM _dl_po UNION SELECT id FROM _dl_pr);
      DELETE FROM purchasing.vendor_bills WHERE id IN (SELECT id FROM _dl_bill);
      DELETE FROM inventory.stock_movements
 WHERE source_document_id IN (SELECT id FROM _dl_grn)
    OR id IN (SELECT stock_movement_id FROM inventory.stock_movement_details WHERE device_id IN (SELECT id FROM _dl_dev));
      DELETE FROM inventory.cost_adjustments WHERE source_document_id IN (SELECT id FROM _dl_grn);
      DELETE FROM inventory.inventory_audit_logs
 WHERE entity_type = 'STOCK_TRANSFER' AND entity_id IN (SELECT id FROM _dl_trf);
      DELETE FROM inventory.item_request_transfer_links WHERE stock_transfer_id IN (SELECT id FROM _dl_trf);
      DELETE FROM inventory.stock_transfer_items WHERE stock_transfer_id IN (SELECT id FROM _dl_trf);
      DELETE FROM inventory.stock_transfers WHERE id IN (SELECT id FROM _dl_trf);
      DELETE FROM master.devices WHERE id IN (SELECT id FROM _dl_dev);
      DELETE FROM purchasing.goods_receipt_items WHERE goods_receipt_id IN (SELECT id FROM _dl_grn);
      DELETE FROM purchasing.goods_receipts WHERE id IN (SELECT id FROM _dl_grn);
      DELETE FROM purchasing.purchase_order_applied_discounts WHERE purchase_order_id IN (SELECT id FROM _dl_po);
      DELETE FROM purchasing.purchase_order_items WHERE purchase_order_id IN (SELECT id FROM _dl_po);
      DELETE FROM purchasing.purchase_request_order_links
 WHERE purchase_order_id IN (SELECT id FROM _dl_po) OR purchase_request_id IN (SELECT id FROM _dl_pr);
      DELETE FROM purchasing.purchase_orders WHERE id IN (SELECT id FROM _dl_po);
      DELETE FROM purchasing.purchase_request_items WHERE purchase_request_id IN (SELECT id FROM _dl_pr);
      DELETE FROM purchasing.purchase_requests WHERE id IN (SELECT id FROM _dl_pr);
      DELETE FROM inventory.item_request_purchase_request_links
 WHERE item_request_id IN (SELECT id FROM _dl_ir) OR purchase_request_id IN (SELECT id FROM _dl_pr);
      DELETE FROM inventory.item_request_fulfillments
 WHERE item_request_item_id IN (SELECT id FROM inventory.item_request_items WHERE item_request_id IN (SELECT id FROM _dl_ir));
      DELETE FROM inventory.inventory_audit_logs WHERE entity_id IN (SELECT id FROM _dl_ir);
      DELETE FROM inventory.item_request_items WHERE item_request_id IN (SELECT id FROM _dl_ir);
      DELETE FROM inventory.item_requests WHERE id IN (SELECT id FROM _dl_ir);
    `)
  }

  test.beforeAll(async ({ request }) => {
    purgeDeviceChain()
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
    purgeDeviceChain()
  })

  test('IR DEVICE ditriage ke PR lalu PO, GRN, dan faktur terlacak pada alur dokumen', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))

    // 1) Permintaan barang DEVICE dari cabang Kemang, disetujui Head Office.
    const created = await api<IdResponse>(page.request, 'POST', '/inventory/item-requests', {
      requesting_outlet_id: BRANCH_ID,
      requesting_department_id: DEPARTMENT_ID,
      purpose: 'OUTLET_REPLENISHMENT',
      urgency: 'NORMAL',
      needed_by_date: today(7),
      notes: irNotes,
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
          quantity_requested: 2,
          notes: null,
        },
      ],
    })
    irId = created.id
    await api(page.request, 'POST', `/inventory/item-requests/${irId}/submit`)
    await api(page.request, 'POST', `/inventory/item-requests/${irId}/approve`)
    const ir = await api<AnyRecord>(page.request, 'GET', `/inventory/item-requests/${irId}`)
    irNumber = ir.item_request_number
    irLineId = ir.items[0].id
    expect(ir.status).toBe('APPROVED')
    expect(ir.items[0].item_type).toBe('DEVICE')

    // 2) Triage ke Permintaan Pembelian gabungan.
    await api(page.request, 'POST', '/inventory/item-requests/bulk/purchase-request', {
      line_ids: [irLineId],
      destination_outlet_id: CENTRAL_ID,
      buyer_company_id: COMPANY_ID,
      requesting_department_id: DEPARTMENT_ID,
      urgency: 'NORMAL',
      expected_delivery_date: today(7),
      notes: prNotes,
      items: [{ item_request_item_id: irLineId, quantity: 2 }],
    })
    prId = psql(`SELECT id FROM purchasing.purchase_requests WHERE notes = '${prNotes}' ORDER BY created_at DESC LIMIT 1;`)
    expect(prId).toBeTruthy()
    prNumber = psql(`SELECT purchase_request_number FROM purchasing.purchase_requests WHERE id = '${prId}';`)
    expect(prNumber).toMatch(/^PR-/)

    // 3) PR hasil triage sudah berstatus SUBMITTED; setujui dua tingkat lalu
    // konversi ke PO tanpa tautan baris eksplisit.
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-1`)
    await api(page.request, 'POST', `/purchasing/requests/${prId}/approve-level-2`)

    const order = await api<IdResponse>(page.request, 'POST', '/purchasing/orders', {
      vendor_id: Number(psql(`SELECT id FROM master.vendors ORDER BY id LIMIT 1;`)),
      buyer_company_id: COMPANY_ID,
      destination_outlet_id: CENTRAL_ID,
      purchase_request_ids: [prId],
      currency_code: 'IDR',
      exchange_rate: 1,
      expected_delivery_date: today(7),
      payment_terms: 'NET 14',
      notes: poNotes,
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
          quantity_ordered: 2,
          unit_price: UNIT_PRICE,
          discount_amount: 0,
          tax_rate: 0,
          tax_amount: 0,
          subtotal_amount: UNIT_PRICE * 2,
          buyer_company_id: COMPANY_ID,
        },
      ],
    })
    poId = order.id
    poItemId = psql(`SELECT id FROM purchasing.purchase_order_items WHERE purchase_order_id = '${poId}' LIMIT 1;`)
    // Tautan PR → PO tersimpan otomatis meski payload tidak membawa baris PR.
    expect(
      psql(`SELECT COALESCE(purchase_request_item_id::text, 'KOSONG') FROM purchasing.purchase_order_items WHERE id = '${poItemId}';`),
    ).not.toBe('KOSONG')

    await api(page.request, 'POST', `/purchasing/orders/${poId}/submit`)
    await api(page.request, 'POST', `/purchasing/orders/${poId}/approve`)
    poNumber = (await api<AnyRecord>(page.request, 'GET', `/purchasing/orders/${poId}`)).purchase_order_number

    // 4) Penerimaan barang dengan dua nomor seri perangkat.
    const receipt = await api<IdResponse>(page.request, 'POST', '/purchasing/receipts', {
      purchase_order_id: poId,
      receiver_company_id: COMPANY_ID,
      destination_outlet_id: CENTRAL_ID,
      courier_id: null,
      shipping_carrier_name: 'Kurir E2E Lineage',
      tracking_number: `RESI-LIN-${stamp}`,
      shipping_cost: 0,
      shipping_cost_paid_by: 'BUYER',
      cost_allocation_method: 'BY_QUANTITY',
      notes: grnNotes,
      items: [
        {
          purchase_order_item_id: poItemId,
          item_type: 'DEVICE',
          product_id: null,
          ingredient_id: null,
          unit_id: pcsUnitId,
          quantity_received: 2,
          quantity_accepted: 2,
          quantity_rejected: 0,
          batch_number: null,
          expiry_date: null,
          rejection_reason: null,
          serial_numbers: [serialOne, serialTwo],
          device_units: [
            { serial_number: serialOne, warranty_expires_at: today(730), room_id: null },
            { serial_number: serialTwo, warranty_expires_at: today(730), room_id: null },
          ],
        },
      ],
    })
    grnId = receipt.id
    await api(page.request, 'POST', `/purchasing/receipts/${grnId}/post`)
    const savedReceipt = await api<AnyRecord>(page.request, 'GET', `/purchasing/receipts/${grnId}`)
    grnNumber = savedReceipt.goods_receipt_number
    expect(savedReceipt.status).toBe('RECEIVED')
    expect(savedReceipt.registered_devices ?? []).toHaveLength(2)
    for (const unit of savedReceipt.registered_devices ?? []) {
      expect(String(unit.device_code)).toMatch(/^DEV-/)
      expect(unit.operational_status).toBe('AVAILABLE')
      expect(Number(unit.current_outlet_id)).toBe(CENTRAL_ID)
      expect(Number(unit.target_ir_outlet_id)).toBe(BRANCH_ID)
      deviceCodes.push(String(unit.device_code))
    }

    // 5) Faktur pemasok tiga-arah.
    const bill = await api<IdResponse>(page.request, 'POST', '/purchasing/bills', {
      vendor_invoice_number: invoiceNumber,
      purchase_order_id: poId,
      bill_date: today(),
      due_date: today(14),
      subtotal_amount: UNIT_PRICE * 2,
      tax_amount: 0,
      shipping_fee_amount: 0,
    })
    billNumber = (await api<AnyRecord>(page.request, 'GET', `/purchasing/bills/${bill.id}`)).vendor_bill_number
    expect(billNumber).toMatch(/^BILL-/)

    // 6) Graf alur dokumen dari perspektif permintaan barang.
    await signIn(page)
    await page.goto(`/supply-chain/lineage?type=ITEM_REQUEST&id=${irId}`)
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    for (const number of [irNumber, prNumber, poNumber, grnNumber, billNumber]) {
      await expect(
        page.locator('[data-dag-card="true"]').filter({ hasText: number }).first(),
        `dokumen ${number} harus tampil pada graf alur`,
      ).toBeVisible({ timeout: 20_000 })
    }
    await expect(page.getByText(new RegExp(deviceCodes[0])).first()).toBeVisible({ timeout: 15_000 })
    await expect(page.getByText(new RegExp(`SN: ${serialOne}`)).first()).toBeVisible()
    expect(errors).toEqual([])
  })

  test('Surat jalan manual memilih unit perangkat melalui pencarian AJAX', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/logistics/shipments')
    await expect(page.getByRole('heading', { name: 'Pengiriman & Surat Jalan' })).toBeVisible()
    await page.getByRole('button', { name: 'Buat Surat Jalan' }).first().click()
    const dialog = page.getByRole('dialog').filter({ hasText: 'Buat Surat Jalan' }).last()
    await expect(dialog).toBeVisible()

    const referenceCombo = dialog.getByRole('combobox', { name: 'Cari dokumen referensi pengiriman' })
    await referenceCombo.click()
    const manualOption = page.getByRole('option').filter({ hasText: 'Tanpa Dokumen Referensi (Input Manual)' })
    await expect(manualOption).toBeVisible({ timeout: 15_000 })
    await manualOption.click()

    await pickOutletById(page, 'shipment-source-outlet-select', CENTRAL_OUTLET_ID)
    const kindSelect = dialog.locator('select').filter({ has: page.locator('option[value="DEVICE"]') }).first()
    await kindSelect.selectOption('DEVICE')
    const deviceCode = deviceCodes[0]
    await pickMasterOption(page, 'shipment-manual-device-select', deviceCode, deviceCode, '/master/devices')
    await expect(dialog.getByTestId('shipment-manual-device-select')).toContainText(deviceCode)

    await dialog.getByRole('button', { name: 'Batal', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })

  test('Detail GRN menawarkan distribusi unit perangkat ke Item Transit', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    await signIn(page)

    await page.goto('/purchasing/receipts')
    await expect(page.getByRole('heading', { name: 'Penerimaan Barang' })).toBeVisible()
    await page.getByLabel('Cari penerimaan barang').fill(grnNumber)
    const row = page.getByRole('row', { name: new RegExp(grnNumber) })
    await expect(row).toBeVisible({ timeout: 15_000 })
    await row.getByRole('button', { name: 'Detail' }).click()

    const detail = page.getByRole('dialog').filter({ hasText: grnNumber }).last()
    await expect(detail).toBeVisible()
    await expect(detail.getByText('Unit Perangkat Terdaftar & Distribusi Pasca-GRN', { exact: true })).toBeVisible()
    for (const code of deviceCodes) {
      await expect(detail.getByText(code, { exact: true })).toBeVisible()
    }
    await expect(detail.getByText(serialOne).first()).toBeVisible()
    await expect(detail.getByText('Tersedia', { exact: true }).first()).toBeVisible()
    await expect(detail.getByText('Kirim ke Cabang (Item Transit)', { exact: true })).toBeVisible()
    await expectHumanFriendly(page)

    await detail.getByText('Kirim ke Cabang (Item Transit)', { exact: true }).click()
    await expect(page).toHaveURL(/\/inventory\/transfers\?create=1/)
    const transferDialog = page.getByRole('dialog').filter({ hasText: 'Buat Pengajuan Transfer' }).last()
    await expect(transferDialog).toBeVisible({ timeout: 15_000 })
    await expect(transferDialog.getByLabel('Cabang asal transfer')).toBeVisible()
    await expect(transferDialog.getByLabel('Cabang tujuan transfer')).toBeVisible()
    for (const code of deviceCodes) {
      await expect(transferDialog.getByText(code, { exact: true }).first()).toBeVisible({ timeout: 15_000 })
    }
    await expect(transferDialog.getByLabel('Catatan')).toHaveValue('Distribusi unit perangkat hasil penerimaan barang.')
    await transferDialog.getByRole('button', { name: 'Simpan Pengajuan' }).click()
    await expect(transferDialog).toHaveCount(0, { timeout: 15_000 })
    await expectHumanFriendly(page)

    const transferNumber = psql(
      `SELECT transfer_number FROM inventory.stock_transfers WHERE goods_receipt_id = '${grnId}' ORDER BY created_at DESC LIMIT 1;`,
    )
    expect(transferNumber).toMatch(/^TRF-/)

    // Alur dokumen dari GRN harus menampilkan kartu transfer di Lajur 7.
    await page.goto(`/supply-chain/lineage?type=GOODS_RECEIPT&id=${grnId}`)
    await expect(page.getByRole('heading', { name: 'Alur Dokumen Terpadu' })).toBeVisible()
    const postGRNLane = page.locator('[data-testid="lineage-lane"][data-lane-key="STAGE_7_POST_GRN_DISTRIBUTION"]')
    await expect(postGRNLane).toBeVisible({ timeout: 20_000 })
    await expect(postGRNLane.getByText(transferNumber, { exact: true }).first()).toBeVisible({ timeout: 20_000 })
    await expectHumanFriendly(page)
    expect(errors).toEqual([])
  })
})
