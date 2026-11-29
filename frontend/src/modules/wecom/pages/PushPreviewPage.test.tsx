import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { wecomApi, type OutboundApplyResult, type OutboundPreview } from '../api'
import { PushPreviewPage } from './PushPreviewPage'

const ok = <T,>(data: T) => ({ success: true as const, data })

const preview: OutboundPreview = {
  generated_at: '2026-11-29T10:00:00+08:00',
  department_names: { '7': '研发', '9': '平台' },
  problems: [],
  summary: {
    wecom_members: 10,
    local_employees: 4,
    create: 2,
    update: 1,
    archive: 1,
    unchanged: 0,
    with_problems: 2,
    wecom_only: 0,
    read_failures: 0,
  },
  items: [
    {
      action: 'create', employee_id: 1, employee_no: 'SS00001', name: '张三', wecom_userid: 'SS00001',
      wx_department_ids: [7], main_department_id: 7, changes: [], problems: [],
    },
    {
      action: 'update', employee_id: 2, employee_no: 'SS00002', name: '李四', wecom_userid: 'wx-2',
      wx_department_ids: [9], main_department_id: 9,
      changes: [{ field: 'name', from: '李四四', to: '李四' }, { field: 'phone', from: '', to: '13800000000' }],
      problems: [],
    },
    {
      action: 'archive', employee_id: 3, employee_no: 'SS00003', name: '王五', wecom_userid: 'wx-3',
      wx_department_ids: [7], main_department_id: 7, changes: [],
      problems: ['企业微信没有停用成员的接口：应用时移入归档部门或删除，需要先决定目标部门'],
    },
    {
      action: 'create', employee_id: 4, employee_no: 'SS00004', name: '赵六', wecom_userid: 'SS00004',
      wx_department_ids: [], main_department_id: 0, changes: [],
      problems: ['没有已映射到企业微信的部门，成员无处可挂：先在部门映射里关联'],
    },
  ],
}

const applied = (over: Partial<OutboundApplyResult> = {}): OutboundApplyResult => ({
  applied: 2, failed: 0, refused: 0, skipped: 0,
  results: [
    { employee_id: 1, employee_no: 'SS00001', action: 'create', status: 'applied', wecom_userid: 'SS00001', message: '' },
    { employee_id: 2, employee_no: 'SS00002', action: 'update', status: 'applied', wecom_userid: 'wx-2', message: '' },
  ],
  ...over,
})

// The employee number identifies the row: it is unique in the table, while a name can repeat (a change line carries
// it too) and the userid column can repeat an employee number.
const row = (employeeNo: string) =>
  screen.getByText(employeeNo, { selector: 'td[data-field="employee_no"]' }).closest('tr') as HTMLElement

beforeEach(() => {
  useAuthStore.setState({ permissions: ['wecom:sync-employees'], user: null })
})

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (data: OutboundPreview = preview) => {
  const call = vi.spyOn(wecomApi.sync, 'previewOutbound').mockResolvedValue(ok(data))
  renderWithProviders(<PushPreviewPage />)
  return call
}

describe('PushPreviewPage', () => {
  it('shows what the push would do, with the department names the payload carries', async () => {
    show()

    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(within(row('SS00001')).getByText('研发 (#7)')).toBeInTheDocument()
    expect(within(row('SS00003')).getByText('研发 (#7)')).toBeInTheDocument()
    expect(within(row('SS00002')).getByText('平台 (#9)')).toBeInTheDocument()
    // summary row
    expect(screen.getByText('本地员工')).toBeInTheDocument()
    expect(screen.getByText('待新建')).toBeInTheDocument()
    // the difference of an update is spelled out, and a local-only phone is shown as such
    expect(screen.getByText('李四四')).toBeInTheDocument()
    expect(screen.getByText('13800000000')).toBeInTheDocument()
    // problems are shown, not hidden
    expect(screen.getByText(/没有已映射到企业微信的部门/)).toBeInTheDocument()
  })

  it('narrows the list by name or employee number', async () => {
    show()
    await screen.findByText('张三')

    await userEvent.type(screen.getByRole('textbox', { name: '搜索姓名 / 工号' }), 'SS00002')
    await waitFor(() => expect(screen.queryByText('张三')).not.toBeInTheDocument())
    expect(screen.getByText('SS00002', { selector: 'td[data-field="employee_no"]' })).toBeInTheDocument()
  })

  it('lets only the rows the server would write be selected', async () => {
    show()
    await screen.findByText('张三')

    expect(within(row('SS00001')).getByRole('checkbox')).toBeEnabled()
    expect(within(row('SS00002')).getByRole('checkbox')).toBeEnabled()
    expect(within(row('SS00003')).getByRole('checkbox')).toBeDisabled() // archive: no destination yet
    expect(within(row('SS00004')).getByRole('checkbox')).toBeDisabled() // refused by a problem
  })

  it('writes the selected employees after a confirmation and reports the outcome', async () => {
    const previewCall = show()
    const apply = vi.spyOn(wecomApi.sync, 'applyOutbound').mockResolvedValue(ok(applied()))
    await screen.findByText('张三')

    await userEvent.click(within(row('SS00001')).getByRole('checkbox'))
    await userEvent.click(within(row('SS00002')).getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: '推送到企业微信' }))

    const dialog = await screen.findByRole('dialog', { name: '推送到企业微信' })
    expect(within(dialog).getByText(/将把 2 名员工写入企业微信通讯录/)).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '推送到企业微信' }))

    await waitFor(() => expect(apply).toHaveBeenCalledWith([1, 2]))
    expect(await screen.findByText('已推送 2，失败 0，拒绝 0，跳过 0')).toBeInTheDocument()
    // the preview is recomputed after the write
    await waitFor(() => expect(previewCall).toHaveBeenCalledTimes(2))
  })

  it('reports the employees that were not written and why', async () => {
    show()
    vi.spyOn(wecomApi.sync, 'applyOutbound').mockResolvedValue(ok(applied({
      applied: 1,
      failed: 1,
      results: [
        { employee_id: 1, employee_no: 'SS00001', action: 'create', status: 'applied', wecom_userid: 'SS00001', message: '' },
        { employee_id: 2, employee_no: 'SS00002', action: 'update', status: 'failed', wecom_userid: 'wx-2', message: '该成员或部门不在应用的可见范围内' },
      ],
    })))
    await screen.findByText('张三')

    await userEvent.click(within(row('SS00001')).getByRole('checkbox'))
    await userEvent.click(screen.getByRole('button', { name: '推送到企业微信' }))
    const dialog = await screen.findByRole('dialog', { name: '推送到企业微信' })
    await userEvent.click(within(dialog).getByRole('button', { name: '推送到企业微信' }))

    expect(await screen.findByText('已推送 1，失败 1，拒绝 0，跳过 0')).toBeInTheDocument()
    expect(screen.getByText(/SS00002（失败）：该成员或部门不在应用的可见范围内/)).toBeInTheDocument()
  })

  it('says there is nothing to push when the directories already agree', async () => {
    show({ ...preview, items: [], summary: { ...preview.summary, create: 0, update: 0, archive: 0, unchanged: 4, with_problems: 0 } })
    expect(await screen.findByText('没有需要推送的差异。')).toBeInTheDocument()
  })

  it('shows the pages that could not be read instead of pretending the preview is complete', async () => {
    show({
      ...preview,
      problems: ['1 个部门的成员读取失败，预览可能不完整：检查应用的可见范围和通讯录权限'],
      summary: { ...preview.summary, read_failures: 1 },
    })
    expect(await screen.findByText(/1 个部门的成员读取失败，预览可能不完整/)).toBeInTheDocument()
  })

  it('says why the preview could not be read instead of showing an empty list', async () => {
    vi.spyOn(wecomApi.sync, 'previewOutbound').mockRejectedValue({
      response: { data: { error: { code: 'WECOM_ACCESS_DENIED' } } },
    })
    renderWithProviders(<PushPreviewPage />)

    expect(await screen.findByText(/企业微信拒绝了通讯录读取/)).toBeInTheDocument()
  })

  it('refuses the page without the employee sync permission', async () => {
    useAuthStore.setState({ permissions: [], user: null })
    const call = vi.spyOn(wecomApi.sync, 'previewOutbound')
    renderWithProviders(<PushPreviewPage />)

    expect(await screen.findByText('无访问权限')).toBeInTheDocument()
    expect(call).not.toHaveBeenCalled()
  })
})
