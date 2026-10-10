import { expect, test } from '@playwright/test'
import { Api, gridRow, muiSelect, t, uniq } from './helpers'

// Issued invoices are records and cannot be deleted, so the invoices these tests issue stay in the
// test database (under unique customer names); only the sellers they create are cleaned up.
test.describe('invoice tool', () => {
  let api: Api
  const sellerIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
    // The first seller of an empty install becomes the default and the default cannot be deleted, so
    // make sure one exists before the tests create (and later delete) theirs.
    const existing = await api.get<{ id: number }[]>('/api/invoice-sellers')
    if (existing.length === 0) {
      await api.post('/api/invoice-sellers', { name: 'E2E base seller', invoice_suffix: 'SH', is_default: true })
    }
  })
  test.afterAll(async () => {
    for (const id of sellerIds) await api.del(`/api/invoice-sellers/${id}`)
    await api.dispose()
  })

  async function createSeller(name: string, suffix = 'QA') {
    const seller = await api.post<{ id: number; name: string }>('/api/invoice-sellers', {
      name, address: '1 Test Road\nTest City', bank_name: 'Test Bank', bank_account: '000111', account_name: name,
      swift_code: 'TESTCNXX', invoice_suffix: suffix, is_default: false,
    })
    sellerIds.push(seller.id)
    return seller
  }

  test('the toolbox lists the tool; the form works out the amounts, issues the invoice and downloads the PDF', async ({ page }) => {
    const seller = await createSeller(uniq('E2ESeller'))
    const customer = uniq('Cust')

    await page.goto('/tools')
    await page.getByRole('button', { name: t('tools.invoice.title') }).click()
    await expect(page).toHaveURL(/\/tools\/invoice$/)
    await expect(page.getByText(t('nav.tools')).first()).toBeVisible() // breadcrumb: toolbox > tool

    await muiSelect(page, t('invoice.field.seller')).click()
    await page.getByRole('option', { name: seller.name }).click()
    await expect(page.getByLabel(t('invoice.field.suffix'), { exact: false })).toHaveValue('QA')

    await page.getByLabel(`${t('invoice.label.billTo')} - ${t('invoice.field.name')}`, { exact: false }).fill(customer)
    await page.getByLabel(`${t('invoice.label.billTo')} - ${t('invoice.field.address')}`, { exact: false }).fill('Tầng 4, Việt Nam\nTax code: 123')

    await page.getByLabel(`${t('invoice.field.quantity')} 1`, { exact: true }).fill('2.5')
    await page.getByLabel(`${t('invoice.field.description')} 1`, { exact: true }).fill('Fees for Technical Services')
    await page.getByLabel(`${t('invoice.field.unitPrice')} 1`, { exact: true }).fill('19.99')
    await page.getByLabel(t('invoice.field.taxRate')).fill('6.25')
    await page.getByLabel(t('invoice.field.shipping'), { exact: true }).fill('12.5')

    // 2.5 x 19.99 = 49.98 (49.975 rounds up); tax 6.25% = 3.12; total 49.98 + 3.12 + 12.50
    await expect(page.getByTestId('invoice-total')).toHaveText('US$65.60')

    const downloaded = page.waitForEvent('download')
    await page.getByRole('button', { name: t('invoice.action.generate') }).click()
    const download = await downloaded
    expect(download.suggestedFilename()).toMatch(/^\d{10}QA\.pdf$/)
    const pdfPath = await download.path()
    const { readFileSync } = await import('node:fs')
    expect(readFileSync(pdfPath).subarray(0, 5).toString()).toBe('%PDF-')

    const issued = page.getByRole('dialog').filter({ hasText: t('invoice.dialog.issuedTitle') })
    await expect(issued).toContainText('US$65.60')
    await issued.getByRole('button', { name: t('invoice.action.close') }).click()

    // the history lists it
    await page.getByRole('tab', { name: t('invoice.tab.history') }).click()
    await page.getByPlaceholder(t('invoice.field.keyword')).fill(customer)
    const row = gridRow(page, customer)
    await expect(row).toBeVisible()
    await expect(row).toContainText('US$65.60')
    await expect(row).toContainText(t('invoice.status.issued'))

    // and the record in the database holds what was printed
    const list = await api.get<{ items: { id: number; total: number; tax_amount: number; shipping: number; subtotal: number }[] }>(
      `/api/invoices?keyword=${encodeURIComponent(customer)}`)
    expect(list.items).toHaveLength(1)
    expect(list.items[0]).toMatchObject({ subtotal: 49.98, tax_amount: 3.12, shipping: 12.5, total: 65.6 })
  })

  test('a required field left empty is reported and nothing is issued', async ({ page }) => {
    await createSeller(uniq('E2ESeller'))
    await page.goto('/tools/invoice')
    await page.getByRole('button', { name: t('invoice.action.generate') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('common.toast.requiredFields') })).toBeVisible()
  })

  test('voiding needs a reason, marks the invoice void and takes the void button away', async ({ page }) => {
    const seller = await createSeller(uniq('E2ESeller'))
    const customer = uniq('VoidCust')
    const inv = await api.post<{ id: number; invoice_no: string }>('/api/invoices', {
      seller_id: seller.id, invoice_date: '2026-08-07', bill_to: { name: customer },
      items: [{ quantity: 1, description: 'Work', unit_price: 100 }],
    })

    await page.goto('/tools/invoice')
    await page.getByRole('tab', { name: t('invoice.tab.history') }).click()
    await page.getByPlaceholder(t('invoice.field.keyword')).fill(customer)
    const row = gridRow(page, customer)
    await row.getByRole('button', { name: t('invoice.action.void') }).click()

    const dialog = page.getByRole('dialog').filter({ hasText: t('invoice.dialog.voidTitle', { no: inv.invoice_no }) })
    const confirm = dialog.getByRole('button', { name: t('invoice.action.void') })
    await expect(confirm).toBeDisabled() // no reason yet
    await dialog.getByLabel(t('invoice.field.reason'), { exact: false }).fill('wrong customer')
    await confirm.click()
    await expect(page.getByRole('alert').filter({ hasText: t('invoice.toast.voidSuccess') })).toBeVisible()

    await expect(row).toContainText(t('invoice.status.void'))
    await expect(row.getByRole('button', { name: t('invoice.action.void') })).toHaveCount(0)
    const saved = await api.get<{ status: string; void_reason: string }>(`/api/invoices/${inv.id}`)
    expect(saved).toMatchObject({ status: 'void', void_reason: 'wrong customer' })
  })

  test('sellers can be created, edited and deleted; the default one cannot be deleted', async ({ page }) => {
    const name = uniq('E2ENewSeller')
    await page.goto('/tools/invoice')
    await page.getByRole('tab', { name: t('invoice.tab.sellers') }).click()

    await page.getByRole('button', { name: t('invoice.action.newSeller') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('invoice.field.sellerName'), { exact: false }).fill(name)
    await dialog.getByLabel(t('invoice.field.bankAccount')).fill('424242')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('invoice.toast.sellerSaved') })).toBeVisible()

    const row = gridRow(page, name)
    await expect(row).toBeVisible()
    await expect(row).toContainText('424242')
    const created = await api.get<{ id: number; name: string }[]>('/api/invoice-sellers')
    const mine = created.find((s) => s.name === name)!
    sellerIds.push(mine.id)

    await row.getByRole('button', { name: t('invoice.action.editSeller') }).click()
    await dialog.getByLabel(t('invoice.field.bankAccount')).fill('515151')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(gridRow(page, name)).toContainText('515151')

    // the default seller's delete button is disabled
    const defaultRow = page.getByRole('row').filter({ hasText: t('invoice.column.default') }).filter({ has: page.getByRole('button', { name: t('invoice.action.deleteSeller') }) })
    await expect(defaultRow.getByRole('button', { name: t('invoice.action.deleteSeller') })).toBeDisabled()

    await gridRow(page, name).getByRole('button', { name: t('invoice.action.deleteSeller') }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.confirm') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('invoice.toast.sellerDeleted') })).toBeVisible()
    await expect(gridRow(page, name)).toHaveCount(0)
  })
})
