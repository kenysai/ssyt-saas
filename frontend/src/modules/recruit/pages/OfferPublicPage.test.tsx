import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Route, Routes } from 'react-router-dom'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { offerLinkApi, type OfferLetterData, type OfferLinkMeta } from '../api'
import { OfferPublicPage } from './OfferPublicPage'

// The pad is its own tested component: here it is a stand-in that signs when asked to.
vi.mock('../components/SignaturePad', () => ({
  SignaturePad: ({ onSave, onCancel, busy }: { onSave: (s: string) => void; onCancel: () => void; busy?: boolean }) => (
    <div role="dialog" aria-label="pad">
      <button disabled={busy} onClick={() => onSave('data:image/png;base64,SIGNED')}>sign now</button>
      <button onClick={onCancel}>close pad</button>
    </div>
  ),
}))

const ok = <T,>(data: T) => ({ success: true as const, data })
const fail = (status: number, code: string, details?: unknown) => Promise.reject({ response: { status, data: { success: false, error: { code, message: 'server words', details } } } })

const meta: OfferLinkMeta = { masked_phone: '138****5678', company_name: '演示科技', company_hr_phone: '021-5555-0100' }
const letter: OfferLetterData = {
  company_name: '演示科技', company_hr_phone: '021-5555-0100', company_payroll_bank: '', company_internship_clause: '', company_valid_days: null, company_documents: '',
  candidate_name: '张三', position: '后端工程师', contract_years: 3, probation_months: 3, probation_salary_rate: 80, salary_value: 18000, salary_text: '', salary_structure: '',
  social_insurance_note: '', benefits: '', onboard_date: '2026-11-16', onboard_time: '', work_location: '软件路 1 号', work_hours: '', offer_date: '2026年10月21日',
  status: '已发出', candidate_decided_at: null, signature_data: null,
}
const verified = (extra: object = {}) => ok({ ok: true, candidate_name: '张三', position: '后端工程师', readonly: false, status: '已发出', ...extra })

beforeEach(() => {
  vi.spyOn(offerLinkApi, 'meta').mockResolvedValue(ok(meta))
  vi.spyOn(offerLinkApi, 'verify').mockResolvedValue(verified() as never)
  vi.spyOn(offerLinkApi, 'detail').mockResolvedValue(ok(letter))
})
afterEach(() => vi.restoreAllMocks())

const show = () => renderWithProviders(
  <Routes><Route path="/public/offer/:token" element={<OfferPublicPage />} /></Routes>,
  { route: '/public/offer/TOKEN123' },
)
const digits = () => screen.findByLabelText('手机号中间 4 位')
const submit = async (value = '9012') => {
  await userEvent.type(await digits(), value)
  await userEvent.click(screen.getByRole('button', { name: '查看 Offer' }))
}
const open = async (extra: Partial<OfferLetterData> = {}, readonly = false) => {
  vi.mocked(offerLinkApi.detail).mockResolvedValue(ok({ ...letter, ...extra }))
  vi.mocked(offerLinkApi.verify).mockResolvedValue(verified({ readonly, status: extra.status ?? '已发出' }) as never)
  show()
  await submit()
  await screen.findByRole('heading', { name: '录 用 通 知 书' })
}

describe('OfferPublicPage: the page head', () => {
  it('tells the browser not to send the link on and not to index it, only while the page is open', async () => {
    const { unmount } = show()
    await digits()
    expect(document.head.querySelector('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
    expect(document.head.querySelector('meta[name="robots"]')).toHaveAttribute('content', 'noindex')
    unmount()
    expect(document.head.querySelector('meta[name="referrer"]')).toBeNull()
    expect(document.head.querySelector('meta[name="robots"]')).toBeNull()
  })
})

describe('OfferPublicPage: a link that cannot be used', () => {
  it.each([
    ['RECRUIT_OFFER_LINK_INVALID', 404, '链接无效'],
    ['RECRUIT_OFFER_LINK_EXPIRED', 410, '链接已过期'],
  ])('ends in a message for %s', async (code, status, title) => {
    vi.mocked(offerLinkApi.meta).mockImplementation(() => fail(status, code) as never)
    show()
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument()
    expect(screen.queryByLabelText('手机号中间 4 位')).not.toBeInTheDocument()
  })

  it('says a withdrawn offer has been taken back, in the server\'s wording for its code', async () => {
    vi.mocked(offerLinkApi.meta).mockImplementation(() => fail(409, 'RECRUIT_OFFER_LINK_WITHDRAWN') as never)
    show()
    expect(await screen.findByText('该 Offer 已被撤回，请联系 HR')).toBeInTheDocument()
  })

  it('does not stop at a meta that failed for another reason: the digits can still be tried', async () => {
    vi.mocked(offerLinkApi.meta).mockRejectedValue(new Error('Network Error'))
    show()
    expect(await digits()).toBeInTheDocument()
  })
})

describe('OfferPublicPage: the phone digits', () => {
  it('shows the first three and last four digits of the number as a hint, and the company', async () => {
    show()
    expect(await screen.findByText('138')).toBeInTheDocument()
    expect(screen.getByText('5678')).toBeInTheDocument()
    expect(screen.getByText('演示科技')).toBeInTheDocument()
  })

  it('takes digits only, four at most, and goes on only with four', async () => {
    show()
    const input = await digits()
    const button = screen.getByRole('button', { name: '查看 Offer' })
    expect(button).toBeDisabled()
    await userEvent.type(input, 'a9b0c1d2e3')
    expect(input).toHaveValue('9012')
    expect(button).toBeEnabled()
  })

  it('sends the digits in the body of verify and detail, never in the address', async () => {
    show()
    await submit()
    await screen.findByRole('heading', { name: '录 用 通 知 书' })
    expect(offerLinkApi.verify).toHaveBeenCalledWith('TOKEN123', '9012')
    expect(offerLinkApi.detail).toHaveBeenCalledWith('TOKEN123', '9012')
    expect(window.location.href).not.toContain('9012')
  })

  it('says how many tries are left after a wrong try, and lets the digits be changed', async () => {
    vi.mocked(offerLinkApi.verify).mockImplementation(() => fail(403, 'RECRUIT_OFFER_PHONE_MISMATCH', { remaining: 4 }) as never)
    show()
    await submit('0000')
    expect(await screen.findByText('手机号中间4位不正确，还可尝试 4 次')).toBeInTheDocument()
    expect(offerLinkApi.detail).not.toHaveBeenCalled()
    await userEvent.type(screen.getByLabelText('手机号中间 4 位'), '1')
    expect(screen.queryByText(/还可尝试/)).not.toBeInTheDocument()
  })

  it('ends in the locked message with the HR phone at the fifth wrong try (none left)', async () => {
    vi.mocked(offerLinkApi.verify).mockImplementation(() => fail(403, 'RECRUIT_OFFER_PHONE_MISMATCH', { remaining: 0 }) as never)
    show()
    await submit('0000')
    expect(await screen.findByRole('heading', { name: '验证次数过多' })).toBeInTheDocument()
    expect(screen.getByText('验证次数过多，请联系 HR 重新生成链接')).toBeInTheDocument()
    expect(screen.getByText('HR 联系电话：021-5555-0100')).toBeInTheDocument()
  })

  it('ends in the locked message when the server says the link is locked', async () => {
    vi.mocked(offerLinkApi.verify).mockImplementation(() => fail(429, 'RECRUIT_OFFER_LINK_LOCKED') as never)
    show()
    await submit()
    expect(await screen.findByRole('heading', { name: '验证次数过多' })).toBeInTheDocument()
  })

  it.each([
    ['RECRUIT_OFFER_LINK_TOO_MANY', 429, '尝试过于频繁，请稍后再试'],
    ['RECRUIT_OFFER_PHONE_INCOMPLETE', 400, '候选人手机信息不完整，请联系 HR'],
  ])('tells %s where it happened, and the digits can be tried again', async (code, status, words) => {
    vi.mocked(offerLinkApi.verify).mockImplementation(() => fail(status, code) as never)
    show()
    await submit()
    expect(await screen.findByText(words)).toBeInTheDocument()
    expect(screen.getByLabelText('手机号中间 4 位')).toBeInTheDocument()
  })

  it('has an expired link end the page even when it was only found out on verifying', async () => {
    vi.mocked(offerLinkApi.verify).mockImplementation(() => fail(410, 'RECRUIT_OFFER_LINK_EXPIRED') as never)
    show()
    await submit()
    expect(await screen.findByRole('heading', { name: '链接已过期' })).toBeInTheDocument()
  })

  it('says verifying failed in plain words when nothing came back', async () => {
    vi.mocked(offerLinkApi.verify).mockRejectedValue(new Error('Network Error'))
    show()
    await submit()
    expect(await screen.findByText('验证失败，请稍后重试')).toBeInTheDocument()
  })
})

describe('OfferPublicPage: the letter', () => {
  it('shows the letter with the ways to answer it', async () => {
    await open()
    expect(screen.getByRole('button', { name: '签名并接受 Offer' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '婉拒此次邀请' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '打印 / 保存为 PDF' })).toBeInTheDocument()
    expect(document.body.textContent).toContain('后端工程师')
  })

  it('shows an accepted letter for reading only, with when it was signed', async () => {
    await open({ status: '已接受', candidate_decided_at: '2026-10-22T02:30:00Z', signature_data: 'data:image/png;base64,AA' }, true)
    expect(screen.getByText(/您已于 \d{4}-\d{2}-\d{2} \d{2}:\d{2} 签收此 Offer/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '签名并接受 Offer' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '婉拒此次邀请' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '打印 / 保存为 PDF' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: '候选人签名' })).toBeInTheDocument()
  })

  it('shows a declined letter as the archive copy, and one HR closed without claiming the candidate did', async () => {
    await open({ status: '已拒绝', candidate_decided_at: '2026-10-22T02:30:00Z' }, true)
    expect(screen.getByText('您已婉拒此 Offer，以下为存档版本')).toBeInTheDocument()
  })

  it('does not say an offer HR closed was the candidate\'s own decision', async () => {
    await open({ status: '已拒绝', candidate_decided_at: null }, true)
    expect(screen.queryByText(/您已婉拒/)).not.toBeInTheDocument()
    expect(screen.getByText('此 Offer 已关闭，以下为存档版本')).toBeInTheDocument()
  })

  it('does not print inside the WeChat browser, and says what to do instead', async () => {
    const print = vi.spyOn(window, 'print').mockImplementation(() => {})
    const ua = vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 MicroMessenger/8.0')
    await open()
    await userEvent.click(screen.getByRole('button', { name: '打印 / 保存为 PDF' }))
    expect(await screen.findByText(/微信内置浏览器不支持打印/)).toBeInTheDocument()
    expect(print).not.toHaveBeenCalled()
    ua.mockRestore()
  })

  it('prints in any other browser', async () => {
    const print = vi.spyOn(window, 'print').mockImplementation(() => {})
    await open()
    await userEvent.click(screen.getByRole('button', { name: '打印 / 保存为 PDF' }))
    expect(print).toHaveBeenCalledTimes(1)
  })
})

describe('OfferPublicPage: accepting', () => {
  it('signs and accepts, then thanks, then shows the letter with the signature', async () => {
    const accept = vi.spyOn(offerLinkApi, 'accept').mockResolvedValue(ok({ ok: true }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: '签名并接受 Offer' }))
    await userEvent.click(await screen.findByRole('button', { name: 'sign now' }))
    await waitFor(() => expect(accept).toHaveBeenCalledWith('TOKEN123', '9012', 'data:image/png;base64,SIGNED'))
    expect(await screen.findByText('录用通知书已签收！')).toBeInTheDocument()
    expect(screen.getByText('感谢您选择演示科技，期待与您共同创造未来！')).toBeInTheDocument()
    expect(screen.getByText('预计报到日期：2026-11-16')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '查看 / 打印录用通知书' }))
    expect(await screen.findByRole('img', { name: '候选人签名' })).toHaveAttribute('src', 'data:image/png;base64,SIGNED')
    expect(screen.queryByRole('button', { name: '签名并接受 Offer' })).not.toBeInTheDocument()
  })

  it('stays on the pad with the server\'s words when the signature is refused', async () => {
    vi.spyOn(offerLinkApi, 'accept').mockImplementation(() => fail(400, 'RECRUIT_OFFER_SIGNATURE_TOO_LARGE', { max_kb: 200 }) as never)
    await open()
    await userEvent.click(screen.getByRole('button', { name: '签名并接受 Offer' }))
    await userEvent.click(await screen.findByRole('button', { name: 'sign now' }))
    expect(await screen.findByText('签名图片不能超过 200 KB')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'sign now' })).toBeEnabled()
    expect(screen.queryByText('录用通知书已签收！')).not.toBeInTheDocument()
  })

  it('ends in a message when the offer can no longer be accepted', async () => {
    vi.spyOn(offerLinkApi, 'accept').mockImplementation(() => fail(409, 'RECRUIT_OFFER_LINK_NOT_ACCEPTABLE') as never)
    await open()
    await userEvent.click(screen.getByRole('button', { name: '签名并接受 Offer' }))
    await userEvent.click(await screen.findByRole('button', { name: 'sign now' }))
    expect(await screen.findByText('该 Offer 当前状态不可接受')).toBeInTheDocument()
  })

  it('can close the pad without signing', async () => {
    const accept = vi.spyOn(offerLinkApi, 'accept')
    await open()
    await userEvent.click(screen.getByRole('button', { name: '签名并接受 Offer' }))
    await userEvent.click(await screen.findByRole('button', { name: 'close pad' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(accept).not.toHaveBeenCalled()
  })
})

describe('OfferPublicPage: declining', () => {
  it('needs a reason, sends it with the note, and thanks', async () => {
    const decline = vi.spyOn(offerLinkApi, 'decline').mockResolvedValue(ok({ ok: true }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: '婉拒此次邀请' }))
    const confirm = await screen.findByRole('button', { name: '确认婉拒' })
    expect(confirm).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: '地点因素' }))
    await userEvent.type(screen.getByLabelText('补充说明（可选）'), '  太远了  ')
    await userEvent.click(confirm)
    await waitFor(() => expect(decline).toHaveBeenCalledWith('TOKEN123', '9012', '地点因素', '太远了'))
    expect(await screen.findByText('已收到您的反馈')).toBeInTheDocument()
  })

  it('then shows the letter as the candidate\'s own archive copy, with nothing left to answer', async () => {
    vi.spyOn(offerLinkApi, 'decline').mockResolvedValue(ok({ ok: true }))
    await open()
    await userEvent.click(screen.getByRole('button', { name: '婉拒此次邀请' }))
    await userEvent.click(await screen.findByRole('button', { name: '其他原因' }))
    await userEvent.click(screen.getByRole('button', { name: '确认婉拒' }))
    await userEvent.click(await screen.findByRole('button', { name: '查看 / 打印录用通知书' }))
    expect(await screen.findByText('您已婉拒此 Offer，以下为存档版本')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '签名并接受 Offer' })).not.toBeInTheDocument()
  })

  it('offers the six reasons', async () => {
    await open()
    await userEvent.click(screen.getByRole('button', { name: '婉拒此次邀请' }))
    for (const r of ['薪资差距', '竞争对手', '个人原因', '地点因素', '岗位不匹配', '其他原因']) expect(await screen.findByRole('button', { name: r })).toBeInTheDocument()
  })

  it('goes back to the letter', async () => {
    await open()
    await userEvent.click(screen.getByRole('button', { name: '婉拒此次邀请' }))
    await userEvent.click(await screen.findByRole('button', { name: '返回查看 Offer' }))
    expect(await screen.findByRole('heading', { name: '录 用 通 知 书' })).toBeInTheDocument()
  })

  it('shows the words of the code when declining is refused', async () => {
    vi.spyOn(offerLinkApi, 'decline').mockImplementation(() => fail(409, 'RECRUIT_OFFER_LINK_NOT_DECLINABLE') as never)
    await open()
    await userEvent.click(screen.getByRole('button', { name: '婉拒此次邀请' }))
    await userEvent.click(await screen.findByRole('button', { name: '其他原因' }))
    await userEvent.click(screen.getByRole('button', { name: '确认婉拒' }))
    expect(await screen.findByText('该 Offer 当前状态不可操作')).toBeInTheDocument()
  })
})
