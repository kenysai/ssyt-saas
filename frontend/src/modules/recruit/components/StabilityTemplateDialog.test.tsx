import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { SAMPLE_STABILITY_TEMPLATE, teamApi, type ProjectTeam } from '../api'
import { StabilityTemplateDialog } from './StabilityTemplateDialog'

const team = (questions: string[]) => ({ id: 3, name: '蚂蚁CMS', stability_template: questions }) as ProjectTeam

afterEach(() => vi.restoreAllMocks())

const questionValues = () => screen.getAllByLabelText(/^第 \d+ 个问题$/).map((el) => (el as HTMLInputElement).value)

describe('StabilityTemplateDialog', () => {
  it('adds a question with Enter (a blank one is not added), moves, deletes, and saves the trimmed list', async () => {
    const update = vi.spyOn(teamApi, 'update').mockResolvedValue({ success: true, data: team([]) })
    renderWithProviders(<StabilityTemplateDialog team={team(['A', 'B'])} onClose={() => {}} />)
    const draft = screen.getByPlaceholderText('新增问题（按 Enter 也可添加）')
    await userEvent.type(draft, '   {Enter}')
    expect(questionValues()).toEqual(['A', 'B'])
    await userEvent.type(draft, '  C  {Enter}')
    expect(questionValues()).toEqual(['A', 'B', 'C'])

    await userEvent.click(screen.getAllByRole('button', { name: '上移' })[2]) // C up
    expect(questionValues()).toEqual(['A', 'C', 'B'])
    expect(screen.getAllByRole('button', { name: '上移' })[0]).toBeDisabled() // the first cannot go up
    await userEvent.click(screen.getByRole('button', { name: '删除 1' })) // A
    expect(questionValues()).toEqual(['C', 'B'])
    await userEvent.clear(screen.getAllByLabelText(/^第 \d+ 个问题$/)[1]) // B emptied: dropped on save
    await userEvent.click(screen.getByRole('button', { name: '保存模板' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(3, { stability_template: ['C'] }))
  })

  it('fills the sample template at once when empty, but asks before overwriting questions', async () => {
    renderWithProviders(<StabilityTemplateDialog team={team([])} onClose={() => {}} />)
    await userEvent.click(screen.getByRole('button', { name: '填入示例模板' }))
    expect(questionValues()).toEqual(SAMPLE_STABILITY_TEMPLATE)
  })

  it('keeps the questions when the overwrite is declined', async () => {
    renderWithProviders(<StabilityTemplateDialog team={team(['Mine'])} onClose={() => {}} />)
    await userEvent.click(screen.getByRole('button', { name: '填入示例模板' }))
    // the confirm is the top layer, drawn over the template dialog which has a 取消 of its own
    const confirm = screen.getAllByRole('dialog').at(-1) as HTMLElement
    await userEvent.click(within(confirm).getByRole('button', { name: '取消' }))
    expect(questionValues()).toEqual(['Mine'])
  })
})
