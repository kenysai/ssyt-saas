import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import i18n from '@/i18n'
import type { AssignmentChangeLog } from '../api'
import { ChangeSummary } from './ChangeSummary'
import { changeSentence } from './changeSentence'

const row = (over: Partial<AssignmentChangeLog>): AssignmentChangeLog => ({
  id: 1, occurred_at: '2026-03-01T02:00:00Z', action: 'join', employee_id: 1, employee_name: '张三', employee_no: 'E001',
  project_id: 5, project_name: 'A', to_project_id: null, to_project_name: null, assignment_id: 9, related_assignment_ids: [],
  batch_id: null, effective_date: null, before: null, after: null, remark: null, operator_id: 'u1', operator_name: '李四', source: 'live',
  ...over,
})
const zh = (r: AssignmentChangeLog) => changeSentence(i18n.getFixedT('zh'), r)
const en = (r: AssignmentChangeLog) => changeSentence(i18n.getFixedT('en'), r)

describe('changeSentence', () => {
  it('join: share, start date, role and planned leave', () => {
    expect(zh(row({ effective_date: '2026-03-01', after: { allocation_pct: 40, role: '开发', planned_leave: '2026-12-31' } })))
      .toBe('张三 加入 A，占比 40%，自 2026-03-01，角色 开发，计划离开 2026-12-31')
  })

  it('join: says so when it came with creating the employee', () => {
    expect(zh(row({ effective_date: '2026-03-01', after: { allocation_pct: 100, via: 'employee_create' } })))
      .toBe('张三 加入 A，占比 100%，自 2026-03-01，新建员工时一并分配')
  })

  it('join from backfilled data with nothing but the project still reads', () => {
    expect(zh(row({ source: 'backfill', after: null }))).toBe('张三 加入 A')
  })

  it('leave: the leave date comes from after, then from the effective date', () => {
    expect(zh(row({ action: 'leave', effective_date: '2026-03-31', before: { status: 'active', leave_date: null }, after: { status: 'left', leave_date: '2026-03-31' } })))
      .toBe('张三 离开 A，离开日期 2026-03-31')
    expect(zh(row({ action: 'leave', effective_date: '2026-04-02', after: { status: 'left' } }))).toBe('张三 离开 A，离开日期 2026-04-02')
  })

  it('transfer: from A to B with the share moved and what A keeps', () => {
    const r = row({ action: 'transfer', to_project_id: 6, to_project_name: 'B', effective_date: '2026-03-01', before: { allocation_pct: 100 }, after: { move_pct: 40, keep_pct: 60, to_assignment_id: 11 } })
    expect(zh(r)).toBe('张三 从 A 转到 B，占比 40%，自 2026-03-01（A 保留 60%）')
    expect(en(r)).toBe('张三 moved from A to B, 40% share, from 2026-03-01 (A keeps 60%)')
  })

  it('transfer of everything has no "keeps" part', () => {
    const r = row({ action: 'transfer', to_project_name: 'B', effective_date: '2026-03-01', after: { move_pct: 100, keep_pct: 0 } })
    expect(zh(r)).toBe('张三 从 A 转到 B，占比 100%，自 2026-03-01')
  })

  it('withdraw', () => {
    expect(zh(row({ action: 'withdraw', before: { allocation_pct: 50, join_date: '2026-03-01', status: 'active' }, remark: '误分配' })))
      .toBe('张三 在 A 的分配被撤销，原占比 50%')
  })

  it('rebalance: before and after, the date, and a split', () => {
    expect(zh(row({ action: 'rebalance', effective_date: '2026-03-01', before: { allocation_pct: 60 }, after: { allocation_pct: 40, split: true, new_assignment_id: 3 } })))
      .toBe('张三 在 A 的占比由 60% 调整为 40%，自 2026-03-01 起，原分配在该日拆分为两段')
    expect(zh(row({ action: 'rebalance', before: { allocation_pct: 60 }, after: { allocation_pct: 40 } })))
      .toBe('张三 在 A 的占比由 60% 调整为 40%')
  })

  it('update: only the changed fields, an empty old value shown as empty', () => {
    expect(zh(row({ action: 'update', before: { role: '开发', allocation_pct: 60, planned_leave: null }, after: { role: '测试', allocation_pct: 40, planned_leave: '2026-12-31' } })))
      .toBe('张三 在 A 的 角色 由 开发 改为 测试，占比 由 60% 改为 40%，计划离开 由 （空） 改为 2026-12-31')
  })

  it('update: a field this version does not know is shown by its key', () => {
    expect(zh(row({ action: 'update', before: { shoe_size: 40 }, after: { shoe_size: 41 } }))).toBe('张三 在 A 的 shoe_size 由 40 改为 41')
  })

  it('adjustment create and approve', () => {
    expect(zh(row({ action: 'adjustment_create', effective_date: '2026-03-01', before: { pct: 100 }, after: { pct: 50, adjustment_id: 2, month: '2026-03' } })))
      .toBe('张三 在 A 的 2026-03 占比调整为 50%（原 100%）')
    expect(zh(row({ action: 'adjustment_approve', before: { approved: false }, after: { approved: true, adjustment_id: 2, month: '2026-03' } })))
      .toBe('张三 在 A 的 2026-03 占比调整已审批')
  })

  it('remark: with and without a project', () => {
    expect(zh(row({ action: 'remark', remark: '客户要求延期' }))).toBe('张三 / A：添加了备注')
    expect(zh(row({ action: 'remark', project_id: null, project_name: null, remark: '谈过话' }))).toBe('张三：添加了备注')
  })

  it('an action it does not know does not break the row', () => {
    expect(zh(row({ action: 'teleport' as AssignmentChangeLog['action'] }))).toBe('张三：teleport')
  })

  it('reads in English too', () => {
    expect(en(row({ effective_date: '2026-03-01', after: { allocation_pct: 40 } }))).toBe('张三 joined A, 40% share, from 2026-03-01')
  })
})

describe('ChangeSummary', () => {
  it('renders the sentence', () => {
    render(<ChangeSummary row={row({ action: 'withdraw', before: { allocation_pct: 50 } })} />)
    expect(screen.getByText('张三 在 A 的分配被撤销，原占比 50%')).toBeInTheDocument()
  })
})
