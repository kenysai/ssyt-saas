import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { RejectDialog } from './RejectDialog'

const show = (onConfirm = vi.fn(), onClose = vi.fn()) => {
  renderWithProviders(<RejectDialog onClose={onClose} onConfirm={onConfirm} />)
  return { onConfirm, onClose }
}
const confirm = () => screen.getByRole('button', { name: '确认淘汰' })

describe('RejectDialog', () => {
  it('offers the eight reasons and cannot be confirmed without one', () => {
    show()
    for (const r of ['技能不匹配', '必备条件不满足', '面试未通过', '薪资差距', '稳定性风险', '候选人放弃', '重复简历', '其他']) {
      expect(screen.getByRole('button', { name: r })).toBeInTheDocument()
    }
    expect(confirm()).toBeDisabled()
  })

  it('sends the reason and the trimmed note, and whether to move the candidate to the talent pool too', async () => {
    const { onConfirm } = show()
    await userEvent.click(screen.getByRole('button', { name: '薪资差距' }))
    expect(confirm()).toBeEnabled()
    await userEvent.type(screen.getByLabelText('补充说明'), '  too high  ')
    await userEvent.click(screen.getByRole('checkbox'))
    await userEvent.click(confirm())
    expect(onConfirm).toHaveBeenCalledWith('薪资差距', 'too high', true)
  })

  it('needs a note once "other" is chosen', async () => {
    const { onConfirm } = show()
    await userEvent.click(screen.getByRole('button', { name: '其他' }))
    expect(confirm()).toBeDisabled()
    expect(screen.getByText('选择「其他」时必须填写补充说明')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('补充说明', { exact: false }), '   ')
    expect(confirm()).toBeDisabled() // blanks are not a note
    await userEvent.type(screen.getByLabelText('补充说明', { exact: false }), 'because')
    expect(confirm()).toBeEnabled()
    await userEvent.click(confirm())
    expect(onConfirm).toHaveBeenCalledWith('其他', 'because', false)
  })

  it('does not close while it is busy', () => {
    const onClose = vi.fn()
    renderWithProviders(<RejectDialog busy onClose={onClose} onConfirm={() => {}} />)
    expect(screen.getByRole('button', { name: '取消' })).toBeDisabled()
    expect(confirm()).toBeDisabled()
  })
})
