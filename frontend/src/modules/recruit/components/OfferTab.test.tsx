import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { companyApi, type Company } from '@/modules/company/api'
import { workplaceApi } from '@/modules/workplace/api'
import { offerApi, type CandidateDetail, type Offer, type OfferCompanySnapshot } from '../api'
import { OfferTab } from './OfferTab'

const ok = <T,>(data: T) => ({ success: true as const, data })
const fail = (status: number, code: string, details?: unknown) => Promise.reject({ response: { status, data: { error: { code, message: 'server words', details } } } })

const candidate = { id: 7, name: '张三', job_title: '后端工程师', candidate_scope: 'pipeline', current_status: '待录用' } as CandidateDetail
const snapshot: OfferCompanySnapshot = {
  company_id: 1, legal_name: '甲有限公司', display_name: '甲科技', hr_phone: '021-1', payroll_bank: '示例银行', internship_clause: '', valid_days: 3, documents: '',
}
const offer = (id: number, status: Offer['status'], extra: Partial<Offer> = {}): Offer => ({
  id, candidate_id: 7, status, company_id: 1, company_name: '甲科技', company_snapshot: status === '草稿' ? null : snapshot, workplace_id: null, workplace_name: null,
  position: '后端工程师', base: '', contract_years: 3, onboard_time: '', work_hours: '', salary_text: '', salary_value: 18000, salary_structure: '', probation_months: 3,
  probation_salary_rate: 80, social_insurance_note: '', benefits: '', onboard_date: '2026-11-16', work_location: '', notes: null, rejection_reason: null, rejection_note: null,
  candidate_note: null, candidate_decided_at: null, has_signature: false, signature_data: null, link_expires_at: null, link_locked: false, created_by_user_id: 'u',
  created_by_name: 'HR 小李', created_at: '2026-10-21T08:00:00Z', updated_at: '2026-10-21T08:00:00Z', ...extra,
})
const companies = [{ id: 1, name: '甲有限公司', display_name: '甲科技', is_default: true, hr_phone: '021-1', offer_valid_days: 3 }] as Company[]

let writeText: ReturnType<typeof vi.fn>
beforeEach(() => {
  writeText = vi.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
  vi.spyOn(companyApi, 'listActive').mockResolvedValue(ok(companies))
  vi.spyOn(workplaceApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => vi.restoreAllMocks())

const show = (offers: Offer[], props: Partial<{ canOffer: boolean; candidate: CandidateDetail }> = {}) => {
  const list = vi.spyOn(offerApi, 'list').mockResolvedValue(ok(offers))
  renderWithProviders(<OfferTab candidate={props.candidate ?? candidate} canOffer={props.canOffer ?? true} />)
  return list
}
const card = async (status: string) => (await screen.findAllByTestId('offer-card')).find((c) => within(c).queryByText(status))!
const buttons = (el: HTMLElement) => within(el).getAllByRole('button').map((b) => b.textContent)

describe('OfferTab: what can be done to each offer', () => {
  it('says there is no offer yet, and offers to create one', async () => {
    show([])
    expect(await screen.findByText(/尚未创建 Offer/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '创建 Offer' })).toBeInTheDocument()
    expect(screen.getByText('Offer 管理 · 共 0 条')).toBeInTheDocument()
  })

  it('lets a draft be edited, sent and deleted, and has no link to copy yet', async () => {
    show([offer(1, '草稿')])
    const c = await card('草稿')
    expect(buttons(c)).toEqual(expect.arrayContaining(['编辑', '发出并复制链接', '删除', '预览', '复制']))
    expect(buttons(c)).not.toContain('复制链接')
    expect(buttons(c)).not.toContain('下载PDF')
    expect(screen.queryByRole('button', { name: '创建 Offer' })).not.toBeInTheDocument() // one draft at a time
  })

  it('lets a sent offer have its link copied, be marked accepted or declined, withdrawn, previewed, downloaded and copied', async () => {
    show([offer(1, '已发出')])
    const c = await card('已发出')
    expect(buttons(c)).toEqual(expect.arrayContaining(['复制链接', '已接受', '已拒绝', '撤回', '预览', '下载PDF', '复制']))
    expect(buttons(c)).not.toContain('编辑')
    expect(within(c).getByText(/每次复制链接都会生成新链接，旧链接立即失效/)).toBeInTheDocument()
  })

  it('has only reading and copying for an offer that is decided or withdrawn', async () => {
    show([offer(1, '已接受'), offer(2, '已拒绝'), offer(3, '已撤回')])
    for (const status of ['已接受', '已拒绝', '已撤回']) {
      const c = await card(status)
      expect(buttons(c), status).toEqual(expect.arrayContaining(['预览', '下载PDF', '复制']))
      for (const gone of ['编辑', '发出并复制链接', '删除', '复制链接', '已接受', '已拒绝', '撤回']) expect(buttons(c), `${status} ${gone}`).not.toContain(gone)
    }
  })

  it('shows what the candidate did: the signature and when, or the reason and what they said', async () => {
    show([
      offer(1, '已接受', { candidate_decided_at: '2026-10-22T02:30:00Z', has_signature: true }),
      offer(2, '已拒绝', { rejection_reason: '薪资差距', candidate_note: '想要更高', candidate_decided_at: '2026-10-22T03:00:00Z' }),
    ])
    const accepted = await card('已接受')
    expect(within(accepted).getByText('✓ 候选人已电子签名确认')).toBeInTheDocument()
    expect(within(accepted).getByText('签名已留存系统')).toBeInTheDocument()
    const declined = await card('已拒绝')
    expect(within(declined).getByText('原因：薪资差距')).toBeInTheDocument()
    expect(within(declined).getByText('想要更高')).toBeInTheDocument()
  })

  it('says a link is locked', async () => {
    show([offer(1, '已发出', { link_locked: true })])
    expect(await screen.findByText(/链接已锁定/)).toBeInTheDocument()
  })

  it('gives somebody who may only view no way to change anything, but the preview and the copy stay', async () => {
    show([offer(1, '已发出'), offer(2, '草稿')], { canOffer: false })
    await screen.findAllByTestId('offer-card')
    expect(screen.queryByRole('button', { name: '创建 Offer' })).not.toBeInTheDocument()
    for (const name of ['编辑', '发出并复制链接', '删除', '复制链接', '已接受', '已拒绝', '撤回']) expect(screen.queryByRole('button', { name }), name).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: '预览' })).toHaveLength(2)
  })

  it('does not offer to create one for somebody in the talent pool, and says why', async () => {
    show([], { candidate: { ...candidate, candidate_scope: 'pool' } })
    expect(await screen.findByText(/储备人才库中/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '创建 Offer' })).not.toBeInTheDocument()
  })

  it('turns off sending, the link, accepting and declining of an offer of somebody in the talent pool, but keeps withdrawing', async () => {
    show([offer(1, '已发出'), offer(2, '草稿')], { candidate: { ...candidate, candidate_scope: 'pool' } })
    const sent = await card('已发出')
    for (const name of ['复制链接', '已接受', '已拒绝']) expect(within(sent).getByRole('button', { name })).toBeDisabled()
    expect(within(sent).getByRole('button', { name: '撤回' })).toBeEnabled()
    expect(within(await card('草稿')).getByRole('button', { name: '发出并复制链接' })).toBeDisabled()
    expect(screen.getByText(/储备人才库中/)).toBeInTheDocument()
  })

  it('shows a failure with a retry when the offers cannot be loaded', async () => {
    const list = vi.spyOn(offerApi, 'list').mockRejectedValue(new Error('Network Error'))
    renderWithProviders(<OfferTab candidate={candidate} canOffer />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '创建 Offer' })).not.toBeInTheDocument()
    list.mockResolvedValue(ok([]))
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(screen.queryByText(/加载失败/)).not.toBeInTheDocument())
  })
})

describe('OfferTab: the preview and the print', () => {
  it('previews the letter of a sent offer from the frozen company, then collapses it', async () => {
    show([offer(1, '已发出')])
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '预览' }))
    expect(await screen.findByRole('heading', { name: '录 用 通 知 书' })).toBeInTheDocument()
    expect(document.body.textContent).toContain('甲科技')
    expect(document.body.textContent).toContain('示例银行储蓄卡')
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '收起' }))
    expect(screen.queryByRole('heading', { name: '录 用 通 知 书' })).not.toBeInTheDocument()
  })

  it('copies the offer in a few lines', async () => {
    show([offer(1, '已发出')])
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '复制' }))
    await waitFor(() => expect(writeText).toHaveBeenCalled())
    expect(writeText.mock.calls[0][0]).toContain('聘用岗位：后端工程师')
    expect(writeText.mock.calls[0][0]).toContain('入职时间：2026-11-16')
  })

  it('opens the print view of a sent offer', async () => {
    show([offer(1, '已发出')])
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '下载PDF' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('button', { name: '打印 / 保存为 PDF' })).toBeInTheDocument()
    expect(within(dialog).getByRole('heading', { name: '录 用 通 知 书' })).toBeInTheDocument()
  })
})

// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
// picked the way the conventions describe: by the title the open popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

// the labels the open popup draws, in the order it draws them
const openOptionLabels = async () => waitFor(() => {
  const nodes = [...document.querySelectorAll('.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content')]
  if (nodes.length === 0) throw new Error('no option is open')
  return nodes.map((node) => node.textContent)
})

const fillAndPreview = async () => {
  await userEvent.click(await screen.findByRole('button', { name: '创建 Offer' }))
  await userEvent.click(screen.getByRole('combobox', { name: /签发公司/ }))
  await pickOption('甲科技 · 甲有限公司')
  await userEvent.type(screen.getByLabelText(/月薪/), '18000')
  await userEvent.type(screen.getByLabelText(/入职时间/), '2026-11-16')
  await userEvent.click(screen.getByRole('button', { name: '预览' }))
}

describe('OfferTab: creating an offer', () => {
  it('previews the letter from the form and the chosen company, and makes nothing until it is confirmed', async () => {
    show([])
    const create = vi.spyOn(offerApi, 'create')
    await fillAndPreview()
    expect(await screen.findByRole('heading', { name: '录 用 通 知 书' })).toBeInTheDocument()
    expect(document.body.textContent).toContain('已经顺利通过甲科技')
    expect(document.body.textContent).toContain('税前工资为人民币 18,000 元/月')
    expect(create).not.toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: '← 返回修改' }))
    expect(screen.getByLabelText(/月薪/)).toHaveValue(18000)
  })

  it('creates, sends and makes the link in that order, and copies the message with the link', async () => {
    show([])
    const calls: string[] = []
    const create = vi.spyOn(offerApi, 'create').mockImplementation(async () => { calls.push('create'); return ok(offer(9, '草稿')) })
    vi.spyOn(offerApi, 'send').mockImplementation(async () => { calls.push('send'); return ok(offer(9, '已发出')) })
    vi.spyOn(offerApi, 'generateLink').mockImplementation(async () => { calls.push('link'); return ok({ link: '/public/offer/TOKEN', expires_at: '2026-10-28T00:00:00Z' }) })
    await fillAndPreview()
    await userEvent.click(await screen.findByRole('button', { name: '确认无误，生成Offer并复制链接' }))
    await waitFor(() => expect(writeText).toHaveBeenCalled())
    expect(calls).toEqual(['create', 'send', 'link'])
    expect(create).toHaveBeenCalledWith(7, expect.objectContaining({
      company_id: 1, position: '后端工程师', salary_value: 18000, onboard_date: '2026-11-16', contract_years: 3, work_location: '', social_insurance_note: '', salary_structure: '',
    }))
    const text = writeText.mock.calls[0][0] as string
    expect(text).toContain('张三 您好！恭喜您通过甲科技的面试')
    expect(text).toContain('（offer3日内有效）')
    expect(text).toContain(`${window.location.origin}/public/offer/TOKEN`)
  })

  it('keeps the draft and says so when sending fails, and makes no link', async () => {
    show([])
    vi.spyOn(offerApi, 'create').mockResolvedValue(ok(offer(9, '草稿')))
    vi.spyOn(offerApi, 'send').mockImplementation(() => fail(409, 'RECRUIT_OFFER_COMPANY_INACTIVE_SEND') as never)
    const link = vi.spyOn(offerApi, 'generateLink')
    await fillAndPreview()
    await userEvent.click(await screen.findByRole('button', { name: '确认无误，生成Offer并复制链接' }))
    expect(await screen.findByText('Offer 已保存为草稿，但发出失败：签发公司已停用或不存在，无法发送 Offer')).toBeInTheDocument()
    expect(link).not.toHaveBeenCalled()
  })

  it('tells why creating failed and sends nothing on', async () => {
    show([])
    vi.spyOn(offerApi, 'create').mockImplementation(() => fail(409, 'RECRUIT_OFFER_COMPANY_INACTIVE') as never)
    const send = vi.spyOn(offerApi, 'send')
    await fillAndPreview()
    await userEvent.click(await screen.findByRole('button', { name: '确认无误，生成Offer并复制链接' }))
    expect(await screen.findByText('所选公司已停用或不存在，无法创建 Offer')).toBeInTheDocument()
    expect(send).not.toHaveBeenCalled()
  })

  it('shows the link to copy by hand when the clipboard refuses', async () => {
    show([])
    writeText.mockRejectedValue(new Error('denied'))
    vi.spyOn(offerApi, 'create').mockResolvedValue(ok(offer(9, '草稿')))
    vi.spyOn(offerApi, 'send').mockResolvedValue(ok(offer(9, '已发出')))
    vi.spyOn(offerApi, 'generateLink').mockResolvedValue(ok({ link: '/public/offer/TOKEN', expires_at: '' }))
    await fillAndPreview()
    await userEvent.click(await screen.findByRole('button', { name: '确认无误，生成Offer并复制链接' }))
    expect(await screen.findByText(new RegExp(`请手动复制以下链接：${window.location.origin}/public/offer/TOKEN`))).toBeInTheDocument()
  })

  it('says when the link could not be made', async () => {
    show([])
    vi.spyOn(offerApi, 'create').mockResolvedValue(ok(offer(9, '草稿')))
    vi.spyOn(offerApi, 'send').mockResolvedValue(ok(offer(9, '已发出')))
    vi.spyOn(offerApi, 'generateLink').mockImplementation(() => fail(409, 'RECRUIT_OFFER_PHONE_UNUSABLE') as never)
    await fillAndPreview()
    await userEvent.click(await screen.findByRole('button', { name: '确认无误，生成Offer并复制链接' }))
    expect(await screen.findByText('候选人手机号不是 11 位手机号，无法生成验证链接，请先修正手机号')).toBeInTheDocument()
    expect(writeText).not.toHaveBeenCalled()
  })
})

describe('OfferTab: actions on an offer', () => {
  it('copies a new link for a sent offer (and shows it was copied)', async () => {
    show([offer(1, '已发出')])
    const link = vi.spyOn(offerApi, 'generateLink').mockResolvedValue(ok({ link: '/public/offer/NEW', expires_at: '' }))
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '复制链接' }))
    await waitFor(() => expect(link).toHaveBeenCalledWith(7, 1))
    expect(await within(await card('已发出')).findByRole('button', { name: '已复制' })).toBeInTheDocument()
    expect(writeText.mock.calls[0][0]).toContain('/public/offer/NEW')
  })

  it('sends a draft after asking, and makes and copies the link', async () => {
    show([offer(1, '草稿')])
    const send = vi.spyOn(offerApi, 'send').mockResolvedValue(ok(offer(1, '已发出')))
    vi.spyOn(offerApi, 'generateLink').mockResolvedValue(ok({ link: '/public/offer/L', expires_at: '' }))
    await userEvent.click(within(await card('草稿')).getByRole('button', { name: '发出并复制链接' }))
    const dialog = await screen.findByRole('dialog', { name: '发出 Offer' })
    expect(send).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: '发出 Offer' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith(7, 1))
    await waitFor(() => expect(writeText).toHaveBeenCalled())
  })

  it.each([
    ['已发出', '已接受', '标记 Offer 已接受', 'accept', /待入职/],
    ['已发出', '撤回', '撤回 Offer', 'withdraw', /确认撤回此已发出的 Offer/],
  ] as const)('asks before it %s -> %s, and then does it', async (status, button, title, method, words) => {
    show([offer(1, status)])
    const call = vi.spyOn(offerApi, method).mockResolvedValue(ok(offer(1, '已接受')))
    await userEvent.click(within(await card(status)).getByRole('button', { name: button }))
    const dialog = await screen.findByRole('dialog', { name: title })
    expect(within(dialog).getByText(words)).toBeInTheDocument()
    expect(call).not.toHaveBeenCalled()
    await userEvent.click(within(dialog).getByRole('button', { name: button }))
    await waitFor(() => expect(call).toHaveBeenCalledWith(7, 1))
  })

  it('asks before it deletes a draft, and does not when asked to stop', async () => {
    show([offer(1, '草稿')])
    const remove = vi.spyOn(offerApi, 'remove').mockResolvedValue(ok(null))
    await userEvent.click(within(await card('草稿')).getByRole('button', { name: '删除' }))
    await userEvent.click(within(await screen.findByRole('dialog', { name: '删除 Offer 草稿' })).getByRole('button', { name: '取消' }))
    expect(remove).not.toHaveBeenCalled()
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    await userEvent.click(within(await card('草稿')).getByRole('button', { name: '删除' }))
    await userEvent.click(within(await screen.findByRole('dialog', { name: '删除 Offer 草稿' })).getByRole('button', { name: '删除' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(7, 1))
  })

  it('says why an action was refused', async () => {
    show([offer(1, '已发出')])
    vi.spyOn(offerApi, 'accept').mockImplementation(() => fail(400, 'RECRUIT_OFFER_ACCEPT_NOT_SENT') as never)
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '已接受' }))
    await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '已接受' }))
    expect(await screen.findByText('只有已发出的 Offer 可以标记接受')).toBeInTheDocument()
  })

  it('records a refusal with the reason, the note and whether to reject the candidate too', async () => {
    show([offer(1, '已发出')])
    const reject = vi.spyOn(offerApi, 'reject').mockResolvedValue(ok(offer(1, '已拒绝')))
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '已拒绝' }))
    const panel = await screen.findByRole('group', { name: '记录拒绝原因' })
    const confirm = within(panel).getByRole('button', { name: '确认拒绝' })
    await userEvent.click(within(panel).getByRole('checkbox'))
    expect(confirm).toBeDisabled() // moving the candidate to rejected needs a reason
    // the wording is the reason's own rule now, so it comes with the form's validation, a frame after the tick
    expect(await within(panel).findByText('勾选「移入淘汰」时必须填写拒绝原因')).toBeInTheDocument()
    expect(reject).not.toHaveBeenCalled() // and nothing was recorded on the way
    await userEvent.click(within(panel).getByRole('combobox'))
    // antd's pickable options are the popup's own items; its role="option" nodes are hidden copies of the three
    // around the active one, so the list is read where it is drawn.
    expect(await openOptionLabels()).toEqual(['请选择', '薪资差距', '竞争对手', '个人原因', '地点', '岗位不匹配', '其他'])
    await pickOption('竞争对手')
    await userEvent.type(within(panel).getByLabelText('备注'), '  去了别家  ')
    expect(confirm).toBeEnabled()
    await userEvent.click(confirm)
    await waitFor(() => expect(reject).toHaveBeenCalledWith(7, 1, { reason: '竞争对手', note: '去了别家', move_to_rejected: true }))
  })

  it('records a refusal with no reason when the candidate is not moved', async () => {
    show([offer(1, '已发出')])
    const reject = vi.spyOn(offerApi, 'reject').mockResolvedValue(ok(offer(1, '已拒绝')))
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '已拒绝' }))
    await userEvent.click(within(await screen.findByRole('group', { name: '记录拒绝原因' })).getByRole('button', { name: '确认拒绝' }))
    await waitFor(() => expect(reject).toHaveBeenCalledWith(7, 1, { reason: '', note: '', move_to_rejected: false }))
  })

  it('edits a draft: the form is filled from it and saved with an update', async () => {
    show([offer(1, '草稿', { position: '前端工程师' })])
    const update = vi.spyOn(offerApi, 'update').mockResolvedValue(ok(offer(1, '草稿')))
    await userEvent.click(within(await card('草稿')).getByRole('button', { name: '编辑' }))
    expect(await screen.findByText('编辑 Offer')).toBeInTheDocument()
    expect(screen.getByLabelText('聘用岗位')).toHaveValue('前端工程师')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(7, 1, expect.objectContaining({ company_id: 1, position: '前端工程师', salary_value: 18000 })))
  })

  it('still offers the company of a draft that has been switched off since', async () => {
    vi.spyOn(companyApi, 'listActive').mockResolvedValue(ok([]))
    show([offer(1, '草稿', { company_id: 5, company_name: '已停用公司' })])
    await userEvent.click(within(await card('草稿')).getByRole('button', { name: '编辑' }))
    // antd draws the chosen label beside the combobox input, not in it
    expect((await screen.findByRole('combobox', { name: /签发公司/ })).closest('.ant-select')).toHaveTextContent('已停用公司')
  })

  it('generates an offer email template with the confirmation link and opens the review dialog', async () => {
    show([offer(1, '已发出')], { candidate: { ...candidate, email: 'zhangsan@example.com' } })
    const link = vi.spyOn(offerApi, 'generateLink').mockResolvedValue(ok({ link: '/public/offer/EMAIL_TOKEN', expires_at: '2026-10-28T00:00:00Z' }))
    await userEvent.click(within(await card('已发出')).getByRole('button', { name: '生成 Offer 邮件' }))
    await waitFor(() => expect(link).toHaveBeenCalledWith(7, 1))
    const dialog = await screen.findByRole('dialog', { name: '审核并发送入职 Offer 邮件' })
    expect(within(dialog).getByLabelText('候选人收件邮箱')).toHaveValue('zhangsan@example.com')
    expect(within(dialog).getByLabelText('邮件主题（可编辑）')).toHaveValue('【录用通知书】甲科技 - 诚邀您加入（张三 - 后端工程师）')
    const bodyInput = within(dialog).getByLabelText('邮件正文（含确认链接，可编辑）') as HTMLTextAreaElement
    expect(bodyInput.value).toContain(`${window.location.origin}/public/offer/EMAIL_TOKEN`)
    expect(bodyInput.value).toContain('税前人民币 18,000 元/月')
    const mailtoLink = within(dialog).getByRole('link', { name: '唤起邮箱客户端发送' })
    expect(mailtoLink.getAttribute('href')).toContain('mailto:zhangsan%40example.com?subject=')
  })
})
