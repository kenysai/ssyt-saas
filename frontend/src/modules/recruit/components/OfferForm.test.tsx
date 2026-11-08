import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import type { Company } from '@/modules/company/api'
import type { Workplace } from '@/modules/workplace/api'
import { emptyOfferForm, type OfferFormState } from '../offerUtils'
import { OfferForm } from './OfferForm'

const company = (id: number, name: string, extra: Partial<Company> = {}) => ({ id, name, display_name: name, is_default: false, ...extra }) as Company
const companies = [company(1, '甲公司'), company(2, '乙公司', { display_name: '乙品牌', is_default: true })]
const workplace = (id: number, company_id: number | null, name: string, extra: Partial<Workplace> = {}) =>
  ({ id, company_id, client_id: null, client_name: '', type: 'own', name, address: '', offer_salary_structure: '', offer_social_insurance_note: '', is_active: true, ...extra }) as Workplace
const workplaces = [
  workplace(10, 1, '甲园区', { address: '甲路 1 号', offer_salary_structure: '甲结构', offer_social_insurance_note: '甲社保' }),
  workplace(11, 1, '空园区'),
  workplace(20, 2, '乙园区', { address: '乙路 2 号' }),
]
const onsite = workplace(30, null, '驻场园区', { type: 'onsite', client_id: 7, client_name: '滴滴' })

// The form is controlled: this holds its state the way OfferTab does.
function Harness({ initial, onSubmit, isNew = true, spy, offered = workplaces }: { initial?: Partial<OfferFormState>; onSubmit: () => void; isNew?: boolean; spy?: (f: OfferFormState) => void; offered?: Workplace[] }) {
  const [form, setForm] = useState<OfferFormState>({ ...emptyOfferForm('后端工程师'), ...initial })
  spy?.(form)
  return <OfferForm form={form} onChange={setForm} companies={companies} workplaces={offered} isNew={isNew} onSubmit={onSubmit} onCancel={() => {}} />
}

const show = (props: Parameters<typeof Harness>[0]) => {
  const state: { form?: OfferFormState } = {}
  renderWithProviders(<Harness {...props} spy={(f) => { state.form = f }} />)
  return state
}
// antd keeps the clickable options in the popup (each carrying its label as the title) and a hidden copy in the
// combobox's own listbox, so the list is read from the popup and chosen by its title.
const openList = async (label: RegExp) => {
  const input = screen.getByRole('combobox', { name: label })
  if (input.getAttribute('aria-expanded') !== 'true') await userEvent.click(input)
  return waitFor(() => {
    const listId = input.getAttribute('aria-controls')
    const dropdown = listId ? document.getElementById(listId)?.closest('.ant-select-dropdown') : null
    if (!dropdown || dropdown.classList.contains('ant-select-dropdown-hidden')) throw new Error(`the list of ${label} is not open`)
    return dropdown as HTMLElement
  })
}
const optionLabels = async (label: RegExp) =>
  Array.from((await openList(label)).querySelectorAll('.ant-select-item-option')).map((node) => node.getAttribute('title'))
const pick = async (label: RegExp, option: string) => {
  await userEvent.click(within(await openList(label)).getByTitle(option))
}
const preview = () => userEvent.click(screen.getByRole('button', { name: '预览' }))

describe('OfferForm', () => {
  it('starts with no company, no workplace, empty texts and the three default numbers', () => {
    show({ onSubmit: vi.fn() })
    expect(screen.getByRole('combobox', { name: /签发公司/ })).not.toHaveTextContent(/[^\s\u200b]/)
    // Every workplace is offered from the start: none of them needs a company to be picked first.
    expect(screen.getByRole('combobox', { name: /办公基地/ })).not.toHaveTextContent(/[^\s\u200b]/)
    expect(screen.getByLabelText('聘用岗位')).toHaveValue('后端工程师')
    for (const label of ['薪资结构', '上班时间', '报到地址', '社保公积金说明', '其他福利', 'HR 备注（内部）', '报到时间段']) expect(screen.getByLabelText(label), label).toHaveValue('')
    expect(screen.getByLabelText('劳动合同期限（年）')).toHaveValue(3)
    expect(screen.getByLabelText('试用期（月）')).toHaveValue(3)
    expect(screen.getByLabelText('试用期薪资（%）')).toHaveValue(80)
  })

  it('lists the default company first, with its display name', async () => {
    show({ onSubmit: vi.fn() })
    expect(await optionLabels(/签发公司/)).toEqual(['乙品牌 · 乙公司', '甲公司'])
  })

  it('asks for the company, the salary and the start date before it goes on, each beside its own field', async () => {
    const onSubmit = vi.fn()
    show({ onSubmit })
    await preview()
    expect(screen.getByText('请选择签发公司')).toBeInTheDocument()
    expect(screen.getByText('请填写月薪金额后再预览')).toBeInTheDocument()
    expect(screen.getByText('请选择入职时间后再预览')).toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('does not take 0 or a negative amount as a salary', async () => {
    const onSubmit = vi.fn()
    show({ onSubmit, initial: { companyId: '1', onboardDate: '2026-11-16', salaryValue: '0' } })
    await preview()
    expect(screen.getByText('请填写月薪金额后再预览')).toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
  })

  it('goes on at once with a salary between 5000 and 20000', async () => {
    const onSubmit = vi.fn()
    show({ onSubmit, initial: { companyId: '1', onboardDate: '2026-11-16', salaryValue: '18000' } })
    await preview()
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })

  it.each([['4999', '偏低（4,999 元）'], ['20001', '偏高（20,001 元）']])('asks before it goes on with a salary of %s', async (salary, wording) => {
    const onSubmit = vi.fn()
    show({ onSubmit, initial: { companyId: '1', onboardDate: '2026-11-16', salaryValue: salary } })
    await preview()
    const dialog = await screen.findByRole('dialog', { name: '月薪金额异常' })
    expect(within(dialog).getByText(new RegExp(wording))).toBeInTheDocument()
    expect(onSubmit).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '取消' }))
    expect(onSubmit).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await preview()
    await userEvent.click(within(await screen.findByRole('dialog', { name: '月薪金额异常' })).getByRole('button', { name: '金额无误，保存' }))
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })

  it('offers every active workplace, whatever company or client it belongs to, and fills the address and defaults the workplace has', async () => {
    const state = show({ onSubmit: vi.fn(), initial: { salaryStructure: '手填结构', workLocation: '手填地址' }, offered: [...workplaces, onsite] })
    await pick(/签发公司/, '甲公司')
    expect(await optionLabels(/办公基地/)).toEqual(['不选择', '甲园区', '空园区', '乙园区', '驻场园区'])
    await pick(/办公基地/, '甲园区')
    expect(state.form).toMatchObject({ workplaceId: '10', base: '甲园区', workLocation: '甲路 1 号', salaryStructure: '甲结构', socialInsuranceNote: '甲社保' })
    expect(screen.getByLabelText('报到地址')).toHaveValue('甲路 1 号')
  })

  it('keeps what was typed where the workplace has nothing to give', async () => {
    const state = show({ onSubmit: vi.fn(), initial: { companyId: '1', salaryStructure: '手填结构', workLocation: '手填地址' } })
    await pick(/办公基地/, '空园区')
    expect(state.form).toMatchObject({ workplaceId: '11', base: '空园区', workLocation: '手填地址', salaryStructure: '手填结构' })
  })

  it('keeps the same workplaces when the company changes', async () => {
    show({ onSubmit: vi.fn(), initial: { companyId: '1', workplaceId: '10' } })
    await pick(/签发公司/, '乙品牌 · 乙公司')
    expect(await optionLabels(/办公基地/)).toEqual(['不选择', '甲园区', '空园区', '乙园区'])
  })

  it('keeps the workplace and what it brought when the company changes, since a workplace is not that company\'s', async () => {
    const state = show({
      onSubmit: vi.fn(),
      initial: {
        companyId: '1', workplaceId: '10', base: '甲园区', workLocation: '甲路 1 号', salaryStructure: '甲结构', socialInsuranceNote: '甲社保',
        position: '工程师', benefits: '年假',
      },
    })
    await pick(/签发公司/, '乙品牌 · 乙公司')
    expect(state.form).toMatchObject({
      companyId: '2', workplaceId: '10', base: '甲园区', workLocation: '甲路 1 号', salaryStructure: '甲结构', socialInsuranceNote: '甲社保',
      position: '工程师', benefits: '年假',
    })
  })

  it('keeps hand-typed texts when the company changes and no workplace was picked', async () => {
    const state = show({ onSubmit: vi.fn(), initial: { companyId: '1', base: '手填 Base', workLocation: '手填地址', salaryStructure: '手填结构' } })
    await pick(/签发公司/, '乙品牌 · 乙公司')
    expect(state.form).toMatchObject({ companyId: '2', base: '手填 Base', workLocation: '手填地址', salaryStructure: '手填结构' })
  })

  it('saves an existing draft as it is, without the preview checks', async () => {
    const onSubmit = vi.fn()
    show({ onSubmit, isNew: false, initial: { companyId: '1', salaryValue: '' } })
    expect(screen.queryByText(/请填写月薪金额/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(onSubmit).toHaveBeenCalledTimes(1)
  })
})
