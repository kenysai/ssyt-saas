import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { SSEHttpError } from '@/api/sse'
import { candidateApi, jobApi, type IntakeEvent } from '../api'
import { ResumeUploadDialog } from './ResumeUploadDialog'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const job = { id: 7, title: '后端工程师', project_team_name: '云图组', status: '招聘中' }

beforeEach(() => {
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([job]))
})
afterEach(() => vi.restoreAllMocks())

type Replay = IntakeEvent[] | Error
// uploadStream replays the frames, then settles; an Error makes it reject like a refused request.
function stream(replays: Replay[]) {
  const calls: FormData[] = []
  const spy = vi.spyOn(candidateApi, 'uploadStream').mockImplementation(async (form, onEvent) => {
    calls.push(form)
    const r = replays.shift() ?? []
    if (r instanceof Error) throw r
    for (const e of r) onEvent(e)
  })
  return { spy, calls }
}

const resume = () => new File(['张三 13800000000 Go'], 'zhang.txt', { type: 'text/plain' })
const open = (props: Partial<React.ComponentProps<typeof ResumeUploadDialog>> = {}) => {
  const onClose = vi.fn()
  renderWithProviders(<ResumeUploadDialog onClose={onClose} {...props} />)
  return { onClose }
}
const pickFile = async (file = resume()) => userEvent.upload(screen.getByLabelText('简历文件'), file)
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
const pickJob = async () => {
  await userEvent.click(screen.getByRole('combobox', { name: /目标职位/ }))
  await pickOption('云图组 - 后端工程师')
}

const saved = (over: Partial<IntakeEvent> = {}): IntakeEvent => ({ stage: 'saved', candidate_id: 11, name: '张三', phone: '13800000000', analysis_status: 'analyzing', scope: 'pipeline', trash_duplicate: null, ...over })

describe('ResumeUploadDialog form', () => {
  it('cannot start without a file and a job, and sends the file, the job and the source when it can', async () => {
    const { calls } = stream([[{ stage: 'open' }, saved(), { stage: 'done' }]])
    open()
    const start = screen.getByRole('button', { name: 'AI 分析并入库' })
    expect(start).toBeDisabled()
    await pickFile()
    expect(start).toBeDisabled()
    await pickJob()
    expect(start).toBeEnabled()
    await userEvent.click(start)
    await waitFor(() => expect(calls).toHaveLength(1))
    const form = calls[0]
    expect((form.get('file') as File).name).toBe('zhang.txt')
    expect(form.get('job_id')).toBe('7')
    expect(form.get('source')).toBe('BOSS直聘')
    expect(form.has('force_archive')).toBe(false) // a first submit never skips the archive check
    expect(form.has('to_pool')).toBe(false)
  })

  it('sends the talent pool fields instead of a job when the upload is for the pool', async () => {
    const { calls } = stream([[saved({ scope: 'pool', analysis_status: 'none' }), { stage: 'done' }]])
    open()
    await pickFile()
    await userEvent.click(screen.getByRole('button', { name: '暂无合适岗位 · 存入储备库' }))
    expect(screen.getByText(/储备入库只跑清洗大师/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('combobox', { name: '方向' }))
    await pickOption('后端')
    await userEvent.click(screen.getByRole('button', { name: '存入储备库' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0].get('to_pool')).toBe('true')
    expect(calls[0].get('reserve_direction')).toBe('后端')
    expect(calls[0].has('job_id')).toBe(false)
    expect(await screen.findByText('张三 · 已存入储备人才库')).toBeInTheDocument()
  })

  it('opens the manual form from the link, and refuses a file of a type the intake does not take', async () => {
    const onManual = vi.fn()
    open({ onManual })
    await userEvent.click(screen.getByRole('button', { name: '手动录入' }))
    expect(onManual).toHaveBeenCalledOnce()
    // a .exe never becomes the chosen file (userEvent honours accept, so the check is exercised with applyAccept off)
    const user = userEvent.setup({ applyAccept: false })
    await user.upload(screen.getByLabelText('简历文件'), new File(['x'], 'run.exe'))
    expect(await screen.findByText(/只支持 PDF/)).toBeInTheDocument()
    expect(screen.queryByText('run.exe')).not.toBeInTheDocument()
  })

  it('refuses a file over the size limit before sending anything', async () => {
    const { spy } = stream([])
    open()
    await pickFile(new File([new Uint8Array(21 << 20)], 'big.pdf'))
    await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    expect(await screen.findByText('文件太大，不能超过 20 MB')).toBeInTheDocument()
    expect(spy).not.toHaveBeenCalled()
  })

  it('wants a vacancy under its own box when the form is sent with none', async () => {
    const { spy } = stream([])
    open()
    await pickFile()
    // Without a vacancy the footer button stays off, so the form's own submit is what reaches the rule.
    fireEvent.submit(document.querySelector('form.ant-form')!)
    expect(await screen.findByText('请选择目标职位（AI 分析按职位做人岗匹配）')).toBeInTheDocument()
    expect(spy).not.toHaveBeenCalled()
  })
})

describe('ResumeUploadDialog results', () => {
  const run = async () => {
    await pickFile()
    await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
  }

  it('shows the stored person and that the analysis goes on in the background', async () => {
    stream([[{ stage: 'open' }, { stage: 'text_extracted', length: 1200 }, { stage: 'delta', text: '{"basics"', total_len: 9 }, saved(), { stage: 'done' }]])
    open()
    await run()
    expect(await screen.findByText('候选人 #11 张三 已入库')).toBeInTheDocument()
    expect(screen.getByText('张三 · 已入库 · 分析后台进行中')).toBeInTheDocument()
    expect(screen.getByText(/分析大师正在后台跑评分/)).toBeInTheDocument()
    expect(screen.getByText('简历正文 1200 字 · 已接收 9 字符')).toBeInTheDocument()
    expect(screen.getByTestId('stream-text')).toHaveTextContent('{"basics"')
    expect(screen.getByRole('button', { name: '继续录入下一位' })).toBeInTheDocument()
  })

  it('shows the score of a person stored with one already', async () => {
    stream([[saved({ analysis_status: 'done', total_score: 91 }), { stage: 'done' }]])
    open()
    await run()
    expect(await screen.findByText('张三 · 已入库 · AI 91 分')).toBeInTheDocument()
  })

  it('tells why a resume was refused with the wording of its code, and stores nothing', async () => {
    stream([[{ stage: 'open' }, { stage: 'error', code: 'RECRUIT_RESUME_UNREADABLE', msg: 'raw' }]])
    open()
    await run()
    expect(await screen.findByText(/无法从文件中读取文字/)).toBeInTheDocument()
    expect(screen.queryByText(/已入库/)).not.toBeInTheDocument()
    expect(screen.getByText('处理完成')).toBeInTheDocument()
  })

  it('tells that a .doc that cannot be converted needs saving as DOCX or PDF', async () => {
    stream([[{ stage: 'error', code: 'RECRUIT_DOC_CONVERSION_FAILED' }]])
    open()
    await run()
    expect(await screen.findByText('无法读取该 .doc 文件，请另存为 DOCX 或 PDF 后再上传。')).toBeInTheDocument()
  })

  it('tells a request the server refused before the stream (a 400 with a code), and one that never arrived', async () => {
    stream([new SSEHttpError(400, { success: false, error: { code: 'RECRUIT_FILE_TYPE_UNSUPPORTED', message: 'x', details: { allowed: ['.pdf', '.docx'] } } })])
    open()
    await run()
    expect(await screen.findByText('不支持的文件类型，请上传 .pdf、.docx')).toBeInTheDocument()
  })

  it('does not call a stream that ended without a final frame a success', async () => {
    stream([[{ stage: 'open' }, { stage: 'delta', text: 'x', total_len: 1 }]])
    open()
    await run()
    expect(await screen.findByText(/连接中断，结果未知/)).toBeInTheDocument()
  })

  it('says the phone number is taken, naming the holder only when the server did', async () => {
    stream([[{ stage: 'dedup_error', code: 'RECRUIT_PHONE_TAKEN', existing_candidate_id: 5, existing_name: '李四', existing_scope: 'pipeline', archive_records: [] }]])
    open()
    await run()
    expect(await screen.findByText('已存在同手机号候选人，未重复入库')).toBeInTheDocument()
    expect(screen.getByText('已有：#5 李四')).toBeInTheDocument()
  })

  it('does not name a holder out of the requester\'s scope', async () => {
    stream([[{ stage: 'dedup_error', code: 'RECRUIT_PHONE_TAKEN', existing_candidate_id: null, existing_name: null, existing_scope: null, archive_records: [] }]])
    open()
    await run()
    expect(await screen.findByText('该手机号已被占用')).toBeInTheDocument()
    expect(screen.queryByText(/已有：/)).not.toBeInTheDocument()
  })

  it('lists the archive records of a duplicate phone number', async () => {
    stream([[{ stage: 'dedup_error', code: 'RECRUIT_PHONE_TAKEN', existing_candidate_id: 5, existing_name: '李四', existing_scope: 'pipeline',
      archive_records: [{ id: 1, source_sheet: '2023', name: '李四', data: { 面试结果: '淘汰', 面试评价: '基础差' }, created_at: '2024-01-01T00:00:00Z' }] }]])
    open()
    await run()
    expect(await screen.findByText('该手机号在历史简历库中还有 1 条面试记录：')).toBeInTheDocument()
    expect(screen.getByText('淘汰')).toBeInTheDocument()
    expect(screen.getByText('基础差')).toBeInTheDocument()
  })
})

describe('ResumeUploadDialog talent pool duplicate', () => {
  const poolHit: IntakeEvent = {
    stage: 'dedup_error', code: 'RECRUIT_PHONE_TAKEN', existing_candidate_id: 5, existing_name: '李四', existing_scope: 'pool',
    existing_reserved_at: '2026-09-01T08:00:00Z', existing_reserve_reason: '暂无编制', archive_records: [],
  }

  it('offers to activate the person to the job of this upload, with the note the rims flow uses', async () => {
    stream([[poolHit]])
    const recommend = vi.spyOn(candidateApi, 'recommend').mockResolvedValue(ok({ id: 5 }))
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    expect(await screen.findByText(/已在储备人才库中/)).toBeInTheDocument()
    expect(screen.getByText(/2026-09-01 存入，原因：暂无编制/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '直接激活到本次岗位' }))
    await waitFor(() => expect(recommend).toHaveBeenCalledWith(5, { job_id: 7, note: '查重命中储备人才库，直接激活' }))
    expect(await screen.findByText(/已将 李四 从储备人才库激活到本次岗位/)).toBeInTheDocument()
  })

  it('opens the pool record, and offers no activation when the upload was for the pool itself', async () => {
    stream([[poolHit]])
    const onOpenCandidate = vi.fn()
    open({ onOpenCandidate })
    await pickFile()
    await userEvent.click(screen.getByRole('button', { name: '暂无合适岗位 · 存入储备库' }))
    await userEvent.click(screen.getByRole('button', { name: '存入储备库' }))
    await userEvent.click(await screen.findByRole('button', { name: '查看储备档案' }))
    expect(onOpenCandidate).toHaveBeenCalledWith(5)
    expect(screen.queryByRole('button', { name: '直接激活到本次岗位' })).not.toBeInTheDocument()
  })

  it('tells when the activation failed, and does not claim it worked', async () => {
    stream([[poolHit]])
    vi.spyOn(candidateApi, 'recommend').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 400, data: { success: false, error: { code: 'RECRUIT_TARGET_JOB_NOT_FOUND' } } } }))
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    await userEvent.click(await screen.findByRole('button', { name: '直接激活到本次岗位' }))
    expect(await screen.findByText('目标岗位不存在')).toBeInTheDocument()
    expect(screen.queryByText(/已将 李四/)).not.toBeInTheDocument()
  })
})

describe('ResumeUploadDialog archive hit', () => {
  const hit: IntakeEvent = {
    stage: 'archive_hit', phone: '13800000000', msg: 'x',
    records: [{ id: 1, source_sheet: '2022', name: '张三', data: { 面试结果: '通过', 面试评价: '不错', 岗位: 'Go' }, created_at: '2023-01-01T00:00:00Z' }],
  }

  it('shows the history and stores nothing until the user insists, then sends force_archive', async () => {
    const { calls } = stream([[{ stage: 'open' }, hit], [saved(), { stage: 'done' }]])
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    expect(await screen.findByText('该候选人在历史简历库中出现过（1 条记录）')).toBeInTheDocument()
    expect(screen.getByText('不错')).toBeInTheDocument()
    expect(calls[0].has('force_archive')).toBe(false)
    expect(screen.queryByText(/已入库/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '仍然入库' }))
    expect(await screen.findByText('候选人 #11 张三 已入库')).toBeInTheDocument()
    expect(calls).toHaveLength(2)
    expect(calls[1].get('force_archive')).toBe('true')
    expect(calls[1].get('job_id')).toBe('7')
    // the hit of the first round is gone
    expect(screen.queryByText('该候选人在历史简历库中出现过（1 条记录）')).not.toBeInTheDocument()
  })

  it('shows only the columns the hit carries, with the note that more are kept from this user', async () => {
    const limited: IntakeEvent = { ...hit, records: [{ id: 1, source_sheet: '2022', name: '张三', data: { 岗位: 'Go' }, hidden_field_count: 2, created_at: '2023-01-01T00:00:00Z' }] }
    stream([[limited]])
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    expect(await screen.findByText('另有 2 项内容仅限有权限的人查看')).toBeInTheDocument()
    expect(screen.getByText('Go')).toBeInTheDocument()
    expect(screen.queryByText('不错')).not.toBeInTheDocument()
  })

  it('goes back to an empty form when the user gives the upload up', async () => {
    stream([[hit]])
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    await userEvent.click(await screen.findByRole('button', { name: '放弃，不入库' }))
    expect(screen.getByText('选择简历文件')).toBeInTheDocument()
    expect(screen.queryByText('zhang.txt')).not.toBeInTheDocument()
  })
})

describe('ResumeUploadDialog recycle bin duplicate', () => {
  const old = { id: 3, name: '张三', phone: '13800000000', deleted_at: '2026-09-02T08:00:00Z', current_status: '面试中' }
  const withTrash = () => stream([[saved({ trash_duplicate: old }), { stage: 'done' }]])
  const run = async () => {
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
  }
  // The confirm is the top layer over the upload dialog. Both antd modals take the same aria id in tests, so the name
  // of a dialog drawn over another cannot be read; it is found as the top layer that shows its own title.
  const confirmDialog = async () => waitFor(() => {
    const top = screen.getAllByRole('dialog').at(-1)
    if (!top || !within(top).queryByText('改用回收站里的旧记录')) throw new Error('the confirm is not open')
    return top
  })

  it('offers both ways, and "keep" changes nothing', async () => {
    withTrash()
    const remove = vi.spyOn(candidateApi, 'remove')
    const restore = vi.spyOn(candidateApi, 'restore')
    open()
    await run()
    expect(await screen.findByText('回收站里还有同手机号的旧记录')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '保留新记录' }))
    expect(await screen.findByText(/已保留新记录/)).toBeInTheDocument()
    expect(remove).not.toHaveBeenCalled()
    expect(restore).not.toHaveBeenCalled()
  })

  it('asks before switching, then moves the new record to the bin FIRST and restores the old one after', async () => {
    withTrash()
    const order: string[] = []
    vi.spyOn(candidateApi, 'remove').mockImplementation(async (id) => { order.push(`remove ${id}`); return ok(null) })
    vi.spyOn(candidateApi, 'restore').mockImplementation(async (id) => { order.push(`restore ${id}`); return ok({ id }) })
    open()
    await run()
    await userEvent.click(await screen.findByRole('button', { name: '改用旧记录' }))
    const confirm = await confirmDialog()
    expect(order).toEqual([]) // nothing happened before the answer
    await userEvent.click(within(confirm).getByRole('button', { name: '改用旧记录' }))
    expect(await screen.findByText(/已改用旧记录 #3 张三/)).toBeInTheDocument()
    expect(order).toEqual(['remove 11', 'restore 3'])
  })

  it('does not claim the switch when it failed halfway', async () => {
    withTrash()
    vi.spyOn(candidateApi, 'remove').mockResolvedValue(ok(null))
    vi.spyOn(candidateApi, 'restore').mockRejectedValue(new Error('boom'))
    open()
    await run()
    await userEvent.click(await screen.findByRole('button', { name: '改用旧记录' }))
    await userEvent.click(within(await confirmDialog()).getByRole('button', { name: '改用旧记录' }))
    expect(await screen.findByText('操作失败，请到回收站手动处理')).toBeInTheDocument()
    expect(screen.queryByText(/已改用旧记录/)).not.toBeInTheDocument()
  })
})

describe('ResumeUploadDialog while it works', () => {
  it('cannot be closed by Escape or the close button while the stream runs', async () => {
    let finish: () => void = () => {}
    vi.spyOn(candidateApi, 'uploadStream').mockImplementation((_f, onEvent) => new Promise<void>((resolve) => {
      onEvent({ stage: 'open' })
      finish = () => { onEvent(saved()); onEvent({ stage: 'done' }); resolve() }
    }))
    const { onClose } = open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    expect(await screen.findByText('清洗大师正在处理简历...')).toBeInTheDocument()
    // Escape on the dialog itself (the focus may be on the body after the button went away) and a click on the backdrop
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape', code: 'Escape' })
    // a click outside the dialog (antd's mask wraps the whole area, and it closes on a press that starts there)
    const wrap = document.querySelector('.ant-modal-wrap')!
    fireEvent.mouseDown(wrap)
    fireEvent.click(wrap)
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: '关闭' })).toBeDisabled()
    finish()
    expect(await screen.findByText('候选人 #11 张三 已入库')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '完成' }))
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('aborts the stream when the dialog goes away', async () => {
    let signal: AbortSignal | undefined
    vi.spyOn(candidateApi, 'uploadStream').mockImplementation((_f, _e, s) => new Promise<void>((_, reject) => {
      signal = s
      s?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
    }))
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    await waitFor(() => expect(signal).toBeDefined())
    // unmount through the testing library's cleanup
    const { cleanup } = await import('@testing-library/react')
    cleanup()
    expect(signal?.aborted).toBe(true)
  })

  it('starts a clean form for the next resume', async () => {
    stream([[saved(), { stage: 'done' }]])
    open()
    await pickFile(); await pickJob()
    await userEvent.click(screen.getByRole('button', { name: 'AI 分析并入库' }))
    await userEvent.click(await screen.findByRole('button', { name: '继续录入下一位' }))
    expect(screen.getByText('选择简历文件')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'AI 分析并入库' })).toBeDisabled()
  })
})
