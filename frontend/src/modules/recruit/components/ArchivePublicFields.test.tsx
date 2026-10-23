import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { ArchivePublicFields } from './ArchivePublicFields'

describe('ArchivePublicFields', () => {
  it('offers the sheet as a column of its own, off unless the batch opens it, and sends it as 来源表', async () => {
    const onChange = vi.fn()
    renderWithProviders(<ArchivePublicFields headers={['日期', '岗位']} value={['岗位']} onChange={onChange} />)
    const sheet = screen.getByRole('checkbox', { name: '来源表（原文件的工作表名）' })
    expect(sheet).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: '岗位' })).toBeChecked()
    await userEvent.click(sheet)
    expect(onChange).toHaveBeenCalledWith(['岗位', '来源表'])
  })

  it('does not list the sheet twice when a file has a column of that name', () => {
    renderWithProviders(<ArchivePublicFields headers={['来源表', '岗位']} value={['来源表']} onChange={() => {}} />)
    expect(screen.getAllByRole('checkbox')).toHaveLength(2)
  })
})
