import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type EmployeeDisciplineRecord } from '../api'
import { EmployeeDisciplineSection } from './EmployeeDisciplineSection'

const ok = <T,>(data: T) => ({ success: true as const, data })
const rec = (o: Partial<EmployeeDisciplineRecord>): EmployeeDisciplineRecord => ({
  id: 1, employee_id: 7, kind: 'penalty', category: 'warning', amount: null, occurred_on: '2025-03-01T00:00:00Z',
  reason: '迟到', created_by: 'admin', created_at: '2025-03-01T00:00:00Z', attachment_count: 0, ...o,
})
const rows = [
  rec({ id: 2, kind: 'reward', category: 'bonus', amount: 500, reason: '年度之星', attachment_count: 1 }),
  rec({ id: 1 }),
]

afterEach(() => vi.restoreAllMocks())

// antd keeps the clickable options in the popup (each carrying its label as the title) and a hidden copy in the
// combobox's own listbox, so a list is opened through the combobox's `aria-controls` and read from the popup.
const openList = async (scope: HTMLElement, name: string) => {
  const input = within(scope).getByRole('combobox', { name })
  if (input.getAttribute('aria-expanded') !== 'true') await userEvent.click(input)
  return waitFor(() => {
    const listId = input.getAttribute('aria-controls')
    const dropdown = listId ? document.getElementById(listId)?.closest('.ant-select-dropdown') : null
    if (!dropdown || dropdown.classList.contains('ant-select-dropdown-hidden')) throw new Error(`the list of ${name} is not open`)
    return dropdown as HTMLElement
  })
}

const optionTitles = async (scope: HTMLElement, name: string) =>
  Array.from((await openList(scope, name)).querySelectorAll('.ant-select-item-option')).map((node) => node.getAttribute('title'))

describe('EmployeeDisciplineSection', () => {
  it('lists the records with kind, category, amount and reason', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok(rows))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    const items = await screen.findAllByRole('listitem')
    expect(items).toHaveLength(2)
    expect(within(items[0]).getByText('奖励')).toBeInTheDocument()
    expect(within(items[0]).getByText('奖金')).toBeInTheDocument()
    expect(within(items[0]).getByText('500')).toBeInTheDocument()
    expect(within(items[1]).getByText('处罚')).toBeInTheDocument()
    expect(within(items[1]).getByText('迟到')).toBeInTheDocument()
  })

  it('offers no way to write for a reader', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok(rows))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit={false} />)
    await screen.findAllByRole('listitem')
    expect(screen.queryByRole('button', { name: '新增奖惩' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '删除' })).not.toBeInTheDocument()
  })

  it('says so when there is nothing, and when the load fails', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValueOnce(ok([]))
    const { unmount } = renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    expect(await screen.findByText('暂无奖惩记录')).toBeInTheDocument()
    unmount()
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockRejectedValueOnce(new Error('boom'))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    expect(await screen.findByText('奖惩记录加载失败')).toBeInTheDocument()
  })

  it('changes the categories with the kind, then saves the record and uploads the chosen file', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok([]))
    const create = vi.spyOn(employeeApi, 'createDisciplineRecord').mockResolvedValue(ok(rec({ id: 9 })))
    const upload = vi.spyOn(employeeApi, 'uploadDisciplineAttachment').mockResolvedValue(ok({} as never))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    await userEvent.click(await screen.findByRole('button', { name: '新增奖惩' }))
    const dialog = await screen.findByRole('dialog')
    const save = within(dialog).getByRole('button', { name: '保存' })
    expect(save).toBeDisabled() // no reason yet

    // penalty is the default; switching to reward swaps the category list
    await userEvent.click(within(await openList(dialog, '类型')).getByTitle('奖励'))
    expect(await optionTitles(dialog, '分类')).toContain('嘉奖')
    expect(await optionTitles(dialog, '分类')).not.toContain('警告')
    await userEvent.click(within(await openList(dialog, '分类')).getByTitle('荣誉'))

    await userEvent.type(within(dialog).getByLabelText(/^事由/), '年度之星')
    const file = new File([new Uint8Array(10)], '证书.pdf', { type: 'application/pdf' })
    fireEvent.change(within(dialog).getByTestId('discipline-file-input'), { target: { files: [file] } })
    expect(await within(dialog).findByText('证书.pdf')).toBeInTheDocument()
    await userEvent.click(save)

    await waitFor(() => expect(create).toHaveBeenCalledWith(7, expect.objectContaining({ kind: 'reward', category: 'honor', reason: '年度之星', amount: undefined })))
    await waitFor(() => expect(upload).toHaveBeenCalledWith(7, 9, file))
  })

  it('does not take a file of a wrong type or over 10 MB', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok([]))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    await userEvent.click(await screen.findByRole('button', { name: '新增奖惩' }))
    const dialog = await screen.findByRole('dialog')
    const input = within(dialog).getByTestId('discipline-file-input')
    const big = new File([new Uint8Array(1)], 'big.pdf')
    Object.defineProperty(big, 'size', { value: 11 * 1024 * 1024 })
    fireEvent.change(input, { target: { files: [new File(['x'], 'run.exe'), big] } })
    expect(within(dialog).queryByText('run.exe')).not.toBeInTheDocument()
    expect(within(dialog).queryByText('big.pdf')).not.toBeInTheDocument()
  })

  it('deletes a record only after confirming', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok(rows))
    const del = vi.spyOn(employeeApi, 'deleteDisciplineRecord').mockResolvedValue(ok(null))
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit />)
    const items = await screen.findAllByRole('listitem')
    await userEvent.click(within(items[1]).getByRole('button', { name: '删除' }))
    expect(del).not.toHaveBeenCalled()
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
    expect(del).toHaveBeenCalledWith(7, 1)
  })

  it('opens the files of a record and downloads one', async () => {
    vi.spyOn(employeeApi, 'listDisciplineRecords').mockResolvedValue(ok(rows))
    vi.spyOn(employeeApi, 'listDisciplineAttachments').mockResolvedValue(ok([
      { id: 5, record_id: 2, file_name: '证书.pdf', content_type: 'application/pdf', size: 10, uploaded_by: 'admin', uploaded_at: '2025-03-01T00:00:00Z' },
    ]))
    const dl = vi.spyOn(employeeApi, 'downloadDisciplineAttachment').mockResolvedValue(new Blob(['x']))
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    renderWithProviders(<EmployeeDisciplineSection employeeId={7} canEdit={false} />)
    const items = await screen.findAllByRole('listitem')
    await userEvent.click(within(items[0]).getByRole('button', { name: /1 个附件/ }))
    await userEvent.click(await screen.findByRole('button', { name: /下载 证书.pdf/ }))
    await waitFor(() => expect(dl).toHaveBeenCalledWith(7, 2, 5))
    expect(screen.queryByRole('button', { name: /删除附件/ })).not.toBeInTheDocument() // a reader cannot delete
  })
})
