import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { DepartmentCascader } from './DepartmentCascader'
import type { Department } from '@/modules/organization/api'

const d = (id: number, name: string, children?: Department[]): Department =>
  ({ id, name, order_index: 0, created_at: '', updated_at: '', children }) as Department

const tree: Department[] = [
  d(1, '研发中心', [d(2, '前端组'), d(3, '后端组', [d(4, '平台小组')])]),
  d(5, '市场部'),
]

function Multi({ initial = [] }: { initial?: number[] }) {
  const [v, setV] = useState<number[]>(initial)
  return <DepartmentCascader departments={tree} label="部门" value={v} onChange={setV} />
}

function Single({ onValue, showUnassigned }: { onValue?: (v: number | null) => void; showUnassigned?: boolean }) {
  const [v, setV] = useState<number | null>(null)
  return <DepartmentCascader multiple={false} departments={tree} label="部门" value={v} onChange={(x) => { setV(x); onValue?.(x) }} showUnassigned={showUnassigned} />
}

// The picker is antd's Cascader: the box the department's name labels is the combobox input, and the tree opens from it.
const picker = () => screen.getByRole('combobox', { name: '部门' })
// The box around it, where the chosen department is drawn and the clear button sits.
const box = () => picker().closest('.ant-select') as HTMLElement
// A row of the open panel. By role, not by text: the chosen department is written in the box as well, and its name
// alone would match both.
const rowOf = (name: string) => screen.getByRole('menuitemcheckbox', { name })

describe('DepartmentCascader (multi)', () => {
  it('expands columns, checks a leaf row, and shows chips with the full path', async () => {
    const user = userEvent.setup()
    renderWithProviders(<Multi />)
    await user.click(picker())
    await user.click(await screen.findByText('研发中心'))
    await user.click(await screen.findByText('后端组'))
    // third column is visible
    await user.click(await screen.findByText('平台小组'))
    expect(rowOf('平台小组')).toHaveAttribute('aria-checked', 'true')
    expect(screen.getByText('研发中心 / 后端组 / 平台小组')).toBeInTheDocument()
    // uncheck again removes chip
    await user.click(rowOf('平台小组'))
    expect(screen.queryByText('研发中心 / 后端组 / 平台小组')).not.toBeInTheDocument()
  })

  it('allows selecting a non-leaf and deleting its chip', async () => {
    const user = userEvent.setup()
    renderWithProviders(<Multi initial={[1]} />)
    const chip = screen.getByText('研发中心').closest('.ant-select-selection-item') as HTMLElement
    expect(chip).toBeInTheDocument()
    await user.click(chip.querySelector('.ant-select-selection-item-remove') as HTMLElement)
    expect(screen.queryByText('研发中心')).not.toBeInTheDocument()
  })
})

describe('DepartmentCascader (single)', () => {
  it('selects on row click, keeps the children column open, and offers no checkbox or radio', async () => {
    const user = userEvent.setup()
    let last: number | null | undefined
    renderWithProviders(<Single onValue={(x) => { last = x }} />)
    await user.click(picker())
    await user.click(await screen.findByText('研发中心'))
    expect(last).toBe(1)
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    // children column is shown, and the chosen department is the box's value
    await user.click(await screen.findByText('前端组'))
    expect(last).toBe(2)
    expect(within(box()).getByTitle('研发中心 / 前端组')).toBeInTheDocument()
  })

  it('marks the chosen row and clears the value', async () => {
    const user = userEvent.setup()
    renderWithProviders(<Single />)
    await user.click(picker())
    // a leaf closes the panel, so the row it chose is out of the a11y tree: it is still marked there
    await user.click(await screen.findByRole('menuitemcheckbox', { name: '市场部' }))
    expect(picker()).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByRole('menuitemcheckbox', { name: '市场部', hidden: true })).toHaveClass('ant-cascader-menu-item-active')
    expect(box()).toHaveTextContent('市场部')
    await user.click(within(box()).getByRole('button', { name: '清除' }))
    expect(box()).not.toHaveTextContent('市场部')
  })

  it('shows the empty state when no department is in scope', async () => {
    const user = userEvent.setup()
    renderWithProviders(
      <DepartmentCascader multiple={false} departments={[]} label="部门" value={null} onChange={() => {}} />,
    )
    await user.click(picker())
    expect(await screen.findByText('暂无记录')).toBeInTheDocument()
  })

  it('keeps the width it is given, so a filter row cannot be pushed around by a long department name', () => {
    renderWithProviders(
      <DepartmentCascader multiple={false} departments={tree} label="部门" width={200} value={null} onChange={() => {}} />,
    )
    expect(picker().closest('.ant-select')).toHaveStyle({ width: '200px' })
  })

  it('offers "无数据" at the bottom when showUnassigned is enabled and emits -1', async () => {
    const user = userEvent.setup()
    let last: number | null | undefined
    renderWithProviders(<Single showUnassigned onValue={(x) => { last = x }} />)
    await user.click(picker())
    await user.click(await screen.findByText('无数据'))
    expect(last).toBe(-1)
    expect(picker().closest('.ant-select')).toHaveTextContent('无数据')
  })
})
