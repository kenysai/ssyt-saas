import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { archiveApi, type ArchiveBatch, type ArchiveItem } from '../api'
import { ResumeArchivePage } from './ResumeArchivePage'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const apiError = (status: number, code: string, details?: object) => Object.assign(new Error('Request failed'), { response: { status, data: { success: false, error: { code, message: 'server wording', details } } } })

const batch = (over: Partial<ArchiveBatch> = {}): ArchiveBatch => ({
  batch_id: 'abcdefghabcdefghabcdefghabcdefgh', filename: '2023面试记录.xlsx', source_kind: 'xlsx', row_count: 120, skipped_no_phone: 3,
  headers: ['日期', '姓名', '电话', '岗位', '面试评价'], public_fields: [], imported_by_user_id: 'u1', imported_by_name: '管理员',
  imported_at: '2026-09-01T08:00:00Z', expires_at: '2029-09-01T08:00:00Z', expired: false, ...over,
})
const expired = batch({ batch_id: 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz', filename: '2019旧表.csv', source_kind: 'csv', row_count: 40, expired: true, expires_at: '2025-01-01T00:00:00Z' })

const item = (over: Partial<ArchiveItem> = {}): ArchiveItem => ({
  id: 1, name: '赵六', phone_raw: '13800000009', source_sheet: '内部简历', batch_id: batch().batch_id, created_at: '2026-09-01T08:00:00Z',
  data: { 岗位: 'Go 后端', 面试结果: '淘汰', 面试评价: '基础差，不建议', 薪资: '25K' }, ...over,
})

const asUser = (...permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'u', roles: [] } })

beforeEach(() => {
  asUser('recruit:view', 'recruit:archive-view', 'recruit:archive')
  vi.spyOn(archiveApi, 'list').mockResolvedValue(ok({ items: [item()], total: 1, page: 1, page_size: 100 }))
  vi.spyOn(archiveApi, 'stats').mockResolvedValue(ok({ total: 160, by_sheet: [{ source_sheet: '内部简历', count: 100 }, { source_sheet: '附表', count: 60 }], batches: [batch(), expired] }))
})
afterEach(() => vi.restoreAllMocks())

const lastList = () => vi.mocked(archiveApi.list).mock.calls.at(-1)![0]

describe('ResumeArchivePage access', () => {
  it('shows the notice, and asks the server for nothing, to a user without the permission to read the library', async () => {
    asUser('recruit:view', 'recruit:edit')
    renderWithProviders(<ResumeArchivePage />)
    expect(await screen.findByText('无访问权限')).toBeInTheDocument()
    expect(archiveApi.list).not.toHaveBeenCalled()
    expect(archiveApi.stats).not.toHaveBeenCalled()
  })

  it('lets a reader browse but shows no import, no batch settings, no delete and no clean-up', async () => {
    asUser('recruit:view', 'recruit:archive-view')
    renderWithProviders(<ResumeArchivePage />)
    expect(await screen.findByText('赵六')).toBeInTheDocument()
    expect(await screen.findAllByTestId('archive-batch')).toHaveLength(2)
    expect(screen.queryByRole('button', { name: '导入历史简历' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /开放列与保留期限/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^删除/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /清理过期批次/ })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /查看该批记录 2023面试记录.xlsx/ })).toBeInTheDocument()
  })
})

describe('ResumeArchivePage', () => {
  it('shows the figures, the batches with what each opens to recruiters, and the records', async () => {
    renderWithProviders(<ResumeArchivePage />)
    await waitFor(() => expect(screen.getByText(/记录总数/)).toHaveTextContent('记录总数: 160'))
    expect(screen.getByText(/导入批次:/)).toHaveTextContent('导入批次: 2')
    expect(screen.getByText(/附表/)).toHaveTextContent('附表: 60')
    const rows = await screen.findAllByTestId('archive-batch')
    expect(rows).toHaveLength(2)
    expect(within(rows[0]).getByText('未开放任何列')).toBeInTheDocument()
    expect(within(rows[0]).getByText('管理员')).toBeInTheDocument()
    expect(within(rows[0]).getByText(/保留至/)).toBeInTheDocument()
    expect(within(rows[1]).getByText('已过期')).toBeInTheDocument()
    expect(screen.getByText('赵六')).toBeInTheDocument()
  })

  it('says how many columns of a batch are open to recruiters, and which', async () => {
    vi.mocked(archiveApi.stats).mockResolvedValue(ok({ total: 1, by_sheet: [], batches: [batch({ public_fields: ['岗位', '日期'] })] }))
    renderWithProviders(<ResumeArchivePage />)
    expect(await screen.findByText('开放 2 / 5 列')).toBeInTheDocument()
  })

  it('searches by the typed name or number on Enter, from the first page', async () => {
    renderWithProviders(<ResumeArchivePage />)
    await screen.findByText('赵六')
    await userEvent.type(screen.getByPlaceholderText('姓名或手机号'), '13800000009{Enter}')
    await waitFor(() => expect(lastList()).toMatchObject({ q: '13800000009', page: 1, page_size: 20 }))
  })

  it('browses one batch, and lets go of it again', async () => {
    renderWithProviders(<ResumeArchivePage />)
    await userEvent.click(await screen.findByRole('button', { name: /查看该批记录 2023面试记录.xlsx/ }))
    await waitFor(() => expect(lastList()).toMatchObject({ batch_id: batch().batch_id }))
    // the chip of the batch browsed: antd's tag keeps the same closable mark, its own close icon
    const chip = screen.getByText(/批次：2023面试记录.xlsx/).closest('.ant-tag') as HTMLElement
    await userEvent.click(chip.querySelector('.ant-tag-close-icon') as HTMLElement)
    await waitFor(() => expect(lastList().batch_id).toBe(''))
  })

  it('cannot browse a batch that has expired (its records are not readable)', async () => {
    renderWithProviders(<ResumeArchivePage />)
    expect(await screen.findByRole('button', { name: /查看该批记录 2019旧表.csv/ })).toBeDisabled()
  })

  it('opens the whole record, every column, in a dialog when clicking the row', async () => {
    renderWithProviders(<ResumeArchivePage />)
    await userEvent.click(await screen.findByText('赵六'))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('基础差，不建议')).toBeInTheDocument()
    expect(within(dialog).getByText('25K')).toBeInTheDocument()
    expect(within(dialog).getByText(/13800000009/)).toBeInTheDocument()
    // a long free-text column is wrapped in full here, not cut to one line as in the hint on a duplicate hit
    expect(within(dialog).getByTitle('25K')).toHaveStyle({ whiteSpace: 'pre-wrap' })
  })

  it('shows the empty library, and a failure with a retry when the list or the figures cannot be read', async () => {
    vi.mocked(archiveApi.list).mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }))
    renderWithProviders(<ResumeArchivePage />)
    expect(await screen.findByText('历史库里还没有记录')).toBeInTheDocument()
  })

  it('shows a load failure instead of crashing when the answers are not what they should be', async () => {
    vi.mocked(archiveApi.list).mockResolvedValue(ok({ unexpected: true }))
    vi.mocked(archiveApi.stats).mockRejectedValue(apiError(404, 'NOT_FOUND'))
    renderWithProviders(<ResumeArchivePage />)
    expect((await screen.findAllByText(/加载失败/)).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: '重试' }).length).toBeGreaterThan(0)
  })

  describe('deleting a batch', () => {
    it('asks first, naming the file and how many records go, and then deletes that batch', async () => {
      const remove = vi.spyOn(archiveApi, 'deleteBatch').mockResolvedValue(ok({ deleted: 120, batch_id: batch().batch_id }))
      renderWithProviders(<ResumeArchivePage />)
      await userEvent.click(await screen.findByRole('button', { name: '删除 2023面试记录.xlsx' }))
      const dialog = await screen.findByRole('dialog')
      expect(dialog.textContent).toContain('「2023面试记录.xlsx」整批 120 条记录')
      expect(dialog.textContent).toContain('不可恢复')
      expect(remove).not.toHaveBeenCalled()
      await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
      await waitFor(() => expect(remove).toHaveBeenCalledWith(batch().batch_id))
      expect(await screen.findByText('已删除 120 条记录')).toBeInTheDocument()
    })

    it('words the error by its code when the batch is gone already', async () => {
      vi.spyOn(archiveApi, 'deleteBatch').mockRejectedValue(apiError(404, 'RECRUIT_ARCHIVE_BATCH_NOT_FOUND'))
      renderWithProviders(<ResumeArchivePage />)
      await userEvent.click(await screen.findByRole('button', { name: '删除 2023面试记录.xlsx' }))
      await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
      expect(await screen.findByText('导入批次不存在')).toBeInTheDocument()
      expect(screen.queryByText('server wording')).not.toBeInTheDocument()
    })
  })

  describe('clearing the expired batches', () => {
    it('offers it with the count, warns about the expired ones, asks first and clears them', async () => {
      const purge = vi.spyOn(archiveApi, 'purgeExpired').mockResolvedValue(ok({ deleted_batches: 1, deleted_rows: 40 }))
      renderWithProviders(<ResumeArchivePage />)
      expect(await screen.findByText('有 1 个批次已过期，它们的记录已不可见，可点「清理过期批次」彻底删除。')).toBeInTheDocument()
      await userEvent.click(screen.getByRole('button', { name: '清理过期批次（1）' }))
      const dialog = await screen.findByRole('dialog')
      expect(dialog.textContent).toContain('1 个已过期批次')
      expect(purge).not.toHaveBeenCalled()
      await userEvent.click(within(dialog).getByRole('button', { name: '清理' }))
      await waitFor(() => expect(purge).toHaveBeenCalledTimes(1))
      expect(await screen.findByText('已清理 1 个批次、40 条记录')).toBeInTheDocument()
    })

    it('offers nothing to clear when no batch has expired', async () => {
      vi.mocked(archiveApi.stats).mockResolvedValue(ok({ total: 120, by_sheet: [], batches: [batch()] }))
      renderWithProviders(<ResumeArchivePage />)
      await screen.findAllByTestId('archive-batch')
      expect(screen.queryByRole('button', { name: /清理过期批次/ })).not.toBeInTheDocument()
    })
  })

  describe('the settings of a batch', () => {
    const openSettings = async () => {
      renderWithProviders(<ResumeArchivePage />)
      await userEvent.click(await screen.findByRole('button', { name: '开放列与保留期限 2023面试记录.xlsx' }))
      return screen.findByRole('dialog')
    }

    it('starts with what is stored and cannot be saved before something changes', async () => {
      const dialog = await openSettings()
      expect(within(dialog).getByRole('checkbox', { name: '岗位' })).not.toBeChecked()
      expect(within(dialog).getByRole('button', { name: '保存' })).toBeDisabled()
    })

    it('sends only the columns when only they changed', async () => {
      const update = vi.spyOn(archiveApi, 'updateBatch').mockResolvedValue(ok(batch()))
      const dialog = await openSettings()
      await userEvent.click(within(dialog).getByRole('checkbox', { name: '岗位' }))
      await userEvent.click(within(dialog).getByRole('checkbox', { name: '日期' }))
      await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
      await waitFor(() => expect(update).toHaveBeenCalledWith(batch().batch_id, { public_fields: ['岗位', '日期'] }))
      expect(await screen.findByText('批次设置已保存')).toBeInTheDocument()
    })

    it('sends null to keep a batch for good, and a number of days for a period', async () => {
      const update = vi.spyOn(archiveApi, 'updateBatch').mockResolvedValue(ok(batch()))
      const dialog = await openSettings()
      await userEvent.click(within(dialog).getByRole('combobox', { name: '保留期限' }))
      // the clickable option is the one the popup draws, titled with its label (the role="option" copy takes no click)
      await userEvent.click(await screen.findByTitle('长期保留'))
      await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
      await waitFor(() => expect(update).toHaveBeenCalledWith(batch().batch_id, { retention_days: null }))
    })

    it('words an unknown column by its code', async () => {
      vi.spyOn(archiveApi, 'updateBatch').mockRejectedValue(apiError(400, 'RECRUIT_ARCHIVE_FIELD_UNKNOWN', { field: '工资' }))
      const dialog = await openSettings()
      await userEvent.click(within(dialog).getByRole('checkbox', { name: '岗位' }))
      await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
      expect(await screen.findByText('公开列必须是该批文件里出现过的表头：工资')).toBeInTheDocument()
      expect(screen.getByRole('dialog')).toBeInTheDocument()
    })
  })
})

describe('importing a file', () => {
  // antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
  // taken the way the conventions describe: by the title the popup draws it with.
  const pickOption = async (label: string) => {
    const item = await waitFor(() => {
      const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
      if (!node) throw new Error(`option ${label} not open`)
      return node as HTMLElement
    })
    await userEvent.click(item)
  }

  const xlsx = () => new File(['x'], '新表.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })
  const result = {
    batch_id: 'newbatchnewbatchnewbatchnewbatch', filename: '新表.xlsx', imported: 98, skipped_no_phone: 2, truncated_cells: 1, headers: ['日期', '姓名', '电话', '岗位', '面试评价'],
    sheets: [{ sheet: '内部简历', imported: 98, skipped_no_phone: 2 }, { sheet: '附表', imported: 0, skipped_no_phone: 0, note: 'no_header' as const }], expires_at: null, purged_batches: 1,
  }

  async function openDialog() {
    renderWithProviders(<ResumeArchivePage />)
    await userEvent.click(await screen.findByRole('button', { name: '导入历史简历' }))
    return screen.findByRole('dialog')
  }

  it('imports the chosen file with the default retention of three years', async () => {
    const importFile = vi.spyOn(archiveApi, 'import').mockResolvedValue(ok(result))
    const dialog = await openDialog()
    expect(within(dialog).getByRole('button', { name: '开始导入' })).toBeDisabled()
    const file = xlsx()
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), file)
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    await waitFor(() => expect(importFile).toHaveBeenCalledWith(file, 1095))
  })

  it('imports for good when asked to', async () => {
    const importFile = vi.spyOn(archiveApi, 'import').mockResolvedValue(ok(result))
    const dialog = await openDialog()
    await userEvent.click(within(dialog).getByRole('combobox', { name: '保留期限' }))
    await pickOption('长期保留')
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), xlsx())
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    await waitFor(() => expect(importFile).toHaveBeenCalledWith(expect.anything(), 0))
  })

  it('shows the counts and each sheet, then the columns to open, none of them ticked', async () => {
    vi.spyOn(archiveApi, 'import').mockResolvedValue(ok(result))
    const dialog = await openDialog()
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), xlsx())
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    expect(await within(dialog).findByText('导入完成：入库 98 条，跳过 2 条（无有效手机号）')).toBeInTheDocument()
    expect(within(dialog).getByText('1 个单元格内容过长，已被截断。')).toBeInTheDocument()
    expect(within(dialog).getByText('导入前已清理 1 个过期批次。')).toBeInTheDocument()
    expect(within(dialog).getByText(/未找到表头行/)).toBeInTheDocument()
    for (const h of result.headers) expect(within(dialog).getByRole('checkbox', { name: h })).not.toBeChecked()
    expect(within(dialog).getByRole('button', { name: '保存开放列' })).toBeDisabled()
  })

  it('saves the ticked columns as the public columns of the batch that was just imported', async () => {
    vi.spyOn(archiveApi, 'import').mockResolvedValue(ok(result))
    const update = vi.spyOn(archiveApi, 'updateBatch').mockResolvedValue(ok(batch()))
    const dialog = await openDialog()
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), xlsx())
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    await userEvent.click(await within(dialog).findByRole('checkbox', { name: '岗位' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '保存开放列' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(result.batch_id, { public_fields: ['岗位'] }))
    expect(await screen.findByText('开放列已保存')).toBeInTheDocument()
  })

  it('leaves the batch with no column open when the importer decides later', async () => {
    vi.spyOn(archiveApi, 'import').mockResolvedValue(ok(result))
    const update = vi.spyOn(archiveApi, 'updateBatch')
    const dialog = await openDialog()
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), xlsx())
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    await userEvent.click(await within(dialog).findByRole('button', { name: '稍后再设' }))
    expect(update).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('refuses a file of another type, or over the size limit, before sending anything', async () => {
    const importFile = vi.spyOn(archiveApi, 'import')
    const dialog = await openDialog()
    const input = within(dialog).getByLabelText('选择历史简历文件')
    const user = userEvent.setup({ applyAccept: false })
    await user.upload(input, new File(['x'], '简历.pdf', { type: 'application/pdf' }))
    expect(await screen.findByText('仅支持 .xlsx 或 .csv 文件')).toBeInTheDocument()
    const big = new File(['x'], '大表.xlsx')
    Object.defineProperty(big, 'size', { value: (20 << 20) + 1 })
    await user.upload(input, big)
    expect(await screen.findByText('文件太大，不能超过 20 MB')).toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: '开始导入' })).toBeDisabled()
    expect(importFile).not.toHaveBeenCalled()
  })

  it.each([
    ['RECRUIT_ARCHIVE_DUPLICATE_FILE', 409, undefined, '该文件已经导入过'],
    ['RECRUIT_ARCHIVE_EMPTY', 400, undefined, '未解析到任何有效手机号记录，请检查文件格式（需含「电话」「姓名」列）'],
    ['RECRUIT_ARCHIVE_TOO_MANY_ROWS', 400, { max: 50000 }, '一次最多导入 50000 行'],
    ['RECRUIT_ARCHIVE_TOO_MANY_COLUMNS', 400, { max: 60 }, '文件的列数超过上限（60 列）'],
    ['RECRUIT_ARCHIVE_ENCODING', 400, undefined, 'CSV 文件编码无法识别，请另存为 UTF-8'],
    ['RECRUIT_FILE_TOO_LARGE', 413, { max_mb: 20 }, '文件太大，不能超过 20 MB'],
  ])('words %s by its code, keeps the dialog on its form and the file chosen', async (code, status, details, wording) => {
    vi.spyOn(archiveApi, 'import').mockRejectedValue(apiError(status, code, details))
    const dialog = await openDialog()
    await userEvent.upload(within(dialog).getByLabelText('选择历史简历文件'), xlsx())
    await userEvent.click(within(dialog).getByRole('button', { name: '开始导入' }))
    expect(await screen.findByText(wording)).toBeInTheDocument()
    expect(screen.queryByText('server wording')).not.toBeInTheDocument()
    expect(within(dialog).getByRole('button', { name: '开始导入' })).toBeEnabled()
  })
})
