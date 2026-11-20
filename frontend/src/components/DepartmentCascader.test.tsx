import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { fireEvent, screen, within } from '@testing-library/react'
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

const openPicker = () => fireEvent.click(document.querySelector('input[aria-haspopup="true"]')!)

describe('DepartmentCascader (multi)', () => {
  it('expands columns, checks, and shows chips with the full path', async () => {
    renderWithProviders(<Multi />)
    openPicker()
    fireEvent.click(await screen.findByText('研发中心'))
    fireEvent.click(await screen.findByText('后端组'))
    // third column is visible
    const leaf = await screen.findByText('平台小组')
    const row = leaf.closest('[role="button"]') as HTMLElement
    fireEvent.click(within(row).getByRole('checkbox'))
    expect(screen.getByText('研发中心 / 后端组 / 平台小组')).toBeInTheDocument()
    // uncheck again removes chip
    fireEvent.click(within(row).getByRole('checkbox'))
    expect(screen.queryByText('研发中心 / 后端组 / 平台小组')).not.toBeInTheDocument()
  })

  it('allows selecting a non-leaf and deleting its chip', async () => {
    renderWithProviders(<Multi initial={[1]} />)
    const chip = screen.getByText('研发中心').closest('.ant-tag') as HTMLElement
    expect(chip).toBeInTheDocument()
    fireEvent.click(chip.querySelector('.ant-tag-close-icon')!)
    expect(screen.queryByText('研发中心')).not.toBeInTheDocument()
  })
})

describe('DepartmentCascader (single)', () => {
  it('selects on row click, expands children, closes on leaf; no checkbox/radio', async () => {
    const user = userEvent.setup()
    let last: number | null | undefined
    renderWithProviders(<Single onValue={(x) => { last = x }} />)
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    await user.click(await screen.findByText('研发中心'))
    expect(last).toBe(1)
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByRole('radio')).not.toBeInTheDocument()
    // children column is shown and the popover remains open
    await user.click(await screen.findByText('前端组'))
    expect(last).toBe(2)
    expect(screen.queryByRole('presentation')).not.toBeInTheDocument()
    expect((document.querySelector('input[aria-haspopup="true"]') as HTMLInputElement).value).toBe('研发中心 / 前端组')
  })

  it('shows a check mark on the selected row and clears the value', async () => {
    const user = userEvent.setup()
    renderWithProviders(<Single />)
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    await user.click(await screen.findByText('市场部'))
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    expect(await screen.findByTestId('CheckIcon')).toBeInTheDocument()
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' })
    await user.click(await screen.findByLabelText('清除'))
    expect((document.querySelector('input[aria-haspopup="true"]') as HTMLInputElement).value).toBe('')
  })

  it('shrinks to content height without forcing a 200px minHeight and shows empty state when no departments are in scope', async () => {
    const user = userEvent.setup()
    const singleDept: Department[] = [d(10, '平台研发部')]
    const { unmount } = renderWithProviders(
      <DepartmentCascader multiple={false} departments={singleDept} label="部门" value={null} onChange={() => {}} />,
    )
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    const row = await screen.findByText('平台研发部')
    const container = row.parentElement as HTMLElement
    expect(getComputedStyle(container).minHeight).not.toBe('200px')
    unmount()

    renderWithProviders(
      <DepartmentCascader multiple={false} departments={[]} label="部门" value={null} onChange={() => {}} />,
    )
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    expect(await screen.findByText('暂无记录')).toBeInTheDocument()
  })

  it('keeps the width it is given, so a filter row cannot be pushed around by a long department name', () => {
    renderWithProviders(
      <DepartmentCascader multiple={false} departments={tree} label="部门" width={200} value={null} onChange={() => {}} />,
    )
    const trigger = document.querySelector('input[aria-haspopup="true"]')?.closest('div') as HTMLElement
    expect(trigger.style.width).toBe('200px')
  })

  it('offers "无数据" at the bottom when showUnassigned is enabled and emits -1', async () => {
    const user = userEvent.setup()
    let last: number | null | undefined
    renderWithProviders(<Single showUnassigned onValue={(x) => { last = x }} />)
    await user.click(document.querySelector('input[aria-haspopup="true"]')!)
    await user.click(await screen.findByText('无数据'))
    expect(last).toBe(-1)
    expect((document.querySelector('input[aria-haspopup="true"]') as HTMLInputElement).value).toBe('无数据')
  })
})
