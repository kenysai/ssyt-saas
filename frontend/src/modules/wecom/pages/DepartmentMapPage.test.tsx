import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { wecomApi, type DepartmentDiffItem, type DepartmentDiffView, type DepartmentMapView, type FillSummary } from '../api'
import { DepartmentMapPage } from './DepartmentMapPage'

const wallet = { id: 12, name: 'Team-Wallet', path: 'BU2 / Team-Wallet' }
const bu2 = { id: 11, name: 'BU2', path: 'BU2' }

const view: DepartmentMapView = {
  departments: [bu2, wallet],
  items: [
    { wx_dept_id: 55, name: 'Team-Wallet', parent_wx_dept_id: 2, path: '公司 / BU2 / Team-Wallet', employee_count: 14, mapped: null,
      suggestion: { department: wallet, reason: 'same_name_and_parent' } },
    { wx_dept_id: 60, name: 'Team-Ops', parent_wx_dept_id: 2, path: '公司 / BU2 / Team-Ops', employee_count: 5, mapped: null, suggestion: null },
    { wx_dept_id: 2, name: 'BU2', parent_wx_dept_id: 1, path: '公司 / BU2', employee_count: 0, mapped: bu2, suggestion: null },
  ],
}

const summary: FillSummary = {
  filled: 3, unmapped: 1, unknown: 2, already_have: 30,
  filled_samples: [{ employee_id: 1, name: '张三', to: ['BU2 / Team-Wallet'] }],
  unmapped_samples: [{ employee_id: 2, name: '李四' }],
}

afterEach(() => vi.restoreAllMocks())

const noDiff: DepartmentDiffView = { items: [], compared: 0, ambiguous: 0 }

const show = (v: DepartmentMapView = view, diff: DepartmentDiffView = noDiff) => {
  vi.spyOn(wecomApi.sync, 'getDepartmentMap').mockResolvedValue({ success: true, data: v })
  vi.spyOn(wecomApi.sync, 'getDepartmentDiff').mockResolvedValue({ success: true, data: diff })
  return renderWithProviders(<DepartmentMapPage />)
}

describe('DepartmentMapPage', () => {
  it('says what to do when no WeCom departments have been staged yet', async () => {
    show({ items: [], departments: [bu2] })
    expect(await screen.findByText(/还没有企业微信部门的数据/)).toBeInTheDocument()
  })

  it('lists the WeCom departments with how many people are in them, and how many are mapped', async () => {
    show()
    expect(await screen.findByText('公司 / BU2 / Team-Wallet')).toBeInTheDocument()
    expect(screen.getByText('14')).toBeInTheDocument()
    // 3 departments, 1 mapped; the unmapped ones hold 14 + 5 people
    expect(screen.getByText('企业微信共 3 个部门，已对应 1 个；未对应的部门涉及 19 个员工（按主部门计）。')).toBeInTheDocument()
    // only an unmapped department with a guess carries a suggestion
    expect(screen.getAllByText(/建议: Team-Wallet/)).toHaveLength(1)
    expect(screen.getByText('请选择')).toBeInTheDocument() // Team-Ops: unmapped, no guess, has people
  })

  it('adopts a suggestion as an unsaved choice and saves exactly that', async () => {
    const save = vi.spyOn(wecomApi.sync, 'saveDepartmentMap').mockResolvedValue({ success: true, data: view })
    show()
    const save0 = await screen.findByRole('button', { name: '保存对应关系（0）' })
    expect(save0).toBeDisabled() // nothing to save yet

    await userEvent.click(await screen.findByText(/建议: Team-Wallet/))
    expect(screen.getByText('未保存')).toBeInTheDocument()
    const saveBtn = screen.getByRole('button', { name: '保存对应关系（1）' })
    await userEvent.click(saveBtn)
    await waitFor(() => expect(save).toHaveBeenCalledWith([{ wx_dept_id: 55, department_id: 12 }]))
  })

  it('can adopt every suggestion at once', async () => {
    show()
    await userEvent.click(await screen.findByRole('button', { name: '采用全部建议（1）' }))
    expect(screen.getByRole('button', { name: '保存对应关系（1）' })).toBeEnabled()
    expect(screen.getByRole('button', { name: '采用全部建议（0）' })).toBeDisabled() // nothing left to adopt
  })

  it('previews filling the employees, then applies only after a confirmation', async () => {
    const preview = vi.spyOn(wecomApi.sync, 'previewEmployeeDepartments').mockResolvedValue({ success: true, data: summary })
    const apply = vi.spyOn(wecomApi.sync, 'applyEmployeeDepartments').mockResolvedValue({ success: true, data: summary })
    show()
    await userEvent.click(await screen.findByRole('button', { name: '预览' }))
    await waitFor(() => expect(preview).toHaveBeenCalled())
    expect(await screen.findByText(/可补全 3 人；有企业微信部门但还没对应的 1 人；没有任何企业微信部门信息的 2 人；已有部门、不改动的 30 人/)).toBeInTheDocument()
    expect(screen.getByText(/张三 → BU2 \/ Team-Wallet/)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: '补全 3 位员工' }))
    expect(apply).not.toHaveBeenCalled() // asks first
    await userEvent.click(await screen.findByRole('button', { name: '确认' }))
    await waitFor(() => expect(apply).toHaveBeenCalledTimes(1))
  })

  it('does not preview while there are unsaved mappings', async () => {
    show()
    await userEvent.click(await screen.findByText(/建议: Team-Wallet/))
    expect(screen.getByRole('button', { name: '预览' })).toBeDisabled()
    expect(screen.getByText('有未保存的对应关系，请先保存再预览。')).toBeInTheDocument()
  })

  describe('differences from WeCom', () => {
    const item = (over: Partial<DepartmentDiffItem>): DepartmentDiffItem => ({
      department_id: 1, local_name: 'Platform', local_path: 'Platform', wx_dept_id: 10, wx_name: 'Platform', name_differs: false,
      local_parent_id: null, local_parent_path: '', parent_status: 'same', wanted_parent_id: null, wanted_parent_path: '', ...over,
    })
    const renamed = item({ department_id: 2, local_name: 'Wallet', local_path: 'Platform / Wallet', wx_name: '钱包组', name_differs: true, local_parent_id: 1, local_parent_path: 'Platform' })
    const moved = item({ department_id: 3, local_name: 'Ops', local_path: 'Ops', wx_name: 'Ops', parent_status: 'differs', wanted_parent_id: 2, wanted_parent_path: 'Platform / Wallet' })
    const cycle = item({ department_id: 4, local_name: 'A', local_path: 'A', wx_name: 'A', parent_status: 'cycle', wanted_parent_id: 5, wanted_parent_path: 'A / B' })
    const diff: DepartmentDiffView = { items: [renamed, moved, cycle], compared: 6, ambiguous: 2 }

    it('says so when no department is mapped yet, and when everything already matches', async () => {
      const first = show(view, { items: [], compared: 0, ambiguous: 0 })
      expect(await screen.findByText('还没有对应好的部门，先在上面完成对应。')).toBeInTheDocument()
      first.unmount()
      show(view, { items: [], compared: 6, ambiguous: 0 })
      expect(await screen.findByText('已对应的 6 个部门，名称和上级都和企业微信一致。')).toBeInTheDocument()
    })

    it('lists each difference with where it goes, marks what cannot be moved, and says what was left out', async () => {
      show(view, diff)
      expect(await screen.findByText('已对应的 6 个部门里，1 个名称不一致，1 个上级部门不一致。', { exact: false })).toBeInTheDocument()
      expect(screen.getByText(/另有 2 个部门被多个企业微信部门对应/)).toBeInTheDocument()
      expect(screen.getByText('钱包组')).toBeInTheDocument() // Wallet → 钱包组
      expect(screen.getByText('最上层', { exact: false })).toBeInTheDocument() // Ops: from the top level
      expect(screen.getByText('不能移动：企业微信的上级是它自己的下级')).toBeInTheDocument()
      // a department that cannot be moved has nothing to tick
      expect(screen.queryByRole('checkbox', { name: /移到企业微信的上级下 A$/ })).not.toBeInTheDocument()
    })

    it('takes over only the ticked differences, after a confirmation that warns about moves', async () => {
      const apply = vi.spyOn(wecomApi.sync, 'applyDepartmentDiff').mockResolvedValue({ success: true, data: { renamed: 1, moved: 0, failed: [] } })
      show(view, diff)
      const applyBtn = await screen.findByRole('button', { name: '应用所选（0）' })
      expect(applyBtn).toBeDisabled()

      await userEvent.click(screen.getByRole('checkbox', { name: '采用企业微信名称 Platform / Wallet' }))
      await userEvent.click(screen.getByRole('button', { name: '应用所选（1）' }))
      expect(screen.queryByText(/一起移动/)).not.toBeInTheDocument() // only a rename: nothing to warn about
      await userEvent.click(screen.getByRole('button', { name: '确认' }))
      await waitFor(() => expect(apply).toHaveBeenCalledWith([2], []))
    })

    it('warns before moving departments, and "select all" ticks every difference that can be taken over', async () => {
      const apply = vi.spyOn(wecomApi.sync, 'applyDepartmentDiff').mockResolvedValue({ success: true, data: { renamed: 1, moved: 1, failed: [] } })
      show(view, diff)
      await userEvent.click(await screen.findByRole('button', { name: '全选' }))
      await userEvent.click(screen.getByRole('button', { name: '应用所选（2）' })) // the rename and the move, not the cycle
      expect(screen.getByText(/里面的员工和下级部门会一起移动/)).toBeInTheDocument()
      await userEvent.click(screen.getByRole('button', { name: '确认' }))
      await waitFor(() => expect(apply).toHaveBeenCalledWith([2], [3]))
    })
  })
})
