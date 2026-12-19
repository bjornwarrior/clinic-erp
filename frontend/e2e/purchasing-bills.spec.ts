import { expect, test, type Page } from '@playwright/test'

const API_BASE_URL = process.env.E2E_API_BASE_URL || 'http://localhost:8080/api/v1'
const ACCESS_TOKEN_KEY = 'access_token'
const ACTIVE_OUTLET_KEY = 'active_outlet_id'

let token = ''

async function signIn(page: Page, outletId: number) {
  if (!token) {
    const response = await page.request.post(`${API_BASE_URL}/auth/login`, {
      data: { identifier: 'superadmin', password: 'GloryAdmin2026!', force_takeover: true },
    })
    const body = await response.json()
    token = body?.data?.access_token
    expect(token).toBeTruthy()
  }
  await page.addInitScript(
    ([accessKey, outletKey, accessValue, outletValue]) => {
      window.localStorage.setItem(accessKey, accessValue)
      window.localStorage.setItem(outletKey, outletValue)
    },
    [ACCESS_TOKEN_KEY, ACTIVE_OUTLET_KEY, token, String(outletId)] as [string, string, string, string],
  )
}

test('faktur pemasok MATCHED tampil dengan perbandingan PO vs GRN vs Faktur', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await signIn(page, 15)
  await page.goto('/purchasing/bills')
  await expect(page.getByRole('heading', { name: 'Faktur Pemasok' })).toBeVisible()
  await expect(page.getByText('BILL-202612-0001')).toBeVisible()
  await expect(page.getByText('Faktur Belum Lunas')).toBeVisible()
  await expect(page.getByText('Total Utang Berjalan')).toBeVisible()
  await expect(page.getByText('Total Dibayar Bulan Ini')).toBeVisible()
  await page.getByRole('row', { name: /BILL-202612-0001/ }).getByRole('button', { name: 'Detail' }).click()
  const modal = page.locator('.fixed.inset-0.z-50')
  await expect(modal.getByText('Sesuai (Three-Way Match)').first()).toBeVisible()
  await expect(modal.getByText('Kuantitas Sesuai')).toBeVisible()
  await expect(modal.getByText('Eudora Brightening Night Cream 15gr')).toBeVisible()
  expect(errors).toEqual([])
})

test('faktur selisih dapat dicocokkan ulang dan setujui selisih wajib bercatatan', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await signIn(page, 14)
  await page.goto('/purchasing/bills')
  const row = page.getByRole('row', { name: /BILL-202612-0002/ })
  await expect(row).toBeVisible()
  await expect(row.getByText('Selisih Ditemukan')).toBeVisible()
  await row.getByRole('button', { name: 'Detail' }).click()
  const modal = page.locator('.fixed.inset-0.z-50')
  const openForce = modal.getByRole('button', { name: 'Setujui Selisih' })
  await expect(openForce).toBeEnabled()
  await openForce.click()
  const forceDialog = page.getByRole('dialog', { name: /Setujui selisih BILL-202612-0002/ })
  await expect(forceDialog).toBeVisible()
  const approve = forceDialog.getByRole('button', { name: 'Setujui Selisih' })
  await expect(approve).toBeDisabled()
  await forceDialog.getByLabel('Catatan Selisih').fill('Selisih kuantitas telah dikonfirmasi manajer keuangan.')
  await expect(approve).toBeEnabled()
  await forceDialog.getByRole('button', { name: 'Batal' }).click()
  await expect(forceDialog).toHaveCount(0)

  await modal.getByRole('button', { name: 'Cocokkan Ulang' }).click()
  const rematchDialog = page.getByRole('dialog', { name: /Cocokkan ulang BILL-202612-0002/ })
  await expect(rematchDialog).toBeVisible()
  await rematchDialog.getByRole('button', { name: 'Cocokkan Ulang' }).click()
  await expect(page.getByText(/berhasil dicocokkan ulang/)).toBeVisible()
  expect(errors).toEqual([])
})
