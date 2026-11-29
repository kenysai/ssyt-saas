import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { companyApi, type Company } from '../api'
import { CompanySettings } from './CompanySettings'

const base = {
  employee_no_prefix: 'E', employee_no_width: 5, employee_no_next: 4, is_wecom_synced: false, is_own: false, employee_count: 2, created_at: '', updated_at: '',
  hr_phone: '', is_active: true, is_default: false, version: 1, offer_count: 0,
  offer_payroll_bank: '', offer_internship_clause: '', offer_valid_days: null, offer_documents: '',
}
const hq = { ...base, id: 1, name: '我司', display_name: '我司', is_default: true, version: 4 } as Company
const sub = {
  ...base, id: 2, name: '子公司有限公司', display_name: '子公司', hr_phone: '021-1', version: 2, offer_count: 3, is_active: false,
  offer_payroll_bank: '示例银行', offer_internship_clause: '见习期条款', offer_valid_days: 3, offer_documents: '身份证\n毕业证',
} as Company

const ok = <T,>(data: T) => ({ success: true as const, data })
const httpError = (status: number, code: string) => Promise.reject({ response: { status, data: { error: { code, message: 'server words' } } } })

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1800)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1800)
  useAuthStore.setState({ permissions: ['config:edit'], user: null })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (list: Company[] = [hq, sub]) => {
  vi.spyOn(companyApi, 'list').mockResolvedValue(ok(list))
  renderWithProviders(<CompanySettings />)
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

describe('CompanySettings as the issuer of offers', () => {
  it('shows the display name and phone under the name, the offer status with the default mark, and the offer count', async () => {
    show()
    const row = await rowOf('子公司有限公司')
    expect(within(row).getByText('子公司 · 021-1')).toBeInTheDocument()
    expect(within(row).getByText('已停用')).toBeInTheDocument()
    expect(within(row).getByText('3')).toBeInTheDocument()
    const first = await rowOf('我司')
    expect(within(first).getByText('招聘电话未维护')).toBeInTheDocument()
    expect(within(first).getByText('启用')).toBeInTheDocument()
    expect(within(first).getByText('默认')).toBeInTheDocument()
  })

  it('cannot make the default or an inactive company the default, nor switch the default off', async () => {
    show()
    const first = await rowOf('我司')
    expect(within(first).getByRole('button', { name: '设为默认' })).toBeDisabled()
    expect(within(first).getByRole('button', { name: '停用' })).toBeDisabled()
    const second = await rowOf('子公司有限公司')
    expect(within(second).getByRole('button', { name: '设为默认' })).toBeDisabled() // inactive
    expect(within(second).getByRole('button', { name: '启用' })).toBeEnabled()
  })

  it('marks the company WeCom mirrors straight from the list', async () => {
    show([hq, sub])
    const set = vi.spyOn(companyApi, 'setWeComSynced').mockResolvedValue(ok({ ...sub, is_wecom_synced: true }))
    const row = await rowOf('子公司有限公司')
    expect(within(row).getByRole('switch', { name: '同步企业微信' })).not.toBeChecked()
    await userEvent.click(within(row).getByRole('switch', { name: '同步企业微信' }))
    await waitFor(() => expect(set).toHaveBeenCalledWith(2, true))
  })

  it('shows the WeCom switch read-only without the edit permission', async () => {
    useAuthStore.setState({ permissions: [], user: null })
    show([hq, sub])
    const row = await rowOf('子公司有限公司')
    expect(within(row).getByRole('switch', { name: '同步企业微信' })).toBeDisabled()
  })

  it('switches a company on, off and to the default', async () => {
    show([hq, sub, { ...base, id: 3, name: '丙', display_name: '丙' } as Company])
    const enable = vi.spyOn(companyApi, 'enable').mockResolvedValue(ok(sub))
    const disable = vi.spyOn(companyApi, 'disable').mockResolvedValue(ok(hq))
    const makeDefault = vi.spyOn(companyApi, 'setDefault').mockResolvedValue(ok(hq))
    await userEvent.click(within(await rowOf('子公司有限公司')).getByRole('button', { name: '启用' }))
    await waitFor(() => expect(enable).toHaveBeenCalledWith(2))
    const third = await rowOf('丙')
    await userEvent.click(within(third).getByRole('button', { name: '设为默认' }))
    await waitFor(() => expect(makeDefault).toHaveBeenCalledWith(3))
    await userEvent.click(within(third).getByRole('button', { name: '停用' }))
    await waitFor(() => expect(disable).toHaveBeenCalledWith(3))
  })

  it('says why a switch was refused', async () => {
    show([{ ...hq, is_default: false }, sub])
    vi.spyOn(companyApi, 'disable').mockImplementation(() => httpError(409, 'COMPANY_DEFAULT_NOT_DISABLE') as never)
    await userEvent.click(within(await rowOf('我司')).getByRole('button', { name: '停用' }))
    expect(await screen.findByText('请先切换默认公司，再停用当前默认公司')).toBeInTheDocument()
  })

  it('edits the offer letter fields, filled from the company, and sends them with the version', async () => {
    show()
    const update = vi.spyOn(companyApi, 'update').mockResolvedValue(ok(sub))
    await userEvent.click(within(await rowOf('子公司有限公司')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('招聘 Offer')).toBeInTheDocument()
    expect(within(dialog).getByLabelText('对外展示名')).toHaveValue('子公司')
    expect(within(dialog).getByLabelText('招聘联系电话')).toHaveValue('021-1')
    expect(within(dialog).getByLabelText('工资卡开户银行')).toHaveValue('示例银行')
    expect(within(dialog).getByLabelText('见习期条款')).toHaveValue('见习期条款')
    expect(within(dialog).getByLabelText('Offer 有效天数（1–90）')).toHaveValue(3)
    expect(within(dialog).getByLabelText('报到须带材料')).toHaveValue('身份证\n毕业证')
    await userEvent.clear(within(dialog).getByLabelText('Offer 有效天数（1–90）'))
    await userEvent.type(within(dialog).getByLabelText('招聘联系电话'), '9')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(2, expect.objectContaining({
      name: '子公司有限公司', display_name: '子公司', hr_phone: '021-19', offer_payroll_bank: '示例银行', offer_internship_clause: '见习期条款',
      offer_valid_days: null, offer_documents: '身份证\n毕业证', version: 2,
    })))
  })

  it('marks the company we are, and shows the mark in the list', async () => {
    show([{ ...hq, is_own: true } as Company, sub])
    expect(within(await rowOf('我司')).getByText('本公司')).toBeInTheDocument()
    expect(within(await rowOf('子公司有限公司')).queryByText('本公司')).not.toBeInTheDocument()
    const update = vi.spyOn(companyApi, 'update').mockResolvedValue(ok(sub))
    await userEvent.click(within(await rowOf('子公司有限公司')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    const own = within(dialog).getByRole('switch', { name: '本公司' })
    expect(own).not.toBeChecked()
    await userEvent.click(own)
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(2, expect.objectContaining({ is_own: true })))
  })

  it('treats a display name equal to the name as not set, and sends none then', async () => {
    show()
    const update = vi.spyOn(companyApi, 'update').mockResolvedValue(ok(hq))
    await userEvent.click(within(await rowOf('我司')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByLabelText('对外展示名')).toHaveValue('')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ display_name: '', offer_valid_days: null, version: 4 })))
  })

  it('refuses a number of days outside 1 to 90 before anything is sent', async () => {
    show()
    const update = vi.spyOn(companyApi, 'update')
    await userEvent.click(within(await rowOf('我司')).getByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText('Offer 有效天数（1–90）'), '91')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('Offer 有效天数必须在 1 到 90 之间')).toBeInTheDocument()
    expect(update).not.toHaveBeenCalled()
  })

  it('creates a company without a version, and reloads the list when somebody else saved first', async () => {
    show()
    const create = vi.spyOn(companyApi, 'create').mockResolvedValue(ok(hq))
    await userEvent.click(await screen.findByRole('button', { name: '新建公司' }))
    let dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/公司名称/), '新公司')
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.not.objectContaining({ version: expect.anything() })))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    const list = vi.mocked(companyApi.list)
    vi.spyOn(companyApi, 'update').mockImplementation(() => httpError(409, 'COMPANY_VERSION_CONFLICT') as never)
    await userEvent.click(within(await rowOf('我司')).getByRole('button', { name: '编辑' }))
    dialog = await screen.findByRole('dialog')
    const calls = list.mock.calls.length
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(await screen.findByText('公司资料已被其他操作更新，请刷新后重试')).toBeInTheDocument()
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(calls))
  })

  it('tells what may be deleted', async () => {
    show()
    await userEvent.click(within(await rowOf('子公司有限公司')).getByRole('button', { name: '删除' }))
    expect(await screen.findByText(/仅无员工、职场和 Offer 引用的非默认公司可删除/)).toBeInTheDocument()
  })

  it('has no actions for somebody who may not edit', async () => {
    useAuthStore.setState({ permissions: [], user: null })
    show()
    await rowOf('我司')
    expect(screen.queryByRole('button', { name: '新建公司' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '设为默认' })).not.toBeInTheDocument()
  })
})
