import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { batchApi, jobApi, type BatchProgress } from '../api'
import { BATCH_POLL_MS, BatchImportDialog } from './BatchImportDialog'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const jobs = [
  { id: 7, title: '后端工程师', project_team_name: '云图组', status: '招聘中' },
  { id: 8, title: '前端工程师', project_team_name: '云图组', status: '招聘中' },
]

beforeEach(() => {
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok(jobs))
})
afterEach(() => vi.restoreAllMocks())

const file = (name: string, size = 100) => new File([new Uint8Array(size)], name)
const pick = (...files: File[]) => userEvent.upload(screen.getByLabelText('选择多个简历文件'), files)
// antd draws the clickable option in the popup and keeps a hidden copy in the combobox's own listbox, so the option
// is taken the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

const progress = (over: Partial<BatchProgress> = {}): BatchProgress => ({
  task_id: 'abc', status: 'running', total: 2, done: 0, success_count: 0, dup_count: 0, fail_count: 0, current_file: 'a.pdf', logs: [], top_candidates: [], operator: '王HR', ...over,
})
const started = { task_id: 'abc', total: 2, job_id: 7, job_title: '后端工程师', to_pool: false }

describe('BatchImportDialog select', () => {
  it('defaults to the first open job, takes files by name and size only once, and sends them all as "files"', async () => {
    const upload = vi.spyOn(batchApi, 'upload').mockResolvedValue(ok(started))
    vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress()))
    renderWithProviders(<BatchImportDialog onClose={() => {}} />)
    const start = screen.getByRole('button', { name: '开始批量 AI 解析入库' })
    expect(start).toBeDisabled()
    await pick(file('a.pdf'), file('b.docx'))
    await pick(file('a.pdf')) // the same name and size again: one file
    expect(screen.getByText('已选 2 份 · 200 B')).toBeInTheDocument()
    // antd's combobox input carries no text: the chosen option is drawn next to it, in the select.
    await waitFor(() => expect(screen.getByRole('combobox', { name: /目标职位/ }).closest('.ant-select')).toHaveTextContent('云图组 - 后端工程师'))
    await userEvent.click(start)
    await waitFor(() => expect(upload).toHaveBeenCalledOnce())
    const form = upload.mock.calls[0][0]
    expect(form.getAll('files').map((f) => (f as File).name)).toEqual(['a.pdf', 'b.docx'])
    expect(form.get('job_id')).toBe('7')
    expect(form.has('to_pool')).toBe(false)
  })

  it('lets a file be removed again', async () => {
    renderWithProviders(<BatchImportDialog onClose={() => {}} />)
    await pick(file('a.pdf'), file('b.pdf'))
    await userEvent.click(screen.getByRole('button', { name: '移除 a.pdf' }))
    expect(screen.queryByText('a.pdf')).not.toBeInTheDocument()
    expect(screen.getByText('已选 1 份 · 100 B')).toBeInTheDocument()
  })

  it('sends the pool fields instead of a job for a batch into the talent pool', async () => {
    const upload = vi.spyOn(batchApi, 'upload').mockResolvedValue(ok({ ...started, job_id: null, to_pool: true }))
    vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress()))
    renderWithProviders(<BatchImportDialog onClose={() => {}} />)
    await pick(file('a.pdf'))
    await userEvent.click(screen.getByRole('button', { name: '暂无合适岗位 · 存入储备库' }))
    await userEvent.click(screen.getByRole('combobox', { name: '储备原因' }))
    await pickOption('暂无编制')
    await userEvent.click(screen.getByRole('button', { name: '开始批量存入储备库' }))
    await waitFor(() => expect(upload).toHaveBeenCalledOnce())
    const form = upload.mock.calls[0][0]
    expect(form.get('to_pool')).toBe('true')
    expect(form.get('reserve_reason')).toBe('暂无编制')
    expect(form.has('job_id')).toBe(false)
  })

  it('ignores files of another type and says so, advises a smaller batch, and refuses more files than the server takes', async () => {
    renderWithProviders(<BatchImportDialog onClose={() => {}} />)
    const user = userEvent.setup({ applyAccept: false })
    await user.upload(screen.getByLabelText('选择多个简历文件'), [file('a.pdf'), file('virus.exe')])
    expect(await screen.findByText('已忽略 1 个不支持的文件')).toBeInTheDocument()
    expect(screen.getByText('已选 1 份 · 100 B')).toBeInTheDocument()

    await user.upload(screen.getByLabelText('选择多个简历文件'), Array.from({ length: 60 }, (_, i) => file(`n${i}.pdf`, 1 + i)))
    expect(screen.getByText(/文件较多，单批建议不超过 50 份/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始批量 AI 解析入库' })).toBeEnabled()

    await user.upload(screen.getByLabelText('选择多个简历文件'), Array.from({ length: 50 }, (_, i) => file(`m${i}.pdf`, 1000 + i)))
    expect(screen.getByText('单次最多上传 100 个文件')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始批量 AI 解析入库' })).toBeDisabled()
  })

  it('tells why the server refused the batch and stays on the form', async () => {
    vi.spyOn(batchApi, 'upload').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 400, data: { success: false, error: { code: 'RECRUIT_BATCH_EMPTY' } } } }))
    renderWithProviders(<BatchImportDialog onClose={() => {}} />)
    await pick(file('a.pdf'))
    await userEvent.click(screen.getByRole('button', { name: '开始批量 AI 解析入库' }))
    expect(await screen.findByText('所有上传的文件为空')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始批量 AI 解析入库' })).toBeInTheDocument()
  })
})

describe('BatchImportDialog running and done', () => {
  const begin = async (onClose = vi.fn(), onOpenCandidate = vi.fn()) => {
    vi.spyOn(batchApi, 'upload').mockResolvedValue(ok(started))
    renderWithProviders(<BatchImportDialog onClose={onClose} onOpenCandidate={onOpenCandidate} />)
    await pick(file('a.pdf'), file('b.pdf'))
    await userEvent.click(screen.getByRole('button', { name: '开始批量 AI 解析入库' }))
    return { onClose, onOpenCandidate }
  }

  it('shows the percentage, the counts, the current file and the log in words, and polls until the batch is done', async () => {
    const poll = vi.spyOn(batchApi, 'progress')
      .mockResolvedValueOnce(ok(progress({
        done: 1, success_count: 1, current_file: 'b.pdf',
        logs: [
          { at: '2026-10-22T10:00:00Z', level: 'info', key: 'batch.started', params: { total: 2, job_title: '后端工程师', to_pool: false, operator: '王HR' } },
          { at: '2026-10-22T10:00:05Z', level: 'success', key: 'file.success', params: { name: '张三', score: 88, pool: false } },
          { at: '2026-10-22T10:00:06Z', level: 'skip', key: 'file.duplicate', params: { phone: '13800000000' } },
          { at: '2026-10-22T10:00:07Z', level: 'error', key: 'file.failed', params: { filename: 'x.pdf', code: 'RECRUIT_RESUME_UNREADABLE' } },
        ],
      })))
      .mockResolvedValue(ok(progress({ status: 'done', done: 2, success_count: 2, top_candidates: [] })))
    await begin()
    expect(await screen.findByText('50%')).toBeInTheDocument()
    expect(screen.getByText('正在处理：b.pdf')).toBeInTheDocument()
    expect(screen.getByTestId('batch-success')).toHaveTextContent('1')
    const log = screen.getByRole('log')
    expect(within(log).getByText(/张三 已入库，AI 88 分/)).toBeInTheDocument()
    expect(within(log).getByText(/手机号 13800000000 已存在，已跳过/)).toBeInTheDocument()
    expect(within(log).getByText(/无法从文件中读取文字/)).toBeInTheDocument()
    expect(within(log).getByText(/张三 已入库/).closest('[data-level]')).toHaveAttribute('data-level', 'success')
    // a second poll finishes it
    expect(await screen.findByText('本批导入完成 · 共 2 份 · 由 王HR 提交', undefined, { timeout: 3000 })).toBeInTheDocument()
    expect(poll.mock.calls.length).toBeGreaterThanOrEqual(2)
  })

  it('cannot be closed by Escape or the close button while it runs', async () => {
    vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress()))
    const { onClose } = await begin()
    await screen.findByText('AI 流水线运行中')
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape', code: 'Escape' })
    // a click outside the dialog (antd's mask wraps the whole area, and it closes on a press that starts there)
    const wrap = document.querySelector('.ant-modal-wrap')!
    fireEvent.mouseDown(wrap)
    fireEvent.click(wrap)
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: '关闭' })).toBeDisabled()
  })

  it('shows the three counts and the top candidates when done, opens one, and can start over', async () => {
    vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress({
      status: 'done', done: 2, success_count: 2, dup_count: 1, fail_count: 3,
      top_candidates: [
        { candidate_id: 21, name: '张三', phone: '138', score: 91, advantages: ['Go 专家'], job_title: '后端工程师', archive_hit_count: 0 },
        { candidate_id: 22, name: '李四', phone: '139', score: 80, advantages: [], job_title: null, archive_hit_count: 1 },
      ],
    })))
    const { onOpenCandidate } = await begin()
    expect(await screen.findByText('本批 AI 评分 Top 5 候选人')).toBeInTheDocument()
    expect(screen.getByTestId('batch-dup')).toHaveTextContent('1')
    expect(screen.getByTestId('batch-fail')).toHaveTextContent('3')
    expect(screen.getByText('Go 专家')).toBeInTheDocument()
    expect(screen.getByText('储备人才库 · 139')).toBeInTheDocument() // a pool candidate has no job
    await userEvent.click(screen.getByRole('button', { name: '打开候选人 张三' }))
    expect(onOpenCandidate).toHaveBeenCalledWith(21)
    await userEvent.click(screen.getByRole('button', { name: '再导入一批' }))
    expect(screen.getByRole('button', { name: '开始批量 AI 解析入库' })).toBeDisabled()
    expect(screen.queryByText('a.pdf')).not.toBeInTheDocument()
  })

  it('stops asking for the progress once the batch is done', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      const poll = vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress({ status: 'done', done: 2, success_count: 2 })))
      await begin()
      expect(await screen.findByText('本批 AI 评分 Top 5 候选人')).toBeInTheDocument()
      const calls = poll.mock.calls.length
      await act(async () => { await vi.advanceTimersByTimeAsync(BATCH_POLL_MS * 5) })
      expect(poll).toHaveBeenCalledTimes(calls)
    } finally {
      vi.useRealTimers()
    }
  })

  it('says when nobody of the batch was stored', async () => {
    vi.spyOn(batchApi, 'progress').mockResolvedValue(ok(progress({ status: 'done', done: 2, fail_count: 2 })))
    await begin()
    expect(await screen.findByText('本批无成功入库的候选人')).toBeInTheDocument()
  })

  it('keeps going when one poll fails, and says so', async () => {
    vi.spyOn(batchApi, 'progress')
      .mockRejectedValueOnce(new Error('network'))
      .mockResolvedValue(ok(progress({ status: 'done', done: 2, success_count: 2 })))
    await begin()
    expect(await screen.findByText('本批导入完成 · 共 2 份 · 由 王HR 提交', undefined, { timeout: 4000 })).toBeInTheDocument()
  })

  it('tells when the server no longer knows the task (expired) and lets the dialog be closed', async () => {
    vi.spyOn(batchApi, 'progress').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 404, data: { success: false, error: { code: 'RECRUIT_BATCH_TASK_NOT_FOUND' } } } }))
    const { onClose } = await begin()
    expect(await screen.findByText('任务不存在或已过期')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '完成' }))
    expect(onClose).toHaveBeenCalledOnce()
  })
})
